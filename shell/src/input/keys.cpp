#include "input/keys.h"

namespace nexiq {

std::optional<Key> key_named(std::string_view name) {
  if (name == "up") return Key::up;
  if (name == "down") return Key::down;
  if (name == "left") return Key::left;
  if (name == "right") return Key::right;
  if (name == "ok" || name == "select" || name == "enter") return Key::select;
  if (name == "back" || name == "escape") return Key::back;
  if (name == "home") return Key::home;
  if (name == "menu" || name == "settings") return Key::menu;
  if (name == "play_pause" || name == "play") return Key::play_pause;
  return std::nullopt;
}

std::string_view name_of(Key key) {
  switch (key) {
    case Key::up:
      return "up";
    case Key::down:
      return "down";
    case Key::left:
      return "left";
    case Key::right:
      return "right";
    case Key::select:
      return "ok";
    case Key::back:
      return "back";
    case Key::home:
      return "home";
    case Key::menu:
      return "menu";
    case Key::play_pause:
      return "play_pause";
  }
  return "";
}

std::optional<Key> key_for_code(unsigned code) {
  switch (code) {
    case 103:
      return Key::up;  // KEY_UP
    case 108:
      return Key::down;  // KEY_DOWN
    case 105:
      return Key::left;  // KEY_LEFT
    case 106:
      return Key::right;  // KEY_RIGHT
    case 28:              // KEY_ENTER
    case 96:              // KEY_KPENTER
    case 352:             // KEY_OK
    case 353:
      return Key::select;  // KEY_SELECT
    case 1:                // KEY_ESC
    case 158:              // KEY_BACK
    case 174:
      return Key::back;  // KEY_EXIT
    case 102:            // KEY_HOME
    case 172:
      return Key::home;  // KEY_HOMEPAGE
    case 139:            // KEY_MENU
    case 127:            // KEY_COMPOSE (context menu)
    case 357:
      return Key::menu;  // KEY_OPTION
    case 164:            // KEY_PLAYPAUSE
    case 207:
      return Key::play_pause;  // KEY_PLAY
    default:
      return std::nullopt;
  }
}

}  // namespace nexiq
