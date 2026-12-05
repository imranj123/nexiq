#include "rhea/host.h"

#include <algorithm>
#include <cmath>
#include <map>
#include <stdexcept>
#include <thread>

namespace nexiq::rhea {
namespace {

struct Pixels {
  RTextureDesc description{};
  std::vector<uint8_t> bytes;
  uint64_t revision = 0;
};

std::map<Rid, Frame> frames;
std::map<Rid, Pixels> textures;
std::string last_error;
uint64_t texture_revision = 0;

Color color(uint32_t rgba) {
  return {static_cast<float>(rgba & 255u) / 255, static_cast<float>((rgba >> 8) & 255u) / 255,
          static_cast<float>((rgba >> 16) & 255u) / 255, static_cast<float>(rgba >> 24) / 255};
}

int create_texture(Rid id, const RTextureDesc* desc, const void* data) {
  Pixels p{*desc, std::vector<uint8_t>(static_cast<size_t>(desc->width) * desc->height * 4),
           ++texture_revision};
  const auto* source = static_cast<const uint8_t*>(data);
  for (size_t i = 0; i < p.bytes.size() / 4; ++i) {
    const uint8_t alpha = source ? source[desc->format == R_TEXTURE_ALPHA8 ? i : i * 4 + 3] : 0;
    for (size_t c = 0; c < 3; ++c)
      p.bytes[i * 4 + c] =
          desc->format == R_TEXTURE_ALPHA8
              ? 255
              : static_cast<uint8_t>(source ? (unsigned(source[i * 4 + c]) * alpha + 127) / 255 : 0);
    p.bytes[i * 4 + 3] = alpha;
  }
  textures[id] = std::move(p);
  return R_TRUE;
}

void update_texture(Rid id, Ruint x, Ruint y, Ruint width, Ruint height, const void* data) {
  auto& p = textures.at(id);
  const auto* source = static_cast<const uint8_t*>(data);
  const bool alpha_only = p.description.format == R_TEXTURE_ALPHA8;
  if (x > p.description.width || width > p.description.width - x || y > p.description.height ||
      height > p.description.height - y || !source) {
    last_error = "Rhea texture update outside its allocation";
    return;
  }
  for (Ruint row = 0; row < height; ++row) {
    for (Ruint col = 0; col < width; ++col) {
      const size_t from = static_cast<size_t>(row) * width + col;
      const size_t to = (static_cast<size_t>(y + row) * p.description.width + x + col) * 4;
      const uint8_t a = source[alpha_only ? from : from * 4 + 3];
      for (size_t c = 0; c < 3; ++c)
        p.bytes[to + c] =
            alpha_only ? 255 : static_cast<uint8_t>((unsigned(source[from * 4 + c]) * a + 127) / 255);
      p.bytes[to + 3] = a;
    }
  }
  p.revision = ++texture_revision;
}

const RBackendVTable backend{"nexiq-gles2-host",
                             [](const RBackendInitInfo*) { return R_TRUE; },
                             [] {},
                             [](Rid window, const RNativeWindow*, Ruint, Ruint) {
                               frames.emplace(window, Frame{});
                               return R_TRUE;
                             },
                             [](Rid window) { frames.erase(window); },
                             create_texture,
                             update_texture,
                             [](Rid id, RFilterType filter) {
                               auto& p = textures.at(id);
                               p.description.filter = filter;
                               p.revision = ++texture_revision;
                             },
                             [](Rid id) { textures.erase(id); },
                             [](const RDrawData* data, RCapture*) {
                               auto& f = frames.at(data->window);
                               f.width = data->framebuffer_width;
                               f.height = data->framebuffer_height;
                               f.window = data->window;
                               f.index = data->frame_index;
                               f.instances.clear();
                               f.commands.clear();
                               if (data->instance_count)
                                 f.instances.assign(data->instances, data->instances + data->instance_count);
                               if (data->command_count)
                                 f.commands.assign(data->commands, data->commands + data->command_count);
                             },
                             [] {},
                             nullptr,
                             nullptr};

}  // namespace

class Runtime {
 public:
  Runtime() : owner_(std::this_thread::get_id()) {
    Rbackend_register(&backend);
    Rerror_set_callback([](RError, RSeverity severity, const char* detail) {
      if (severity != R_SEVERITY_WARNING) last_error = detail;
    });
    RInitDesc init{};
    init.backend = R_BACKEND_CUSTOM;
    init.headless = R_TRUE;
    init.disable_render_thread = R_TRUE;
    init.worker_threads = -1;
    if (!Rinit_ex(&init)) throw std::runtime_error("cannot initialize hosted Rhea: " + last_error);
    // NEXIQ's animator owns motion and the preview's clock.
    Rset_animations_enabled(R_FALSE);
  }
  ~Runtime() {
    Rshutdown();
    frames.clear();
    textures.clear();
    last_error.clear();
  }
  void check_thread() const {
    if (owner_ != std::this_thread::get_id()) throw std::logic_error("Rhea used off its owning thread");
  }

