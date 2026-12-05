#pragma once

#include <Rhea.h>
#include <rhea/rhea_backend.h>

#include <memory>
#include <vector>

#include "platform/display.h"
#include "render/icons.h"
#include "render/painter.h"
#include "render/texture.h"
#include "text/text.h"

namespace nexiq::rhea {

struct Frame {
  unsigned width = 0, height = 0;
  std::vector<RDrawInstance> instances;
  std::vector<RDrawCommand> commands;
  Rid window = R_INVALID_ID;
  uint64_t index = 0;
};

// Rhea's custom-backend viewport callbacks receive this in command_buffer.
// These services belong to the shell; callbacks never swap or bind a framebuffer.
struct DrawContext {
  Painter& painter;
  Fonts& fonts;
  Icons* icons;
};

class Runtime;

// Hosted windows have no native display or presentation loop. All methods run
// on the shell's UI/render thread; Rhea retains each window's latest draw list.
class Window {
 public:
  explicit Window(Size size);
  ~Window();
  Window(const Window&) = delete;
  Window& operator=(const Window&) = delete;

  void content(Rid widget);
  void resize(Size size);
  void key(RKey key);
  void update();
  const Frame& frame() const;

 private:
  std::shared_ptr<Runtime> runtime_;
  Rid id_ = R_INVALID_ID;
};

// Lives with its layer so GL objects are destroyed on that layer's GL context.
class Renderer {
 public:
  Renderer();
  ~Renderer();
  Renderer(const Renderer&) = delete;
  Renderer& operator=(const Renderer&) = delete;
  void draw(const Frame& frame, Painter& painter, Fonts& fonts, Icons* icons = nullptr);

 private:
  struct Impl;
  std::unique_ptr<Impl> impl_;
};

}  // namespace nexiq::rhea
