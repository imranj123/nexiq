#include "text/text.h"

#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_OUTLINE_H
#include <hb-ot.h>
#include <hb.h>

#include <algorithm>
#include <cmath>
#include <iterator>
#include <stdexcept>
#include <unordered_map>

#include "render/painter.h"

namespace nexiq {
namespace {

constexpr int atlas_size = 1024;
constexpr int subpixel_steps = 4;

struct Face {
  FT_Face ft = nullptr;
  hb_blob_t* blob = nullptr;
  hb_face_t* face = nullptr;
  hb_font_t* font = nullptr;
  float em = 1000;
  float ascender = 0;
  float descender = 0;
  FT_F26Dot6 size = 0;
};

struct Shaped {
  uint32_t glyph;
  float advance;
  float x_offset;
  float y_offset;
  bool space;
  uint8_t face;
};

using Line = std::vector<Shaped>;

float width_of(const Line& line) {
  float w = 0;
  for (const Shaped& g : line) w += g.advance;
  return w;
}

float visible_width(const Line& line) {
  size_t end = line.size();
  while (end > 0 && line[end - 1].space) --end;
  float w = 0;
  for (size_t i = 0; i < end; ++i) w += line[i].advance;
  return w;
}

struct Slot {
  float u0, v0, u1, v1;
  int left, top, width, height;
};

uint64_t key(uint8_t face, uint32_t glyph, FT_F26Dot6 size, int sub) {
  return (static_cast<uint64_t>(face) << 61) | (static_cast<uint64_t>(sub) << 56) |
         (static_cast<uint64_t>(size & 0xffffff) << 32) | glyph;
}

}  // namespace

struct Fonts::Impl {
  FT_Library library = nullptr;
  static constexpr uint8_t primary_faces = 5;
  Face faces[7];

  GLuint texture = 0;
  int shelf_x = 0, shelf_y = 0, shelf_height = 0;
  std::unordered_map<uint64_t, Slot> slots;
  std::vector<uint8_t> scratch;
  std::vector<float> vertices;

  const Face& face(Weight w) const { return faces[static_cast<size_t>(w)]; }

  std::vector<Shaped> shape(uint8_t index, std::string_view text, float size, float tracking) const {
    const auto& f = faces[index];
    const float scale = size / f.em;
    hb_buffer_t* buffer = hb_buffer_create();
    hb_buffer_add_utf8(buffer, text.data(), static_cast<int>(text.size()), 0, static_cast<int>(text.size()));
    hb_buffer_guess_segment_properties(buffer);
    hb_shape(f.font, buffer, nullptr, 0);
    unsigned count = 0;
    const hb_glyph_info_t* info = hb_buffer_get_glyph_infos(buffer, &count);
    const hb_glyph_position_t* pos = hb_buffer_get_glyph_positions(buffer, &count);
    std::vector<Shaped> out;
    out.reserve(count);
    for (unsigned i = 0; i < count; ++i) {
      out.push_back({info[i].codepoint, static_cast<float>(pos[i].x_advance) * scale + tracking,
                     static_cast<float>(pos[i].x_offset) * scale, static_cast<float>(pos[i].y_offset) * scale,
                     text[info[i].cluster] == ' ', index});
    }
    hb_buffer_destroy(buffer);
    return out;
  }