 private:
  std::thread::id owner_;
};

Window::Window(Size size) {
  static std::weak_ptr<Runtime> shared;
  runtime_ = shared.lock();
  if (!runtime_) shared = runtime_ = std::make_shared<Runtime>();
  runtime_->check_thread();
  if (size.width <= 0 || size.height <= 0)
    throw std::invalid_argument("Rhea window needs positive dimensions");
  id_ = Rwindow_create("NEXIQ", size.width, size.height, R_WINDOW_DEFAULT);
  if (!Rwindow_is_valid(id_)) throw std::runtime_error("cannot create hosted Rhea window");
  Rwindow_set_clear_color(id_, 0, 0, 0, 0);
}

Window::~Window() { Rwindow_destroy(id_); }
void Window::content(Rid widget) {
  runtime_->check_thread();
  Rwindow_set_content(id_, widget);
}
void Window::resize(Size size) {
  runtime_->check_thread();
  if (size.width <= 0 || size.height <= 0)
    throw std::invalid_argument("Rhea window needs positive dimensions");
  Rwindow_set_size(id_, size.width, size.height);
}
void Window::key(RKey key) {
  runtime_->check_thread();
  Rwindow_inject_key(id_, key, R_TRUE, 0);
  Rwindow_inject_key(id_, key, R_FALSE, 0);
}
void Window::update() {
  runtime_->check_thread();
  last_error.clear();
  Rwindow_request_redraw(id_);
  Rdraw_frame();
  if (!last_error.empty()) throw std::runtime_error(last_error);
}
const Frame& Window::frame() const {
  runtime_->check_thread();
  return frames.at(id_);
}

struct Renderer::Impl {
  struct Cached {
    std::unique_ptr<Texture> texture;
    uint64_t revision = 0;
  };
  std::map<Rid, Cached> cache;
  GLuint texture(Rid id) {
    const auto& pixels = textures.at(id);
    auto& c = cache[id];
    if (c.revision != pixels.revision) {
      const auto& d = pixels.description;
      if (!c.texture || c.texture->size().width != static_cast<int>(d.width) ||
          c.texture->size().height != static_cast<int>(d.height))
        c.texture = std::make_unique<Texture>(Size{static_cast<int>(d.width), static_cast<int>(d.height)});
      glBindTexture(GL_TEXTURE_2D, c.texture->id());
      glTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, static_cast<int>(d.width), static_cast<int>(d.height), GL_RGBA,
                      GL_UNSIGNED_BYTE, pixels.bytes.data());
      const GLint filter = d.filter == R_FILTER_NEAREST ? GL_NEAREST : GL_LINEAR;
      glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, filter);
      glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, filter);
      c.revision = pixels.revision;
    }
    return c.texture->id();
  }
};

Renderer::Renderer() : impl_(std::make_unique<Impl>()) {}
Renderer::~Renderer() = default;

