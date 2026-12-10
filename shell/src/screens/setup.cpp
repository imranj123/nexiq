#include <algorithm>

#include "render/painter.h"
#include "ui/kit.h"
#include "ui/screens.h"

// The Setup Assistant's pages (app/setup.cpp decides which and with what).
namespace nexiq {
namespace {

using namespace kit;

std::string focus_of(const Json& s) { return s.value("focus", ""); }

std::string clock_label(int seconds) {
  return std::to_string(seconds / 60) + ":" + (seconds % 60 < 10 ? "0" : "") + std::to_string(seconds % 60);
}

ArrivalTrack intro_track(Property property, std::initializer_list<Keyframe> seconds) {
  std::vector<Keyframe> frames(seconds);
  for (auto& frame : frames) frame.at /= 8.f;
  return {property, std::move(frames), {Millis(8000), curves::ease_in_out}};
}

View introduction(const Json& state) {
  const auto& t = theme();
  const bool settled = reduced_motion() || state.value("settled", false);
  View art{
      .id = "welcome-art", .width = fill, .height = 460, .axis = Axis::overlay, .justify = Place::centre};
  if (!settled) {
    // Each stroke carries its own travelling bend along its body.
    for (int i = 0; i < 7; ++i) {
      const float n = static_cast<float>(i) - 3;
      const Color ink = i == 2 || i == 3 ? t.accent : t.text;
      art.children.push_back(
          {.id = "welcome-line-" + std::to_string(i),
           .width = 1800,
           .height = 184,
           .top = 170 + n * 16,
           .fill = ink,
           .opacity = 0,
           .arrival = {intro_track(Property::x, {{0, -1900}, {1.1f, 0}, {1.9f, 0}, {2.5f, 1900}, {8, 1900}}),
                       {Property::stroke_phase,
                        {{0, 0}, {1, 1.35f + n * .09f}},
                        {Millis(2500), curves::linear}},
                       intro_track(Property::opacity, {{0, 0}, {.3f, .7f}, {1.9f, .7f}, {2.5f, 0}, {8, 0}})},
           .flow_stroke = FlowStroke{1.8f, 46 + n * 3, 1.25f + n * .025f, n * .10f}});
    }
    // The open loops travel across the same width and gather at the centre.
    for (int i = 0; i < 7; ++i) {
      const float n = static_cast<float>(i) - 3;
      art.children.push_back(
          {.id = "welcome-loop-" + std::to_string(i),
           .width = 352,
           .height = 352,
           .top = 88,
           .radius = 176,
           .border = {1.3f, 1, i == 3 ? t.accent : t.text},
           .opacity = 0,
           .arrival = {
               intro_track(Property::x,
                           {{0, n * 244 - 340}, {1.6f, n * 244 - 340}, {2.7f, n * 244}, {3.7f, 0}, {8, 0}}),
               intro_track(
                   Property::scale,
                   {{0, .3f}, {1.6f, .3f}, {2.6f, 1}, {3.7f, .62f + n * .075f}, {4.4f, .2f}, {8, .2f}}),
               intro_track(Property::opacity,
                           {{0, 0}, {1.6f, 0}, {2.2f, .65f}, {3.6f, .65f}, {4.4f, 0}, {8, 0}})}});
    }
    // A radial flourish gathers the movement into the mark's position.
    for (int i = 0; i < 8; ++i) {
      const float angle = static_cast<float>(i) * 45;
      art.children.push_back(
          {.id = "welcome-ray-" + std::to_string(i),
           .width = 380,
           .height = 380,
           .top = 74,
           .axis = Axis::overlay,
           .opacity = 0,
           .rotate = angle,
           .arrival = {intro_track(Property::rotate_z, {{0, angle - 70},
                                                        {3.4f, angle - 70},
                                                        {4.5f, angle + 30},
                                                        {5.3f, angle + 80},
                                                        {8, angle + 80}}),
                       intro_track(Property::scale,
                                   {{0, .2f}, {3.4f, .2f}, {4.15f, 1}, {5.3f, .22f}, {8, .22f}}),
                       intro_track(Property::opacity,
                                   {{0, 0}, {3.4f, 0}, {3.9f, .85f}, {4.6f, .85f}, {5.3f, 0}, {8, 0}})},
           .children = {{.width = 138,
                         .height = 1.6f,
                         .left = 216,
                         .top = 189,
                         .fill = i % 3 == 0 ? t.accent : t.text,
                         .radius = 1},
                        {.width = 5,
                         .height = 5,
                         .left = 352,
                         .top = 187.5f,
                         .fill = i % 3 == 0 ? t.accent : t.text,
                         .radius = 2.5f}}});
    }
    for (int i = 0; i < 10; ++i) {
      const float start = 4.9f + static_cast<float>(i) * .11f;
      auto stroke = icon("setup-mark-" + std::to_string(i), 160, t.text);
      stroke.id = "welcome-trace-" + std::to_string(i);
      stroke.top = 184;
      stroke.opacity = 0;
      stroke.arrival = {intro_track(Property::opacity,
                                    {{0, 0}, {start, 0}, {start + .14f, 1}, {6.3f, 1}, {6.8f, 0}, {8, 0}})};
      art.children.push_back(std::move(stroke));
    }
  }
  auto logo = mark(160);
  logo.id = "setup-welcome-mark";
  logo.top = 184;
  if (!settled)
    logo.arrival = {intro_track(Property::opacity, {{0, 0}, {6.15f, 0}, {6.8f, 1}, {8, 1}}),
                    intro_track(Property::scale, {{0, 1}, {6.15f, 1}, {6.8f, 1.035f}, {7.5f, 1}, {8, 1}})};
  art.children.push_back(std::move(logo));
  auto title = text("Get started", {.size = 56, .weight = Weight::semibold});
  title.top = 458;
  title.enter = setup_enter(0, {0, 12});
  auto copy = text("Set up your display with the NEXIQ app.", {.size = 21, .color = t.muted});
  copy.top = 538;
  copy.enter = setup_enter(1, {0, 8});
  auto button = pill("Continue", true, "Continue");
  button.width = 210;
  button.top = 594;
  button.children.front().width = fill;
  button.children.front().style.align = Align::centre;
  button.enter = setup_enter(2, {0, 8});
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .justify = Place::centre,
          .fill = t.bg,
          .children = {std::move(art), std::move(title), std::move(copy), std::move(button)}};
}

View nearby(const Json& s) {
  const auto& t = theme();
  const auto phase = s.value("phase", "advertising");
  const auto device = s.value("name", "NEXIQ");
  const bool claimed = s.value("claimed", false);
  const bool online = !s.value("ssid", "").empty();
  const int step = s.value("step", phase == "confirm" ? 1 : phase == "authorized" ? 2 : 0);
  const int seconds = s.value("seconds", -1);
  const float width = std::min(528.0f, std::max(320.0f, s.value("viewport_width", 1280.0f) - 600));
  const float left_width = std::min(540.0f, s.value("viewport_width", 1280.0f) - width - 164);
  auto screen = setup_frame(s, step, claimed);
  const auto title_text = s.value("title", "Set up with your phone");
  const auto body_text = s.value("body", "");
  if (claimed) {
    View check = icon("check", 58, t.text, 2.5f);
    check.enter = setup_enter(2, {}, .88f);
    const float remaining = std::clamp(static_cast<float>(seconds) / 5.f, 0.f, 1.f);
    View countdown{.axis = Axis::row,
                   .gap = 12,
                   .align = Place::centre,
                   .children = {{.width = 26,
                                 .height = 26,
                                 .paint =
                                     [remaining](Painter& painter, Vec2 size) {
                                       const Rect track{1, 1, size.x - 2, size.y - 2};
                                       painter.arc(track, 3, 0, 1, theme().line2);
                                       painter.arc(track, 3, .75f, remaining, theme().accent);
                                     }},
                                text(seconds >= 0 ? "Starting content in " + std::to_string(seconds) + " s"
                                                  : "Starting content",
                                     {.size = 18, .color = t.text})}};
    screen.children.push_back(
        {.width = fill,
         .height = 374,
         .top = 188,
         .gap = 28,
         .align = Place::centre,
         .enter = setup_enter(0, {0, 12}),
         .children = {{.width = 112,
                       .height = 112,
                       .align = Place::centre,
                       .justify = Place::centre,
                       .fill = t.panel,
                       .radius = 56,
                       .border = {1, 1, t.line2},
                       .children = {check}},
                      text(title_text, {.size = 48, .weight = Weight::semibold, .align = Align::centre}, 900),
                      text(body_text, {.size = 22, .color = t.muted, .align = Align::centre}, 800),
                      std::move(countdown)}});
    return screen;
  }
  View label = text(s.value("badge", phase == "confirm" ? "VERIFY CODE" : "PAIR PHONE"),
                    {.size = 14, .weight = Weight::semibold, .color = t.accent, .tracking = 130});
  View headline =
      text(title_text,
           {.size = title_text.size() > 26 ? 46.0f : 52.0f, .weight = Weight::semibold, .line_height = 1.1f},
           fill);
  View copy = text(body_text, {.size = 22, .color = t.muted, .line_height = 1.42f}, fill);
  label.enter = setup_enter();
  headline.enter = setup_enter(1);
  copy.enter = setup_enter(2);
  View words{.id = "setup-words",
             .width = left_width,
             .left = 64,
             .top = 192,
             .gap = 22,
             .children = {std::move(label), std::move(headline), std::move(copy)}};
  screen.children.push_back(std::move(words));
  if (phase == "advertising" || phase == "locked") {
    auto alternative = pill("Set up another way", focus_of(s) == "Set Up Another Way", "Set Up Another Way");
    alternative.width = 260;
    alternative.enter = setup_enter(3);
    screen.children.push_back({.left = 64,
                               .top = 548,
                               .gap = 16,
                               .children = {std::move(alternative), text("Use a remote or USB keyboard",
                                                                         {.size = 15, .color = t.muted})}});
  }

  View visual{.id = "setup-visual",
              .width = width,
              .height = 444,
              .right = 64,
              .top = 168,
              .axis = Axis::overlay,
              .enter = setup_enter(1, {16, 0})};
  if (phase == "confirm") {
    const auto remaining =
        seconds < 0 ? std::nullopt : std::optional<float>(static_cast<float>(seconds) / 60);
    visual.children.push_back(pairing_tiles(s.value("code", ""), "CODE ON THIS DISPLAY",
                                            "Check that the app shows the same code", remaining,
                                            seconds >= 0 ? "Code expires in " + clock_label(seconds) : ""));
  } else if (phase == "authorized") {
    struct Step {
      const char* name;
      std::string detail;
    };
    const Step list[] = {
        {"Phone paired", "NEXIQ app"},
        {online ? "Wi-Fi connected" : "Wi-Fi",
         online ? s.value("ssid", "") : "Choose the venue network in the app"},
        {online ? "Adding to organization" : "Organization", online ? "Confirm in the app" : "Waiting"},
        {"First content", "Downloads after enrollment"}};
    View checklist{.left = 20,
                   .right = 20,
                   .top = 32,
                   .gap = 8,
                   .children = {text("SETUP PROGRESS", {.size = 14, .color = t.muted, .tracking = 120})}};
    for (int i = 0; i < 4; ++i) {
      const int active = online ? 2 : 1;
      View indicator = i < active    ? icon("check", 30, t.text, 2.2f)
                       : i == active ? ring(30, 2)
                                     : icon("clock", 30, t.faint);
      indicator.id = "setup-status-" + std::to_string(i) +
                     (i < active    ? "-done"
                      : i == active ? "-active"
                                    : "-waiting");
      if (i < active) indicator.enter = setup_enter(0, {}, .84f);
      checklist.children.push_back(
          {.id = "setup-step-" + std::to_string(i),
           .width = fill,
           .height = 70,
           .axis = Axis::row,
           .gap = 18,
           .padding = Insets::xy(14, 0),
           .align = Place::centre,
           .fill = i == active ? t.panel2 : Color{},
           .radius = 14,
           .children = {
               std::move(indicator),
               {.width = fill,
                .gap = 4,
                .children = {
                    text(list[i].name, {.size = 21, .weight = Weight::semibold}, fill),
                    text(list[i].detail, {.size = 15, .color = i == active ? t.accent : t.muted}, fill)}}}});
    }
    checklist.children.push_back(
        text("Leave this display on. Setup continues in the app.", {.size = 15, .color = t.muted}, fill));
    visual.children.push_back(std::move(checklist));
  } else if (phase == "connected" || phase == "advertising") {
    visual.children.push_back(setup_connection(
        phase == "connected" ? "Connecting…" : device,
        phase == "connected" ? "Keep the NEXIQ app open nearby" : "Choose this display in the NEXIQ app",
        phase == "connected"));
  } else {
    View illustration{.width = fill,
                      .height = 296,
                      .top = 34,
                      .axis = Axis::overlay,
                      .align = Place::centre,
                      .justify = Place::centre};
    illustration.children.push_back(icon_tile("lock", 112));
    visual.children.push_back(std::move(illustration));
    visual.children.push_back(
        {.width = fill,
         .top = 337,
         .gap = 12,
         .align = Place::centre,
         .children = {text(phase == "advertising" ? device
                           : phase == "connected" ? "Pairing"
                           : seconds >= 0         ? "Retry in " + clock_label(seconds)
                                                  : "Pairing paused",
                           {.size = 32, .weight = Weight::semibold}),
                      text(phase == "advertising" ? "Look for this name in the NEXIQ app"
                           : phase == "connected" ? "Secure connection"
                                                  : "You can still set up another way",
                           {.size = 17, .color = t.muted})}});
  }
  if (phase == "advertising") {
    visual.children.push_back({.width = fill,
                               .top = 422,
                               .axis = Axis::row,
                               .gap = 8,
                               .align = Place::centre,
                               .justify = Place::centre,
                               .children = {text("Ready to pair", {.size = 15, .color = t.muted})}});
  }
  screen.children.push_back(std::move(visual));
  return screen;
}

View chooser(const Json& s) {
  const Json choices = {{{"id", "Set Up with Device"},
                         {"label", "Use the setup network"},
                         {"icon", "wifi"},
                         {"detail", "Phone over Wi-Fi"},
                         {"chevron", true}},
                        {{"id", "Set Up Manually"},
                         {"label", "Set up manually"},
                         {"icon", "settings"},
                         {"detail", "Remote or keyboard"},
                         {"chevron", true}}};
  auto list = controls(choices, s, 496, 1, 84);
  list.top = 184;
  return setup_split(s, 0, "PAIR PHONE", "Other ways to set up",
                     "Use a phone on the setup network, or set the basics with a remote or keyboard.",
                     std::move(list));
}

View choice_list(const Json& s, const std::string& glyph) {
  const auto& items = s.at("items");
  const auto focus = s.value("focus", s.value("initial_focus", ""));
  const auto picked = s.value("picked", "");
  int at = 0;
  for (int i = 0; i < static_cast<int>(items.size()); ++i)
    if (items[static_cast<size_t>(i)]["label"] == focus) at = i;
  const int count = static_cast<int>(items.size());
  const int first = std::clamp(at - 2, 0, std::max(0, count - 6));
  Json rows = Json::array();
  for (int i = first; i < std::min(count, first + 6); ++i) {
    const auto& item = items[static_cast<size_t>(i)];
    rows.push_back({{"label", item["label"]}, {"icon", glyph}, {"check", item["label"] == picked}});
  }
  auto list = controls(rows, s, 496);
  list.top = 184;
  return list;
}

View region(const Json& s) {
  return setup_split(s, 0, "REGION", "Choose your region", "This sets time zone and regional defaults.",
                     choice_list(s, "globe"));
}

View language(const Json& s) {
  return setup_split(s, 1, "LANGUAGE", "Choose a language",
                     "Used for system screens. Customer content keeps its own language.",
                     choice_list(s, "language"));
}

void add_action(View& page, const Json& s, const std::string& label, const std::string& id, float top = 548) {
  auto action = pill(label, focus_of(s) == id, id);
  action.width = 230;
  action.left = 64;
  action.top = top;
  action.enter = setup_enter(3);
  page.children.push_back(std::move(action));
}

View pair(const Json& s) {
  if (!s.contains("ssid")) {
    if (!s.value("online", false)) {
      auto page = setup_split(s, 0, "PAIR PHONE", "Preparing the setup network",
                              "Stay on this screen while the display creates a temporary network.",
                              setup_connection("Starting setup network", "Keep this display on"));
      if (s.value("retry", false)) add_action(page, s, "Try again", "Retry network");
      return page;
    }
    auto page = setup_split(
        s, 0, "PAIR PHONE", "This display is online", "Continue to add this display to your organization.",
        setup_network("Connected", "This display already has a network connection", false));
    add_action(page, s, "Continue", "Continue");
    return page;
  }
  View visual{.width = 528,
              .gap = 18,
              .padding = Insets{38, 38, 0, 38},
              .align = Place::centre,
              .children = {qr_card(s.value("url", ""), 210), details({{"Network", s.value("ssid", "")},
                                                                      {"Setup PIN", s.value("pin", "")},
                                                                      {"Password", s.value("psk", "")}})}};
  auto page = setup_split(s, 0, "PAIR PHONE", "Connect your phone",
                          "Scan the code in the NEXIQ app, or join the network and enter the PIN.",
                          std::move(visual));
  add_action(page, s, "Continue", "Continue");
  return page;
}

View wifi(const Json& s) {
  const bool connected = s.value("connected", false);
  auto page =
      setup_split(s, 2, "WI-FI", connected ? "Connected to Wi-Fi" : "Connect this display to Wi-Fi",
                  connected ? "Continue to finish setting up this display."
                            : "Choose the venue’s network in the NEXIQ app.",
                  setup_network(connected ? s.value("ssid", "Connected") : "Waiting for Wi-Fi details",
                                connected ? "This display is online" : "Setup continues in the NEXIQ app",
                                false, !connected));
  if (connected) add_action(page, s, "Continue", "Continue");
  return page;
}

View update(const Json& s) {
  const auto version = s.value("version", "");
  Json rows = {{{"id", "View changelog"},
                {"label", "View update details"},
                {"icon", "download"},
                {"detail", version},
                {"chevron", true}},
               {{"id", "Later"}, {"label", "Continue setup"}, {"icon", "back"}}};
  if (s.value("changelog_open", false)) {
    View notes{.width = 496, .gap = 12, .children = {text("What’s new", heading_style())}};
    for (const auto& line : s.value("notes", std::vector<std::string>{}))
      notes.children.push_back(text(line, {.size = 19, .color = theme().muted, .max_lines = 2}, 496));
    notes.children.push_back(text("Back returns to the update overview", caption()));
    auto page = setup_split(s, 3, "SOFTWARE", "Software update", "Version " + version + " is available.",
                            std::move(notes));
    add_action(page, s, "Download now", "Download");
    return page;
  }
  return setup_split(s, 3, "SOFTWARE", "Software update",
                     "Version " + version + " is available. You can install it later.",
                     controls(rows, s, 496, 1, 84));
}

View name(const Json& s) {
  const auto focus = focus_of(s);
  auto board = keyboard(s.value("name", ""), focus, s.value("shifted", false), s.value("digits", false));
  auto page =
      setup_split(s, 2, "DISPLAY NAME", "Name this display",
                  "Use a name your team will recognise in the fleet, like a location.", std::move(board));
  page.children.push_back(save_name(focus));
  return page;
}

View add(const Json& s) {
  const bool claimed = s.value("claimed", false);
  const auto code = s.value("code", "");
  if (claimed) {
    auto page = setup_split(s, 3, "ADD TO ORGANIZATION", s.value("title", "Added to NEXIQ"),
                            s.value("body", ""), setup_network("Connected", "Enrollment is complete", false));
    add_action(page, s, "Continue", "Continue");
    return page;
  }
  if (!code.empty()) {
    auto page = setup_split(s, 3, "ADD TO ORGANIZATION", "Add this display",
                            "In the NEXIQ app, choose Add with code and enter the code shown here.",
                            pairing_tiles(code, "CODE ON THIS DISPLAY", "Enter this code in the NEXIQ app",
                                          {}, s.value("expiry_label", "")));
    add_action(page, s, "Add later", "Add Later");
    return page;
  }
  auto page = setup_split(s, 3, "ADD TO ORGANIZATION", "Waiting for a connection",
                          s.value("body", "Connect this display to a network to get a code."),
                          setup_network("No code yet", "Plug in Ethernet or set up Wi-Fi first", true));
  add_action(page, s, "Back to network", "Back to network", 520);
  add_action(page, s, "Add later", "Add Later", 581);
  return page;
}

View welcome(const Json& s) {
  const bool saving = s.value("saving", false);
  const bool retry = s.value("retry", false);
  auto page = setup_frame(s, 3, !saving && !retry);
  auto button = pill(retry ? "Try again" : "Get Started", true, "Get Started");
  button.width = 230;
  button.children.front().width = fill;
  button.children.front().style.align = Align::centre;
  button.enter = setup_enter(3);
  auto symbol = icon_tile(saving ? "clock" : retry ? "alert" : "check", 112);
  symbol.enter = setup_enter(0, {}, .92f);
  auto title = text(saving || retry ? "Finishing setup" : s.value("name", "This display") + " is ready",
                    {.size = 48, .weight = Weight::heavy, .align = Align::centre}, 1000);
  title.enter = setup_enter(1);
  auto copy = text(retry    ? "The display couldn’t confirm setup. Try again."
                   : saving ? "Waiting for the display to save setup."
                            : "Your assigned program starts next.",
                   {.size = 22, .color = theme().muted, .align = Align::centre}, 1000);
  copy.enter = setup_enter(2);
  page.children.push_back({.width = fill,
                           .top = 188,
                           .gap = 24,
                           .align = Place::centre,
                           .children = {std::move(symbol), std::move(title), std::move(copy)}});
  if (!saving) page.children.back().children.push_back(std::move(button));
  return page;
}

Json regions_fixture() {
  Json items = Json::array();
  for (const char* r :
       {"United Kingdom", "United States", "Canada", "Australia", "Germany", "France", "Spain", "Italy",
        "Netherlands", "Ireland", "India", "United Arab Emirates", "Singapore", "Japan"}) {
    items.push_back({{"code", "XX"}, {"label", r}});
  }
  return {{"items", items},
          {"picked", "United Kingdom"},
          {"initial_focus", "United Kingdom"},
          {"steps", 8},
          {"step", 0}};
}

Json languages_fixture() {
  Json items = Json::array();
  for (const char* l : {"English (United Kingdom)", "English (United States)", "English (Australia)",
                        "Deutsch", "Français", "Español", "Italiano", "Nederlands", "日本語"}) {
    items.push_back({{"code", "xx"}, {"label", l}});
  }
  return {{"items", items},
          {"picked", "English (United Kingdom)"},
          {"initial_focus", "English (United Kingdom)"},
          {"steps", 8},
          {"step", 1}};
}

Screen page(std::string id, View (*view)(const Json&), std::map<std::string, Json> fixtures) {
  return {std::move(id),
          [view](const Json& state) {
            auto result = view(state);
            if (result.fill.a == 0) result.fill = theme().bg;
            return result;
          },
          std::move(fixtures)};
}

}  // namespace