  std::vector<Shaped> shape_with_fallback(Weight weight, std::string_view text, float size,
                                          float tracking) const {
    const auto primary = static_cast<uint8_t>(weight);
    auto glyphs = shape(primary, text, size, tracking);
    if (std::ranges::none_of(glyphs, [](const Shaped& g) { return g.glyph == 0; })) return glyphs;

    // Keep contiguous letters in one font so HarfBuzz can join Arabic
    // letters and position marks. Latin retains its selected Inter weight.
    struct Run {
      uint8_t face;
      size_t first;
      size_t end;
    };
    hb_buffer_t* chars = hb_buffer_create();
    hb_buffer_add_utf8(chars, text.data(), static_cast<int>(text.size()), 0, static_cast<int>(text.size()));
    hb_buffer_guess_segment_properties(chars);
    const bool rtl = HB_DIRECTION_IS_BACKWARD(hb_buffer_get_direction(chars));
    unsigned count = 0;
    const auto* codepoints = hb_buffer_get_glyph_infos(chars, &count);
    std::vector<Run> runs;
    for (unsigned i = 0; i < count; ++i) {
      const auto codepoint = codepoints[i].codepoint;
      uint8_t face_index = primary;
      hb_codepoint_t unused = 0;
      const auto script = hb_unicode_script(hb_unicode_funcs_get_default(), codepoint);
      if (!runs.empty() && (script == HB_SCRIPT_COMMON || script == HB_SCRIPT_INHERITED) &&
          hb_font_get_nominal_glyph(faces[runs.back().face].font, codepoint, &unused)) {
        face_index = runs.back().face;
      } else if (!hb_font_get_nominal_glyph(faces[primary].font, codepoint, &unused)) {
        for (uint8_t j = primary_faces; j < std::size(faces); ++j) {
          if (faces[j].font && hb_font_get_nominal_glyph(faces[j].font, codepoint, &unused)) {
            face_index = j;
            break;
          }
        }
      }
      const size_t first = codepoints[i].cluster;
      const size_t end = i + 1 == count ? text.size() : codepoints[i + 1].cluster;
      if (runs.empty() || runs.back().face != face_index)
        runs.push_back({face_index, first, end});
      else
        runs.back().end = end;
    }
    hb_buffer_destroy(chars);
    if (rtl) std::ranges::reverse(runs);
    glyphs.clear();
    for (const auto& run : runs) {
      const auto shaped = shape(run.face, text.substr(run.first, run.end - run.first), size, tracking);
      glyphs.insert(glyphs.end(), shaped.begin(), shaped.end());
    }
    return glyphs;
  }

  void reset_atlas() {
    slots.clear();
    shelf_x = shelf_y = shelf_height = 0;
    std::vector<uint8_t> zeros(static_cast<size_t>(atlas_size) * atlas_size);
    glBindTexture(GL_TEXTURE_2D, texture);
    glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
    glTexImage2D(GL_TEXTURE_2D, 0, GL_ALPHA, atlas_size, atlas_size, 0, GL_ALPHA, GL_UNSIGNED_BYTE,
                 zeros.data());
  }

  void ensure_texture() {
    if (texture) return;
    glGenTextures(1, &texture);
    glBindTexture(GL_TEXTURE_2D, texture);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
    reset_atlas();
  }

