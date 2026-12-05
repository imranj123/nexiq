#include "ui/kit.h"
#include "ui/screens.h"

namespace nexiq {
namespace {

using namespace kit;

std::string rejected_words(const std::string& reason) {
  if (reason == "expired") return "That setup expired. Add this display again from the NEXIQ app.";
  if (reason == "used") return "That setup was already used. Add this display again from the NEXIQ app.";
  if (reason == "wrong_org") return "This display belongs to another organization.";
  if (reason == "plan_limit") {
    return "Your NEXIQ plan has no room for another display. Upgrade it, then add this display again.";
  }
  return "The NEXIQ app could not add this display. Try again, or use the code.";
}

// Set up, and nothing plays: the code while the screen belongs to no one,
// else how to give it something to show (OS 0's empty content screen).
View empty(const Json& s) {
  const std::string id = s.value("device_id", "");
  View device{.right = 40,
              .top = 28,
              .children = {text(id.empty() ? "" : "Device ID: " + id, {.size = 14, .color = white(0.55f)})}};
  if (!s.value("claimed", false)) {
    View words{.width = 560,
               .left = 56,
               .top = 130,
               .gap = 16,
               .children = {text("Add This Display", {.size = 44, .weight = Weight::semibold}),
                            text(s.contains("rejected") ? rejected_words(s.value("rejected", ""))
                                 : s.value("offline", false)
                                     ? "Connect this display to your network, then add it in NEXIQ."
                                     : "Scan the code with your phone, or enter it in NEXIQ under "
                                       "Displays, Add display.",
                                 {.size = 19, .color = white(0.75f), .line_height = 1.45f}, 560)}};
    if (s.contains("code")) {
      words.children.push_back(
          {.width = fill,
           .gap = 10,
           .padding = Insets::xy(26, 24),
           .fill = white(0.20f),
           .fill_to = white(0.06f),
           .gradient = 160,
           .radius = 22,
           .border = {1, 0.20f},
           .children = {
               text(s.value("code", ""), {.size = 52, .weight = Weight::semibold, .tracking = 120})}});
    }
    std::vector<View> sheet{status_bar("NEXIQ", device), words};
    if (s.contains("claim_url")) {
      View card = qr_card(s.value("claim_url", ""));
      card.right = 100;
      card.top = 150;
      sheet.push_back(card);
    }
    return {
        .width = fill, .height = fill, .axis = Axis::overlay, .children = {glass_sheet(std::move(sheet))}};
  }
  const auto& t = theme();
  const bool unavailable = s.value("unavailable", false);
  const bool skipped = s.value("developer_skip_setup", false);
  const std::string org = s.value("org", "");
  const std::string name = s.value("name", "");
  const std::string identity = name.empty() ? org : org.empty() ? name : name + " · " + org;
  const auto title = s.value("title", skipped       ? "Setup skipped for this session"
                                      : unavailable ? "Content is unavailable"
                                                    : "Ready for content");
  const auto copy = s.value(
      "copy", skipped        ? "Open Service with Home, or press F12 for the developer console."
              : unavailable  ? "This display will retry automatically. Check the assigned program in NEXIQ."
              : name.empty() ? "Assign a program to this display in the NEXIQ app."
                             : "Assign a program to " + name + " in the NEXIQ app.");
  View words{.width = fill,
             .top = 178,
             .gap = 24,
             .align = Place::centre,
             .children = {
                 unavailable ? icon_tile("alert", 112) : mark(128),
                 text(title, {.size = 48, .weight = Weight::heavy, .align = Align::centre}, fill),
                 text(copy, {.size = 22, .color = t.muted, .line_height = 1.4f, .align = Align::centre}, 780),
                 text(s.value("foot", identity), {.size = 16, .color = t.muted})}};
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = t.bg,
          .children = {std::move(words), console_footer(id, "NEXIQ OS 1")}};
}

}  // namespace

// A new program crossfades in under a small pill (OS 0 held the screen on a
// full-screen "Updating", which flickered on a Pi 3).
View updating(const Json&) {
  return {.width = fill, .height = fill, .axis = Axis::overlay, .children = {busy_pill("Updating content")}};
}

Screen content_updating_screen() { return {"content.updating", updating, {{"default", Json::object()}}}; }

Screen content_empty_screen() {
  return {"content.empty",
          empty,
          {{"default", {{"claimed", true}, {"org", "Harbour Cafe"}, {"device_id", "dev_7f3a"}}},
           {"unavailable", {{"claimed", true}, {"unavailable", true}, {"name", "Front counter"}}},
           {"unclaimed",
            {{"claimed", false},
             {"device_id", "dev_7f3a"},
             {"code", "KX4D-92PL"},
             {"claim_url", "https://nexiq.app/claim/KX4D-92PL"}}}}};
}

}  // namespace nexiq
