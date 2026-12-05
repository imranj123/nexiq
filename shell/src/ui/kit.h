#pragma once

#include <optional>
#include <string>
#include <vector>

#include "ui/screens.h"
#include "ui/theme.h"
#include "ui/view.h"

// The pieces every NEXIQ OS 1 screen is made of, as in the approved mockups
// (docs/superpowers/specs/2026-10-22-nexiq-os-1-design.md). Screens compose
// these; they rarely need raw colours or sizes.
namespace nexiq::kit {

inline Color ink() { return theme().accent_ink; }
inline Color live() { return theme().ok; }
inline Color accent() { return theme().accent; }
inline Color white(float alpha) {
  auto color = theme().text;
  color.a = alpha;
  return color;
}

// Type.
inline TextStyle title() { return {.size = 48, .weight = Weight::semibold, .line_height = 1.1f}; }
inline TextStyle heading_style() { return {.size = 38, .weight = Weight::semibold, .line_height = 1.1f}; }
inline TextStyle body() { return {.size = 20, .color = white(0.75f), .line_height = 1.45f}; }
inline TextStyle caption() { return {.size = 15, .color = white(0.55f), .line_height = 1.5f}; }
inline TextStyle row_text(bool focused) {
  return {.size = 18,
          .weight = focused ? Weight::semibold : Weight::regular,
          .color = focused ? ink() : white(1)};
}

// Reduced motion keeps the same size on focus and disables tilt.
void set_reduced_motion(bool reduced);
bool reduced_motion();

// Materials.
View glass_sheet(std::vector<View> children);  // Setup's sheet over the graphite background
View glass_panel(std::vector<View> children);  // Settings, the strip: over content
View glass_tile(std::string id, bool focused, std::vector<View> children, float width, float height);

// Controls. A focusable item takes its id and whether it has focus.
View pill(const std::string& label, bool focused, std::string id = {});
View controls(const Json& items, const Json& state, int width, int columns = 1, int height = 64, int gap = 8,
              bool tiles = false);
View list_row(const std::string& label, bool focused, const std::string& value = {}, bool chevron = true,
              const std::string& icon_name = {});
View choice_row(const std::string& label, bool focused, bool checked, int distance);

// Pieces.
View ring(float size = 34, float stroke = 1.6f, bool turning = true);
View mark(float size);
View dots(int count, int current);
View status_bar(const std::string& label, int steps = 0, int step = 0);
View status_bar(const std::string& label, View right);
View glow(float size, float strength = 0.12f, bool green = false);
View qr_card(const std::string& data, float size = 320);
View code_tiles(const std::string& digits);
// Label and value rows in one rounded group (the setup network's details).
View details(const std::vector<std::pair<std::string, std::string>>& rows);
// The on-screen keyboard: keys are focusable as "key:<letter>", "key:delete",
// "key:123", "key:shift", "key:space" and "key:done".
View keyboard(const std::string& value, const std::string& focus, bool shifted, bool digits);
View save_name(const std::string& focus);
View icon_tile(const std::string& icon_name, float size = 120);
View busy_pill(const std::string& words);
View low_power_pill();
View hint(const std::string& words, const std::string& icon_name = "chevron-left");

// Over content: legibility gradients at the top and bottom of the screen.
View scrim(float top, float bottom);
// Rows in one rounded group with hairlines between them (Settings).
View group(std::vector<View> rows);
// A tile of Home's dock: an icon (or a picture) over a gradient, its label under.
View dock_tile(const std::string& id, const std::string& icon_name, bool focused, bool badge = false);
// A tile of the control strip: icon, label and a line under it.
View strip_tile(const std::string& id, const std::string& icon_name, const std::string& sub, bool focused);

// A Settings page: what is behind blurred and dimmed, a visual on the left
// (the page's icon in a glass tile, or a preview), and the panel on the right.
struct SettingsPage {
  std::string crumb;
  std::string title;
  std::string hint;
  std::vector<View> groups;
  std::string footnote;
  View visual;
  std::string caption;
  std::string clock;
  std::optional<bool> online;
  std::string identity;
};
View settings_page(SettingsPage p);
View console_status(const std::string& name, const std::string& time, std::optional<bool> online = {});
View console_footer(const std::string& keys, const std::string& details = {});

// The approved split dialog keeps actions apart from its context and gives
// the safe action first focus.
View console_dialog(const Json& state);
View setup_frame(const Json& state, int step, bool complete = false);
Enter setup_enter(int order = 0, Vec2 offset = {0, 12}, float scale = 1);
View setup_split(const Json& state, int step, const std::string& badge, const std::string& title,
                 const std::string& copy, View visual);
View setup_connection(const std::string& title, const std::string& detail, bool connecting = true);
View setup_devices(bool connecting = false);
View setup_network(const std::string& title, const std::string& detail, bool offline,
                   bool connecting = false);
View pairing_tiles(const std::string& code, const std::string& label, const std::string& detail,
                   std::optional<float> progress = {}, const std::string& countdown = {});

// A Setup Assistant page: the graphite background, one glass sheet, the
// status bar with progress, the step's icon, title and words on the left,
// and whatever the step shows on the right.
struct Stage {
  std::string icon;
  std::string title;
  std::string body;
  std::vector<View> actions;  // under the words (pills)
  std::string note;           // small print under the actions
  std::string back_hint;      // "Back goes to the previous step"
  View side;                  // the right half
  int steps = 0;
  int step = 0;
  std::optional<View> status;  // instead of the progress dots
  float top = 130;             // where the words start
  float title_size = 48;
};
View stage(Stage s);

}  // namespace nexiq::kit
