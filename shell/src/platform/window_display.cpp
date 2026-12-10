#include <SDL3/SDL.h>

#include <algorithm>
#include <optional>
#include <stdexcept>
#include <string>
#include <utility>

#include "platform/display.h"
#include "render/gl.h"

namespace nexiq {
namespace {

using Clock = std::chrono::steady_clock;

// The requested size is in pixels; a window is sized in points. Keeps the
// shape, and keeps the window on the screen.
Size fit_on_screen(Size pixels) {
  const SDL_DisplayID display = SDL_GetPrimaryDisplay();
  const float density = std::max(SDL_GetDisplayContentScale(display), 1.0f);
  float width = static_cast<float>(pixels.width) / density;
  float height = static_cast<float>(pixels.height) / density;
  SDL_Rect usable{};
  if (SDL_GetDisplayUsableBounds(display, &usable)) {
    const float shrink = std::min(
        {1.0f, 0.9f * static_cast<float>(usable.w) / width, 0.9f * static_cast<float>(usable.h) / height});
    width *= shrink;
    height *= shrink;
  }
  return {static_cast<int>(width), static_cast<int>(height)};
}

class WindowDisplay final : public Display {
 public:
  WindowDisplay(Size requested, Visibility visibility) {
    if (!SDL_Init(SDL_INIT_VIDEO)) throw std::runtime_error(std::string("SDL: ") + SDL_GetError());
#if !defined(__APPLE__)
    SDL_GL_SetAttribute(SDL_GL_CONTEXT_PROFILE_MASK, SDL_GL_CONTEXT_PROFILE_ES);
    SDL_GL_SetAttribute(SDL_GL_CONTEXT_MAJOR_VERSION, 2);
    SDL_GL_SetAttribute(SDL_GL_CONTEXT_MINOR_VERSION, 0);
#endif
    const Size points = fit_on_screen(requested);
    window_ = SDL_CreateWindow("NEXIQ OS", points.width, points.height,
                               SDL_WINDOW_OPENGL | SDL_WINDOW_RESIZABLE | SDL_WINDOW_HIGH_PIXEL_DENSITY |
                                   (visibility == Visibility::hidden ? SDL_WINDOW_HIDDEN : 0));
    if (!window_) throw std::runtime_error(std::string("window: ") + SDL_GetError());
    context_ = SDL_GL_CreateContext(window_);
    if (!context_) throw std::runtime_error(std::string("GL context: ") + SDL_GetError());
    SDL_GL_SetSwapInterval(1);
  }

  ~WindowDisplay() override {
    SDL_GL_DestroyContext(context_);
    SDL_DestroyWindow(window_);
    SDL_Quit();
  }

  Size size() const override {
    Size s;
    SDL_GetWindowSizeInPixels(window_, &s.width, &s.height);
    return s;
  }

  bool poll() override {
    SDL_Event event;
    while (SDL_PollEvent(&event)) {
      if (event.type == SDL_EVENT_QUIT) return false;
      if (event.type == SDL_EVENT_KEY_DOWN) {
        if (const auto key = key_for_sdl(event.key.key)) keys_.push_back(*key);
      }
    }
    // Pumping events runs work queued for the main thread, such as GStreamer's
    // GL on macOS, which leaves its own context current.
    // SDL skips a context it believes is current, so let go of it first.
    SDL_GL_MakeCurrent(window_, nullptr);
    SDL_GL_MakeCurrent(window_, context_);
    return true;
  }

  Presented present() override {
    const auto start = Clock::now();
    glFinish();
    const auto raster = std::chrono::duration_cast<std::chrono::microseconds>(Clock::now() - start);
    SDL_GL_SwapWindow(window_);
    return {raster, Clock::now()};
  }

  std::vector<Key> take_keys() override { return std::exchange(keys_, {}); }

 private:
  static std::optional<Key> key_for_sdl(SDL_Keycode code) {
    switch (code) {
      case SDLK_UP:
        return Key::up;
      case SDLK_DOWN:
        return Key::down;
      case SDLK_LEFT:
        return Key::left;
      case SDLK_RIGHT:
        return Key::right;
      case SDLK_RETURN:
      case SDLK_SPACE:
        return Key::select;
      case SDLK_ESCAPE:
      case SDLK_BACKSPACE:
        return Key::back;
      case SDLK_H:
        return Key::home;
      case SDLK_M:
        return Key::menu;
      default:
        return std::nullopt;
    }
  }

  std::vector<Key> keys_;
  SDL_Window* window_ = nullptr;
  SDL_GLContext context_ = nullptr;
};

}  // namespace

std::unique_ptr<Display> open_window_display(Size requested, Visibility visibility) {
  return std::make_unique<WindowDisplay>(requested, visibility);
}

}  // namespace nexiq
