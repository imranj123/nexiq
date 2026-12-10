#include <algorithm>

#include "render/painter.h"
#include "ui/kit.h"
#include "ui/screens.h"

// Home, the control strip and Settings: glass over whatever is playing.
namespace nexiq {
namespace {

using namespace kit;

std::string focus_of(const Json& s) { return s.value("focus", ""); }

Json control(const char* label, const char* glyph, std::string value = {}, bool chevron = true,
             bool healthy = false) {
  return {{"label", label},
          {"icon", glyph},
          {"value", std::move(value)},
          {"chevron", chevron},
          {"healthy", healthy}};
}

View console_page(const Json& state, SettingsPage page) {
  page.caption = state.value("name", "");
  page.clock = state.value("time", "");
  if (state.contains("online")) page.online = state.value("online", false);
  page.identity = state.value("device_id", "");
  const auto ip = state.value("ip", "");
  if (!ip.empty()) page.identity += "  ·  " + ip;
  return settings_page(std::move(page));
}

int panel_width(const Json& s, int margin) {
  return std::max(320, static_cast<int>(s.value("viewport_width", 1280.0f)) - margin);
}

View handoff_details(const std::vector<std::pair<std::string, std::string>>& rows) {
  auto info = details(rows);
  info.fill = {};
  info.radius = 0;
  return info;
}

View service_sheet(const Json& s, const std::string& title, const std::string& detail, const Json& rows) {
  constexpr int panel = 448;
  View sheet{
      .width = panel,
      .height = 656,
      .right = 48,
      .top = 32,
      .gap = 12,
      .padding = Insets::xy(16, 25),
      .fill = theme().bg,
      .radius = 24,
      .enter = Enter{.duration = Millis(500), .from_offset = {48, 0}},
      .children = {{.width = fill,
                    .gap = 9,
                    .padding = Insets::xy(16, 9),
                    .children = {text("SERVICE", {.size = 13, .color = theme().muted, .tracking = 140}),
                                 text(title, {.size = 32, .weight = Weight::heavy, .max_lines = 1}, fill),
                                 text(detail, {.size = 16, .color = theme().muted, .max_lines = 1}, fill)}},
                   controls(rows, s, panel - 32, 1, 56),
                   spacer(),
                   {.width = fill,
                    .padding = Insets::xy(16, 0),
                    .children = {text(s.value("back_hint", "BACK  Return to content    HOME  Close"),
                                      {.size = 14, .color = theme().muted})}}}};
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = Color::black(0.5f),
          .children = {std::move(sheet)}};
}

View home(const Json& s) {
  const auto online = s.value("online", false);
  const auto restarting = s.value("restarting", false);
  const auto playing = s.value("playing", "");
  const auto storage = s.value("storage", "");
  if (s.contains("rows")) return service_sheet(s, s.value("name", "Display"), s.value("org", ""), s["rows"]);
  const Json tiles{{"playback", control("Playback", "play",
                                        restarting        ? "Restarting"
                                        : playing.empty() ? "No program"
                                                          : "Playing",
                                        true, !restarting && !playing.empty())},
                   {"network", control("Network", "wifi", s.value("ssid", "Not connected"), true,
                                       !s.value("ssid", "").empty())},
                   {"cloud", control("Cloud", "globe", online ? "Online" : "Offline", true, online)},
                   {"output", control("Output", "display", s.value("output", "Automatic"))},
                   {"storage", control("Storage", "storage", storage.empty() ? "View details" : storage)},
                   {"settings", control("Settings", "settings")}};
  const auto order = s.value("home_tiles", std::vector<std::string>{"playback", "network", "cloud", "output",
                                                                    "storage", "settings"});
  Json rows = Json::array();
  for (const auto& id : order) {
    if (id == "playback" && !s.value("show_top_shelf", true)) continue;
    if (tiles.contains(id)) rows.push_back(tiles[id]);
  }
  return service_sheet(s, s.value("name", "Display"), s.value("org", ""), rows);
}

View playback(const Json& s) {
  const auto playing = s.value("playing", "");
  if (s.contains("rows")) return service_sheet(s, "Playback", s.value("until", ""), s["rows"]);
  return service_sheet(
      s, "Playback", s.value("until", ""),
      {control("Current program", "play", playing.empty() ? "None assigned" : playing, false),
       control("Playback status", "info",
               s.value("restarting", false) ? "Restarting"
               : playing.empty()            ? "Idle"
                                            : "Playing",
               false, !playing.empty() && !s.value("restarting", false))});
}

View strip(const Json& s) {
  const int width = panel_width(s, 96);
  const auto rows = s.value("rows", Json{control("Network", "wifi", s.value("ssid", "Not connected"), false,
                                                 s.value("online", false)),
                                         control("Output", "display", s.value("output", "Automatic"), false),
                                         control("Identify", "identify", "Flash name on screen", false),
                                         control("Restart content", "restart", "Keeps last frame", false)});
  View panel{
      .width = static_cast<float>(width),
      .height = 136,
      .left = 48,
      .bottom = 40,
      .gap = 12,
      .padding = Insets::xy(32, 17),
      .fill = theme().panel,
      .radius = 20,
      .border = {1, 1, theme().line},
      .enter = Enter{.duration = Millis(500), .from_offset = {0, 40}},
      .children = {{.width = fill,
                    .axis = Axis::row,
                    .gap = 16,
                    .children = {text("SERVICE", {.size = 14, .color = theme().muted, .tracking = 140}),
                                 {.width = fill, .height = 1},
                                 text(s.value("name", ""), {.size = 14, .color = theme().muted})}},
                   controls(rows, s, width - 64, 4, 64, 16)}};
  return {.width = fill, .height = fill, .axis = Axis::overlay, .children = {std::move(panel)}};
}

View settings_any(const Json& s) {
  const auto presentation = s.value("presentation", "");
  if (presentation == "dialog") return console_dialog(s);
  Json rows = Json::array();
  const auto focus = focus_of(s).empty() ? s.value("initial_focus", "") : focus_of(s);
  const int window = s.value("window", 0);
  for (const auto& group : s.value("groups", Json::array())) {
    const int count = static_cast<int>(group.size());
    int first = 0;
    int last = count;
    if (window > 0 && count > window) {
      int at = 0;
      for (int i = 0; i < count; ++i)
        if (group[static_cast<size_t>(i)].value("id", group[static_cast<size_t>(i)].value("label", "")) ==
            focus)
          at = i;
      first = std::clamp(at - window / 2, 0, count - window);
      last = first + window;
    }
    for (int i = first; i < last; ++i) rows.push_back(group[static_cast<size_t>(i)]);
  }
  if (presentation == "service") return service_sheet(s, s.value("title", ""), s.value("hint", ""), rows);
  if (s.value("page", "") == "root" || s.value("title", "") == "Settings") {
    View grid = controls(rows, s, panel_width(s, 128), 3, 176, 24, true);
    grid.left = 64;
    grid.top = 176;
    return {
        .width = fill,
        .height = fill,
        .axis = Axis::overlay,
        .fill = theme().bg,
        .children = {console_status(s.value("name", ""), s.value("time", ""), s.value("online", false)),
                     {.left = 64, .top = 96, .children = {text("Settings", heading_style())}},
                     {.right = 64, .top = 112, .children = {text(s.value("org", ""), caption())}},
                     std::move(grid),
                     console_footer("← → ↑ ↓  Move     OK  Open     HOME  Close", s.value("device_id", ""))}};
  }
  const auto title = s.value("title", "");
  View visual = icon_tile(s.value("icon", title == "About" ? "info" : "settings"), 88);
  if (s.contains("qr") || presentation == "handoff") {
    const auto data = s.value("qr", "");
    const auto qr = data.empty() ? icon_tile("phone", 112) : qr_card(data, 210);
    auto handoff = View{.width = fill,
                        .gap = 24,
                        .padding = Insets::xy(40, 32),
                        .align = Place::centre,
                        .children = {qr, handoff_details({{"Scan with", "NEXIQ app"}})}};
    if (s.contains("network"))
      handoff.children.push_back(handoff_details({{"Network", s.value("network", "")},
                                                  {"Setup PIN", s.value("pin", "")},
                                                  {"Password", s.value("password", "")}}));
    return console_page(s, {.crumb = s.value("crumb", ""),
                            .title = title,
                            .hint = s.value("hint", ""),
                            .groups = {std::move(handoff)},
                            .visual = std::move(visual),
                            .caption = s.value("name", "")});
  }
  if (s.contains("notes")) {
    View notes{.width = fill, .gap = 14};
    const auto lines = s.value("notes", std::vector<std::string>{});
    for (size_t i = 0; i < std::min(lines.size(), size_t(7)); ++i)
      notes.children.push_back(text(lines[i], {.size = 21, .color = theme().muted, .max_lines = 2}, fill));
    if (lines.empty()) notes.children.push_back(text("No release notes were supplied.", body(), fill));
    return console_page(s, {.crumb = s.value("crumb", ""),
                            .title = title,
                            .hint = s.value("hint", ""),
                            .groups = {std::move(notes)},
                            .visual = std::move(visual)});
  }
  const int count = std::max(1, static_cast<int>(rows.size()));
  const int preferred_height = count > 7 ? 44 : count > 5 ? 56 : 64;
  // 536 design units between the context header and the footer.
  const int row_height = std::min(preferred_height, (536 - (count - 1) * 8) / count);
  return console_page(s, {.crumb = s.value("crumb", ""),
                          .title = title,
                          .hint = s.value("hint", ""),
                          .groups = {controls(rows, s, panel_width(s, 564), 1, row_height, 8)},
                          .visual = std::move(visual)});
}

View settings_name(const Json& s) {
  const auto focus = focus_of(s);
  auto board = keyboard(s.value("field", ""), focus, s.value("shifted", false), s.value("digits", false));
  auto page = console_page(s, {.crumb = "Settings / General",
                               .title = "Display name",
                               .hint = "This name identifies the display in the NEXIQ app and dashboard.",
                               .groups = {std::move(board)},
                               .visual = icon_tile("pencil", 88)});
  page.children.push_back(save_name(focus));
  return page;
}

View on_off(const std::string& label, bool on, bool focused) {
  View row = list_row(label, focused, on ? "On" : "Off", false);
  if (focused) row.children[2].children[0].style.color = Color::hex(0x6C6C70);
  return row;
}

// A small picture of Home as the options are now (the mockup's live preview).
View home_preview(bool show_home, bool top_shelf) {
  View mini{.width = 400,
            .height = 225,
            .axis = Axis::overlay,
            .fill = Color::hex(0x17140F),
            .radius = 28,
            .border = {1, 0.24f},
            .shadow = {0.45f, 60, 30},
            .clips = true};
  if (show_home) {
    mini.children.push_back({.width = fill,
                             .height = 17,
                             .left = 10,
                             .right = 10,
                             .top = 8,
                             .fill = white(0.16f),
                             .radius = 6,
                             .border = {1, 0.22f}});
    if (top_shelf) {
      mini.children.push_back({.width = 120,
                               .height = 44,
                               .left = 10,
                               .bottom = 72,
                               .fill = white(0.22f),
                               .radius = 8,
                               .border = {2, 1}});
    }
    View dock{.width = fill,
              .height = 56,
              .left = 10,
              .right = 10,
              .bottom = 9,
              .axis = Axis::row,
              .gap = 6,
              .padding = Insets::all(7),
              .fill = white(0.14f),
              .radius = 10,
              .border = {1, 0.20f}};
    for (int i = 0; i < 6; ++i) {
      dock.children.push_back(
          {.width = fill, .height = fill, .fill = white(i == 0 ? 0.92f : 0.18f), .radius = 6});
    }
    mini.children.push_back(std::move(dock));
  } else {
    View strip_mini{.width = fill,
                    .height = 40,
                    .left = 10,
                    .right = 10,
                    .bottom = 9,
                    .axis = Axis::row,
                    .gap = 5,
                    .padding = Insets::all(6),
                    .fill = white(0.14f),
                    .radius = 10,
                    .border = {1, 0.20f}};
    for (int i = 0; i < 6; ++i)
      strip_mini.children.push_back({.width = fill, .height = fill, .fill = white(0.18f), .radius = 5});
    mini.children.push_back(std::move(strip_mini));
  }
  return mini;
}

View settings_home(const Json& s) {
  const std::string f = focus_of(s);
  const bool show_home = s.value("show_home", true);
  const bool top_shelf = s.value("show_top_shelf", true);
  return settings_page(
      {.crumb = "Settings",
       .title = "Home",
       .groups = {group({on_off("Show Home", show_home, f == "Show Home"),
                         on_off("Show Top Shelf", top_shelf, f == "Show Top Shelf")}),
                  group({list_row("Tiles", f == "Tiles", top_shelf ? "6 shown" : "5 shown")})},
       .footnote =
           "The top shelf is the Now playing card. With Home off, Home and Menu open quick controls instead.",
       .visual = home_preview(show_home, top_shelf),
       .caption = "Preview of Home"});
}

View management(const Json& s) {
  const auto method = s.value("page", "unlock");
  const bool pending = s.value("pending", false);
  if (method == "cooldown") {
    auto dialog = s;
    dialog.update({{"badge", "MANAGEMENT LOCKED"},
                   {"tone", "warn"},
                   {"body", s.value("message", "")},
                   {"actions", {control("Back", "", "", false)}}});
    return console_dialog(dialog);
  }
  const auto focus = focus_of(s);
  const bool pin = method == "enter-pin" || method == "set-pin";
  const bool saved = s.value("saved", false);
  const auto message = pending ? "Waiting for confirmation…" : s.value("message", "");
  View side{.width = fill, .gap = 18, .padding = Insets::xy(32, 30), .align = Place::centre};
  const TextStyle detail{.size = 17, .color = theme().muted, .align = Align::centre};
  if (pin && !saved) {
    const int entered = std::clamp(s.value("digits", 0), 0, 8);
    View mask{.width = fill,
              .height = 62,
              .axis = Axis::row,
              .gap = 17,
              .padding = Insets::xy(18, 0),
              .align = Place::centre,
              .fill = theme().panel2,
              .radius = 12,
              .border = {2, 1, theme().accent}};
    for (int i = 0; i < 8; ++i)
      mask.children.push_back({.width = 14,
                               .height = 14,
                               .fill = i < entered ? theme().text : Color{},
                               .radius = 7,
                               .border = {1.6f, 1, theme().muted}});
    mask.children.push_back({.width = fill, .height = 1});
    mask.children.push_back(text(std::to_string(entered) + " of 8", caption()));
    side.children.push_back(std::move(mask));
    Json keys = Json::array();
    for (char digit : std::string("123456789")) {
      const std::string label(1, digit);
      keys.push_back({{"id", "pin:" + label}, {"label", label}});
    }
    keys.push_back({{"id", "Delete"}, {"label", "Backspace"}, {"icon", "backspace"}});
    keys.push_back({{"id", "pin:0"}, {"label", "0"}});
    keys.push_back({{"id", "Continue"}, {"label", "Continue"}, {"icon", "check"}});
    side.children.push_back(controls(keys, s, 332, 3, 56, 10));
  } else if (!pin) {
    const auto url = s.value("qr", "");
    const auto expires = s.value("expires", "");
    side.children.push_back(url.empty() ? icon_tile("phone", 124) : qr_card(url, 210));
    side.children.push_back(text(url.empty() ? "Approve from your phone" : "Scan with the NEXIQ app",
                                 {.size = 22, .weight = Weight::semibold, .align = Align::centre}, fill));
    if (!url.empty() && !expires.empty())
      side.children.push_back(text("Code expires in " + expires, detail, fill));
    if (url.empty() && message.empty())
      side.children.push_back(text("Choose New code to request approval.", detail, fill));
  } else {
    side.children.push_back(icon_tile("check", 112));
  }
  if (!message.empty()) side.children.push_back(text(message, detail, fill));
  auto page = console_page(s, {.crumb = "Settings / Account / Management",
                               .title = s.value("title", "Unlock management"),
                               .hint = s.value("hint", ""),
                               .groups = {std::move(side)},
                               .visual = icon_tile("lock", 88)});
  Json actions = Json::array();
  if (!pin && s.value("allow_pin", false)) actions.push_back(control("Use service PIN", "lock", "", false));
  if (!pin) actions.push_back({{"id", "New Code"}, {"label", "New code"}, {"icon", "restart"}});
  actions.push_back(control(saved ? "Done" : "Cancel", "", "", false));
  auto menu = controls(actions, s, 300, 1, 47, 8);
  menu.left = 64;
  menu.bottom = 80;
  page.children.push_back(std::move(menu));
  return page;
}

View notice(const Json& s) {
  const auto kind = s.value("kind", "restarting");
  const auto& t = theme();
  const bool compact = s.value("compact", false);
  const bool warning = kind == "offline" || kind == "low-power";
  const bool working = kind == "restarting" || kind == "updating" || kind == "download";
  std::string label = kind == "offline"     ? "Offline · playing saved content"
                      : kind == "low-power" ? "Check the power supply"
                      : kind == "download"  ? s.value("label", "Downloading update")
                      : kind == "updating"  ? "Updating content"
                                            : "Restarting content";
  View indicator =
      working ? ring(24, 2.4f) : icon(kind == "offline" ? "wifi" : "power", 24, warning ? t.warn : t.text);
  if (kind == "download" && s.contains("progress")) {
    const float fraction = std::clamp(s.value("progress", 0.f), 0.f, 1.f);
    if (!s.contains("label")) label += "  " + std::to_string(static_cast<int>(fraction * 100 + .5f)) + "%";
    indicator = {.width = 24, .height = 24, .paint = [fraction](Painter& p, Vec2 size) {
                   const Rect track{2, 2, size.x - 4, size.y - 4};
                   p.arc(track, 2.4f, 0, 1, theme().line2);
                   p.arc(track, 2.4f, -.25f, fraction, theme().accent);
                 }};
  }
  View capsule{.id = compact ? "notice-icon" : "notice-pill",
               .width = compact ? 56.f : fit,
               .height = 56,
               .axis = Axis::row,
               .gap = 14,
               .padding = Insets::xy(compact ? 16 : 20, 0),
               .align = Place::centre,
               .fill = t.panel,
               .radius = 28,
               .enter = Enter{.duration = Millis(300), .from_offset = {0, 12}},
               .children = {std::move(indicator)}};
  capsule.bottom = s.value("above_strip", false) ? 196 : 48;
  if (compact)
    capsule.right = 48;
  else
    capsule.children.push_back(text(label, {.size = 18, .weight = Weight::semibold}));
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .justify = Place::centre,
          .children = {std::move(capsule)}};
}

