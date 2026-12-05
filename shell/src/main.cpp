#include <unistd.h>

#include <algorithm>
#include <cmath>
#include <csignal>
#include <cstdio>
#include <cstdlib>
#include <ctime>
#include <exception>
#include <filesystem>
#include <fstream>
#include <stdexcept>
#include <string>
#include <string_view>
#include <thread>

#include "app/app.h"
#include "app/content.h"
#if defined(NEXIQ_HEADLESS)
#include "surface/remote.h"
#endif
#include "core/assets.h"
#include "core/boot_marks.h"
#include "core/frame_clock.h"
#include "core/frame_stats.h"
#include "daemon/client.h"
#include "daemon/fake.h"
#include "preview/live.h"
#if defined(NEXIQ_DRM)
#include "input/evdev.h"
#endif
#include "media/images.h"
#include "media/playlist.h"
#include "motion/animator.h"
#if defined(NEXIQ_VIDEO)
#include "media/video.h"
#endif
#include "platform/display.h"
#include "render/background.h"
#include "text/text.h"
#include "ui/compositor.h"
#include "ui/host.h"
#include "ui/screens.h"

namespace {

using namespace nexiq;
using Clock = std::chrono::steady_clock;

volatile std::sig_atomic_t stopping = 0;
constexpr int developer_console_exit = 77;

struct Options {
  Backend backend = default_backend();
  Size size{1920, 1080};
  long frames = 0;
  bool every_frame = false;
  bool demo = false;
  bool hold = false;
  bool developer_fps = false;
  bool developer_console = false;
  bool developer_skip_setup = false;
  std::string screenshot;
  std::string video;
  std::string playlist;
  std::string daemon;
  std::string fake_daemon;
  std::string content_mode;
  std::string screen;
  std::string recovery_status;
  std::string fixture = "default";
  int preview_port = 0;
};

[[noreturn]] void usage() {
  std::fputs(
      "usage: nexiq-shell [--backend drm|window|headless] [--size WxH] [--frames N] [--every-frame] "
      "[--demo]\n"
      "                   [--screenshot out.ppm] [--video clip.mp4] [--playlist folder]\n"
      "                   [--screen id [--fixture name]] [--screens] [--hold-on-exit] [--daemon url|none]\n"
      "                   [--fake-daemon state.json] [--content inline|process] [--preview-port N]\n"
      "                   [--recovery-status directory]\n",
      stderr);
  std::exit(2);
}

Options parse(int argc, char** argv) {
  Options options;
  for (int i = 1; i < argc; ++i) {
    const std::string_view arg = argv[i];
    if (arg == "--screens") {
      for (const std::string& id : screens().ids()) std::printf("%s\n", id.c_str());
      std::exit(0);
    }
    if (arg == "--every-frame" || arg == "--demo" || arg == "--hold-on-exit") {
      (arg == "--demo" ? options.demo : arg == "--hold-on-exit" ? options.hold : options.every_frame) = true;
      continue;
    }
    if (i + 1 >= argc) usage();
    const char* value = argv[++i];
    if (arg == "--backend") {
      const auto backend = backend_named(value);
      if (!backend) usage();
      options.backend = *backend;
    } else if (arg == "--size") {
      if (std::sscanf(value, "%dx%d", &options.size.width, &options.size.height) != 2 ||
          options.size.width <= 0 || options.size.height <= 0) {
        usage();
      }
    } else if (arg == "--frames") {
      options.frames = std::atol(value);
    } else if (arg == "--screen") {
      options.screen = value;
    } else if (arg == "--recovery-status") {
      options.recovery_status = value;
    } else if (arg == "--fixture") {
      options.fixture = value;
    } else if (arg == "--content") {
      options.content_mode = value;
    } else if (arg == "--fake-daemon") {
      options.fake_daemon = value;
    } else if (arg == "--daemon") {
      options.daemon = value;
    } else if (arg == "--playlist") {
      options.playlist = value;
    } else if (arg == "--video") {
      options.video = value;
    } else if (arg == "--screenshot") {
      options.screenshot = value;
    } else if (arg == "--preview-port") {
      options.preview_port = std::atoi(value);
    } else {
      usage();
    }
  }
  // The root console enables this profile after developer sign-in.
  if (geteuid() == 0 && std::filesystem::exists("/usr/lib/nexiq/developer.enabled")) {
    options.developer_console = options.backend == Backend::drm;
    if (const char* skip = std::getenv("NEXIQ_DEV_SKIP_SETUP"))
      options.developer_skip_setup = std::string_view(skip) == "1";
    if (const char* fps = std::getenv("NEXIQ_DEV_FPS")) options.developer_fps = std::string_view(fps) == "1";
    if (const char* screen = std::getenv("NEXIQ_DEV_SCREEN"); screen && *screen) {
      options.screen = screen;
      if (const char* fixture = std::getenv("NEXIQ_DEV_FIXTURE")) options.fixture = fixture;
      options.daemon = "none";
    }
  }
  return options;
}

class DeveloperHud {
 public:
  DeveloperHud(Layer& root, Fonts& fonts)
      : layer_(root.add("developer-fps")), fonts_(fonts), since_(Clock::now()) {
    layer_.set_frame({16, 16, 440, 52}).set_radius(8).set_fill(Color::black(0.9f));
    label("Developer   Measuring frame rate");
  }

