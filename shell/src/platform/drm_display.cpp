#include <EGL/egl.h>
#include <EGL/eglext.h>
#include <drm_fourcc.h>
#include <fcntl.h>
#include <gbm.h>
#include <linux/fb.h>
#include <poll.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <unistd.h>
#include <xf86drm.h>
#include <xf86drmMode.h>

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstdio>
#include <cstring>
#include <optional>
#include <stdexcept>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

#include "platform/display.h"
#include "render/gl.h"

namespace nexiq {
namespace {

using Clock = std::chrono::steady_clock;

[[noreturn]] void fail(const std::string& what) { throw std::runtime_error("drm: " + what); }

[[noreturn]] void fail_system(const std::string& what) { fail(what + ": " + std::strerror(errno)); }

struct Output {
  int fd = -1;
  uint32_t connector = 0;
  uint32_t crtc = 0;
  uint32_t encoder = 0;
  std::string port;
  drmModeModeInfo mode{};
  std::vector<drmModeModeInfo> modes;
};

double rate_of(const drmModeModeInfo& mode) {
  if (!mode.htotal || !mode.vtotal) return mode.vrefresh;
  return mode.clock * 1000.0 / (mode.htotal * mode.vtotal);
}

std::string mode_label(const drmModeModeInfo& mode) {
  return std::to_string(mode.hdisplay) + " × " + std::to_string(mode.vdisplay) + " · " +
         std::to_string(std::lround(rate_of(mode))) + " Hz";
}

std::string port_name(const drmModeConnector& connector) {
  const char* type = drmModeGetConnectorTypeName(connector.connector_type);
  return std::string(type ? type : "Display") + "-" + std::to_string(connector.connector_type_id);
}

uint32_t crtc_for(int fd, drmModeRes* resources, drmModeConnector* connector, uint32_t& encoder_id) {
  if (drmModeEncoder* encoder = drmModeGetEncoder(fd, connector->encoder_id)) {
    const uint32_t crtc = encoder->crtc_id;
    if (crtc) encoder_id = encoder->encoder_id;
    drmModeFreeEncoder(encoder);
    if (crtc) return crtc;
  }
  for (int e = 0; e < connector->count_encoders; ++e) {
    drmModeEncoder* encoder = drmModeGetEncoder(fd, connector->encoders[e]);
    if (!encoder) continue;
    for (int c = 0; c < resources->count_crtcs; ++c) {
      if (encoder->possible_crtcs & (1u << c)) {
        encoder_id = encoder->encoder_id;
        drmModeFreeEncoder(encoder);
        return resources->crtcs[c];
      }
    }
    drmModeFreeEncoder(encoder);
  }
  return 0;
}

bool find_output(int fd, Output& out) {
  drmModeRes* resources = drmModeGetResources(fd);
  if (!resources) return false;
  for (int i = 0; i < resources->count_connectors; ++i) {
    drmModeConnector* connector = drmModeGetConnector(fd, resources->connectors[i]);
    if (!connector) continue;
    if (!out.crtc && connector->connection == DRM_MODE_CONNECTED && connector->count_modes > 0) {
      out.mode = connector->modes[0];
      for (int m = 0; m < connector->count_modes; ++m) {
        if (connector->modes[m].type & DRM_MODE_TYPE_PREFERRED) {
          out.mode = connector->modes[m];
          break;
        }
      }
      out.modes.assign(connector->modes, connector->modes + connector->count_modes);
      out.connector = connector->connector_id;
      out.port = port_name(*connector);
      out.crtc = crtc_for(fd, resources, connector, out.encoder);
    }
    drmModeFreeConnector(connector);
  }
  drmModeFreeResources(resources);
  return out.crtc != 0;
}

Output open_output() {
  for (int card = 0; card < 4; ++card) {
    const std::string path = "/dev/dri/card" + std::to_string(card);
    const int fd = open(path.c_str(), O_RDWR | O_CLOEXEC);
    if (fd < 0) continue;
    Output out;
    out.fd = fd;
    if (find_output(fd, out)) {
      if (!drmIsMaster(fd) && drmSetMaster(fd)) {
        close(fd);
        fail("another program owns the display (stop the player or the desktop first)");
      }
      return out;
    }
    close(fd);
  }
  fail("no connected display");
}

void destroy_framebuffer(gbm_bo* bo, void* data) {
  const auto fb = static_cast<uint32_t>(reinterpret_cast<uintptr_t>(data));
  drmModeRmFB(gbm_device_get_fd(gbm_bo_get_device(bo)), fb);
}

uint32_t framebuffer_for(gbm_bo* bo) {
  if (void* cached = gbm_bo_get_user_data(bo)) {
    return static_cast<uint32_t>(reinterpret_cast<uintptr_t>(cached));
  }
  const int fd = gbm_device_get_fd(gbm_bo_get_device(bo));
  uint32_t handles[4] = {};
  uint32_t pitches[4] = {};
  uint32_t offsets[4] = {};
  uint64_t modifiers[4] = {};
  const uint64_t modifier = gbm_bo_get_modifier(bo);
  for (int plane = 0; plane < gbm_bo_get_plane_count(bo); ++plane) {
    handles[plane] = gbm_bo_get_handle_for_plane(bo, plane).u32;
    pitches[plane] = gbm_bo_get_stride_for_plane(bo, plane);
    offsets[plane] = gbm_bo_get_offset(bo, plane);
    modifiers[plane] = modifier;
  }
  const uint32_t width = gbm_bo_get_width(bo);
  const uint32_t height = gbm_bo_get_height(bo);
  const uint32_t format = gbm_bo_get_format(bo);
  uint32_t fb = 0;
  const bool added = (modifier != DRM_FORMAT_MOD_INVALID &&
                      !drmModeAddFB2WithModifiers(fd, width, height, format, handles, pitches, offsets,
                                                  modifiers, &fb, DRM_MODE_FB_MODIFIERS)) ||
                     !drmModeAddFB2(fd, width, height, format, handles, pitches, offsets, &fb, 0);
  if (!added) fail_system("add framebuffer");
  gbm_bo_set_user_data(bo, reinterpret_cast<void*>(static_cast<uintptr_t>(fb)), destroy_framebuffer);
  return fb;
}

struct Flip {
  bool done = false;
  Clock::time_point at;
};

void on_flip(int, unsigned, unsigned sec, unsigned usec, void* data) {
  auto* flip = static_cast<Flip*>(data);
  flip->done = true;
  flip->at = Clock::time_point(std::chrono::seconds(sec) + std::chrono::microseconds(usec));
}

struct Scanout {
  gbm_surface* surface = nullptr;
  EGLSurface window = EGL_NO_SURFACE;
  gbm_bo* shown = nullptr;
};

struct ModeTrial {
  drmModeModeInfo previous_mode;
  Scanout previous;
  Clock::time_point expires;
};

struct MirrorOutput {
  uint32_t connector = 0;
  uint32_t crtc = 0;
  drmModeModeInfo mode{};
  std::string port;
  Scanout scanout;
  gbm_bo* queued = nullptr;
  Clock::time_point flip_deadline{};
};

class DrmDisplay final : public Display {
 public:
  DrmDisplay() : output_(open_output()) {
    saved_ = drmModeGetCrtc(output_.fd, output_.crtc);
    gbm_ = gbm_create_device(output_.fd);
    if (!gbm_) fail_system("gbm device");

    auto get_display =
        reinterpret_cast<PFNEGLGETPLATFORMDISPLAYEXTPROC>(eglGetProcAddress("eglGetPlatformDisplayEXT"));
    egl_ = get_display ? get_display(EGL_PLATFORM_GBM_KHR, gbm_, nullptr)
                       : eglGetDisplay(reinterpret_cast<EGLNativeDisplayType>(gbm_));
    if (egl_ == EGL_NO_DISPLAY || !eglInitialize(egl_, nullptr, nullptr)) fail("EGL display");
    eglBindAPI(EGL_OPENGL_ES_API);

    config_ = choose_config();
    const EGLint context_attributes[] = {EGL_CONTEXT_CLIENT_VERSION, 2, EGL_NONE};
    context_ = eglCreateContext(egl_, config_, EGL_NO_CONTEXT, context_attributes);
    const auto initial = make_scanout(output_.mode);
    if (!initial || !make_current(*initial)) fail("EGL context");
    scanout_ = *initial;
    const auto* renderer = glGetString(GL_RENDERER);
    std::fprintf(stderr, "drm: display %dx%d at %.2f Hz, renderer %s\n", size().width, size().height,
                 refresh_rate(), renderer ? reinterpret_cast<const char*>(renderer) : "unknown");
  }