Json playing() {
  return {{"name", "Front counter"},
          {"ssid", "Shop-Guest"},
          {"time", "12:41"},
          {"playing", "Lunch menu"},
          {"until", "Until 15:00 · then Afternoon specials"},
          {"progress", 0.58},
          {"show_top_shelf", true},
          {"update", true},
          {"claimed", true},
          {"show_home", true}};
}

Json settings_root_fixture() {
  return {
      {"title", "Settings"},
      {"page", "root"},
      {"name", "Front Counter"},
      {"online", true},
      {"time", "09:42"},
      {"initial_focus", "Display"},
      {"groups",
       {{control("General", "general", "Front Counter"), control("Network", "wifi", "Connected", true, true),
         control("Display", "display", "HDMI 1 · 1080p60"), control("Content", "play", "Morning service"),
         control("Account", "account", "Harbour Café"), control("System", "system", "Software and power")}}}};
}

Json about_fixture() {
  return {{"crumb", "Settings › General"},
          {"title", "About"},
          {"visual", "about"},
          {"version", "Version 1.0.0"},
          {"initial_focus", "Software"},
          {"groups",
           {{{{"label", "Model"}, {"value", "Raspberry Pi 3 Model B Plus Rev 1.3"}},
             {{"label", "Software"}, {"value", "NEXIQ OS 1 (1.0.0)"}},
             {{"label", "Storage"}, {"value", "12.2 GB free of 12.5 GB"}},
             {{"label", "Memory"}, {"value", "232 MB used of 855 MB"}}},
            {{{"label", "Wi-Fi"}, {"value", "Shop-Guest · 78%"}},
             {{"label", "IP Address"}, {"value", "192.168.1.8"}},
             {{"label", "Wi-Fi Address"}, {"value", "b8:27:eb:23:1c:74"}},
             {{"label", "Bluetooth"}, {"value", "B8:27:EB:DC:E3:8B"}}}}}};
}

}  // namespace