  void presented(Micros build, const Presented& frame) {
    const auto sample = stats_.add(build, frame.raster, frame.at);
    if (!sample) return;
    const auto seconds = std::chrono::duration<double>(frame.at - since_).count();
    since_ = frame.at;
    if (seconds <= 0) return;
    char line[160];
    std::snprintf(line, sizeof line, "DEV %.1f FPS   Build %.1f ms   Raster %.1f ms   Jank %d",
                  sample->frames / seconds, static_cast<double>(sample->build_p90.count()) / 1000.0,
                  static_cast<double>(sample->raster_p90.count()) / 1000.0, sample->janky);
    label(line);
  }

 private:
  void label(const std::string& text) {
    const auto layout = fonts_.layout(text, {.size = 15, .weight = Weight::medium});
    layer_.set_content(
        [this, layout](Painter& painter, Vec2) { fonts_.draw(painter, layout, {14, 14}, Color::white(1)); });
  }

  Layer& layer_;
  Fonts& fonts_;
  FrameStatsLog stats_{std::chrono::seconds(1)};
  Clock::time_point since_;
};

void write_ppm(const std::string& path, Size size, const std::vector<uint8_t>& rgba) {
  std::ofstream out(path, std::ios::binary);
  out << "P6\n" << size.width << ' ' << size.height << "\n255\n";
  for (size_t i = 0; i < rgba.size(); i += 4) out.write(reinterpret_cast<const char*>(&rgba[i]), 3);
}

Json recovery_page(const std::filesystem::path& directory, bool confirm_recreate) {
  std::ifstream status(directory / "recovery-status");
  std::string phase;
  int percent = 0;
  status >> phase >> percent;
  const bool usb_only = std::filesystem::exists(directory / "recovery-usb-only");
  if (usb_only && (phase == "ready" || phase == "restart-failed")) {
    if (std::filesystem::exists(directory / "recovery-recreate-confirmed"))
      phase = "recreating";
    else if (confirm_recreate)
      phase = "confirm-recreate";
  }
  if (phase == "ready" && std::filesystem::exists(directory / "recovery-restart"))
    phase = "requesting-restart";
  Json state{{"badge", "RECOVERY"}, {"moving", false}, {"phase", phase}};
  if (phase == "installing") {
    state.update({{"title", "Restoring software"},
                  {"words", "Keep this display connected to power."},
                  {"progress", static_cast<float>(std::clamp(percent, 0, 100)) / 100.f}});
  } else if (phase == "confirm-recreate") {
    state.update({{"screen", "settings.page"},
                  {"presentation", "dialog"},
                  {"title", "Recreate display data?"},
                  {"body", "This erases the display identity, Wi-Fi settings and saved content."},
                  {"tone", "bad"},
                  {"action_heading", "Confirm your choice"},
                  {"actions",
                   {{{"label", "Cancel"}, {"icon", "back"}, {"detail", "Return to recovery"}},
                    {{"label", "Erase data"},
                     {"icon", "trash"},
                     {"detail", "Format display storage"},
                     {"danger", true}}}},
                  {"initial_focus", "Cancel"}});
  } else if (phase == "recreating") {
    state.update({{"title", "Recreating display data"}, {"words", "Keep this display connected to power."}});
  } else if (phase == "failed" || phase == "recreate-failed" || phase == "recreated") {
    const Json action{
        {"label", "Back to recovery"}, {"icon", "back"}, {"detail", "Return to recovery options"}};
    const bool recreated = phase == "recreated";
    state.update({{"screen", "settings.page"},
                  {"presentation", "dialog"},
                  {"title", recreated           ? "Display data recreated"
                            : phase == "failed" ? "Recovery package could not be installed"
                                                : "Could not recreate display data"},
                  {"body", recreated           ? "Return to recovery to continue."
                           : phase == "failed" ? "Use a signed recovery package made for this display model."
                                               : "Check the storage and try again."},
                  {"tone", recreated ? "" : "warn"},
                  {"action_heading", "Next step"},
                  {"actions", Json::array({action})},
                  {"initial_focus", "Back to recovery"}});
  } else if (phase == "complete") {
    state.update(
        {{"title", "Software restored"}, {"words", "Restarting the display."}, {"graphic", "check"}});
  } else if (phase == "restarting" || phase == "requesting-restart") {
    state.update({{"title", phase == "restarting" ? "Restarting" : "Requesting restart"},
                  {"words", "Keep this display connected to power."}});
  } else if (phase == "ready" || phase == "restart-failed") {
    const bool manual = std::filesystem::exists(directory / "recovery-manual");
    std::ifstream pairing(directory / "recovery-wifi-code");
    std::string code;
    std::time_t expires = 0;
    pairing >> code >> expires;
    const bool valid_code = expires > std::time(nullptr) && code.size() == 4 &&
                            code.find_first_not_of("0123456789") == std::string::npos;
    const std::string instructions = phase == "restart-failed" ? "Could not restart. Try again."
                                     : valid_code ? "Confirm Wi-Fi code " + code + " in the NEXIQ app."
                                     : usb_only ? "Cloud recovery is unavailable. Insert a signed USB bundle."
                                                : "Insert a signed USB bundle or approve a rescue in NEXIQ.";
    state.update({{"title", "Display recovery"}, {"words", instructions}});
    if (manual || usb_only) {
      Json actions = Json::array();
      if (manual)
        actions.push_back(
            {{"label", "Restart normally"}, {"icon", "restart"}, {"detail", "Boot back into NEXIQ OS"}});
      if (usb_only)
        actions.push_back({{"label", "Recreate display data"},
                           {"icon", "storage"},
                           {"detail", "Review what will be erased"},
                           {"chevron", true}});
      state.update({{"screen", "settings.page"},
                    {"presentation", "dialog"},
                    {"icon", "recovery"},
                    {"body", instructions},
                    {"action_heading", "Recovery options"},
                    {"back_hint", "↑ ↓  Move     OK  Choose"},
                    {"actions", std::move(actions)},
                    {"initial_focus", manual ? "Restart normally" : "Recreate display data"}});
    }
  } else {
    state.update({{"title", "Starting recovery"}, {"words", "Keep this display connected to power."}});
  }
  return state;
}

// Recovery owns only the display. The initramfs runs the signed installer
// separately, so a renderer failure cannot interrupt an install.
int run_recovery(const Options& options) {
  auto display = open_display(options.backend, options.size);
  Fonts fonts(assets_dir());
  Images images(4u << 20);
  Icons icons(assets_dir() / "icons");
  Animator animator;
  Compositor compositor(false);
  Layer stage("recovery");
  const Size pixels = display->size();
  const float density = static_cast<float>(pixels.height) / Compositor::design_height;
  const Vec2 design{static_cast<float>(pixels.width) / density, Compositor::design_height};
  stage.set_size(design);
  ScreenHost host(stage, fonts, images, icons, animator);
  host.resize(design, density);
#if defined(NEXIQ_DRM)
  std::unique_ptr<Evdev> evdev;
  if (options.backend == Backend::drm) evdev = std::make_unique<Evdev>();
#endif
  Json shown;
  bool confirm_recreate = false;
  long frames = 0;
  while (!stopping && (options.frames == 0 || frames < options.frames) && display->poll()) {
    auto state = recovery_page(options.recovery_status, confirm_recreate);
    const auto phase = state.value("phase", "");
    if (phase != "confirm-recreate") confirm_recreate = false;
    if (state != shown) {
      shown = std::move(state);
      host.show(*screens().find(shown.value("screen", "power")), shown, phase);
    }
    auto keys = display->take_keys();
#if defined(NEXIQ_DRM)
    if (evdev) std::ranges::copy(evdev->read(), std::back_inserter(keys));
#endif
    for (const Key key : keys) {
      if (key != Key::select && key != Key::back) {
        host.press(key);
        continue;
      }
      const auto directory = std::filesystem::path(options.recovery_status);
      const auto focus = host.focused();
      if (key == Key::select && focus == "Restart normally") std::ofstream(directory / "recovery-restart");
      if (focus == "Back to recovery") std::ofstream(directory / "recovery-dismiss");
      if (key == Key::select && focus == "Recreate display data") {
        confirm_recreate = true;
        break;
      }
      if (phase == "confirm-recreate") {
        if (key == Key::select && focus == "Erase data") {
          std::ofstream request(directory / "recovery-recreate-confirmed");
        }
        confirm_recreate = false;
        break;
      }
    }
    animator.tick(Clock::now());
    images.upload(2u << 20);
    host.update();
    if (host.complete() && (stage.needs_frame() || frames == 0 || options.every_frame)) {
      compositor.draw(stage, pixels);
      display->present();
      ++frames;
    }
#if defined(NEXIQ_DRM)
    if (evdev) {
      evdev->wait(Millis(16));
      continue;
    }
#endif
    std::this_thread::sleep_for(Millis(16));
  }
  if (!options.screenshot.empty()) {
    const auto rgba = display->pixels();
    if (rgba.empty()) throw std::runtime_error("--screenshot needs --backend headless");
    write_ppm(options.screenshot, pixels, rgba);
  }
  return 0;
}

// A test pattern for the renderer, not a screen: a row of tiles whose focus
// moves along on the focus spring (--demo). Home arrives with Task 15.
class Demo {
 public:
  static constexpr int tiles = 5;