  ~DrmDisplay() override {
    if (!holding_ && saved_ && saved_->mode_valid && saved_->buffer_id) {
      uint32_t connector = output_.connector;
      drmModeSetCrtc(output_.fd, saved_->crtc_id, saved_->buffer_id, saved_->x, saved_->y, &connector, 1,
                     &saved_->mode);
    }
    if (saved_) drmModeFreeCrtc(saved_);
    eglMakeCurrent(egl_, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
    disable_mirror(true);
    destroy_scanout(scanout_);
    if (trial_) destroy_scanout(trial_->previous);
    eglDestroyContext(egl_, context_);
    eglTerminate(egl_);
    gbm_device_destroy(gbm_);
    close(output_.fd);
  }

  Size size() const override { return {output_.mode.hdisplay, output_.mode.vdisplay}; }

  bool poll() override {
    if (trial_ && Clock::now() >= trial_->expires) finish_mode_test(false);
    poll_mirror();
    return true;
  }

  bool test_mode(std::string_view port, std::string_view label) override {
    if (trial_ || !scanout_.shown || label == mode_label(output_.mode)) return false;
    drmModeConnector* connector = drmModeGetConnector(output_.fd, output_.connector);
    if (!connector) return false;
    std::optional<drmModeModeInfo> chosen;
    if (connector->connection == DRM_MODE_CONNECTED && port_name(*connector) == port) {
      for (int i = 0; i < connector->count_modes; ++i) {
        const auto& mode = connector->modes[i];
        if (!(mode.flags & DRM_MODE_FLAG_INTERLACE) && mode_label(mode) == label) {
          chosen = mode;
          break;
        }
      }
    }
    drmModeFreeConnector(connector);
    if (!chosen) return false;
    const auto candidate = make_scanout(*chosen);
    if (!candidate) return false;
    if (!make_current(*candidate)) {
      destroy_scanout(*candidate);
      return false;
    }
    trial_ = ModeTrial{output_.mode, scanout_, Clock::now() + std::chrono::seconds(15)};
    scanout_ = *candidate;
    output_.mode = *chosen;
    pending_mode_.reset();
    test_state_ = ModeTest::State::starting;
    return true;
  }

  ModeTest mode_test() const override {
    if (!trial_) return {test_state_, 0};
    const auto left = std::chrono::ceil<std::chrono::seconds>(trial_->expires - Clock::now());
    return {test_state_, std::max(0, static_cast<int>(left.count()))};
  }

  void finish_mode_test(bool keep) override {
    if (!trial_) return;
    if (keep && test_state_ == ModeTest::State::testing && Clock::now() < trial_->expires) {
      destroy_scanout(trial_->previous);
      trial_.reset();
      test_state_ = ModeTest::State::kept;
      return;
    }
    restore_mode(ModeTest::State::restored);
  }

  bool needs_present() const override {
    return (trial_ && !scanout_.shown) || (mirror_ && !mirror_->scanout.shown);
  }

  void set_mirroring(bool on) override {
    mirror_requested_ = on;
    next_mirror_probe_ = {};
    if (!on) disable_mirror();
  }

  bool mirroring() const override { return mirror_requested_; }
  std::string_view primary_port() const override { return output_.port; }
  std::optional<SecondaryOutput> secondary_output() const override {
    if (!mirror_ || !mirror_requested_ || mirror_failed_) return std::nullopt;
    return SecondaryOutput{mirror_->port, {mirror_->mode.hdisplay, mirror_->mode.vdisplay}};
  }
  std::string_view mirror_port() const override {
    return mirror_ && mirror_->scanout.shown && mirror_requested_ && !mirror_failed_
               ? std::string_view(mirror_->port)
               : std::string_view{};
  }

  std::optional<Size> begin_mirror_frame() override {
    if (!mirror_ || mirror_->queued || !awake_ || !mirror_requested_ || mirror_failed_) return std::nullopt;
    if (!make_current(mirror_->scanout)) {
      mirror_failed_ = true;
      disable_mirror();
      return std::nullopt;
    }
    return Size{mirror_->mode.hdisplay, mirror_->mode.vdisplay};
  }

  void present_mirror_frame() override {
    auto& target = *mirror_;
    gbm_bo* next = nullptr;
    try {
      if (!eglSwapBuffers(egl_, target.scanout.window)) fail("swap mirror buffers");
      next = gbm_surface_lock_front_buffer(target.scanout.surface);
      if (!next) fail("no mirror buffer to show");
      const uint32_t fb = framebuffer_for(next);
      if (!target.scanout.shown) {
        if (drmModeSetCrtc(output_.fd, target.crtc, fb, 0, 0, &target.connector, 1, &target.mode))
          fail_system("enable mirror");
        target.scanout.shown = next;
      } else {
        mirror_flip_ = {};
        if (drmModePageFlip(output_.fd, target.crtc, fb, DRM_MODE_PAGE_FLIP_EVENT, &mirror_flip_))
          fail_system("flip mirror");
        target.queued = next;
        target.flip_deadline = Clock::now() + std::chrono::milliseconds(250);
        mirror_event_pending_ = true;
      }
    } catch (const std::runtime_error& error) {
      if (next) gbm_surface_release_buffer(target.scanout.surface, next);
      std::fprintf(stderr, "drm: secondary output: %s\n", error.what());
      mirror_failed_ = true;
    }
    if (!make_current(scanout_)) fail("restore primary EGL surface");
  }

  std::vector<OutputInfo> outputs() const override {
    std::vector<OutputInfo> ports;
    drmModeRes* resources = drmModeGetResources(output_.fd);
    if (!resources) return ports;
    for (int i = 0; i < resources->count_connectors; ++i) {
      drmModeConnector* connector = drmModeGetConnectorCurrent(output_.fd, resources->connectors[i]);
      if (!connector) continue;
      if (connector->connector_type == DRM_MODE_CONNECTOR_HDMIA ||
          connector->connector_id == output_.connector) {
        OutputInfo info{.port = port_name(*connector),
                        .connected = connector->connection == DRM_MODE_CONNECTED,
                        .primary = connector->connector_id == output_.connector};
        if (info.connected && info.primary && scanout_.shown) info.active_mode = mode_label(output_.mode);
        if (info.connected && mirror_ && mirror_->scanout.shown &&
            mirror_->connector == connector->connector_id)
          info.active_mode = mode_label(mirror_->mode);
        for (int m = 0; m < connector->count_modes; ++m) {
          const auto& mode = connector->modes[m];
          if (mode.flags & DRM_MODE_FLAG_INTERLACE) continue;
          const auto label = mode_label(mode);
          if (std::ranges::find(info.modes, label) == info.modes.end()) info.modes.push_back(label);
        }
        ports.push_back(std::move(info));
      }
      drmModeFreeConnector(connector);
    }
    drmModeFreeResources(resources);
    std::ranges::sort(ports, {}, &OutputInfo::port);
    return ports;
  }

  Presented present() override {
    try {
      return present_frame();
    } catch (const std::runtime_error& error) {
      if (!trial_ || flip_in_flight_) throw;
      std::fprintf(stderr, "drm: display mode test failed: %s\n", error.what());
      restore_mode(ModeTest::State::failed);
      return {{}, Clock::now()};
    }
  }

  void set_awake(bool awake) override {
    awake_ = awake;
    if (!awake) disable_mirror();
    if (!awake) finish_mode_test(false);
    drmModeObjectProperties* props =
        drmModeObjectGetProperties(output_.fd, output_.connector, DRM_MODE_OBJECT_CONNECTOR);
    if (!props) return;
    for (uint32_t i = 0; i < props->count_props; ++i) {
      drmModePropertyRes* prop = drmModeGetProperty(output_.fd, props->props[i]);
      if (prop && std::string_view(prop->name) == "DPMS") {
        drmModeConnectorSetProperty(output_.fd, output_.connector, prop->prop_id,
                                    awake ? DRM_MODE_DPMS_ON : DRM_MODE_DPMS_OFF);
      }
      drmModeFreeProperty(prop);
    }
    drmModeFreeObjectProperties(props);
    // Waking sets the mode again, so the next frame lights the panel.
    if (awake) pending_mode_ = output_.mode;
  }

  std::vector<double> refresh_rates() const override {
    std::vector<double> rates;
    for (const auto& m : output_.modes) {
      if (same_size(m) && !(m.flags & DRM_MODE_FLAG_INTERLACE)) rates.push_back(rate_of(m));
    }
    return rates;
  }

  double refresh_rate() const override { return rate_of(output_.mode); }

  // When the shell closes the device, the kernel shows its framebuffer
  // console again (fb0): copying the frame there keeps it on the panel.
  void hold_after_exit() override {
    const int fb = open("/dev/fb0", O_RDWR | O_CLOEXEC);
    if (fb < 0) return;
    const Size size_ = size();
    fb_var_screeninfo var{};
    fb_fix_screeninfo fix{};
    if (ioctl(fb, FBIOGET_VSCREENINFO, &var) == 0 && ioctl(fb, FBIOGET_FSCREENINFO, &fix) == 0 &&
        (var.bits_per_pixel == 32 || var.bits_per_pixel == 16)) {
      const int w = std::min(static_cast<int>(var.xres), size_.width);
      const int h = std::min(static_cast<int>(var.yres), size_.height);
      std::vector<uint8_t> rgba(static_cast<size_t>(size_.width) * size_.height * 4);
      glPixelStorei(GL_PACK_ALIGNMENT, 1);
      glReadPixels(0, 0, size_.width, size_.height, GL_RGBA, GL_UNSIGNED_BYTE, rgba.data());
      void* map = mmap(nullptr, fix.smem_len, PROT_WRITE, MAP_SHARED, fb, 0);
      if (map != MAP_FAILED) {
        auto* base = static_cast<uint8_t*>(map) + var.yoffset * fix.line_length;
        for (int y = 0; y < h; ++y) {
          const uint8_t* src = &rgba[(static_cast<size_t>(size_.height - 1 - y) * size_.width) * 4];
          uint8_t* row = base + static_cast<size_t>(y) * fix.line_length;
          for (int x = 0; x < w; ++x) {
            const uint8_t* p = src + x * 4;
            const uint32_t v = (static_cast<uint32_t>(p[0] >> (8 - var.red.length)) << var.red.offset) |
                               (static_cast<uint32_t>(p[1] >> (8 - var.green.length)) << var.green.offset) |
                               (static_cast<uint32_t>(p[2] >> (8 - var.blue.length)) << var.blue.offset);
            if (var.bits_per_pixel == 32) {
              std::memcpy(row + x * 4, &v, 4);
            } else {
              const auto v16 = static_cast<uint16_t>(v);
              std::memcpy(row + x * 2, &v16, 2);
            }
          }
        }
        munmap(map, fix.smem_len);
        holding_ = true;
      }
    }
    close(fb);
  }

  void set_refresh_rate(double hz) override {
    if (trial_) return;
    const drmModeModeInfo* best = nullptr;
    for (const auto& m : output_.modes) {
      if (!same_size(m) || (m.flags & DRM_MODE_FLAG_INTERLACE)) continue;
      if (!best || std::abs(rate_of(m) - hz) < std::abs(rate_of(*best) - hz)) best = &m;
    }
    if (best && std::abs(rate_of(*best) - rate_of(output_.mode)) > 0.01) pending_mode_ = *best;
  }

 private:
  std::optional<MirrorOutput> find_mirror() {
    std::optional<MirrorOutput> candidate;
    drmModeRes* resources = drmModeGetResources(output_.fd);
    if (!resources) return candidate;
    for (int i = 0; i < resources->count_connectors && !candidate; ++i) {
      const auto id = resources->connectors[i];
      if (id == output_.connector) continue;
      drmModeConnector* connector = drmModeGetConnector(output_.fd, id);
      if (!connector) continue;
      if (connector->connector_type == DRM_MODE_CONNECTOR_HDMIA &&
          connector->connection == DRM_MODE_CONNECTED) {
        uint32_t crtc = 0;
        for (int e = 0; e < connector->count_encoders && !crtc; ++e) {
          if (connector->encoders[e] == output_.encoder) continue;
          drmModeEncoder* encoder = drmModeGetEncoder(output_.fd, connector->encoders[e]);
          if (!encoder) continue;
          for (int c = 0; c < resources->count_crtcs; ++c) {
            if (resources->crtcs[c] != output_.crtc && (encoder->possible_crtcs & (1u << c))) {
              crtc = resources->crtcs[c];
              break;
            }
          }
          drmModeFreeEncoder(encoder);
        }
        if (crtc) {
          for (int m = 0; m < connector->count_modes; ++m) {
            const auto& mode = connector->modes[m];
            if (mode.flags & DRM_MODE_FLAG_INTERLACE || mode.hdisplay > 1920 || mode.vdisplay > 1080 ||
                rate_of(mode) > 60.5)
              continue;
            const auto& best = candidate ? candidate->mode : mode;
            if (!candidate || mode.hdisplay * mode.vdisplay > best.hdisplay * best.vdisplay ||
                (mode.hdisplay == best.hdisplay && mode.vdisplay == best.vdisplay &&
                 rate_of(mode) > rate_of(best)))
              candidate =
                  MirrorOutput{.connector = id, .crtc = crtc, .mode = mode, .port = port_name(*connector)};
          }
        }
      }
      drmModeFreeConnector(connector);
    }
    drmModeFreeResources(resources);
    return candidate;
  }

  void disable_mirror(bool exiting = false) {
    if (!mirror_) return;
    auto& target = *mirror_;
    if (target.scanout.shown && drmModeSetCrtc(output_.fd, target.crtc, 0, 0, 0, nullptr, 0, nullptr) &&
        !exiting)
      return;
    if (target.queued) gbm_surface_release_buffer(target.scanout.surface, target.queued);
    destroy_scanout(target.scanout);
    mirror_.reset();
  }

  void poll_mirror() {
    if (mirror_event_pending_) {
      pollfd ready{.fd = output_.fd, .events = POLLIN, .revents = 0};
      if (::poll(&ready, 1, 0) > 0 && (ready.revents & POLLIN)) read_flips();
      if (mirror_flip_.done) {
        mirror_event_pending_ = false;
        if (mirror_ && mirror_->queued) {
          auto& target = *mirror_;
          gbm_surface_release_buffer(target.scanout.surface, target.scanout.shown);
          target.scanout.shown = std::exchange(target.queued, nullptr);
        }
      }
    }
    const auto now = Clock::now();
    if (mirror_ && (!mirror_requested_ || !awake_ || mirror_failed_ ||
                    (mirror_->queued && now >= mirror_->flip_deadline))) {
      disable_mirror();
      next_mirror_probe_ = now + std::chrono::seconds(2);
      if (mirror_) return;
    }
    if (!mirror_requested_ || !awake_ || now < next_mirror_probe_) return;
    next_mirror_probe_ = now + std::chrono::seconds(2);
    if (mirror_) {
      auto* connector = drmModeGetConnectorCurrent(output_.fd, mirror_->connector);
      const bool connected = connector && connector->connection == DRM_MODE_CONNECTED;
      if (connector) drmModeFreeConnector(connector);
      if (!connected) disable_mirror();
    } else if (!mirror_event_pending_) {
      if (auto target = find_mirror()) {
        if (auto surface = make_scanout(target->mode)) {
          target->scanout = *surface;
          mirror_ = std::move(target);
          mirror_failed_ = false;
        }
      }
    }
  }

  std::optional<Scanout> make_scanout(const drmModeModeInfo& mode) {
    auto* surface = gbm_surface_create(gbm_, mode.hdisplay, mode.vdisplay, GBM_FORMAT_XRGB8888,
                                       GBM_BO_USE_SCANOUT | GBM_BO_USE_RENDERING);
    if (!surface) return std::nullopt;
    const auto window =
        eglCreateWindowSurface(egl_, config_, reinterpret_cast<EGLNativeWindowType>(surface), nullptr);
    if (window == EGL_NO_SURFACE) {
      gbm_surface_destroy(surface);
      return std::nullopt;
    }
    return Scanout{surface, window};
  }

  bool make_current(const Scanout& scanout) {
    return eglMakeCurrent(egl_, scanout.window, scanout.window, context_) == EGL_TRUE;
  }

  void destroy_scanout(const Scanout& scanout) {
    if (scanout.shown) gbm_surface_release_buffer(scanout.surface, scanout.shown);
    eglDestroySurface(egl_, scanout.window);
    gbm_surface_destroy(scanout.surface);
  }

  void restore_mode(ModeTest::State result) {
    const auto candidate = scanout_;
    auto& previous = trial_->previous;
    if (!make_current(previous)) fail("restore EGL surface");
    if (candidate.shown && drmModeSetCrtc(output_.fd, output_.crtc, framebuffer_for(previous.shown), 0, 0,
                                          &output_.connector, 1, &trial_->previous_mode))
      fail_system("restore display mode");
    scanout_ = previous;
    output_.mode = trial_->previous_mode;
    trial_.reset();
    pending_mode_.reset();
    destroy_scanout(candidate);
    test_state_ = result;
  }

  Presented present_frame() {
    const auto start = Clock::now();
    glFinish();
    if (!eglSwapBuffers(egl_, scanout_.window)) fail("swap buffers");
    gbm_bo* next = gbm_surface_lock_front_buffer(scanout_.surface);
    if (!next) fail("no buffer to show");
    const auto raster = std::chrono::duration_cast<std::chrono::microseconds>(Clock::now() - start);
    Flip flip;
    try {
      const uint32_t fb = framebuffer_for(next);
      if (!scanout_.shown || pending_mode_) {
        auto mode = pending_mode_.value_or(output_.mode);
        if (drmModeSetCrtc(output_.fd, output_.crtc, fb, 0, 0, &output_.connector, 1, &mode))
          fail_system("set mode");
        output_.mode = mode;
        pending_mode_.reset();
        if (trial_) test_state_ = ModeTest::State::testing;
        flip = {true, Clock::now()};
      } else {
        flip_ = {};
        if (drmModePageFlip(output_.fd, output_.crtc, fb, DRM_MODE_PAGE_FLIP_EVENT, &flip_))
          fail_system("page flip");
        flip_in_flight_ = true;
        wait_for(flip_);
        flip_in_flight_ = false;
        flip = flip_;
      }
    } catch (...) {
      gbm_surface_release_buffer(scanout_.surface, next);
      throw;
    }
    if (scanout_.shown) gbm_surface_release_buffer(scanout_.surface, scanout_.shown);
    scanout_.shown = next;
    return {raster, flip.at};
  }

  EGLConfig choose_config() {
    const EGLint attributes[] = {EGL_SURFACE_TYPE,
                                 EGL_WINDOW_BIT,
                                 EGL_RENDERABLE_TYPE,
                                 EGL_OPENGL_ES2_BIT,
                                 EGL_RED_SIZE,
                                 8,
                                 EGL_GREEN_SIZE,
                                 8,
                                 EGL_BLUE_SIZE,
                                 8,
                                 EGL_NONE};
    EGLConfig configs[64];
    EGLint count = 0;
    eglChooseConfig(egl_, attributes, configs, 64, &count);
    for (EGLint i = 0; i < count; ++i) {
      EGLint visual = 0;
      eglGetConfigAttrib(egl_, configs[i], EGL_NATIVE_VISUAL_ID, &visual);
      if (static_cast<uint32_t>(visual) == GBM_FORMAT_XRGB8888) return configs[i];
    }
    fail("no XRGB8888 EGL config");
  }

  bool same_size(const drmModeModeInfo& m) const {
    return m.hdisplay == output_.mode.hdisplay && m.vdisplay == output_.mode.vdisplay;
  }

  void read_flips() {
    drmEventContext events{};
    events.version = 2;
    events.page_flip_handler = on_flip;
    drmHandleEvent(output_.fd, &events);
  }

  void wait_for(Flip& flip) {
    pollfd waiting{.fd = output_.fd, .events = POLLIN, .revents = 0};
    while (!flip.done) {
      const int ready = ::poll(&waiting, 1, 1000);
      if (ready < 0 && errno != EINTR) fail_system("wait for flip");
      if (ready == 0) fail("page flip timed out");
      if (ready > 0 && (waiting.revents & POLLIN)) read_flips();
    }
  }

  Output output_;
  drmModeCrtc* saved_ = nullptr;
  std::optional<drmModeModeInfo> pending_mode_;
  bool holding_ = false;
  gbm_device* gbm_ = nullptr;
  Scanout scanout_;
  std::optional<ModeTrial> trial_;
  ModeTest::State test_state_ = ModeTest::State::idle;
  Flip flip_;
  bool flip_in_flight_ = false;
  std::optional<MirrorOutput> mirror_;
  Flip mirror_flip_;
  Clock::time_point next_mirror_probe_{};
  bool mirror_requested_ = false;
  bool mirror_event_pending_ = false;
  bool mirror_failed_ = false;
  bool awake_ = true;
  EGLDisplay egl_ = EGL_NO_DISPLAY;
  EGLContext context_ = EGL_NO_CONTEXT;
  EGLConfig config_ = nullptr;
};

}  // namespace

std::unique_ptr<Display> open_drm_display() { return std::make_unique<DrmDisplay>(); }

}  // namespace nexiq