std::vector<Screen> system_screens() {
  Json strip_focus = playing();
  strip_focus["initial_focus"] = "Identify";
  Json home_shelf_off = playing();
  home_shelf_off["show_top_shelf"] = false;
  Json settings_home_focus = playing();
  settings_home_focus["initial_focus"] = "Show Top Shelf";
  Json home_off = settings_home_focus;
  home_off["show_home"] = false;
  return {
      {"management",
       management,
       {{"default",
         {{"title", "Unlock Management"},
          {"hint", "Approve this screen in the NEXIQ app, or enter your service PIN."},
          {"allow_pin", true},
          {"digits", 4},
          {"page", "unlock"}}},
        {"phone",
         {{"page", "unlock"},
          {"qr", "nexiq://manage?device=review&nonce=preview"},
          {"expires", "1:42"},
          {"hint", "Ask an organization owner or admin to approve this screen in the NEXIQ app."}}},
        {"cooldown",
         {{"title", "Try again later"},
          {"message", "Too many attempts. Try again in 15 minutes, or approve from the app."},
          {"page", "cooldown"}}},
        {"pin", {{"title", "Enter service PIN"}, {"digits", 4}, {"page", "enter-pin"}}},
        {"configure", {{"title", "Service PIN"}, {"allow_pin", true}, {"page", "set-pin"}}}}},
      {"sleep",
       [](const Json&) { return View{.width = fill, .height = fill, .fill = Color::black(1)}; },
       {{"default", Json::object()}}},
      {"notice",
       notice,
       {{"default", {{"kind", "restarting"}}},
        {"download", {{"kind", "download"}, {"progress", .42f}}},
        {"offline", {{"kind", "offline"}}},
        {"low-power", {{"kind", "low-power"}}},
        {"updating", {{"kind", "updating"}}},
        {"compact", {{"kind", "offline"}, {"compact", true}}}}},
      {"home", home, {{"default", playing()}, {"no-top-shelf", home_shelf_off}}},
      {"service.playback", playback, {{"default", playing()}}},
      {"service.identify",
       [](const Json& s) {
         return View{.width = fill,
                     .height = fill,
                     .gap = 20,
                     .align = Place::centre,
                     .justify = Place::centre,
                     .fill = theme().bg,
                     .children = {mark(72),
                                  text(s.value("name", "Display"), {.size = 64, .weight = Weight::semibold}),
                                  text(s.value("output_port", ""), {.size = 30, .color = theme().text}),
                                  text(s.value("output", ""), {.size = 27, .color = theme().muted})}};
       },
       {{"default", playing()}}},
      {"strip", strip, {{"default", strip_focus}}},
      {"settings.page", settings_any, {{"default", settings_root_fixture()}, {"about", about_fixture()}}},
      {"settings.name",
       settings_name,
       {{"default", {{"field", "Front counter"}, {"initial_focus", "key:done"}}}}},
      {"settings.home", settings_home, {{"default", settings_home_focus}, {"home-off", home_off}}},
  };
}

}  // namespace nexiq
