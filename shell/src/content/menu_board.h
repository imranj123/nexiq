#pragma once

#include <optional>
#include <string>

#include "motion/curve.h"
#include "ui/screens.h"
#include "ui/view.h"

namespace nexiq {

// How a board draws its products (OS 0's MenuLook): a preset, then whatever
// the menu's style sets.
struct MenuLook {
  Color background, accent, ink, muted, card_color;
  int columns = 1;
  std::string photo, price, name_style, card;
  float radius = 12;
  float density = 1;
  std::string section;
  bool centered = false;
  bool photos = true;
  bool description = true;
  bool nutrition = false;
  float pad = 28, gap = 16, name_size = 22, price_size = 0, body_size = 15;
  Weight weight = Weight::semibold;
  float tracking = 0;
};

MenuLook menu_look(const Json& style);
std::string money(int cents, const std::string& currency);
// The price after the item's offer, when it has one.
std::optional<int> sale_price(const Json& item);

// A published menu as OS 0 drew it (player/lib/widgets/menu_board.dart): a
// designed board (elements placed by percentage) or a list in sections, the
// size of its zone. Sold-out items stay on it. `shown` is how long it has
// been up: paged products turn their pages with it.
View menu_board(const Json& menu, Vec2 size, Millis shown);
// Changes when a page turns, so the board is drawn again only then.
std::string menu_pages_key(const Json& menu, Millis shown);

}  // namespace nexiq