  // Null when the atlas is full: draw what is queued, reset, and ask again.
  const Slot* rasterise(uint8_t index, uint32_t glyph, FT_F26Dot6 size, int sub) {
    Face& f = faces[index];
    const uint64_t k = key(index, glyph, size, sub);
    if (const auto found = slots.find(k); found != slots.end()) return &found->second;

    if (f.size != size) {
      FT_Set_Char_Size(f.ft, 0, size, 72, 72);
      f.size = size;
    }
    if (FT_Load_Glyph(f.ft, glyph, FT_LOAD_NO_HINTING | FT_LOAD_NO_BITMAP)) return &slots[k];
    FT_GlyphSlot g = f.ft->glyph;
    if (g->format == FT_GLYPH_FORMAT_OUTLINE) FT_Outline_Translate(&g->outline, sub * 64 / subpixel_steps, 0);
    if (FT_Render_Glyph(g, FT_RENDER_MODE_NORMAL)) return &slots[k];
    const FT_Bitmap& bitmap = g->bitmap;
    const int w = static_cast<int>(bitmap.width);
    const int h = static_cast<int>(bitmap.rows);
    if (w == 0 || h == 0) return &(slots[k] = Slot{0, 0, 0, 0, 0, 0, 0, 0});

    if (shelf_x + w + 1 > atlas_size) {
      shelf_x = 0;
      shelf_y += shelf_height + 1;
      shelf_height = 0;
    }
    if (shelf_y + h + 1 > atlas_size) return nullptr;
    scratch.resize(static_cast<size_t>(w) * h);
    for (int row = 0; row < h; ++row) {
      std::copy_n(bitmap.buffer + row * bitmap.pitch, w, scratch.begin() + row * w);
    }
    glBindTexture(GL_TEXTURE_2D, texture);
    glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
    glTexSubImage2D(GL_TEXTURE_2D, 0, shelf_x, shelf_y, w, h, GL_ALPHA, GL_UNSIGNED_BYTE, scratch.data());
    const float a = atlas_size;
    Slot slot{static_cast<float>(shelf_x) / a,
              static_cast<float>(shelf_y) / a,
              static_cast<float>(shelf_x + w) / a,
              static_cast<float>(shelf_y + h) / a,
              g->bitmap_left,
              g->bitmap_top,
              w,
              h};
    shelf_x += w + 1;
    shelf_height = std::max(shelf_height, h);
    return &(slots[k] = slot);
  }
};

Fonts::Fonts(const std::filesystem::path& dir) : impl_(std::make_unique<Impl>()) {
  if (FT_Init_FreeType(&impl_->library)) throw std::runtime_error("text: FreeType");
  const char* files[] = {"Inter-Regular.otf",   "Inter-Medium.otf", "Inter-SemiBold.otf",
                         "Inter-ExtraBold.otf", "Inter-Black.otf",  "NotoSansArabic.ttf",
                         "NotoSansJP.ttf"};
  for (size_t i = 0; i < std::size(files); ++i) {
    Face& f = impl_->faces[i];
    const std::string path = (dir / "fonts" / files[i]).string();
    if (FT_New_Face(impl_->library, path.c_str(), 0, &f.ft)) {
      if (i < Impl::primary_faces) throw std::runtime_error("text: cannot open " + path);
      continue;
    }
    f.blob = hb_blob_create_from_file(path.c_str());
    f.face = hb_face_create(f.blob, 0);
    f.font = hb_font_create(f.face);
    f.em = static_cast<float>(hb_face_get_upem(f.face));
    hb_font_set_scale(f.font, static_cast<int>(f.em), static_cast<int>(f.em));
    hb_font_extents_t extents{};
    hb_font_get_h_extents(f.font, &extents);
    f.ascender = static_cast<float>(extents.ascender) / f.em;
    f.descender = static_cast<float>(-extents.descender) / f.em;
  }
}

Fonts::~Fonts() {
  if (impl_->texture) glDeleteTextures(1, &impl_->texture);
  for (Face& f : impl_->faces) {
    hb_font_destroy(f.font);
    hb_face_destroy(f.face);
    hb_blob_destroy(f.blob);
    if (f.ft) FT_Done_Face(f.ft);
  }
  FT_Done_FreeType(impl_->library);
}

TextLayout Fonts::layout(std::string_view text, const TextStyle& style, float max_width) const {
  const Face& f = impl_->face(style.weight);
  const float tracking = style.tracking / 1000 * style.size;

  std::vector<Line> lines;
  for (size_t begin = 0; begin <= text.size();) {
    const size_t newline = std::min(text.find('\n', begin), text.size());
    const std::vector<Shaped> glyphs =
        impl_->shape_with_fallback(style.weight, text.substr(begin, newline - begin), style.size, tracking);
    size_t start = 0;
    do {
      float width = 0;
      size_t end = start;
      size_t space = std::string_view::npos;
      while (end < glyphs.size()) {
        if (!glyphs[end].space && width + glyphs[end].advance > max_width && end > start) break;
        if (glyphs[end].space) space = end;
        width += glyphs[end].advance;
        ++end;
      }
      if (end < glyphs.size() && space != std::string_view::npos && space > start) end = space;
      lines.emplace_back(glyphs.begin() + static_cast<long>(start), glyphs.begin() + static_cast<long>(end));
      start = end;
      while (start < glyphs.size() && glyphs[start].space) ++start;
    } while (start < glyphs.size());
    begin = newline + 1;
  }

  TextLayout out;
  out.weight = style.weight;
  out.size = style.size;
  if (style.max_lines > 0 && static_cast<int>(lines.size()) > style.max_lines) {
    lines.resize(static_cast<size_t>(style.max_lines));
    out.truncated = true;
    const std::vector<Shaped> ellipsis =
        impl_->shape(static_cast<uint8_t>(style.weight), "…", style.size, tracking);
    Line& last = lines.back();
    const float room = std::isfinite(max_width) ? max_width - width_of(ellipsis) : unbounded;
    while (!last.empty() && (last.back().space || width_of(last) > room)) last.pop_back();
    last.insert(last.end(), ellipsis.begin(), ellipsis.end());
  }

  const float line_box = style.size * style.line_height;
  const float baseline = (line_box - (f.ascender + f.descender) * style.size) / 2 + f.ascender * style.size;
  float widest = 0;
  for (const Line& line : lines) widest = std::max(widest, visible_width(line));
  const float box = std::isfinite(max_width) ? max_width : widest;

  for (size_t i = 0; i < lines.size(); ++i) {
    const float slack = box - visible_width(lines[i]);
    float x = style.align == Align::centre ? slack / 2 : style.align == Align::end ? slack : 0;
    const float y = static_cast<float>(i) * line_box + baseline;
    for (const Shaped& g : lines[i]) {
      if (!g.space) out.glyphs.push_back({g.glyph, x + g.x_offset, y - g.y_offset, g.face});
      x += g.advance;
    }
  }
  out.lines = static_cast<int>(lines.size());
  out.bounds = {widest, static_cast<float>(lines.size()) * line_box};
  return out;
}

void Fonts::draw(Painter& painter, const TextLayout& layout, Vec2 origin, Color color) {
  Impl& im = *impl_;
  im.ensure_texture();
  const float ppu = painter.pixels_per_design_unit();
  const auto size = static_cast<FT_F26Dot6>(std::lround(layout.size * ppu * 64));

  im.vertices.clear();
  for (const PlacedGlyph& g : layout.glyphs) {
    const float px = (origin.x + g.x) * ppu;
    const float whole = std::floor(px);
    const int sub = std::min(static_cast<int>((px - whole) * subpixel_steps), subpixel_steps - 1);
    const float py = std::round((origin.y + g.y) * ppu);
    const Slot* slot = im.rasterise(g.face, g.glyph, size, sub);
    if (!slot) {
      painter.glyphs(im.vertices, im.texture, color);
      im.vertices.clear();
      im.reset_atlas();
      slot = im.rasterise(g.face, g.glyph, size, sub);
      if (!slot) continue;
    }
    if (slot->width == 0) continue;
    const float x0 = (whole + static_cast<float>(slot->left)) / ppu;
    const float y0 = (py - static_cast<float>(slot->top)) / ppu;
    const float x1 = x0 + static_cast<float>(slot->width) / ppu;
    const float y1 = y0 + static_cast<float>(slot->height) / ppu;
    const float quad[] = {x0, y0, slot->u0, slot->v0, x1, y0, slot->u1, slot->v0, x0, y1, slot->u0, slot->v1,
                          x1, y0, slot->u1, slot->v0, x1, y1, slot->u1, slot->v1, x0, y1, slot->u0, slot->v1};
    im.vertices.insert(im.vertices.end(), std::begin(quad), std::end(quad));
  }
  painter.glyphs(im.vertices, im.texture, color);
}

}  // namespace nexiq