  Demo(Layer& root, Fonts& fonts) {
    static constexpr const char* names[tiles] = {"Menu", "Playlist", "Clock", "Weather", "Settings"};
    Layer& row = root.add("row").set_frame({80, 300, 1120, 124});
    for (int i = 0; i < tiles; ++i) {
      tiles_[i] = &row.add("tile").set_frame({static_cast<float>(i) * 224, 0, 200, 124}).set_radius(14);
      const TextLayout name = fonts.layout(names[i], {.size = 22, .weight = Weight::medium});
      for (const bool dark : {false, true}) {
        const Color ink = dark ? Color::hex(0x1C1C1E) : Color::white(0.92f);
        tiles_[i]
            ->add(dark ? "dark" : "light")
            .set_frame({18, 124 - 18 - name.bounds.y, name.bounds.x + 2, name.bounds.y})
            .set_raster_scale(1.08f)
            .set_content([&fonts, name, ink](Painter& p, Vec2) { fonts.draw(p, name, {0, 0}, ink); });
      }
      look(*tiles_[i], i == 0);
    }
  }

  void advance(Animator& animator) {
    const int from = focused_;
    focused_ = (focused_ + 1) % tiles;
    animator.animate(tv_motion::focus, [&] {
      look(*tiles_[from], false);
      look(*tiles_[focused_], true);
    });
  }