std::vector<Screen> setup_screens() {
  return {
      page("setup.intro", introduction, {{"default", Json::object()}, {"settled", {{"settled", true}}}}),
      page("setup.nearby", nearby,
           {{"default",
             {{"phase", "advertising"},
              {"name", "NEXIQ-7F3A"},
              {"title", "Set up with your phone"},
              {"body", "Open the NEXIQ app, go to Setup, and choose Set up a screen."}}},
            {"connecting",
             {{"phase", "connected"},
              {"name", "NEXIQ-7F3A"},
              {"title", "Connecting to your phone"},
              {"body", "Keep the NEXIQ app open and stay near this display."}}},
            {"code",
             {{"phase", "confirm"},
              {"code", "4817"},
              {"title", "Check the code"},
              {"seconds", 46},
              {"body", "Compare these four digits with the code in the NEXIQ app, then confirm there."}}},
            {"phone-paired",
             {{"phase", "authorized"},
              {"title", "Finish on your phone"},
              {"body",
               "Follow the steps in the NEXIQ app to connect this display to Wi-Fi and add it to your "
               "account."}}},
            {"online",
             {{"phase", "authorized"},
              {"step", 2},
              {"name", "NEXIQ-7F3A"},
              {"title", "Finish on your phone"},
              {"ssid", "Harbour"},
              {"body",
               "Follow the steps in the NEXIQ app to connect this display to Wi-Fi and add it to your "
               "account."}}},
            {"locked",
             {{"phase", "locked"},
              {"seconds", 80},
              {"name", "NEXIQ-7F3A"},
              {"title", "Pairing is paused"},
              {"body", "Too many codes didn’t match. Wait, or use another setup method."}}},
            {"all-set",
             {{"phase", "authorized"},
              {"claimed", true},
              {"title", "Front Counter is ready"},
              {"seconds", 5},
              {"body", "This display is now part of Harbour Cafe."}}}}),
      page("setup.chooser", chooser,
           {{"default", Json::object()}, {"with-phone", {{"back_to_nearby", true}}}}),
      page("setup.region", region, {{"default", regions_fixture()}}),
      page("setup.language", language, {{"default", languages_fixture()}}),
      page("setup.pair", pair,
           {{"default",
             {{"ssid", "NEXIQ-7F3A"},
              {"psk", "harbour-lamp-4471"},
              {"pin", "482915"},
              {"url", "nexiq://setup?device=dev_7F3A&pin=482915&psk=harbour-lamp-4471&ssid=NEXIQ-7F3A"},
              {"steps", 8},
              {"step", 2}}},
            {"online", {{"online", true}, {"steps", 8}, {"step", 2}}},
            {"starting", {{"online", false}, {"steps", 8}, {"step", 2}}}}),
      page("setup.wifi", wifi,
           {{"default", {{"connected", false}, {"steps", 8}, {"step", 3}}},
            {"connected", {{"connected", true}, {"ssid", "Harbour"}, {"steps", 8}, {"step", 3}}}}),
      page("setup.update", update,
           {{"default",
             {{"version", "1.0.1"},
              {"notes", {"Smoother video on Pi 3", "Faster start"}},
              {"steps", 8},
              {"step", 4}}},
            {"changelog",
             {{"version", "1.0.1"},
              {"notes", {"Smoother video on Pi 3", "Faster start"}},
              {"changelog_open", true},
              {"steps", 8},
              {"step", 4}}}}),
      page("setup.name", name,
           {{"default", {{"name", "Front counter"}, {"initial_focus", "key:q"}, {"steps", 8}, {"step", 5}}},
            {"long-name",
             {{"name", std::string(120, 'W')}, {"initial_focus", "key:done"}, {"steps", 8}, {"step", 5}}}}),
      page("setup.add", add,
           {{"default",
             {{"title", "Add This Display"},
              {"body", "Scan the code with your phone, or enter it in NEXIQ under Displays, Add display."},
              {"code", "KX4D-92PL"},
              {"claim_url", "https://nexiq.app/claim/KX4D-92PL"},
              {"expires_at", "in 9:42"},
              {"steps", 8},
              {"step", 6}}},
            {"offline",
             {{"title", "Add This Display"},
              {"body", "No internet. The code appears once this display is online, or skip for now."},
              {"steps", 8},
              {"step", 6}}},
            {"added",
             {{"claimed", true},
              {"title", "Added to NEXIQ"},
              {"body", "This display is linked to Harbour Cafe."},
              {"steps", 8},
              {"step", 6}}}}),
      page("setup.welcome", welcome,
           {{"default", {{"name", "Front counter"}}},
            {"saving", {{"saving", true}}},
            {"retry", {{"retry", true}}}}),
  };
}

}  // namespace nexiq
