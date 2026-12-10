#include "media/images.h"

#include <gtest/gtest.h>
#include <lcms2.h>
#include <png.h>
#include <turbojpeg.h>
#include <webp/encode.h>

#include <array>
#include <filesystem>
#include <fstream>
#include <functional>

#include "media/picture.h"
#include "platform/display.h"

namespace nexiq {
namespace {

using Rgb = std::array<int, 3>;
using Paint = std::function<Rgb(int x, int y)>;

std::vector<uint8_t> pixels(int w, int h, const Paint& paint, int alpha = 255) {
  std::vector<uint8_t> out(static_cast<size_t>(w) * h * 4);
  for (int y = 0; y < h; ++y) {
    for (int x = 0; x < w; ++x) {
      const Rgb c = paint(x, y);
      uint8_t* p = &out[(static_cast<size_t>(y) * w + x) * 4];
      p[0] = static_cast<uint8_t>(c[0]), p[1] = static_cast<uint8_t>(c[1]), p[2] = static_cast<uint8_t>(c[2]);
      p[3] = static_cast<uint8_t>(alpha);
    }
  }
  return out;
}

std::vector<uint8_t> jpeg(int w, int h, const Paint& paint) {
  tjhandle tj = tjInitCompress();
  auto rgba = pixels(w, h, paint);
  unsigned char* data = nullptr;
  unsigned long size = 0;
  tjCompress2(tj, rgba.data(), w, 0, h, TJPF_RGBA, &data, &size, TJSAMP_444, 98, TJFLAG_ACCURATEDCT);
  std::vector<uint8_t> out(data, data + size);
  tjFree(data);
  tjDestroy(tj);
  return out;
}

std::vector<uint8_t> with_marker(std::vector<uint8_t> jpeg, uint8_t marker,
                                 const std::vector<uint8_t>& payload) {
  const size_t length = payload.size() + 2;
  std::vector<uint8_t> segment{0xFF, marker, static_cast<uint8_t>(length >> 8), static_cast<uint8_t>(length)};
  segment.insert(segment.end(), payload.begin(), payload.end());
  jpeg.insert(jpeg.begin() + 2, segment.begin(), segment.end());
  return jpeg;
}

std::vector<uint8_t> exif_orientation(int value) {
  std::vector<uint8_t> p{'E', 'x', 'i', 'f', 0,    0,    'I', 'I', 42, 0, 8, 0,
                         0,   0,   1,   0,   0x12, 0x01, 3,   0,   1,  0, 0, 0};
  p.push_back(static_cast<uint8_t>(value));
  p.insert(p.end(), {0, 0, 0, 0, 0, 0, 0});
  return p;
}

std::vector<uint8_t> display_p3_icc() {
  cmsCIExyY white{0.3127, 0.3290, 1};
  cmsCIExyYTRIPLE primaries{{0.680, 0.320, 1}, {0.265, 0.690, 1}, {0.150, 0.060, 1}};
  const cmsFloat64Number srgb_curve[] = {2.4, 1 / 1.055, 0.055 / 1.055, 1 / 12.92, 0.04045};
  cmsToneCurve* curve = cmsBuildParametricToneCurve(nullptr, 4, srgb_curve);
  cmsToneCurve* curves[3] = {curve, curve, curve};
  cmsHPROFILE p3 = cmsCreateRGBProfile(&white, &primaries, curves);
  cmsUInt32Number size = 0;
  cmsSaveProfileToMem(p3, nullptr, &size);
  std::vector<uint8_t> icc(size);
  cmsSaveProfileToMem(p3, icc.data(), &size);
  cmsCloseProfile(p3);
  cmsFreeToneCurve(curve);
  std::vector<uint8_t> payload{'I', 'C', 'C', '_', 'P', 'R', 'O', 'F', 'I', 'L', 'E', 0, 1, 1};
  payload.insert(payload.end(), icc.begin(), icc.end());
  return payload;
}

Rgb at(const Picture& p, int x, int y) {
  const uint8_t* q = &p.rgba[(static_cast<size_t>(y) * p.size.width + x) * 4];
  return {q[0], q[1], q[2]};
}

void expect_near(Rgb got, Rgb want, int tolerance) {
  for (int c = 0; c < 3; ++c) EXPECT_NEAR(got[c], want[c], tolerance) << "channel " << c;
}

TEST(Picture, AJpegIsDecodedToTheBoxItCovers) {
  const auto bytes = jpeg(1600, 1200, [](int, int) { return Rgb{200, 120, 40}; });
  const auto p = decode_picture(bytes, {400, 200}, Fit::cover);
  ASSERT_TRUE(p);
  EXPECT_EQ(p->size.width, 400);
  EXPECT_EQ(p->size.height, 200);
  expect_near(at(*p, 200, 100), {200, 120, 40}, 2);
}

TEST(Picture, CoverCropsTheMiddleContainFitsTheWhole) {
  const auto bytes = jpeg(300, 100, [](int x, int) {
    return x < 100 ? Rgb{255, 0, 0} : x < 200 ? Rgb{0, 255, 0} : Rgb{0, 0, 255};
  });
  const auto cover = decode_picture(bytes, {100, 100}, Fit::cover);
  EXPECT_EQ(cover->size.width, 100);
  expect_near(at(*cover, 50, 50), {0, 255, 0}, 8);
  expect_near(at(*cover, 2, 50), {0, 255, 0}, 8);

  const auto contain = decode_picture(bytes, {150, 150}, Fit::contain);
  EXPECT_EQ(contain->size.width, 150);
  EXPECT_EQ(contain->size.height, 50);
  expect_near(at(*contain, 5, 25), {255, 0, 0}, 8);
}

TEST(Picture, ASmallPictureKeepsItsSize) {
  const auto bytes = jpeg(64, 32, [](int, int) { return Rgb{10, 20, 30}; });
  const auto p = decode_picture(bytes, {1280, 640}, Fit::cover);
  EXPECT_EQ(p->size.width, 64);
  EXPECT_EQ(p->size.height, 32);
}

TEST(Picture, ExifOrientationTurnsThePicture) {
  const auto bytes = jpeg(40, 20, [](int x, int) { return x < 20 ? Rgb{255, 0, 0} : Rgb{0, 0, 255}; });
  const auto p = decode_picture(with_marker(bytes, 0xE1, exif_orientation(6)), {100, 100}, Fit::contain);
  ASSERT_TRUE(p);
  EXPECT_EQ(p->size.width, 20);
  EXPECT_EQ(p->size.height, 40);
  expect_near(at(*p, 10, 5), {255, 0, 0}, 8);
  expect_near(at(*p, 10, 35), {0, 0, 255}, 8);
}

TEST(Picture, DisplayP3BecomesSrgb) {
  const auto plain = jpeg(16, 16, [](int, int) { return Rgb{200, 100, 50}; });
  const auto p3 = decode_picture(with_marker(plain, 0xE2, display_p3_icc()), {16, 16}, Fit::cover);
  const auto srgb = decode_picture(plain, {16, 16}, Fit::cover);
  EXPECT_GT(at(*p3, 8, 8)[0], at(*srgb, 8, 8)[0] + 8) << "P3 red is redder than sRGB's";
  EXPECT_LT(at(*p3, 8, 8)[2], at(*srgb, 8, 8)[2]);
}

TEST(Picture, DownscalingAveragesLightNotNumbers) {
  std::vector<uint8_t> png;
  {
    auto rgba = pixels(64, 64, [](int x, int y) { return (x + y) % 2 ? Rgb{255, 255, 255} : Rgb{0, 0, 0}; });
    png_image image{};
    image.version = PNG_IMAGE_VERSION;
    image.width = 64;
    image.height = 64;
    image.format = PNG_FORMAT_RGBA;
    png_alloc_size_t size = 0;
    png_image_write_to_memory(&image, nullptr, &size, 0, rgba.data(), 0, nullptr);
    png.resize(size);
    png_image_write_to_memory(&image, png.data(), &size, 0, rgba.data(), 0, nullptr);
  }
  const auto p = decode_picture(png, {32, 32}, Fit::cover);
  ASSERT_TRUE(p);
  EXPECT_NEAR(at(*p, 16, 16)[0], 188, 2) << "half the light is sRGB 188, not 128";
}

TEST(Picture, AlphaIsPremultiplied) {
  auto rgba = pixels(8, 8, [](int, int) { return Rgb{255, 255, 255}; }, 128);
  uint8_t* data = nullptr;
  const size_t size = WebPEncodeLosslessRGBA(rgba.data(), 8, 8, 32, &data);
  const std::vector<uint8_t> webp(data, data + size);
  WebPFree(data);
  const auto p = decode_picture(webp, {8, 8}, Fit::cover);
  ASSERT_TRUE(p);
  EXPECT_NEAR(p->rgba[3], 128, 1);
  EXPECT_NEAR(p->rgba[0], 128, 1);
}

TEST(Picture, NotAPictureIsNothing) {
  const std::vector<uint8_t> junk{0xFF, 0xD8, 0xFF, 0x00, 1, 2, 3};
  EXPECT_FALSE(decode_picture(junk, {10, 10}, Fit::cover));
  EXPECT_FALSE(decode_picture(std::vector<uint8_t>{'h', 'i'}, {10, 10}, Fit::cover));
}

#if defined(NEXIQ_HEADLESS)
TEST(Images, UploadsInSlicesThenEvictsTheOldest) {
  auto display = open_display(Backend::headless, {64, 64});
  const auto dir = std::filesystem::temp_directory_path() / "nexiq-images-test";
  std::filesystem::create_directories(dir);
  for (const char* name : {"a.jpg", "b.jpg"}) {
    const auto bytes = jpeg(400, 200, [](int x, int) { return Rgb{x % 256, 80, 160}; });
    std::ofstream(dir / name, std::ios::binary)
        .write(reinterpret_cast<const char*>(bytes.data()), static_cast<long>(bytes.size()));
  }
  {
    Images images(400 * 200 * 4);
    const ImageRequest a{dir / "a.jpg", {400, 200}};
    const ImageRequest b{dir / "b.jpg", {400, 200}};
    const ImageRequest missing{dir / "missing.jpg", {400, 200}};
    EXPECT_FALSE(images.get(a));
    images.get(missing);

    int frames = 0;
    auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(5);
    while (!images.get(a) && std::chrono::steady_clock::now() < deadline) {
      images.upload(400 * 4 * 50);
      ++frames;
      std::this_thread::sleep_for(std::chrono::milliseconds(1));
    }
    ASSERT_TRUE(images.get(a));
    EXPECT_GE(frames, 4);
    EXPECT_EQ(images.get(a)->size().width, 400);
    // Each file decodes on its own thread: the missing one may answer after a.
    deadline = std::chrono::steady_clock::now() + std::chrono::seconds(5);
    while (!images.failed(missing) && std::chrono::steady_clock::now() < deadline) {
      images.upload(400 * 4 * 50);
      std::this_thread::sleep_for(std::chrono::milliseconds(1));
    }
    EXPECT_TRUE(images.failed(missing));

    deadline = std::chrono::steady_clock::now() + std::chrono::seconds(5);
    while (!images.get(b) && std::chrono::steady_clock::now() < deadline) {
      images.upload(1 << 20);
      std::this_thread::sleep_for(std::chrono::milliseconds(1));
    }
    ASSERT_TRUE(images.get(b));
    EXPECT_EQ(images.resident_bytes(), 400u * 200 * 4) << "a went to make room for b";
    EXPECT_FALSE(images.busy());
  }
  std::filesystem::remove_all(dir);
}
#endif

}  // namespace
}  // namespace nexiq