void Renderer::draw(const Frame& frame, Painter& painter, Fonts& fonts, Icons* icons) {
  if (!frame.width || !frame.height) return;
  std::erase_if(impl_->cache, [](const auto& entry) { return !textures.contains(entry.first); });
  const Vec2 units = painter.units();
  const float sx = units.x / static_cast<float>(frame.width);
  const float sy = units.y / static_cast<float>(frame.height);
  GLint viewport[4], old_clip[4];
  glGetIntegerv(GL_VIEWPORT, viewport);
  glGetIntegerv(GL_SCISSOR_BOX, old_clip);
  const bool was_clipped = glIsEnabled(GL_SCISSOR_TEST);
  struct Restore {
    bool enabled;
    GLint* clip;
    ~Restore() {
      glScissor(clip[0], clip[1], clip[2], clip[3]);
      if (enabled)
        glEnable(GL_SCISSOR_TEST);
      else
        glDisable(GL_SCISSOR_TEST);
    }
  } restore{was_clipped, old_clip};
  auto clip = [&](float x0, float y0, float x1, float y1) {
    const float dx = static_cast<float>(viewport[2]) / static_cast<float>(frame.width);
    const float dy = static_cast<float>(viewport[3]) / static_cast<float>(frame.height);
    int left = viewport[0] + static_cast<int>(std::floor(x0 * dx));
    int bottom = viewport[1] + viewport[3] - static_cast<int>(std::ceil(y1 * dy));
    int right = viewport[0] + static_cast<int>(std::ceil(x1 * dx));
    int top = viewport[1] + viewport[3] - static_cast<int>(std::floor(y0 * dy));
    left = std::max(left, viewport[0]);
    bottom = std::max(bottom, viewport[1]);
    right = std::min(right, viewport[0] + viewport[2]);
    top = std::min(top, viewport[1] + viewport[3]);
    if (was_clipped) {
      left = std::max(left, old_clip[0]);
      bottom = std::max(bottom, old_clip[1]);
      right = std::min(right, old_clip[0] + old_clip[2]);
      top = std::min(top, old_clip[1] + old_clip[3]);
    }
    glEnable(GL_SCISSOR_TEST);
    glScissor(left, bottom, std::max(0, right - left), std::max(0, top - bottom));
  };
  for (const auto& command : frame.commands) {
    if (command.type == R_DRAW_CALLBACK) {
      DrawContext context{painter, fonts, icons};
      RViewportDrawInfo info{};
      info.backend = R_BACKEND_CUSTOM;
      info.viewport = command.viewport;
      info.window = frame.window;
      info.frame_index = frame.index;
      info.x = command.rect[0];
      info.y = command.rect[1];
      info.width = command.rect[2];
      info.height = command.rect[3];
      info.clip_x = command.clip[0];
      info.clip_y = command.clip[1];
      info.clip_width = command.clip[2];
      info.clip_height = command.clip[3];
      info.framebuffer_width = static_cast<int>(frame.width);
      info.framebuffer_height = static_cast<int>(frame.height);
      info.command_buffer = &context;
      clip(static_cast<float>(command.clip[0]), static_cast<float>(command.clip[1]),
           static_cast<float>(command.clip[0] + command.clip[2]),
           static_cast<float>(command.clip[1] + command.clip[3]));
      command.callback(&info, command.user_data);
      painter.begin(painter.pixels(), units);
      continue;
    }
    if (command.type != R_DRAW_INSTANCES) throw std::runtime_error("Rhea host: unsupported draw command");
    if (command.first_instance > frame.instances.size() ||
        command.instance_count > frame.instances.size() - command.first_instance)
      throw std::runtime_error("Rhea host: invalid instance range");
    for (unsigned i = command.first_instance; i < command.first_instance + command.instance_count; ++i) {
      const auto& in = frame.instances[i];
      clip(in.clip[0], in.clip[1], in.clip[2], in.clip[3]);
      const Rect rect{in.rect[0] * sx, in.rect[1] * sy, (in.rect[2] - in.rect[0]) * sx,
                      (in.rect[3] - in.rect[1]) * sy};
      const Mat4 centre = Mat4::translate(rect.x + rect.width / 2, rect.y + rect.height / 2);
      const Vec2 size{rect.width, rect.height};
      const Color ink = color(in.color);
      const unsigned kind = in.flags & R_PRIM_MASK;
      if (kind == R_PRIM_GLYPH) {
        const float x0 = rect.x, y0 = rect.y, x1 = x0 + rect.width, y1 = y0 + rect.height;
        const float u0 = in.uv[0], v0 = in.uv[1], u1 = in.uv[2], v1 = in.uv[3];
        painter.glyphs(
            {x0, y0, u0, v0, x1, y0, u1, v0, x0, y1, u0, v1, x0, y1, u0, v1, x1, y0, u1, v0, x1, y1, u1, v1},
            impl_->texture(command.texture), ink);
      } else if (kind == R_PRIM_RECT) {
        if (in.radii[1] != in.radii[0] || in.radii[2] != in.radii[0] || in.radii[3] != in.radii[0])
          throw std::runtime_error("Rhea host: unequal corner radii not implemented");
        if (in.flags & R_INSTANCE_TEXTURED) {
          if (ink.r != 1 || ink.g != 1 || ink.b != 1)
            throw std::runtime_error("Rhea host: image tint not implemented");
          painter.image(centre, size, in.radii[0] * sx, impl_->texture(command.texture), ink.a,
                        Painter::rows::top_first,
                        {in.uv[0], in.uv[1], in.uv[2] - in.uv[0], in.uv[3] - in.uv[1]}, 1);
        } else
          painter.fill(centre, size, in.radii[0] * sx, ink);
        if (in.border_width > 0)
          painter.border(centre, size, in.radii[0] * sx, in.border_width * sx, color(in.border_color));
      } else
        throw std::runtime_error("Rhea host: unsupported primitive " + std::to_string(kind));
    }
  }
}

}  // namespace nexiq::rhea
