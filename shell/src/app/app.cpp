#include "app/app.h"

#include <ctime>
#include <utility>

#include "app/update.h"
#include "content/slides.h"
#include "ui/kit.h"
#include "ui/screens.h"

namespace nexiq {
namespace {

std::string clock_text() {
  const std::time_t t = std::time(nullptr);
  std::tm local{};
  localtime_r(&t, &local);
  char text[8];
  std::strftime(text, sizeof text, "%H:%M", &local);
  return text;
}

// "2026-10-22T15:00:00Z" as the local time of day.
std::time_t utc_time(const std::string& iso) {
  std::tm utc{};
  if (iso.size() < 19 || !strptime(iso.c_str(), "%Y-%m-%dT%H:%M:%S", &utc)) return 0;
  return timegm(&utc);
}

std::string time_of(const std::string& iso) {
  const std::time_t t = utc_time(iso);
  if (!t) return {};
  std::tm local{};
  localtime_r(&t, &local);
  char text[8];
  std::strftime(text, sizeof text, "%H:%M", &local);
  return text;
}

}  // namespace

App::App(ScreenHost& system, ScreenHost& notices, DaemonActions& daemon, bool animate_setup_boot,
         bool developer_skip_setup)
    : system_(system),
      notices_(notices),
      daemon_(daemon),
      animate_setup_boot_(animate_setup_boot),
      developer_skip_setup_(developer_skip_setup) {
  show(system_, {"boot", {{"turning", false}}}, shown_system_);
}

void App::show(ScreenHost& host, const Page& page, Page& shown) {
  if (page.screen == shown.screen && page.state == shown.state) return;
  const Screen* screen = screens().find(page.screen);
  if (!screen) return;
  shown = page;
  if (&host == &system_ && over_ != Over::management && !resume_focus_.empty()) {
    shown.state["initial_focus"] = std::exchange(resume_focus_, "");
  }
  // Settings pages share a screen; each page is its own page on the host.
  host.show(*screen, shown.state, page.screen + ":" + page.state.value("page", ""));
}

void App::hide(ScreenHost& host, Page& shown) {
  if (shown.screen.empty()) return;
  shown = {};
  host.clear();
}

// What Home, the strip and Settings say about the screen and what plays.
Json App::around() const {
  const DeviceState& s = *state_;
  Json a{{"name", s.name},
         {"ssid", s.network_ssid},
         {"org", s.org},
         {"device_id", s.device_id},
         {"online", s.cloud_online},
         {"output", output_},
         {"outputs", outputs_},
         {"restarting", restarting_},
         {"storage",
          s.about && s.about->storage_free_mb ? std::to_string(*s.about->storage_free_mb) + " MB free" : ""},
         {"time", clock_text()},
         {"claimed", s.claimed},
         {"show_home", s.home.show_home},
         {"show_top_shelf", s.home.show_top_shelf},
         {"update", s.ota && s.ota->phase == "offered"}};
  if (s.about && s.about->wifi) a["ip"] = s.about->wifi->ip;
  for (const auto& output : outputs_) {
    if (output.value("primary", false) && output.value("connected", false)) {
      a["output_port"] = output.value("port", "");
      break;
    }
  }
  if (mode_testing_available_) {
    a["mode_testing_available"] = true;
    a["mirroring"] = mirroring_;
    a["independent"] = independent_;
    if (!mode_result_.empty()) a["mode_result"] = mode_result_;
    if (!mirror_result_.empty()) a["mirror_result"] = mirror_result_;
    if (display_mode_test_.state == ModeTest::State::testing) a["mode_trial"] = "testing";
    if (mode_change_ && (mode_change_->operation == ModeOperation::mirror_on ||
                         mode_change_->operation == ModeOperation::mirror_off)) {
      a["mirror_authorizing"] = true;
    } else if (mode_change_ || display_mode_test_.state == ModeTest::State::starting) {
      a["mode_trial"] = "pending";
    }
    if (a.contains("mode_trial")) a["mode_seconds_left"] = display_mode_test_.seconds_left;
  }
  if (s.home.cloud_managed) a["home_tiles"] = s.home.tiles;
  if (program_ && program_->target_kind == "playlist") {
    const Json& list = program_->playlists.value(program_->target_ref, Json::object());
    a["playing"] = list.value("name", "Playlist");
  } else if (program_ && program_->target_kind == "layout") {
    a["playing"] = program_->layouts.value(program_->target_ref, Json::object()).value("name", "Layout");
  }
  if (program_ && !program_->until.empty()) {
    if (const auto at = time_of(program_->until); !at.empty()) a["until"] = "Until " + at;
  }
  return a;
}

std::optional<Page> App::identification_for(std::string_view port) const {
  if (!state_ || mode_ != Mode::content || over_ == Over::busy || over_ == Over::sleep) return std::nullopt;
  const bool local = now_ < identify_until_;
  if (!local && utc_time(state_->identify_until) <= std::time(nullptr)) return std::nullopt;
  const std::string& target = local ? identify_port_ : state_->identify_output;
  if (target.empty() && port.empty() && !local && over_ != Over::none) return std::nullopt;
  Json display{{"name", state_->name}, {"output", output_}};
  if (target.empty() && port.empty()) {
    display["output_port"] = around().value("output_port", "");
    return Page{"service.identify", std::move(display)};
  }
  for (const auto& output : outputs_) {
    if (output.value("port", "") != target || !output.value("connected", false)) continue;
    const bool primary = output.value("primary", false);
    const auto mode = primary ? output_ : output.value("active_mode", "");
    if (!mode.empty() && ((primary && port.empty()) || (!primary && port == target))) {
      display["output_port"] = target;
      display["output"] = mode;
      return Page{"service.identify", std::move(display)};
    }
  }
  return std::nullopt;
}

std::optional<Page> App::over_page() const {
  if (const auto identify = identification_for({})) return identify;
  switch (over_) {
    case Over::none:
      if (developer_skip_setup_ && state_ && !state_->setup_complete)
        return Page{"content.empty",
                    {{"claimed", true},
                     {"device_id", state_->device_id},
                     {"name", state_->name},
                     {"org", state_->org},
                     {"developer_skip_setup", true}}};
      if (state_ && !state_->claimed) {
        Json state{{"claimed", false}, {"device_id", state_->device_id}, {"offline", !state_->cloud_online}};
        if (!state_->claim_rejected.empty()) state["rejected"] = state_->claim_rejected;
        if (state_->cloud_online && state_->pairing)
          state.update({{"code", state_->pairing->code},
                        {"claim_url", state_->pairing->claim_url},
                        {"expires_at", state_->pairing->expires_at}});
        return Page{"content.empty", std::move(state)};
      }
      return std::nullopt;
    case Over::sleep:
      return Page{"sleep", Json::object()};
    case Over::home:
      return Page{"home", around()};
    case Over::strip:
      return Page{"strip", around()};
    case Over::playback:
      return Page{"service.playback", around()};
    case Over::settings:
      return settings_->page();
    case Over::management:
      return management_->page();
    case Over::busy:
      return takeover();
  }
  return std::nullopt;
}

std::optional<Page> App::takeover() const {
  if (state_->power == "reboot" || state_->power == "shutdown" || state_->power == "recovery" ||
      state_->power == "factory-reset")
    return power_page(state_->power);
  if (mode_ == Mode::content && update_takes_over(state_->ota, content_playing()))
    return update_page(*state_->ota);
  return std::nullopt;
}

void App::open(Over over) {
  cancel_mode_change();
  over_ = over;
  service_idle_until_ = now_ + std::chrono::seconds(30);
  settings_.reset();
  management_.reset();
  pending_action_.clear();
}

void App::news(const DaemonNews& news, Clock::time_point now) {
  connected_ = news.connected;
  if (news.state) {
    if (!developer_skip_setup_ && state_ && state_->setup_complete && !news.state->setup_complete &&
        !news.state->claimed) {
      mode_ = Mode::setup;
      setup_.reset();
      open(Over::none);
    }
    state_ = news.state;
  }
  if (news.program) {
    const auto signature = signature_of(*news.program);
    has_program_ = !slides_of(*news.program).empty();
    if (program_ && signature != program_signature_ && has_program_)
      content_changed_until_ = now + std::chrono::seconds(6);
    program_signature_ = signature;
    program_ = news.program;
  }
  management_ready_ = news.management_ready;
  if (!state_) return;
  for (const auto& action : news.actions) {
    if (!action.display_mode_authorization || !awaiting_mode_authorization_) continue;
    awaiting_mode_authorization_ = false;
    if (!mode_change_) continue;
    if (action.accepted) {
      mode_authorized_ = true;
    } else {
      const auto operation = mode_change_->operation;
      cancel_mode_change();
      if (operation == ModeOperation::mirror_on || operation == ModeOperation::mirror_off) {
        mirror_result_ = "The playback change was not authorized.";
      } else {
        mode_result_ = "The display mode change was not authorized.";
      }
    }
  }
  if (management_) management_->update(*state_, news.actions);
  if (settings_) settings_->actions(news.actions);
  if (setup_) setup_->actions(news.actions);
  if (over_ == Over::management && management_ && can_manage() && !pending_action_.empty()) {
    const auto pending = std::exchange(pending_action_, "");
    management_.reset();
    over_ = resume_;
    if (over_ == Over::settings && settings_) {
      settings_->update(*state_, connected_, management_ready_);
      settings_done(settings_->press(Key::select, pending), pending);
    } else {
      select(pending);
    }
  }
  if (over_ == Over::management && management_ && !can_manage() && pending_action_.empty()) {
    management_.reset();
    over_ = resume_;
  }
  tick(now);
}

void App::presented(Clock::time_point now) {
  if (mode_ != Mode::boot || boot_frame_at_) return;
  boot_frame_at_ = now;
  if (animate_setup_boot_ && (!state_ || !state_->setup_complete)) {
    Json boot{{"turning", true}};
    if (state_) boot.update({{"name", state_->name}, {"device_id", state_->device_id}});
    show(system_, {"boot", std::move(boot)}, shown_system_);
  }
}

void App::tick(Clock::time_point now) {
  now_ = now;
  if (!state_) return;
  if (now >= identify_until_ && !identify_focus_.empty()) resume_focus_ = std::exchange(identify_focus_, "");
  if ((over_ == Over::home || over_ == Over::strip || over_ == Over::playback) && now >= service_idle_until_)
    open(Over::none);
  if (mode_ == Mode::boot) {
    if (!developer_skip_setup_ && !state_->setup_complete && animate_setup_boot_ &&
        (!boot_frame_at_ || now - *boot_frame_at_ < std::chrono::milliseconds(450)))
      return;
    mode_ = (state_->setup_complete || developer_skip_setup_) ? Mode::content : Mode::setup;
    if (mode_ == Mode::setup && animate_setup_boot_)
      setup_intro_until_ = now + std::chrono::milliseconds(kit::reduced_motion() ? 1200 : 8400);
  }
  if (mode_ == Mode::setup && !setup_) setup_ = std::make_unique<Setup>(daemon_);
  const auto download = mode_ == Mode::content ? download_label(state_->ota) : std::nullopt;
  const bool operator_present = over_ == Over::home || over_ == Over::strip || over_ == Over::playback;
  const bool playing = mode_ == Mode::content && content_playing();
  std::string kind;
  if (operator_present && mode_ == Mode::content) {
    if (restarting_)
      kind = "restarting";
    else if (state_->power_low)
      kind = "low-power";
    else if (download)
      kind = "download";
    else if (now < content_changed_until_)
      kind = "updating";
    else if (playing && !state_->cloud_online)
      kind = "offline";
  }
  if (kind != notice_kind_) {
    notice_kind_ = kind;
    notice_since_ = now;
  }
  if (!kind.empty()) {
    const bool compact = now - notice_since_ >= std::chrono::milliseconds(4500);
    Json notice{{"kind", kind},
                {"compact", compact},
                {"above_strip", over_ == Over::strip},
                {"page", kind + (compact ? ":icon" : ":pill")}};
    if (kind == "download") {
      notice["label"] = *download;
      if (state_->ota->phase == "downloading" && state_->ota->progress)
        notice["progress"] = *state_->ota->progress;
    }
    show(notices_, {"notice", std::move(notice)}, shown_notice_);
  } else {
    hide(notices_, shown_notice_);
  }
  if (const auto page = takeover()) {
    if ((state_->power == "recovery" || state_->power == "factory-reset") && settings_) {
      // Keep the confirmation page in case the daemon can't start recovery.
      settings_->update(*state_, connected_, management_ready_);
      over_ = Over::busy;
    } else if (over_ != Over::busy || settings_) {
      open(Over::busy);
    }
    show(system_, *page, shown_system_);
    return;
  }
  if (over_ == Over::busy) over_ = settings_ ? Over::settings : Over::none;
  if (mode_ == Mode::setup && setup_) {
    setup_->update(*state_, connected_, now);
    if (setup_->finished()) {
      mode_ = Mode::content;
      setup_intro_until_.reset();
      setup_.reset();
    } else {
      const bool pairing = state_->ble && state_->ble->phase != "advertising";
      if (setup_intro_until_ && (now >= *setup_intro_until_ || pairing || state_->claimed))
        setup_intro_until_.reset();
      if (setup_intro_until_) {
        show(system_, {"setup.intro", Json::object()}, shown_system_);
        return;
      }
      show(system_, setup_->page(), shown_system_);
      return;
    }
  }
  if (mode_ != Mode::content) return;
  if (!state_->display_on) {
    over_ = Over::sleep;
  } else if (over_ == Over::sleep) {
    over_ = Over::none;
  }
  if (over_ == Over::settings && settings_) {
    settings_->set_context(around());
    settings_->update(*state_, connected_, management_ready_);
  }
  if (const auto page = over_page()) {
    show(system_, *page, shown_system_);
  } else {
    hide(system_, shown_system_);
  }
}

void App::open_settings(const std::string& page) {
  settings_return_ = over_;
  settings_return_focus_ = system_.focused();
  over_ = Over::settings;
  settings_ = std::make_unique<Settings>(daemon_, page);
  settings_->set_preview_note(preview_note_);
  settings_->set_context(around());
  settings_->update(*state_, connected_, management_ready_);
}

void App::select(const std::string& focused) {
  switch (over_) {
    case Over::home:
    case Over::strip:
      if (focused == "Playback") over_ = Over::playback;
      if (focused == "Settings") open_settings("root");
      if (focused == "Network" || focused == "Cloud") open_settings("network");
      if (focused == "Output") open_settings("display");
      if (focused == "Storage") open_settings("about");
      if (focused == "Identify") {
        identify_port_.clear();
        identify_until_ = now_ + std::chrono::seconds(10);
        open(Over::none);
      }
      if (focused == "Restart content") {
        if (!can_manage()) {
          unlock(focused);
        } else {
          restart_content_ = true;
        }
      }
      break;
    default:
      break;
  }
}

bool App::can_manage() const {
  return state_ && (!state_->management || !state_->management->required ||
                    (state_->management->unlocked && management_ready_));
}

void App::request_mode_change(ModeOperation operation, const std::string& port, const std::string& label) {
  if (!mode_testing_available_ || awaiting_mode_authorization_ || mode_change_) return;
  mode_change_ = ModeChange{operation, port, label};
  if (operation == ModeOperation::test) mode_focus_ = label;
  mode_result_.clear();
  mirror_result_.clear();
  awaiting_mode_authorization_ = true;
  daemon_.authorize_display_mode();
}

void App::cancel_mode_change() {
  mode_change_.reset();
  mode_authorized_ = false;
  if (display_mode_test_.state == ModeTest::State::starting ||
      display_mode_test_.state == ModeTest::State::testing)
    cancel_mode_test_ = true;
}

void App::remote_display_control(Display& display, const Json& request) {
  const auto action = request.value("action", "");
  if (!can_manage() || mode_ != Mode::content || mode_change_) return;
  if (action == "test") {
    if (remote_mode_trial_ || display.mode_test().state == ModeTest::State::testing) return;
    remote_trial_id_ = request.value("request_id", "");
    if (remote_trial_id_.empty()) return;
    remote_mode_trial_ = display.test_mode(request.value("output", ""), request.value("mode", ""));
    remote_trial_state_ = remote_mode_trial_ ? "testing" : "failed";
  } else if (action == "keep" || action == "revert") {
    if (!remote_mode_trial_ || request.value("trial_id", "") != remote_trial_id_ ||
        display.mode_test().state != ModeTest::State::testing)
      return;
    display.finish_mode_test(action == "keep");
  } else if (!remote_mode_trial_ && !independent_ && (action == "mirror" || action == "single")) {
    manual_mirror_ = action == "mirror";
  }
}

Json App::remote_display_status() const {
  return {{"playback", independent_ ? "independent"
                       : mirroring_ ? "mirrored"
                                    : "single"},
          {"mode_control", true},
          {"trial_id", remote_trial_id_},
          {"trial_state", remote_trial_state_.empty() ? "idle" : remote_trial_state_},
          {"trial_seconds", remote_trial_seconds_}};
}

void App::sync_display_modes(Display& display) {
  mode_testing_available_ = true;
  const bool in_settings = over_ == Over::settings && settings_;
  const bool on_output_page = in_settings && !settings_->selected_output().empty();
  const bool on_playback_page = in_settings && settings_->display_playback_page();
  if ((!on_output_page && !on_playback_page && !remote_mode_trial_) || !can_manage()) cancel_mode_change();
  if (remote_mode_trial_ && !can_manage()) {
    display.finish_mode_test(false);
    remote_mode_trial_ = false;
    remote_trial_state_ = "restored";
    remote_trial_seconds_ = 0;
  }
  if (std::exchange(cancel_mode_test_, false)) display.finish_mode_test(false);
  if (std::exchange(mode_authorized_, false) && mode_change_) {
    const auto request = *std::exchange(mode_change_, std::nullopt);
    switch (request.operation) {
      case ModeOperation::test:
        if (on_output_page && !display.test_mode(request.port, request.label))
          mode_result_ = "Could not test this mode. The display mode was not changed.";
        break;
      case ModeOperation::keep:
        if (on_output_page) display.finish_mode_test(true);
        break;
      case ModeOperation::mirror_on:
      case ModeOperation::mirror_off:
        if (on_playback_page && !independent_) manual_mirror_ = request.operation == ModeOperation::mirror_on;
        break;
    }
  }
  const auto current = display.mode_test();
  if (remote_mode_trial_) {
    remote_trial_seconds_ = current.seconds_left;
    switch (current.state) {
      case ModeTest::State::testing:
        remote_trial_state_ = "testing";
        break;
      case ModeTest::State::kept:
        remote_trial_state_ = "kept";
        remote_mode_trial_ = false;
        break;
      case ModeTest::State::restored:
        remote_trial_state_ = "restored";
        remote_mode_trial_ = false;
        break;
      case ModeTest::State::failed:
        remote_trial_state_ = "failed";
        remote_mode_trial_ = false;
        break;
      default:
        break;
    }
  }
  if (current.state != display_mode_test_.state) {
    switch (current.state) {
      case ModeTest::State::kept:
        mode_result_ = "Mode kept until this display restarts.";
        break;
      case ModeTest::State::restored:
        mode_result_ = "Previous display mode restored.";
        break;
      case ModeTest::State::failed:
        mode_result_ = "This mode could not be shown. Previous mode restored.";
        break;
      default:
        break;
    }
    if (mode_change_ && mode_change_->operation == ModeOperation::keep &&
        current.state != ModeTest::State::testing) {
      mode_change_.reset();
      mode_authorized_ = false;
    }
  }
  if (on_output_page && !mode_change_ && current.state != ModeTest::State::starting &&
      current.state != ModeTest::State::testing && !mode_focus_.empty())
    resume_focus_ = std::exchange(mode_focus_, "");
  if (!on_output_page && over_ != Over::management) mode_focus_.clear();
  display_mode_test_ = current;
  const bool ready = mode_ == Mode::content && state_ && state_->claimed;
  if (!ready) manual_mirror_ = false;
  independent_ = ready && std::ranges::any_of(outputs_, [&](const Json& output) {
                   const auto port = output.value("port", "");
                   return port != display.primary_port() && output_assigned(port);
                 });
  const bool use_secondary = ready && (manual_mirror_ || independent_);
  if (use_secondary != display.mirroring()) display.set_mirroring(use_secondary);
  mirroring_ = display.mirroring() && !independent_;
}

bool App::output_assigned(std::string_view port) const {
  return program_ && program_->outputs.contains(port);
}

void App::unlock(const std::string& focused) {
  resume_focus_ = system_.focused();
  resume_ = over_;
  pending_action_ = focused;
  management_ = std::make_unique<Management>(daemon_, Management::Purpose::unlock);
  management_->update(*state_, {});
  over_ = Over::management;
}

void App::settings_done(Settings::Done done, const std::string& focused) {
  switch (done) {
    case Settings::Done::close:
      open(settings_return_);
      resume_focus_ = settings_return_focus_;
      break;
    case Settings::Done::sleep:
      over_ = Over::none;
      break;
    case Settings::Done::unlock:
      unlock(focused);
      break;
    case Settings::Done::set_pin:
      resume_ = Over::settings;
      pending_action_.clear();
      management_ = std::make_unique<Management>(daemon_, Management::Purpose::set_pin);
      management_->update(*state_, {});
      over_ = Over::management;
      break;
    case Settings::Done::identify:
      identify_port_ = settings_->selected_output();
      identify_until_ = now_ + std::chrono::seconds(10);
      identify_focus_ = focused;
      break;
    case Settings::Done::test_mode:
      request_mode_change(ModeOperation::test, settings_->selected_output(), focused);
      break;
    case Settings::Done::keep_mode:
      request_mode_change(ModeOperation::keep);
      break;
    case Settings::Done::revert_mode:
      cancel_mode_change();
      break;
    case Settings::Done::mirror:
      request_mode_change(focused == "Mirrored" ? ModeOperation::mirror_on : ModeOperation::mirror_off);
      break;
    case Settings::Done::stay:
      break;
  }
}

void App::press(Key key, Clock::time_point now) {
  now_ = now;
  service_idle_until_ = now + std::chrono::seconds(30);
  // Nothing to choose while the box restarts or updates.
  if (over_ == Over::busy) return;
  if (mode_ == Mode::setup && setup_) {
    if (setup_intro_until_) {
      if (key == Key::select || key == Key::back || key == Key::home) setup_intro_until_.reset();
      tick(now);
      return;
    }
    if (!system_.press(key)) setup_->press(key, system_.focused(), now);
    tick(now);
    return;
  }
  if (mode_ != Mode::content || !state_) return;
  if ((key == Key::home || key == Key::menu) && (mode_change_ || display_mode_test_.seconds_left > 0))
    cancel_mode_change();
  if (now_ < identify_until_) {
    if (key == Key::back || key == Key::home) {
      identify_until_ = now_;
      tick(now_);
    }
    return;
  }
  if (over_ == Over::sleep) {
    daemon_.display(true);
    return;
  }
  if (can_manage()) daemon_.management_touch();
  if (over_ == Over::management && management_) {
    if (!system_.press(key) && management_->press(key, system_.focused()) == Management::Done::cancel) {
      management_.reset();
      pending_action_.clear();
      over_ = resume_;
    }
    tick(now);
    return;
  }
  if (over_ != Over::none && system_.press(key)) return;
  if (over_ == Over::settings && settings_ && (key == Key::select || key == Key::back)) {
    settings_->update(*state_, connected_, management_ready_);
    settings_done(settings_->press(key, system_.focused()), system_.focused());
    tick(now);
    return;
  }
  if (over_ == Over::none && key != Key::home && key != Key::menu) return;

  switch (key) {
    case Key::home:
      if (over_ != Over::none) {
        over_ = Over::none;
      } else {
        open(state_->home.show_home ? Over::home : Over::strip);
      }
      break;
    case Key::menu:
      open(over_ == Over::strip ? Over::none : Over::strip);
      break;
    case Key::back:
      over_ = over_ == Over::playback ? Over::home : Over::none;
      break;
    case Key::select:
      select(system_.focused());
      break;
    default:
      break;
  }
  tick(now);
}

}  // namespace nexiq
