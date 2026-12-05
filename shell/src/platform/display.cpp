#include "platform/display.h"

#include <stdexcept>

namespace nexiq {

std::unique_ptr<Display> open_drm_display();
std::unique_ptr<Display> open_window_display(Size requested, Visibility visibility);
std::unique_ptr<Display> open_headless_display(Size requested);

std::optional<Backend> backend_named(std::string_view name) {
  if (name == "drm") return Backend::drm;
  if (name == "window") return Backend::window;
  if (name == "headless") return Backend::headless;
  return std::nullopt;
}

Backend default_backend() {
#if defined(NEXIQ_DRM)
  return Backend::drm;
#elif defined(NEXIQ_WINDOW)
  return Backend::window;
#else
  return Backend::headless;
#endif
}

std::unique_ptr<Display> open_display(Backend backend, [[maybe_unused]] Size requested,
                                      [[maybe_unused]] Visibility visibility) {
  switch (backend) {
#if defined(NEXIQ_DRM)
    case Backend::drm:
      return open_drm_display();
#endif
#if defined(NEXIQ_WINDOW)
    case Backend::window:
      return open_window_display(requested, visibility);
#endif
#if defined(NEXIQ_HEADLESS)
    case Backend::headless:
      return open_headless_display(requested);
#endif
    default:
      throw std::runtime_error("this build has no such display backend");
  }
}

}  // namespace nexiq
