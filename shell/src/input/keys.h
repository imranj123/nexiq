#pragma once

#include <cstdint>
#include <optional>
#include <string_view>

namespace nexiq {

// A press from any remote: a keyboard, an IR or HDMI remote (evdev), the phone
// (nexiqd's `key` command) or a developer's keyboard (the window).
enum class Key : uint8_t { up, down, left, right, select, back, home, menu, play_pause };

// "up", "ok", "back", "home", "settings" (the phone's names) and the rest.
std::optional<Key> key_named(std::string_view name);
std::string_view name_of(Key key);
// Linux input event codes (linux/input-event-codes.h).
std::optional<Key> key_for_code(unsigned code);

}  // namespace nexiq
