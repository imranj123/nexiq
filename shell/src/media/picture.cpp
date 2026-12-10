#include "media/picture.h"

#include <lcms2.h>
#include <png.h>
#include <turbojpeg.h>
#include <webp/decode.h>

#include <algorithm>
#include <array>
#include <cmath>
#include <csetjmp>
#include <cstring>
#include <string_view>

namespace nexiq {
namespace {

// Straight-alpha RGBA as decoded, top row first.
struct Raw {
  int width = 0;
  int height = 0;
  std::vector<uint8_t> rgba;
  std::vector<uint8_t> icc;
  int orientation = 1;
};

struct Box {
  float x, y, width, height;
};

bool starts(std::span<const uint8_t> bytes, std::string_view prefix) {
  return bytes.size() >= prefix.size() && std::memcmp(bytes.data(), prefix.data(), prefix.size()) == 0;
}

// Only the scale the picture is decoded at: as small as possible while still
// covering (or fitting) the box, never larger than the picture.
float decode_scale(int width, int height, Size box, Fit fit) {
  const float sx = static_cast<float>(box.width) / static_cast<float>(width);
  const float sy = static_cast<float>(box.height) / static_cast<float>(height);
  return std::min(1.0f, fit == Fit::cover ? std::max(sx, sy) : std::min(sx, sy));
}

int exif_orientation(std::span<const uint8_t> tiff) {
  if (tiff.size() < 8) return 1;
  const bool little = tiff[0] == 'I';
  const auto read16 = [&](size_t at) -> unsigned {
    return little ? tiff[at] | tiff[at + 1] << 8 : tiff[at] << 8 | tiff[at + 1];
  };
  const auto read32 = [&](size_t at) -> size_t {
    return little ? read16(at) | read16(at + 2) << 16 : read16(at) << 16 | read16(at + 2);
  };
  const size_t ifd = read32(4);
  if (ifd + 2 > tiff.size()) return 1;
  const unsigned entries = read16(ifd);
  for (unsigned i = 0; i < entries; ++i) {
    const size_t entry = ifd + 2 + i * 12;
    if (entry + 12 > tiff.size()) break;
    if (read16(entry) == 0x0112) {
      const auto value = static_cast<int>(read16(entry + 8));
      return value >= 1 && value <= 8 ? value : 1;
    }
  }
  return 1;
}

void read_jpeg_markers(std::span<const uint8_t> bytes, Raw& raw) {
  std::vector<std::pair<int, std::span<const uint8_t>>> icc;
  size_t i = 2;
  while (i + 4 <= bytes.size() && bytes[i] == 0xFF) {
    const uint8_t marker = bytes[i + 1];
    if (marker == 0xDA) break;
    const size_t length = static_cast<size_t>(bytes[i + 2] << 8 | bytes[i + 3]);
    if (length < 2 || i + 2 + length > bytes.size()) break;
    const auto payload = bytes.subspan(i + 4, length - 2);
    if (marker == 0xE1 && starts(payload, std::string_view("Exif\0\0", 6))) {
      raw.orientation = exif_orientation(payload.subspan(6));
    } else if (marker == 0xE2 && payload.size() > 14 &&
               starts(payload, std::string_view("ICC_PROFILE\0", 12))) {
      icc.emplace_back(payload[12], payload.subspan(14));
    }
    i += 2 + length;
  }
  std::ranges::sort(icc, {}, &std::pair<int, std::span<const uint8_t>>::first);
  for (const auto& [sequence, chunk] : icc) raw.icc.insert(raw.icc.end(), chunk.begin(), chunk.end());
}

bool decode_jpeg(std::span<const uint8_t> bytes, Size box, Fit fit, Raw& raw) {
  read_jpeg_markers(bytes, raw);
  tjhandle tj = tjInitDecompress();
  if (!tj) return false;
  int width = 0, height = 0, subsampling = 0, colourspace = 0;
  auto* data = const_cast<unsigned char*>(bytes.data());
  const auto size = static_cast<unsigned long>(bytes.size());
  bool ok = tjDecompressHeader3(tj, data, size, &width, &height, &subsampling, &colourspace) == 0;
  if (ok) {
    const bool turned = raw.orientation >= 5;
    const float s = turned ? decode_scale(height, width, box, fit) : decode_scale(width, height, box, fit);
    const auto need_w = static_cast<int>(std::ceil(static_cast<float>(width) * s));
    const auto need_h = static_cast<int>(std::ceil(static_cast<float>(height) * s));
    int count = 0;
    const tjscalingfactor* factors = tjGetScalingFactors(&count);
    tjscalingfactor best{1, 1};
    for (int f = 0; f < count; ++f) {
      const int w = TJSCALED(width, factors[f]);
      const int h = TJSCALED(height, factors[f]);
      if (w >= need_w && h >= need_h && w < TJSCALED(width, best)) best = factors[f];
    }
    raw.width = TJSCALED(width, best);
    raw.height = TJSCALED(height, best);
    raw.rgba.resize(static_cast<size_t>(raw.width) * raw.height * 4);
    const bool cmyk = colourspace == TJCS_CMYK || colourspace == TJCS_YCCK;
    ok = tjDecompress2(tj, data, size, raw.rgba.data(), raw.width, 0, raw.height,
                       cmyk ? TJPF_CMYK : TJPF_RGBA, TJFLAG_ACCURATEDCT) == 0;
    if (ok && cmyk) {
      // Adobe writes CMYK inverted, so ink-free is 255.
      for (size_t p = 0; p < raw.rgba.size(); p += 4) {
        const unsigned k = raw.rgba[p + 3];
        for (size_t c = 0; c < 3; ++c)
          raw.rgba[p + c] = static_cast<uint8_t>((raw.rgba[p + c] * k + 127) / 255);
        raw.rgba[p + 3] = 255;
      }
      raw.icc.clear();
    }
  }
  tjDestroy(tj);
  return ok;
}

struct PngSource {
  std::span<const uint8_t> bytes;
  size_t at = 0;
};

void read_png_bytes(png_structp png, png_bytep out, png_size_t length) {
  auto* source = static_cast<PngSource*>(png_get_io_ptr(png));
  if (source->at + length > source->bytes.size()) png_error(png, "truncated");
  std::memcpy(out, source->bytes.data() + source->at, length);
  source->at += length;
}

bool decode_png(std::span<const uint8_t> bytes, Raw& raw) {
  png_structp png = png_create_read_struct(PNG_LIBPNG_VER_STRING, nullptr, nullptr, nullptr);
  if (!png) return false;
  png_infop info = png_create_info_struct(png);
  PngSource source{bytes};
  std::vector<png_bytep> rows;
  if (setjmp(png_jmpbuf(png))) {
    png_destroy_read_struct(&png, &info, nullptr);
    return false;
  }
  png_set_read_fn(png, &source, read_png_bytes);
  png_read_info(png, info);
  png_set_expand(png);
  png_set_strip_16(png);
  png_set_gray_to_rgb(png);
  png_set_add_alpha(png, 0xFF, PNG_FILLER_AFTER);
  png_set_interlace_handling(png);
  png_read_update_info(png, info);

  png_charp name = nullptr;
  int compression = 0;
  png_bytep profile = nullptr;
  png_uint_32 profile_length = 0;
  if (png_get_iCCP(png, info, &name, &compression, &profile, &profile_length)) {
    raw.icc.assign(profile, profile + profile_length);
  }
  raw.width = static_cast<int>(png_get_image_width(png, info));
  raw.height = static_cast<int>(png_get_image_height(png, info));
  raw.rgba.resize(static_cast<size_t>(raw.width) * raw.height * 4);
  rows.resize(static_cast<size_t>(raw.height));
  for (int y = 0; y < raw.height; ++y)
    rows[static_cast<size_t>(y)] = raw.rgba.data() + static_cast<size_t>(y) * raw.width * 4;
  png_read_image(png, rows.data());
  png_destroy_read_struct(&png, &info, nullptr);
  return true;
}

bool decode_webp(std::span<const uint8_t> bytes, Size box, Fit fit, Raw& raw) {
  WebPDecoderConfig config;
  if (!WebPInitDecoderConfig(&config) ||
      WebPGetFeatures(bytes.data(), bytes.size(), &config.input) != VP8_STATUS_OK) {
    return false;
  }
  const int width = config.input.width;
  const int height = config.input.height;
  const float s = decode_scale(width, height, box, fit);
  raw.width = width;
  raw.height = height;
  if (s < 1) {
    raw.width = std::max(1, static_cast<int>(std::ceil(static_cast<float>(width) * s)));
    raw.height = std::max(1, static_cast<int>(std::ceil(static_cast<float>(height) * s)));
    config.options.use_scaling = 1;
    config.options.scaled_width = raw.width;
    config.options.scaled_height = raw.height;
  }
  raw.rgba.resize(static_cast<size_t>(raw.width) * raw.height * 4);
  config.output.colorspace = MODE_RGBA;
  config.output.is_external_memory = 1;
  config.output.u.RGBA.rgba = raw.rgba.data();
  config.output.u.RGBA.stride = raw.width * 4;
  config.output.u.RGBA.size = raw.rgba.size();
  const bool ok = WebPDecode(bytes.data(), bytes.size(), &config) == VP8_STATUS_OK;
  WebPFreeDecBuffer(&config.output);
  return ok;
}

void to_srgb(Raw& raw) {
  if (raw.icc.empty()) return;
  cmsHPROFILE in = cmsOpenProfileFromMem(raw.icc.data(), static_cast<cmsUInt32Number>(raw.icc.size()));
  if (!in) return;
  if (cmsGetColorSpace(in) == cmsSigRgbData) {
    cmsHPROFILE srgb = cmsCreate_sRGBProfile();
    cmsHTRANSFORM t =
        cmsCreateTransform(in, TYPE_RGBA_8, srgb, TYPE_RGBA_8, INTENT_PERCEPTUAL, cmsFLAGS_COPY_ALPHA);
    if (t) {
      cmsDoTransform(t, raw.rgba.data(), raw.rgba.data(), static_cast<cmsUInt32Number>(raw.rgba.size() / 4));
      cmsDeleteTransform(t);
    }
    cmsCloseProfile(srgb);
  }
  cmsCloseProfile(in);
}

void orient(Raw& raw) {
  const int o = raw.orientation;
  if (o <= 1) return;
  const int w = raw.width, h = raw.height;
  const bool turned = o >= 5;
  const int ow = turned ? h : w, oh = turned ? w : h;
  std::vector<uint8_t> out(raw.rgba.size());
  for (int y = 0; y < oh; ++y) {
    for (int x = 0; x < ow; ++x) {
      int sx = x, sy = y;
      switch (o) {
        case 2:
          sx = w - 1 - x;
          break;
        case 3:
          sx = w - 1 - x, sy = h - 1 - y;
          break;
        case 4:
          sy = h - 1 - y;
          break;
        case 5:
          sx = y, sy = x;
          break;
        case 6:
          sx = y, sy = h - 1 - x;
          break;
        case 7:
          sx = w - 1 - y, sy = h - 1 - x;
          break;
        case 8:
          sx = w - 1 - y, sy = x;
          break;
      }
      std::memcpy(&out[(static_cast<size_t>(y) * ow + x) * 4],
                  &raw.rgba[(static_cast<size_t>(sy) * w + sx) * 4], 4);
    }
  }
  raw.rgba = std::move(out);
  raw.width = ow;
  raw.height = oh;
  raw.orientation = 1;
}

const std::array<float, 256>& linear_table() {
  static const auto table = [] {
    std::array<float, 256> t{};
    for (int i = 0; i < 256; ++i) {
      const float c = static_cast<float>(i) / 255;
      t[static_cast<size_t>(i)] = c <= 0.04045f ? c / 12.92f : std::pow((c + 0.055f) / 1.055f, 2.4f);
    }
    return t;
  }();
  return table;
}

constexpr int encode_steps = 4096;

const std::array<uint8_t, encode_steps + 1>& encode_table() {
  static const auto table = [] {
    std::array<uint8_t, encode_steps + 1> t{};
    for (int i = 0; i <= encode_steps; ++i) {
      const float l = static_cast<float>(i) / encode_steps;
      const float c = l <= 0.0031308f ? l * 12.92f : 1.055f * std::pow(l, 1 / 2.4f) - 0.055f;
      t[static_cast<size_t>(i)] = static_cast<uint8_t>(std::lround(std::clamp(c, 0.0f, 1.0f) * 255));
    }
    return t;
  }();
  return table;
}

struct Tap {
  int from;
  int count;
  size_t weights;
};

// Area-average weights from a span of the source onto `out` samples.
std::vector<Tap> taps(float start, float length, int out, std::vector<float>& weights) {
  std::vector<Tap> result(static_cast<size_t>(out));
  const float step = length / static_cast<float>(out);
  for (int o = 0; o < out; ++o) {
    const float a = start + step * static_cast<float>(o);
    const float b = a + step;
    const int first = static_cast<int>(std::floor(a));
    const int last = static_cast<int>(std::ceil(b)) - 1;
    Tap& tap = result[static_cast<size_t>(o)];
    tap = {first, last - first + 1, weights.size()};
    for (int s = first; s <= last; ++s) {
      const float cover = std::min(b, static_cast<float>(s + 1)) - std::max(a, static_cast<float>(s));
      weights.push_back(cover / step);
    }
  }
  return result;
}

// Averages in linear light with premultiplied alpha, then encodes sRGB and
// premultiplies again in the space the compositor blends in.
Picture resample(const Raw& raw, Box from, Size out) {
  const auto& linear = linear_table();
  const auto& encode = encode_table();
  std::vector<float> x_weights, y_weights;
  const auto xs = taps(from.x, from.width, out.width, x_weights);
  const auto ys = taps(from.y, from.height, out.height, y_weights);

  Picture picture{out, std::vector<uint8_t>(static_cast<size_t>(out.width) * out.height * 4)};
  std::vector<float> row(static_cast<size_t>(out.width) * 4);
  std::vector<float> sum(row.size());
  for (int oy = 0; oy < out.height; ++oy) {
    std::ranges::fill(sum, 0.0f);
    const Tap& ty = ys[static_cast<size_t>(oy)];
    for (int k = 0; k < ty.count; ++k) {
      const int sy = std::clamp(ty.from + k, 0, raw.height - 1);
      const float wy = y_weights[ty.weights + static_cast<size_t>(k)];
      const uint8_t* src = &raw.rgba[static_cast<size_t>(sy) * raw.width * 4];
      for (int ox = 0; ox < out.width; ++ox) {
        const Tap& tx = xs[static_cast<size_t>(ox)];
        float r = 0, g = 0, b = 0, a = 0;
        for (int j = 0; j < tx.count; ++j) {
          const uint8_t* p = src + static_cast<size_t>(std::clamp(tx.from + j, 0, raw.width - 1)) * 4;
          const float w = x_weights[tx.weights + static_cast<size_t>(j)] * static_cast<float>(p[3]) / 255;
          r += linear[p[0]] * w;
          g += linear[p[1]] * w;
          b += linear[p[2]] * w;
          a += w;
        }
        float* s = &sum[static_cast<size_t>(ox) * 4];
        s[0] += r * wy;
        s[1] += g * wy;
        s[2] += b * wy;
        s[3] += a * wy;
      }
    }
    uint8_t* dst = &picture.rgba[static_cast<size_t>(oy) * out.width * 4];
    for (int ox = 0; ox < out.width; ++ox) {
      const float* s = &sum[static_cast<size_t>(ox) * 4];
      const float a = std::clamp(s[3], 0.0f, 1.0f);
      uint8_t* d = dst + static_cast<size_t>(ox) * 4;
      for (int c = 0; c < 3; ++c) {
        const float straight = a > 0 ? std::clamp(s[c] / a, 0.0f, 1.0f) : 0.0f;
        const float encoded = encode[static_cast<size_t>(std::lround(straight * encode_steps))];
        d[c] = static_cast<uint8_t>(std::lround(encoded * a));
      }
      d[3] = static_cast<uint8_t>(std::lround(a * 255));
    }
  }
  return picture;
}

}  // namespace

std::optional<Picture> decode_picture(std::span<const uint8_t> bytes, Size box, Fit fit) {
  if (box.width <= 0 || box.height <= 0) return std::nullopt;
  Raw raw;
  bool ok = false;
  if (starts(bytes, "\xFF\xD8")) {
    ok = decode_jpeg(bytes, box, fit, raw);
  } else if (starts(bytes, "\x89PNG")) {
    ok = decode_png(bytes, raw);
  } else if (starts(bytes, "RIFF") && bytes.size() > 12 && std::memcmp(bytes.data() + 8, "WEBP", 4) == 0) {
    ok = decode_webp(bytes, box, fit, raw);
  }
  if (!ok || raw.width <= 0 || raw.height <= 0) return std::nullopt;

  to_srgb(raw);
  orient(raw);
  const auto w = static_cast<float>(raw.width);
  const auto h = static_cast<float>(raw.height);
  const auto bw = static_cast<float>(box.width);
  const auto bh = static_cast<float>(box.height);
  Box from{0, 0, w, h};
  if (fit == Fit::cover) {
    if (w / h > bw / bh) {
      from.width = h * bw / bh;
      from.x = (w - from.width) / 2;
    } else {
      from.height = w * bh / bw;
      from.y = (h - from.height) / 2;
    }
  }
  const float scale = std::min(1.0f, fit == Fit::cover ? bw / from.width : std::min(bw / w, bh / h));
  const Size out{std::max(1, static_cast<int>(std::lround(from.width * scale))),
                 std::max(1, static_cast<int>(std::lround(from.height * scale)))};
  return resample(raw, from, out);
}

}  // namespace nexiq