 private:
  static void look(Layer& tile, bool focused) {
    tile.find("dark")->set_opacity(focused ? 1 : 0);
    tile.find("light")->set_opacity(focused ? 0 : 1);
    if (focused) {
      tile.set_fill(Color::white(0.94f)).set_scale(1.08f).set_shadow({0.45f, 40, 18});
    } else {
      tile.set_fill(Color::white(0.12f)).set_scale(1).set_shadow({0.25f, 24, 8});
    }
  }

  Layer* tiles_[tiles] = {};
  int focused_ = 0;
};

// Pictures for eight seconds each and clips to their end, in name order.
std::vector<PlaylistItem> items_in(const std::filesystem::path& folder) {
  std::vector<PlaylistItem> items;
  for (const auto& entry : std::filesystem::directory_iterator(folder)) {
    std::string ext = entry.path().extension().string();
    std::ranges::transform(ext, ext.begin(),
                           [](unsigned char c) { return static_cast<char>(std::tolower(c)); });
    if (ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp") {
      items.push_back({PlaylistItem::Kind::image, entry.path()});
    } else if (ext == ".mp4" || ext == ".mov" || ext == ".mkv" || ext == ".webm") {
      items.push_back({PlaylistItem::Kind::video, entry.path()});
    }
  }
  std::ranges::sort(items, {}, &PlaylistItem::file);
  return items;
}

int run(const Options& options, [[maybe_unused]] const char* argv0) {
  auto display = open_display(options.backend, options.size);
  Background background;
  Fonts fonts(assets_dir());
  const char* flat = std::getenv("NEXIQ_FLAT_BACKDROP");
  Compositor compositor(!flat || std::string_view(flat) != "1");
  Layer root("root");
  root.set_content([&background](Painter& painter, Vec2) { background.draw(painter.pixels()); });
  // Content fills the screen with nothing over it, as a set-up box does.
  Layer& content = root.add("content");
  std::unique_ptr<Demo> demo;
  if (options.demo) demo = std::make_unique<Demo>(root, fonts);
  Animator animator;
  FrameClock clock;
  FrameStatsLog stats;
  auto last_move = Clock::now();
  Images images(96u << 20);
  std::unique_ptr<Playlist> playlist;
  // On a panel the shell talks to nexiqd unless told not to; elsewhere only when asked.
  std::unique_ptr<DaemonClient> daemon;
  const std::string daemon_url =
      options.daemon.empty() && options.backend == Backend::drm ? "http://127.0.0.1:8090" : options.daemon;
  if (!daemon_url.empty() && daemon_url != "none" && options.fake_daemon.empty()) {
    const char* socket = std::getenv("NEXIQ_MANAGEMENT_SOCKET");
    daemon = std::make_unique<DaemonClient>(daemon_url, socket ? socket : "");
  }
  std::unique_ptr<FakeDaemon> fake;
  if (!options.fake_daemon.empty()) {
    std::ifstream in(options.fake_daemon);
    if (!in) throw std::runtime_error("cannot read " + options.fake_daemon);
    fake = std::make_unique<FakeDaemon>(Json::parse(in));
  }
  DaemonActions* actions = daemon ? static_cast<DaemonActions*>(daemon.get()) : fake.get();
  bool told_daemon = false;
  std::unique_ptr<BootMarks> marks;
  if (const auto dir = boot_marks_dir()) marks = std::make_unique<BootMarks>(*dir);
  Icons icons(assets_dir() / "icons");
  // Content is drawn on the content layer (here, or by nexiq-content); the
  // system interface sits over it, and notices over everything.
  Layer& pages = content.add("pages");
  Layer& system = root.add("system");
  Layer& notices = root.add("notices");
  std::unique_ptr<DeveloperHud> developer_hud;
  if (options.developer_fps) developer_hud = std::make_unique<DeveloperHud>(root, fonts);
  ScreenHost host(system, fonts, images, icons, animator);
  ScreenHost notice_host(notices, fonts, images, icons, animator);
  const auto started = Clock::now();
  bool shown_once = false;
  bool panel_off = false;
  const Screen* screen = nullptr;
  if (!options.screen.empty()) {
    screen = screens().find(options.screen);
    if (!screen) throw std::runtime_error("no screen called " + options.screen + " (see --screens)");
    if (!screen->fixtures.contains(options.fixture))
      throw std::runtime_error("no fixture " + options.fixture);
  }
  bool screen_shown = false;
  // With nexiqd (or the fake) and no screen asked for, the app runs the TV.
  std::unique_ptr<App> app;
  const bool media = !options.playlist.empty() || !options.video.empty();
  if (actions && !screen)
    app = std::make_unique<App>(host, notice_host, *actions, options.backend == Backend::drm,
                                options.developer_skip_setup);
  // On a panel content runs in its own process; in a window, here.
  const std::string content_mode = !options.content_mode.empty()     ? options.content_mode
                                   : options.backend == Backend::drm ? "process"
                                                                     : "inline";
  std::unique_ptr<ContentApp> inline_content;
  if (app && !media && content_mode == "inline") {
    inline_content = std::make_unique<ContentApp>(pages, fonts, images, icons, animator, actions);
  }
#if defined(NEXIQ_HEADLESS)
  std::unique_ptr<RemoteContent> remote;
  std::unique_ptr<RemoteContent> secondary;
  std::vector<std::unique_ptr<RemoteContent>> retiring;
  std::string secondary_port;
  bool secondary_dirty = false;
  const auto make_worker = [&](std::string_view port, bool output_only) {
    const auto self = std::filesystem::absolute(argv0).parent_path() / "nexiq-content";
    std::vector<std::string> args;
    if (fake) args = {"--fake-daemon", options.fake_daemon};
    if (daemon) args = {"--daemon", daemon_url};
    args.insert(args.end(), {"--output", std::string(port), "--output-only", output_only ? "1" : "0"});
    return std::make_unique<RemoteContent>(
        std::filesystem::exists(self) ? self.string() : "/usr/bin/nexiq-content", args);
  };
  if (app && !media && content_mode == "process") {
    remote = make_worker(display->primary_port(), false);
  }
#endif
  // A development image's preview: the panel and its keys on the LAN, behind a token.
  std::unique_ptr<LivePreview> live;
  std::vector<Key> preview_keys;
  if (options.preview_port > 0) {
    live = std::make_unique<LivePreview>(options.preview_port, random_token());
    std::fprintf(stderr, "preview: port %d, token %s (shell/PREVIEW.md)\n", live->port(),
                 live->token().c_str());
    if (app) app->set_preview_note("Port " + std::to_string(live->port()) + " · token " + live->token());
  }
  const auto panel_state = [&] {
    Json s{{"screen", host.screen()}, {"focused", host.focused()}};
    if (app) {
      s["mode"] = app->mode() == App::Mode::boot    ? "boot"
                  : app->mode() == App::Mode::setup ? "setup"
                                                    : "content";
      if (!app->shown().screen.empty()) s["screen"] = app->shown().screen;
    }
    return s;
  };
#if defined(NEXIQ_DRM)
  std::unique_ptr<Evdev> evdev;
  if (options.backend == Backend::drm) evdev = std::make_unique<Evdev>();
#endif
  if (!options.playlist.empty()) {
    playlist =
        std::make_unique<Playlist>(content, animator, open_media(images, [&] { return display->size(); }),
                                   items_in(options.playlist), Millis(600));
  }
#if defined(NEXIQ_VIDEO)
  std::unique_ptr<Video> video;
  const auto open_video = [&] {
    return std::make_unique<Video>(options.video, video_cap_for(display->size()));
  };
  if (!options.video.empty()) video = open_video();
#else
  if (!options.video.empty()) throw std::runtime_error("this build has no video (GStreamer not found)");
#endif

  bool return_to_console = false;
  Layer mirror_frame;
  Layer mirror_empty;
  Layer mirror_system;
  ScreenHost mirror_host(mirror_system, fonts, images, icons, animator);
  Json last_mirror_identification;
  auto next_output_scan = Clock::time_point{};
  auto next_output_report = Clock::time_point{};
  Json reported_outputs;
  for (long frame = 0; !stopping && (options.frames == 0 || frame < options.frames);) {
    if (!display->poll()) break;
    if (app && daemon && options.backend == Backend::drm) app->sync_display_modes(*display);
    const Size pixels = display->size();
    root.set_size(
        {static_cast<float>(pixels.width) * Compositor::design_height / static_cast<float>(pixels.height),
         Compositor::design_height});
    const auto start = Clock::now();
    if (app && options.backend == Backend::drm && start >= next_output_scan) {
      Json outputs = Json::array();
      for (const auto& port : display->outputs()) {
        Json status{{"port", port.port},
                    {"connected", port.connected},
                    {"primary", port.primary},
                    {"active_mode", port.active_mode},
                    {"modes", port.modes}};
#if defined(NEXIQ_HEADLESS)
        const auto* worker = port.primary                  ? remote.get()
                             : port.port == secondary_port ? secondary.get()
                                                           : nullptr;
        if (worker && worker->starts() > 0 && !port.active_mode.empty())
          status["worker"] = worker->restarting() ? "restarting"
                             : worker->frame()    ? "presenting"
                                                  : "starting";
#endif
        if (port.primary) status.update(app->remote_display_status());
        outputs.push_back(std::move(status));
      }
      if (daemon && (outputs != reported_outputs || start >= next_output_report)) {
        daemon->report_outputs(outputs);
        reported_outputs = outputs;
        next_output_report = start + std::chrono::seconds(30);
      }
      app->set_outputs(std::move(outputs));
      next_output_scan = start + std::chrono::seconds(2);
    }
    if (demo && options.backend != Backend::headless && start - last_move > std::chrono::milliseconds(1500)) {
      demo->advance(animator);
      last_move = start;
    }
    const auto display_at = clock.next(start);
    animator.tick(display_at);
    content.set_frame({0, 0, root.frame().width, root.frame().height});
    std::vector<Key> keys = display->take_keys();
    std::ranges::copy(preview_keys, std::back_inserter(keys));
    preview_keys.clear();
#if defined(NEXIQ_DRM)
    if (evdev) {
      std::ranges::copy(evdev->read(), std::back_inserter(keys));
      if (options.developer_console && evdev->take_console_request()) {
        return_to_console = true;
        if (panel_off) display->set_awake(true);
        break;
      }
    }
#endif
    if (app && options.backend == Backend::drm)
      app->set_output(std::to_string(pixels.width) + " × " + std::to_string(pixels.height) + " · " +
                      std::to_string(static_cast<int>(std::lround(display->refresh_rate()))) + " Hz");
    if (daemon || fake) {
      auto news = daemon ? daemon->take() : fake->take();
      if (news.program) select_output(*news.program, display->primary_port(), true);
      if (app) app->news(news, display_at);
      if (inline_content) inline_content->news(news, display_at);
      if (news.state)
        std::fprintf(stderr, "nexiqd: %s, %s\n", news.state->name.c_str(),
                     news.state->setup_complete ? "set up" : "not set up");
      for (const DaemonCommand& c : news.commands) {
        if (c.name == "display_mode" && app && options.backend == Backend::drm)
          app->remote_display_control(*display, c.args);
        if (c.name != "key") continue;
        const auto key = key_named(c.args.value("key", ""));
        if (!key) continue;
        const auto output = c.args.value("output", "");
        if (output.empty() || output == display->primary_port()) {
          keys.push_back(*key);
          continue;
        }
#if defined(NEXIQ_HEADLESS)
        if (secondary && secondary->frame() && !secondary->restarting() && output == secondary_port &&
            output == display->mirror_port() && app->output_assigned(output) && *key != Key::home &&
            *key != Key::menu)
          secondary->press(*key);
#endif
      }
    }
    for (const Key key : keys) {
      if (!app) {
        host.press(key);
        continue;
      }
      // Home and Menu are the system's; other keys reach content when
      // nothing is over it.
      const bool for_content = app->mode() == App::Mode::content && app->over() == App::Over::none &&
                               key != Key::home && key != Key::menu;
      if (!for_content) {
        app->press(key, display_at);
        continue;
      }
      if (inline_content) inline_content->press(key);
#if defined(NEXIQ_HEADLESS)
      if (remote) remote->press(key);
#endif
    }
    std::shared_ptr<const Texture> secondary_image;
    bool draw_secondary = false;
    bool redraw_secondary = false;
#if defined(NEXIQ_HEADLESS)
    const auto output = display->secondary_output();
    std::erase_if(retiring, [&](const auto& child) { return child->reap(display_at); });
    draw_secondary =
        remote && output && app->mode() == App::Mode::content && app->output_assigned(output->port);
    const auto port = draw_secondary ? output->port : std::string_view{};
    if (port != secondary_port) {
      secondary_port = port;
      mirror_frame.set_image({});
      if (secondary) {
        secondary->retire(display_at);
        retiring.push_back(std::move(secondary));
      }
      if (!port.empty()) secondary = make_worker(port, true);
      secondary_dirty = true;
    }
    if (secondary) {
      if (secondary->update(output->size, display_at)) secondary_dirty = true;
      secondary_image = secondary->frame();
    }
    redraw_secondary = output && secondary_dirty;
#endif
    images.upload(2u << 20);
    if (playlist) {
      playlist->update(display_at);
      playlist->take_events();
    }
    system.set_frame({0, 0, root.frame().width, root.frame().height});
    pages.set_frame({0, 0, root.frame().width, root.frame().height});
    notices.set_frame({0, 0, root.frame().width, root.frame().height});
    const float density = static_cast<float>(pixels.height) / Compositor::design_height;
    for (ScreenHost* h : {&host, &notice_host}) h->resize({root.frame().width, root.frame().height}, density);
    if (inline_content) inline_content->resize({root.frame().width, root.frame().height}, density);
#if defined(NEXIQ_HEADLESS)
    // The setup screens have no media to render. Start the child on the first
    // content page, then continue supervising it throughout the session.
    if (remote && (remote->starts() > 0 || app->mode() == App::Mode::content)) {
      if (app->take_content_restart()) remote->restart(display_at);
      if (remote->update(pixels, display_at)) content.set_image(remote->frame());
      if (app) app->set_restarting(remote->restarting());
    }
#endif
    // Home's Now Playing tile shows what plays.
    if (Layer* thumbnail = system.find("thumbnail")) thumbnail->set_image(content.image());
    if (screen && !screen_shown) {
      host.show(*screen, screen->fixtures.at(options.fixture));
      screen_shown = true;
    }
    if (app) app->tick(display_at);
    host.update();
    notice_host.update();
    if (inline_content) inline_content->update(display_at);
#if defined(NEXIQ_VIDEO)
    if (video) {
      if (video->state() == VideoSource::State::ended) video = open_video();
      if (video->update(display_at)) content.set_image(video->texture());
      if (video->state() == VideoSource::State::failed) throw std::runtime_error("video failed");
    }
#endif
    // Playing media draws on every refresh, so each frame lands on the vsync
    // it is due at; sleeping between frames would show them late, unevenly.
    const bool playing = playlist || !options.video.empty() || (inline_content && inline_content->playing());
    // Until its pictures are in, the first frame waits: what is on the panel
    // now (U-Boot's picture of this same screen) stays.
    if (!shown_once && !host.complete() && Clock::now() - started < std::chrono::seconds(3)) {
      std::this_thread::sleep_for(std::chrono::milliseconds(5));
      continue;
    }
    shown_once = true;
    // Asleep, the panel is off: nothing is drawn until a key or nexiqd wakes it.
    const bool asleep = app && app->asleep();
    if (asleep != panel_off) {
      panel_off = asleep;
      display->set_awake(!asleep);
    }
    const bool asked = live && live->waiting();
    const auto mirror_port = display->mirror_port();
    const auto mirror_identification =
        app && !mirror_port.empty() ? app->identification_for(mirror_port) : std::nullopt;
    const Json mirror_identity = mirror_identification ? mirror_identification->state : Json{};
    const bool mirror_identity_changed =
        !mirror_port.empty() && mirror_identity != last_mirror_identification;
    if (asleep && asked) live->serve({root, pixels, animator, panel_state(), host.focused()}, preview_keys);
    if (asleep || (!options.every_frame && !playing && !asked && !root.needs_frame() &&
                   !display->needs_present() && !mirror_identity_changed && !redraw_secondary)) {
      if (options.backend == Backend::headless && !live) break;
#if defined(NEXIQ_DRM)
      // A press wakes it at once, so it reaches the screen within a frame.
      if (evdev) {
        evdev->wait(std::chrono::milliseconds(16));
        continue;
      }
#endif
      std::this_thread::sleep_for(std::chrono::milliseconds(16));
      continue;
    }
    ++frame;
    compositor.draw(root, pixels);
    if (asked) live->serve({root, pixels, animator, panel_state(), host.focused()}, preview_keys);
    const auto build = std::chrono::duration_cast<Micros>(Clock::now() - start);
    const Presented presented = display->present();
    clock.presented(presented.at);
    if (const auto mirror = display->begin_mirror_frame()) {
      const float width =
          static_cast<float>(mirror->width) * Compositor::design_height / static_cast<float>(mirror->height);
      const Size source = draw_secondary ? *mirror : pixels;
      const float aspect = static_cast<float>(source.width) / static_cast<float>(source.height);
      const float content_width = std::min(width, aspect * Compositor::design_height);
      const float content_height = content_width / aspect;
      mirror_frame.set_frame({(width - content_width) / 2, (Compositor::design_height - content_height) / 2,
                              content_width, content_height});
      if (mirror_identification) {
        mirror_system.set_frame({0, 0, width, Compositor::design_height});
        mirror_host.resize({width, Compositor::design_height},
                           static_cast<float>(mirror->height) / Compositor::design_height);
        if (mirror_identity_changed)
          mirror_host.show(*screens().find("service.identify"), mirror_identification->state);
        mirror_host.update();
        compositor.draw(mirror_system, *mirror);
      } else if (const auto image = draw_secondary ? secondary_image : content.image()) {
        mirror_frame.set_image(image);
        compositor.draw(mirror_frame, *mirror);
      } else {
        if (mirror_empty.frame().width == 0) {
          const auto label =
              fonts.layout("NEXIQ", {.size = 44, .weight = Weight::semibold, .align = Align::centre}, 320);
          mirror_empty.set_content([&fonts, label](Painter& painter, Vec2) {
            fonts.draw(painter, label, {0, 0}, Color::white(0.88f));
          });
        }
        mirror_empty.set_frame({(width - 320) / 2, 328, 320, 64});
        compositor.draw(mirror_empty, *mirror);
      }
      display->present_mirror_frame();
#if defined(NEXIQ_HEADLESS)
      secondary_dirty = false;
#endif
      if (!mirror_identification && !last_mirror_identification.is_null()) mirror_host.clear();
      last_mirror_identification = mirror_identity;
    }
    if (app) app->presented(presented.at);
    if (developer_hud) developer_hud->presented(build, presented);
    if (daemon && !told_daemon && !options.developer_skip_setup) {
      daemon->frame_shown();
      told_daemon = true;
    }
    if (marks) {
      marks->mark("first-frame");
      // Time to content: the first frame with the program on the panel.
      if (app && app->mode() == App::Mode::content && (content.image() || inline_content))
        marks->mark("first-content");
    }
    if (const auto line = stats.add(build, presented.raster, presented.at)) {
      std::fprintf(stderr, "frame stats: %s\n", line->line().c_str());
    }
  }

  if (const auto rest = stats.flush()) std::fprintf(stderr, "frame stats: %s\n", rest->line().c_str());
  display->finish_mode_test(false);
  display->set_mirroring(false);
  if (return_to_console) return developer_console_exit;
  if (options.hold) {
    compositor.draw(root, display->size());
    display->hold_after_exit();
  }
  if (!options.screenshot.empty()) {
    const auto pixels = display->pixels();
    if (pixels.empty()) throw std::runtime_error("--screenshot needs --backend headless");
    write_ppm(options.screenshot, display->size(), pixels);
  }
  return 0;
}

}  // namespace

int main(int argc, char** argv) {
  std::signal(SIGINT, [](int) { stopping = 1; });
  std::signal(SIGTERM, [](int) { stopping = 1; });
  try {
    const auto options = parse(argc, argv);
    return options.recovery_status.empty() ? run(options, argv[0]) : run_recovery(options);
  } catch (const std::exception& error) {
    std::fprintf(stderr, "nexiq-shell: %s\n", error.what());
    return 1;
  }
}
