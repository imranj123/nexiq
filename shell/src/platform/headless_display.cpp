#include <EGL/egl.h>
#include <EGL/eglext.h>

#include <stdexcept>

#include "platform/display.h"
#include "render/gl.h"

namespace nexiq {
namespace {

using Clock = std::chrono::steady_clock;

class HeadlessDisplay final : public Display {
 public:
  explicit HeadlessDisplay(Size requested) : size_(requested) {
    auto get_display =
        reinterpret_cast<PFNEGLGETPLATFORMDISPLAYEXTPROC>(eglGetProcAddress("eglGetPlatformDisplayEXT"));
    if (!get_display) throw std::runtime_error("EGL: no eglGetPlatformDisplayEXT");
    display_ = get_display(EGL_PLATFORM_SURFACELESS_MESA, EGL_DEFAULT_DISPLAY, nullptr);
    if (display_ == EGL_NO_DISPLAY || !eglInitialize(display_, nullptr, nullptr)) {
      throw std::runtime_error("EGL: no surfaceless display");
    }
    const EGLint config_attributes[] = {EGL_SURFACE_TYPE,
                                        EGL_PBUFFER_BIT,
                                        EGL_RENDERABLE_TYPE,
                                        EGL_OPENGL_ES2_BIT,
                                        EGL_RED_SIZE,
                                        8,
                                        EGL_GREEN_SIZE,
                                        8,
                                        EGL_BLUE_SIZE,
                                        8,
                                        EGL_ALPHA_SIZE,
                                        8,
                                        EGL_NONE};
    EGLConfig config;
    EGLint count = 0;
    if (!eglChooseConfig(display_, config_attributes, &config, 1, &count) || count == 0) {
      throw std::runtime_error("EGL: no RGBA8 pbuffer config");
    }
    const EGLint surface_attributes[] = {EGL_WIDTH, size_.width, EGL_HEIGHT, size_.height, EGL_NONE};
    surface_ = eglCreatePbufferSurface(display_, config, surface_attributes);
    eglBindAPI(EGL_OPENGL_ES_API);
    const EGLint context_attributes[] = {EGL_CONTEXT_CLIENT_VERSION, 2, EGL_NONE};
    context_ = eglCreateContext(display_, config, EGL_NO_CONTEXT, context_attributes);
    if (surface_ == EGL_NO_SURFACE || context_ == EGL_NO_CONTEXT ||
        !eglMakeCurrent(display_, surface_, surface_, context_)) {
      throw std::runtime_error("EGL: no pbuffer context");
    }
  }

  ~HeadlessDisplay() override {
    eglMakeCurrent(display_, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
    eglDestroyContext(display_, context_);
    eglDestroySurface(display_, surface_);
    eglTerminate(display_);
  }

  Size size() const override { return size_; }

  Presented present() override {
    const auto start = Clock::now();
    glFinish();
    const auto now = Clock::now();
    return {std::chrono::duration_cast<std::chrono::microseconds>(now - start), now};
  }

  std::vector<uint8_t> pixels() override {
    const auto row = static_cast<size_t>(size_.width) * 4;
    std::vector<uint8_t> bottom_up(row * static_cast<size_t>(size_.height));
    glPixelStorei(GL_PACK_ALIGNMENT, 1);
    glReadPixels(0, 0, size_.width, size_.height, GL_RGBA, GL_UNSIGNED_BYTE, bottom_up.data());
    std::vector<uint8_t> top_down(bottom_up.size());
    for (int y = 0; y < size_.height; ++y) {
      const auto from = bottom_up.begin() + static_cast<long>(row) * (size_.height - 1 - y);
      std::copy(from, from + static_cast<long>(row), top_down.begin() + static_cast<long>(row) * y);
    }
    return top_down;
  }

 private:
  Size size_;
  EGLDisplay display_ = EGL_NO_DISPLAY;
  EGLSurface surface_ = EGL_NO_SURFACE;
  EGLContext context_ = EGL_NO_CONTEXT;
};

}  // namespace

std::unique_ptr<Display> open_headless_display(Size requested) {
  return std::make_unique<HeadlessDisplay>(requested);
}

}  // namespace nexiq
