#include "content/menu_board.h"

#include <algorithm>
#include <cctype>
#include <cmath>
#include <cstdint>
#include <cstdio>

namespace nexiq {
namespace {

// OS 0 sized the board in pixels of a 1080-line screen; the design has 720.
constexpr float px = 1 / 1.5f;

std::string str(const Json& j, const char* key) {
  const auto it = j.find(key);
  if (it == j.end()) return {};
  if (it->is_string()) return it->get<std::string>();
  if (it->is_number()) return it->dump();
  return {};
}

float num(const Json& j, const char* key, float otherwise) {
  const auto it = j.find(key);
  return it != j.end() && it->is_number() ? it->get<float>() : otherwise;
}

// Positive numbers only: a zero or a missing size falls back.
float positive(const Json& j, const char* key, float otherwise) {
  const float v = num(j, key, 0);
  return v > 0 ? v : otherwise;
}

bool flag(const Json& j, const char* key) {
  const auto it = j.find(key);
  return it != j.end() && it->is_boolean() && it->get<bool>();
}

const Json& list(const Json& j, const char* key) {
  static const Json none = Json::array();
  const auto it = j.find(key);
  return it != j.end() && it->is_array() ? *it : none;
}

Color hex_or(const Json& value, Color otherwise) {
  if (!value.is_string()) return otherwise;
  std::string raw = value.get<std::string>();
  raw.erase(0, raw.find_first_not_of(" \t"));
  raw.erase(raw.find_last_not_of(" \t") + 1);
  if ((raw.size() != 7 && raw.size() != 9) || raw[0] != '#') return otherwise;
  if (!std::all_of(raw.begin() + 1, raw.end(), [](unsigned char c) { return std::isxdigit(c); }))
    return otherwise;
  const unsigned long n = std::stoul(raw.substr(1), nullptr, 16);
  if (raw.size() == 7) return Color::hex(static_cast<unsigned>(n));
  return Color::hex(static_cast<unsigned>(n >> 8), static_cast<float>(n & 0xff) / 255.0f);
}

Color hex_at(const Json& j, const char* key, Color otherwise) {
  const auto it = j.find(key);
  return it == j.end() ? otherwise : hex_or(*it, otherwise);
}

constexpr Color clear{0, 0, 0, 0};

Weight weight_of(const Json& j, const char* key, Weight otherwise = Weight::semibold) {
  const std::string w = str(j, key);
  if (w == "regular") return Weight::regular;
  if (w == "medium") return Weight::medium;
  if (w == "bold") return Weight::semibold;
  return otherwise;
}

// Dark words on a light accent, light words on a dark one.
Color on_accent(Color accent) {
  const float luma = accent.r * 0.299f + accent.g * 0.587f + accent.b * 0.114f;
  return luma > 0.6f ? Color::hex(0x1A1A1A) : Color::white(1);
}

std::string upper(std::string s) {
  for (char& c : s) c = static_cast<char>(std::toupper(static_cast<unsigned char>(c)));
  return s;
}

size_t characters(const std::string& s) {
  return static_cast<size_t>(std::count_if(s.begin(), s.end(), [](char c) { return (c & 0xC0) != 0x80; }));
}

int cents(const Json& j, const char* key) { return static_cast<int>(std::lround(num(j, key, 0))); }

View words(std::string s, float size, Weight weight, Color color, Align align = Align::start, int lines = 0,
           float tracking = 0, float line_height = 1.2f) {
  return text(std::move(s), {.size = size,
                             .weight = weight,
                             .color = color,
                             .line_height = line_height,
                             .tracking = size > 0 ? tracking / size * 1000 : 0,
                             .align = align,
                             .max_lines = lines});
}

// A line through the words (a sold-out name, a price it was).
View struck(View label, Color line) {
  const float h = label.style.size * label.style.line_height;
  const float thick = std::max(1.0f, label.style.size * 0.07f);
  const float width = label.width;
  label.width = fit;
  View words_struck{.axis = Axis::overlay,
                    .children = {std::move(label),
                                 {.height = thick, .left = 0, .right = 0, .top = h * 0.55f, .fill = line}}};
  if (width == fit) return words_struck;
  return {.width = width, .children = {std::move(words_struck)}};
}

View gap_y(float h) { return {.width = 1, .height = h}; }
View gap_x(float w) { return {.width = w, .height = 1}; }

// OS 0's _paintBox: a fill or a gradient, the corners, and a shadow.
void paint(View& v, const Json& el, Color fill, float radius, float k, bool shadow = true) {
  v.fill = fill;
  v.radius = radius;
  if (!str(el, "fill_to").empty()) {
    v.fill_to = hex_at(el, "fill_to", fill);
    // OS 0's angle runs from the left edge; CSS's from the top.
    v.gradient = num(el, "fill_angle", 0) + 90;
  }
  const auto sh = el.find("shadow");
  if (shadow && sh != el.end() && sh->is_object()) {
    const float blur = num(*sh, "blur", 0);
    const float dx = num(*sh, "x", 0);
    const float dy = num(*sh, "y", 0);
    if (!str(*sh, "color").empty() && (blur > 0 || dx != 0 || dy != 0)) {
      v.shadow = {.opacity = hex_at(*sh, "color", Color::black(1)).a,
                  .blur = std::clamp(blur, 0.0f, 24.0f) * k,
                  .y = dy * k};
    }
  }
}

// Turned and faded as the designer set it.
void chrome(View& v, const Json& el) {
  v.rotate = num(el, "rotation", 0);
  const float opacity = num(el, "opacity", 0);
  if (opacity > 0 && opacity < 100) v.opacity = opacity / 100;
}

// Words shrunk to fit their box, never grown (Flutter's FittedBox).
View fitted(View label) {
  label.style.shrink = true;
  return label;
}

View photo(const std::string& path, float width, float height, float radius, bool circle,
           Fit how = Fit::cover) {
  View v{.width = circle ? height : width,
         .height = height,
         .radius = circle ? height / 2 : radius,
         .clips = true};
  if (!path.empty()) {
    v.image = path;
    v.image_fit = how;
  }
  return v;
}

std::string image_of(const Json& item) {
  const std::string image = str(item, "image_path");
  return image.empty() ? str(item, "motion_path") : image;
}

const Json* find_item(const Json& menu, const std::string& id) {
  if (id.empty()) return nullptr;
  for (const Json& section : list(menu, "sections")) {
    if (!section.is_object()) continue;
    for (const Json& item : list(section, "items")) {
      if (!item.is_object()) continue;
      std::string own = str(item, "product_id");
      if (own.empty()) own = str(item, "id");
      if (own == id) return &item;
    }
  }
  return nullptr;
}

MenuLook with_photo(MenuLook look, const std::string& photo) {
  if (photo == "none") {
    look.photo = "none";
    look.photos = false;
  } else if (photo == "inside") {
    look.photo = "top";
  } else if (photo == "left" || photo == "top" || photo == "circle" || photo == "wide" || photo == "cutout") {
    look.photo = photo;
    look.photos = true;
  }
  return look;
}

MenuLook with_card(const MenuLook& look, const Json& el) {
  MenuLook next = with_photo(look, str(el, "photo"));
  if (const auto p = str(el, "price"); !p.empty()) next.price = p;
  if (const auto n = str(el, "name_style"); !n.empty()) next.name_style = n;
  if (const auto c = str(el, "card"); !c.empty()) next.card = c;
  return next;
}

View copy_of(const Json& item, const MenuLook& look, float k, bool sold) {
  const std::string raw = str(item, "name");
  const Align align = look.centered ? Align::centre : Align::start;
  View title =
      words(look.name_style == "upper" ? upper(raw) : raw, look.name_size * k, look.weight,
            look.name_style == "banner" ? on_accent(look.accent) : look.ink, align, 0, look.tracking * px);
  if (sold) title = struck(std::move(title), look.muted);
  View column{.align = look.centered ? Place::centre : Place::start};
  if (look.name_style == "banner") {
    column.children.push_back(
        {.padding = Insets::xy(10 * k, 6 * k), .fill = look.accent, .children = {title}});
  } else {
    column.children.push_back(std::move(title));
  }
  if (look.description && !str(item, "description").empty()) {
    column.children.push_back(
        words(str(item, "description"), look.body_size * k, Weight::regular, look.muted, align, 3));
  }
  const auto calories = item.find("calories");
  const Json& allergens = list(item, "allergens");
  const bool has_calories = calories != item.end() && calories->is_number();
  if (look.nutrition && (has_calories || !allergens.empty())) {
    std::string line;
    if (has_calories) line = std::to_string(static_cast<int>(calories->get<double>())) + " kcal";
    std::string names;
    for (const Json& a : allergens) {
      if (!names.empty()) names += ", ";
      names += a.is_string() ? a.get<std::string>() : a.dump();
    }
    if (!names.empty()) line += (line.empty() ? "" : " · ") + names;
    column.children.push_back(words(line, look.body_size * 0.86f * k, Weight::regular, look.muted, align));
  }
  return column;
}

View price_of(const Json& item, const MenuLook& look, float k, bool sold) {
  const int price = cents(item, "price_cents");
  std::string currency = str(item, "currency");
  if (currency.empty()) currency = "GBP";
  const auto sale = sale_price(item);
  const int compare = cents(item, "compare_at_cents");
  const auto offer = item.find("offer");
  const bool on_chip = look.price == "chip" || look.price == "banner";
  View label = words(money(sale.value_or(price), currency),
                     (look.price_size > 0 ? look.price_size : (look.price == "trailing" ? 22.0f : 16.0f)) * k,
                     look.weight, on_chip ? on_accent(look.accent) : look.ink);
  View extras{.align = Place::end};
  if (sold) extras.children.push_back(words("Sold out", 14 * k, Weight::regular, look.accent));
  if (offer != item.end() && offer->is_object() && !str(*offer, "label").empty()) {
    extras.children.push_back(words(str(*offer, "label"), 14 * k, Weight::regular, look.accent));
  }
  if (compare > price) {
    extras.children.push_back(
        struck(words(money(compare, currency), 14 * k, Weight::regular, look.muted), look.muted));
  }
  if (look.price == "chip") {
    return {.align = look.centered ? Place::centre : Place::start,
            .children = {{.padding = Insets::xy(10 * k, 4 * k),
                          .fill = look.accent,
                          .radius = 6 * px,
                          .children = {label}},
                         extras}};
  }
  if (look.price == "banner") {
    return {.width = fill, .padding = Insets::xy(10 * k, 6 * k), .fill = look.accent, .children = {label}};
  }
  return {.align = Place::end, .children = {extras, label}};
}

View framed(const MenuLook& look, float k, View body) {
  if (look.card == "plain") return body;
  View v{.width = fill,
         .padding = Insets::all(12 * k),
         .fill = look.card == "filled" ? look.card_color : clear,
         .radius = look.radius * px,
         .children = {std::move(body)}};
  if (look.card == "outline") v.border = {.width = 2 * px, .alpha = 1, .color = look.accent};
  return v;
}

// The picture hangs out of the top of the card; the card is the name and price.
View cutout(const Json& item, const MenuLook& look, float k, bool sold, const std::string& image) {
  const bool show = look.photos && !image.empty();
  View plate{.align = Place::centre,
             .children = {copy_of(item, look, k, sold), gap_y(6 * k), price_of(item, look, k, sold)}};
  View card{.width = fill,
            .padding = {(show ? 56 : 12) * k, 12 * k, 12 * k, 12 * k},
            .align = Place::centre,
            .fill = look.card == "outline" ? clear : look.card_color,
            .radius = look.radius * px,
            .children = {std::move(plate)}};
  if (look.card == "outline") card.border = {.width = 2 * px, .alpha = 1, .color = look.accent};
  View stack{.width = fill, .axis = Axis::overlay, .children = {std::move(card)}};
  if (show) {
    stack.children.push_back({.left = 0,
                              .right = 0,
                              .top = -40 * k,
                              .axis = Axis::row,
                              .justify = Place::centre,
                              .children = {photo(image, 96 * k, 96 * k, 0, false, Fit::contain)}});
  }
  return {.width = fill,
          .padding = {show ? 48 * k : 0, 0, 0, 0},
          .opacity = sold ? 0.55f : 1,
          .children = {std::move(stack)}};
}

View product(const Json& item, const MenuLook& look, float k) {
  const bool sold = flag(item, "sold_out");
  const std::string image = image_of(item);
  if (look.photo == "cutout") return cutout(item, look, k, sold, image);
  const bool show = look.photos && look.photo != "none" && !image.empty();
  std::optional<View> picture;
  if (show) {
    const float h = (look.photo == "wide" ? 120.0f : look.photo == "left" ? 84.0f : 150.0f) * k;
    const bool narrow = look.photo == "left" || look.photo == "circle";
    picture = photo(image, narrow ? 84 * k : fill, h, look.radius * px, look.photo == "circle");
  }
  const bool chip_first = look.price == "chip" || look.price == "banner";
  const Place cross = look.centered ? Place::centre : Place::start;
  View body;
  if (look.photo == "left" && picture) {
    View column{.width = fill, .align = cross};
    if (chip_first)
      column.children.insert(column.children.end(), {price_of(item, look, k, sold), gap_y(6 * k)});
    column.children.push_back(copy_of(item, look, k, sold));
    if (look.price == "below")
      column.children.insert(column.children.end(), {gap_y(6 * k), price_of(item, look, k, sold)});
    body = {.width = fill, .axis = Axis::row, .children = {*picture, gap_x(look.gap * k), std::move(column)}};
    if (look.price == "trailing") body.children.push_back(price_of(item, look, k, sold));
  } else if (look.price == "trailing" && look.photo != "top" && look.photo != "wide") {
    View copy = copy_of(item, look, k, sold);
    copy.width = fill;
    body = {.width = fill, .axis = Axis::row, .children = {std::move(copy), price_of(item, look, k, sold)}};
  } else {
    body = {.width = fill, .align = cross};
    if (picture && look.photo != "left") body.children.push_back(*picture);
    if (picture) body.children.push_back(gap_y(8 * k));
    if (chip_first) body.children.insert(body.children.end(), {price_of(item, look, k, sold), gap_y(6 * k)});
    if (look.price == "trailing") {
      View copy = copy_of(item, look, k, sold);
      copy.width = fill;
      body.children.push_back(
          {.width = fill, .axis = Axis::row, .children = {std::move(copy), price_of(item, look, k, sold)}});
    } else {
      body.children.push_back(copy_of(item, look, k, sold));
    }
    if (look.price == "below")
      body.children.insert(body.children.end(), {gap_y(6 * k), price_of(item, look, k, sold)});
  }
  return {.width = fill,
          .padding = Insets::xy(0, look.gap * 0.5f * k),
          .opacity = sold ? 0.55f : 1,
          .children = {framed(look, k, std::move(body))}};
}

// One layer of a designed product card: words from the product, or a picture.
View card_words(const Json& part, const Json& item, const MenuLook& look, Vec2 box, float k) {
  const std::string field = str(part, "field");
  std::string line;
  if (field == "name") {
    line = str(item, "name");
  } else if (field == "price") {
    std::string currency = str(item, "currency");
    line = money(sale_price(item).value_or(cents(item, "price_cents")), currency.empty() ? "GBP" : currency);
  } else if (field == "description") {
    line = str(item, "description");
  } else {
    line = str(part, "text");
  }
  const float designed = positive(part, "size", 22) * k;
  const float pad_x = box.x * 0.1f;
  const float pad_y = box.y * 0.16f;
  const float inner_w = std::max(1.0f, box.x - pad_x * 2);
  const float inner_h = std::max(1.0f, box.y - pad_y * 2);
  const float from_line = inner_w / static_cast<float>(std::max<size_t>(characters(line), 1)) * 1.5f;
  const float font = std::clamp(std::min(designed, std::min(from_line, inner_h * 0.7f)), 8 * px, 32 * px);
  const bool centred = str(part, "align") == "center";
  View v{.width = box.x,
         .height = box.y,
         .axis = Axis::overlay,
         .padding = {pad_y, pad_x, pad_y, pad_x},
         .align = Place::centre,
         .justify = centred ? Place::centre : Place::start,
         .children = {words(line, font, weight_of(part, "weight"), hex_at(part, "color", look.ink),
                            centred ? Align::centre : Align::start, 2, 0, 1.05f)}};
  paint(v, part, clear, 0, k);
  return v;
}

View card_picture(const Json& part, const Json& item, const MenuLook& look, Vec2 box, float k) {
  const std::string shape = str(part, "shape");
  const std::string path = str(part, "source") == "product" ? image_of(item) : str(part, "image_path");
  const Color fill = str(part, "color").empty() ? clear : hex_at(part, "color", look.accent);
  float radius = 0;
  if (shape == "circle") {
    radius = std::min(box.x, box.y) / 2;
  } else if (num(part, "radius", 0) > 0) {
    radius = num(part, "radius", 0) * k;
  } else if (shape == "round") {
    radius = 18 * k;
  }
  View v{.width = box.x, .height = box.y, .axis = Axis::overlay, .clips = true};
  if (!str(part, "fill_to").empty()) {
    paint(v, part, fill, radius, k);
  } else {
    paint(v, part, fill, radius, k);
    const std::string fade = str(part, "fade");
    const std::string end = str(part, "end");
    const float angle = num(part, "angle", 0);
    if (!fade.empty() || !end.empty() || angle != 0) {
      v.fill_to = end.empty() ? clear : hex_at(part, "end", clear);
      v.gradient = fade == "top"      ? 0
                   : fade == "right"  ? 90
                   : fade == "bottom" ? 180
                   : fade == "left"   ? 270
                                      : angle;
    }
  }
  if (!path.empty()) {
    v.children.push_back(
        photo(path, box.x, box.y, radius, false, str(part, "fit") == "contain" ? Fit::contain : Fit::cover));
  }
  return v;
}

View card(const Json& parts, const Json& item, const MenuLook& look, Vec2 box, float k) {
  View v{.width = box.x, .height = box.y, .axis = Axis::overlay, .clips = true};
  for (const Json& part : parts) {
    if (!part.is_object() || flag(part, "hidden")) continue;
    const Vec2 size{box.x * num(part, "w", 4) / 100, box.y * num(part, "h", 4) / 100};
    View layer = str(part, "kind") == "text" ? card_words(part, item, look, size, k)
                                             : card_picture(part, item, look, size, k);
    layer.left = box.x * num(part, "x", 0) / 100;
    layer.top = box.y * num(part, "y", 0) / 100;
    chrome(layer, part);
    v.children.push_back(std::move(layer));
  }
  return v;
}

std::vector<const Json*> items_of(const Json& sections) {
  std::vector<const Json*> items;
  for (const Json& section : sections) {
    if (!section.is_object()) continue;
    for (const Json& item : list(section, "items")) {
      if (item.is_object()) items.push_back(&item);
    }
  }
  return items;
}

// A products element's block: designed cards in a row, or a list of names and
// prices under their sections.
View product_block(const Json& sections, const MenuLook& base, Vec2 box, float k, Color color, float size,
                   const std::string& photo_style, const Json& parts, float card_gap, bool centered) {
  if (!parts.empty()) {
    const std::string heading = sections.size() == 1 ? str(sections[0], "name") : "";
    const auto items = items_of(sections);
    const float gap = card_gap * k;
    const float count = items.empty() ? 1 : static_cast<float>(items.size());
    const float head = heading.empty() ? 0 : size * 0.7f;
    const float avail_h = std::max(1.0f, box.y - head);
    const float avail_w = std::max(1.0f, box.x - gap * (count - 1));
    float card_w = avail_h * 0.75f;
    if (card_w * count > avail_w) card_w = avail_w / count;
    const float card_h = std::min(avail_h, card_w / 0.75f);
    View row{.axis = Axis::row, .gap = gap};
    for (const Json* item : items) row.children.push_back(card(parts, *item, base, {card_w, card_h}, k));
    View column{
        .width = box.x, .height = box.y, .align = centered ? Place::centre : Place::start, .clips = true};
    if (!heading.empty()) {
      column.children.push_back(
          {.height = head, .children = {words(heading, size * 0.45f, Weight::semibold, base.accent)}});
    }
    column.children.push_back(std::move(row));
    return column;
  }
  const MenuLook look = with_photo(base, photo_style);
  View rows{.width = box.x, .height = box.y, .clips = true};
  for (const Json& section : sections) {
    if (!section.is_object()) continue;
    const std::string heading = str(section, "name");
    if (!heading.empty()) {
      rows.children.push_back({.padding = {8 * k, 0, 4 * k, 0},
                               .children = {words(heading, size * 0.45f, Weight::semibold, look.accent)}});
    }
    for (const Json& item : list(section, "items")) {
      if (!item.is_object()) continue;
      if (look.photo == "cutout") {
        rows.children.push_back(product(item, look, k));
        continue;
      }
      const bool sold = flag(item, "sold_out");
      std::string currency = str(item, "currency");
      if (currency.empty()) currency = "GBP";
      const std::string image = image_of(item);
      View row{.width = fill, .axis = Axis::row, .padding = Insets::xy(0, 3 * k), .align = Place::centre};
      if (look.photos && look.photo != "none" && !image.empty()) {
        row.children.push_back(photo(image, size * 0.7f, size * 0.7f, 0, true));
        row.children.push_back(gap_x(8 * k));
      }
      View name = words(str(item, "name"), size * 0.42f, Weight::regular, color, Align::start, 1);
      name.width = fill;
      row.children.push_back(sold ? struck(std::move(name), color) : std::move(name));
      row.children.push_back(
          words(sold ? "Sold out" : money(sale_price(item).value_or(cents(item, "price_cents")), currency),
                size * 0.42f, Weight::semibold, look.accent));
      rows.children.push_back(std::move(row));
    }
  }
  return rows;
}

// What a products element shows: its category, a page at a time. For a
// moment after a page turns, the page before too, leaving as the new one
// arrives (OS 0's AnimatedSwitcher, 450 ms).
constexpr Millis page_turn{450};

struct Pages {
  Json sections;
  int page = 0;
  int count = 1;
  std::optional<int> leaving;
  Json leaving_sections;
};

Pages pages_of(const Json& el, const Json& menu, Millis shown, bool with_items = true) {
  std::string want = str(el, "category");
  want.erase(0, want.find_first_not_of(' '));
  want.erase(want.find_last_not_of(' ') + 1);
  const int page_size = static_cast<int>(std::lround(num(el, "page_size", 0)));
  const long every = std::lround(num(el, "page_every", 0)) * 1000L;
  std::vector<const Json*> matched;
  const std::string wanted = upper(want);
  for (const Json* item : items_of(list(menu, "sections"))) {
    std::string got = str(*item, "category");
    got.erase(0, got.find_first_not_of(' '));
    got.erase(got.find_last_not_of(' ') + 1);
    if (want.empty() || upper(got) == wanted) matched.push_back(item);
  }
  Pages p;
  const int total = static_cast<int>(matched.size());
  p.count = page_size <= 0 || total == 0 ? 1 : (total + page_size - 1) / page_size;
  if (every > 0 && p.count > 1) {
    p.page = static_cast<int>((shown.count() / every) % p.count);
    if (str(el, "page_enter") != "none" && shown.count() >= every &&
        shown.count() % every < page_turn.count()) {
      p.leaving = (p.page + p.count - 1) % p.count;
    }
  }
  if (!with_items) return p;
  const auto page_sections = [&](int page) -> Json {
    if (want.empty() && page_size <= 0) return list(menu, "sections");
    Json visible = Json::array();
    const int start = page_size <= 0 || total <= page_size ? 0 : page * page_size;
    const int end = page_size <= 0 || total <= page_size ? total : std::min(total, start + page_size);
    for (int i = start; i < end; ++i) visible.push_back(*matched[static_cast<size_t>(i)]);
    return Json::array({{{"name", want}, {"items", visible}}});
  };
  p.sections = page_sections(p.page);
  if (p.leaving) p.leaving_sections = page_sections(*p.leaving);
  return p;
}

// How a board's piece arrives (OS 0's _Enter): it fades in, and rises or pops.
std::optional<Enter> enter_of(const Json& el) {
  const std::string kind = str(el, "enter");
  if (kind.empty() || kind == "none") return std::nullopt;
  const std::string ease = str(el, "ease");
  Enter e{.delay = Millis(std::clamp(std::lround(num(el, "delay", 0)), 0L, 4000L)),
          .duration = Millis(std::clamp(std::lround(positive(el, "duration", 700)), 80L, 4000L)),
          .curve = ease == "linear" ? curves::linear
                   : ease == "ease" ? curves::ease_in_out
                                    : curves::ease_out};
  if (kind == "rise") e.from_offset = {0, 28 * px};
  if (kind == "pop") e.from_scale = 0.86f;
  return e;
}

View board_art(const Json& el, const MenuLook& look, Vec2 box, float k) {
  const std::string kind = str(el, "kind");
  if (kind == "line") {
    const float thick = std::max(px, positive(el, "stroke_width", 2) * k);
    const Color ink =
        str(el, "stroke").empty() ? hex_at(el, "color", look.ink) : hex_at(el, "stroke", look.ink);
    View line{.height = thick, .left = 0, .right = 0};
    paint(line, el, ink, 0, k);
    return {
        .width = box.x, .height = box.y, .axis = Axis::overlay, .align = Place::centre, .children = {line}};
  }
  const Color fill = hex_at(el, "color", look.accent);
  const std::string shape = str(el, "shape");
  const float stroke = num(el, "stroke_width", 0) * k;
  const float radius = shape == "circle"          ? std::min(box.x, box.y) / 2
                       : num(el, "radius", 0) > 0 ? num(el, "radius", 0) * k
                       : shape == "round"         ? 18 * k
                                                  : 0;
  const std::string path = str(el, "image_path");
  const bool picture = kind == "image" && !path.empty();
  const Color face = picture && str(el, "color").empty() && str(el, "fill_to").empty() ? clear : fill;
  View v{.width = box.x, .height = box.y, .axis = Axis::overlay, .clips = picture};
  paint(v, el, face, radius, k);
  if (stroke > 0 && !str(el, "stroke").empty()) {
    v.border = {.width = stroke, .alpha = 1, .color = hex_at(el, "stroke", fill)};
  }
  if (picture) {
    v.children.push_back(
        photo(path, box.x, box.y, radius, false, str(el, "fit") == "contain" ? Fit::contain : Fit::cover));
  }
  return v;
}

View piece(const Json& el, const Json& menu, const MenuLook& look, Vec2 box, float k, Millis shown) {
  const std::string kind = str(el, "kind");
  const std::string words_in = str(el, "text");
  const float size = positive(el, "size", 28) * k;
  const Color color = hex_at(el, "color", kind == "bar" || kind == "badge" ? look.accent : look.ink);
  if (kind == "products") {
    const Pages pages = pages_of(el, menu, shown);
    const float inset = std::min(std::clamp(num(el, "padding", 0), 0.0f, 120.0f) * k,
                                 std::max(0.0f, (std::min(box.x, box.y) - 1) / 2));
    const Vec2 inner{box.x - inset * 2, box.y - inset * 2};
    const auto block_of = [&](const Json& sections, int page) {
      View block =
          product_block(sections, look, inner, k, color, size, str(el, "photo"), list(el, "parts"),
                        std::clamp(num(el, "card_gap", 12), 0.0f, 80.0f), str(el, "align") == "center");
      block.id = "page:" + std::to_string(page);
      return block;
    };
    View v{.axis = Axis::overlay, .padding = Insets::all(inset), .clips = true};
    if (pages.leaving) {
      View old = block_of(pages.leaving_sections, *pages.leaving);
      old.opacity = 0;
      v.children.push_back(std::move(old));
    }
    View block = block_of(pages.sections, pages.page);
    // A page arrives when it turns in; the first is simply there.
    if (pages.leaving) {
      block.enter = Enter{.duration = page_turn,
                          .from_offset = {str(el, "page_enter") == "slide" ? inner.x * 0.12f : 0, 0}};
    }
    v.children.push_back(std::move(block));
    paint(v, el, clear, 0, k);
    return v;
  }
  if (kind == "product") {
    const Json* item = find_item(menu, str(el, "product_id"));
    if (!item) {
      return {.axis = Axis::overlay,
              .align = Place::centre,
              .children = {words("Product", size * 0.5f, Weight::regular, color)}};
    }
    const Json& parts = list(el, "parts");
    View body = !parts.empty() ? card(parts, *item, look, box, k) : product(*item, with_card(look, el), k);
    View v{.children = {std::move(body)}};
    paint(v, el, clear, 0, k);
    return v;
  }
  if (kind == "badge") {
    View pill{.padding = Insets::xy(18 * k, 8 * k),
              .children = {words(words_in.empty() ? "Offer" : words_in, size * 0.7f, Weight::semibold,
                                 on_accent(color))}};
    paint(pill, el, color, 999, k);
    return {.axis = Axis::overlay, .align = Place::centre, .children = {std::move(pill)}};
  }
  if (kind == "bar") {
    View v{.axis = Axis::overlay,
           .padding = {0, 16 * k, 0, 16 * k},
           .align = Place::centre,
           .children = {words(words_in, size * 0.55f, weight_of(el, "weight"), on_accent(color), Align::start,
                              0, 1.2f * px)}};
    paint(v, el, color, 0, k);
    return v;
  }
  if (kind == "shape" || kind == "image" || kind == "line") return board_art(el, look, box, k);
  const bool centred = str(el, "align") == "center";
  View v{.axis = Axis::overlay,
         .align = Place::centre,
         .justify = centred ? Place::centre : Place::start,
         .children = {fitted(words(words_in, size, weight_of(el, "weight"), color,
                                   centred ? Align::centre : Align::start, 0, 0, 1.05f))}};
  paint(v, el, clear, 0, k);
  return v;
}

const Json& elements_of(const Json& menu) {
  static const Json none = Json::array();
  const auto style = menu.find("style");
  if (style == menu.end() || !style->is_object()) return none;
  return list(*style, "elements");
}

// The board's unit: OS 0 scaled with the zone's height, between 0.55 and 1.6.
float scale_for(Vec2 size) { return std::clamp(size.y / px / 900, 0.55f, 1.6f) * px; }

View designed_board(const Json& menu, const MenuLook& look, const Json& elements, Vec2 size, Millis shown) {
  const float k = scale_for(size);
  View board{
      .width = size.x, .height = size.y, .axis = Axis::overlay, .fill = look.background, .clips = true};
  size_t index = 0;
  for (const Json& el : elements) {
    ++index;
    if (!el.is_object() || flag(el, "hidden")) continue;
    const Rect r{num(el, "x", 0) / 100 * size.x, num(el, "y", 0) / 100 * size.y,
                 num(el, "w", 20) / 100 * size.x, num(el, "h", 12) / 100 * size.y};
    View v = piece(el, menu, look, {r.width, r.height}, k, shown);
    const std::string id = str(el, "id");
    v.id = "element:" + (id.empty() ? std::to_string(index) : id);
    v.width = r.width;
    v.height = r.height;
    v.left = r.x;
    v.top = r.y;
    v.enter = enter_of(el);
    chrome(v, el);
    board.children.push_back(std::move(v));
  }
  return board;
}

View heading(const std::string& words_in, const MenuLook& look, float s) {
  const Align align = look.centered ? Align::centre : Align::start;
  View label = words(look.section == "bar" ? upper(words_in) : words_in, 18 * s, Weight::semibold,
                     look.section == "bar" ? Color::white(1) : look.muted, align, 0, 0.6f * px);
  View inner;
  if (look.section == "bar") {
    inner = {.width = fill, .padding = Insets::xy(12 * s, 8 * s), .fill = look.accent, .children = {label}};
  } else if (look.section == "pill") {
    inner = {.width = fill,
             .axis = Axis::row,
             .justify = look.centered ? Place::centre : Place::start,
             .children = {{.padding = Insets::xy(14 * s, 6 * s),
                           .fill = look.accent,
                           .radius = 100 * px,
                           .children = {words(words_in, 16 * s, Weight::semibold, on_accent(look.accent))}}}};
  } else {
    inner = std::move(label);
  }
  return {.width = fill,
          .padding = {0, 0, 10 * s, 0},
          .align = look.centered ? Place::centre : Place::start,
          .children = {std::move(inner)}};
}

View listed_board(const Json& menu, const MenuLook& look, Vec2 size) {
  const float s = scale_for(size) * look.density;
  const std::string name = str(menu, "name");
  View board{.width = size.x,
             .height = size.y,
             .padding = Insets::all(look.pad * s),
             .fill = look.background,
             .clips = true};
  if (!name.empty()) {
    board.children.push_back({.width = fill,
                              .padding = {0, 0, 16 * s, 0},
                              .align = look.centered ? Place::centre : Place::start,
                              .children = {words(name, 36 * s * (look.name_size / 22), Weight::semibold,
                                                 look.ink, look.centered ? Align::centre : Align::start)}});
  }
  const Json& sections = list(menu, "sections");
  if (std::none_of(sections.begin(), sections.end(), [](const Json& j) { return j.is_object(); })) {
    board.children.push_back(
        {.width = fill,
         .height = fill,
         .axis = Axis::overlay,
         .align = Place::centre,
         .justify = Place::centre,
         .children = {words("Nothing on this menu yet", 22 * px, Weight::regular, look.muted)}});
    return board;
  }
  const float room = size.x - look.pad * s * 2;
  View list_view{.width = fill, .height = fill, .clips = true};
  for (const Json& section : sections) {
    if (!section.is_object()) continue;
    View v{
        .width = fill, .padding = {0, 0, 22 * s, 0}, .align = look.centered ? Place::centre : Place::start};
    const std::string title = str(section, "name");
    if (look.section != "none" && !title.empty()) v.children.push_back(heading(title, look, s));
    std::vector<const Json*> items;
    for (const Json& item : list(section, "items")) {
      if (item.is_object()) items.push_back(&item);
    }
    if (look.columns <= 1) {
      for (const Json* item : items) v.children.push_back(product(*item, look, s));
    } else {
      const float gap = look.gap * s;
      const float width =
          (room - gap * static_cast<float>(look.columns - 1)) / static_cast<float>(look.columns);
      View grid{.width = fill, .gap = gap};
      for (size_t i = 0; i < items.size(); i += static_cast<size_t>(look.columns)) {
        View row{.width = fill,
                 .axis = Axis::row,
                 .gap = gap,
                 .justify = look.centered ? Place::centre : Place::start};
        for (size_t j = i; j < std::min(items.size(), i + static_cast<size_t>(look.columns)); ++j) {
          row.children.push_back({.width = width, .children = {product(*items[j], look, s)}});
        }
        grid.children.push_back(std::move(row));
      }
      v.children.push_back(std::move(grid));
    }
    list_view.children.push_back(std::move(v));
  }
  board.children.push_back(std::move(list_view));
  return board;
}

// ---- The approved templates (design canvas, Round 5): "full" and "spot" ----

// Arrives the way the approved boards move: fast, then settles with no bounce.
constexpr Bezier settle{0.16f, 1, 0.3f, 1};
// Overshoots a little and lands, for a product dropped in.
constexpr Bezier land{0.3f, 1.25f, 0.5f, 1};

struct Featured {
  const Json* item;
  std::string id;
};

std::string id_of(const Json& item) {
  const std::string own = str(item, "product_id");
  return own.empty() ? str(item, "id") : own;
}

// The items the board turns through: the style's list, else the first three
// with a picture.
std::vector<Featured> featured_of(const Json& menu, const Json& style) {
  std::vector<Featured> out;
  for (const Json& id : list(style, "featured")) {
    if (!id.is_string()) continue;
    if (const Json* item = find_item(menu, id.get<std::string>()))
      out.push_back({item, id.get<std::string>()});
  }
  if (!out.empty()) return out;
  for (const Json& section : list(menu, "sections")) {
    for (const Json& item : list(section, "items")) {
      if (out.size() == 3) return out;
      if (item.is_object() && !flag(item, "sold_out") && !image_of(item).empty())
        out.push_back({&item, id_of(item)});
    }
  }
  return out;
}

// Which featured item is up after `shown`, each for the style's `cycle` seconds.
size_t turn_of(const Json& style, size_t count, Millis shown) {
  if (count == 0) return 0;
  const float seconds = std::clamp(num(style, "cycle", 6), 2.0f, 60.0f);
  const auto step = static_cast<long long>(seconds * 1000);
  return static_cast<size_t>((shown.count() / step) % static_cast<long long>(count));
}

std::string price_of(const Json& item) {
  const std::string currency = str(item, "currency");
  const auto sale = sale_price(item);
  return money(sale ? *sale : cents(item, "price_cents"), currency.empty() ? "GBP" : currency);
}

// A short word in the accent after a row's name: the item's first tag, its
// offer, or "Sold out".
std::string tag_of(const Json& item) {
  if (flag(item, "sold_out")) return "Sold out";
  for (const Json& t : list(item, "tags"))
    if (t.is_string() && !t.get<std::string>().empty()) return t.get<std::string>();
  if (const auto offer = item.find("offer"); offer != item.end() && offer->is_object())
    return str(*offer, "label");
  return {};
}

struct FullLook {
  Color background, ink, muted, accent, rule;
};

FullLook full_look(const Json& style) {
  FullLook l;
  l.background = hex_at(style, "background", Color::hex(0x111111));
  const float luma = l.background.r * 0.299f + l.background.g * 0.587f + l.background.b * 0.114f;
  const bool light = luma > 0.6f;
  l.ink = hex_at(style, "ink", light ? Color::hex(0x2A1C14) : Color::hex(0xF5F5F7));
  l.muted = hex_at(style, "muted", light ? Color::hex(0x7A6656) : Color::hex(0xA1A1A6));
  l.accent = hex_at(style, "accent", Color::hex(0xFF6A1F));
  l.rule = light ? Color::black(0.14f) : Color::white(0.12f);
  return l;
}

// One typographic row: name, a tag, the price, a hairline under it, and a dot
// in the margin while it is the featured item.
View full_row(const Json& item, const FullLook& l, float h, float size, bool featured, float k) {
  const bool sold = flag(item, "sold_out");
  View name = words(str(item, "name"), size, Weight::semibold, sold ? l.muted : l.ink, Align::start, 1);
  name.style.shrink = true;
  View line{.left = 0,
            .right = 0,
            .top = 0,
            .bottom = 0,
            .axis = Axis::row,
            .gap = 10 * k,
            .align = Place::centre,
            .children = {sold ? struck(std::move(name), l.muted) : std::move(name)}};
  if (const std::string tag = tag_of(item); !tag.empty())
    line.children.push_back(words(upper(tag), size * 0.6f, Weight::semibold, sold ? l.muted : l.accent,
                                  Align::start, 1, size * 0.6f * 0.06f));
  line.children.push_back(spacer());
  line.children.push_back(words(price_of(item), size, Weight::heavy, sold ? l.muted : l.ink, Align::end, 1));
  View row{.width = fill,
           .height = h,
           .axis = Axis::overlay,
           .children = {std::move(line), {.height = 1, .left = 0, .right = 0, .bottom = 0, .fill = l.rule}}};
  if (featured)
    row.children.push_back({.id = "dot-" + id_of(item),
                            .width = 8 * k,
                            .height = 8 * k,
                            .left = -18 * k,
                            .top = h / 2 - 4 * k,
                            .fill = l.accent,
                            .radius = 4 * k,
                            .enter = Enter{.duration = Millis(400), .curve = settle}});
  return row;
}

View full_heading(const std::string& name, const FullLook& l, float k) {
  return {.width = fill,
          .padding = {.bottom = 8 * k},
          .children = {words(upper(name), 15 * k, Weight::heavy, l.accent, Align::start, 1, 15 * k * 0.16f),
                       {.width = fill, .height = 2 * k, .fill = l.ink}}};
}

// Sections split into two columns: the split, in menu order, that leaves the
// taller column shortest (on a tie, fewer sections on the left).
std::vector<std::vector<const Json*>> columns_of(const Json& menu) {
  std::vector<const Json*> sections;
  std::vector<size_t> rows;
  for (const Json& s : list(menu, "sections")) {
    if (!s.is_object() || list(s, "items").empty()) continue;
    sections.push_back(&s);
    rows.push_back(list(s, "items").size() + 2);
  }
  size_t best = sections.size() > 1 ? 1 : sections.size(), tallest = SIZE_MAX;
  for (size_t split = 1; split < sections.size(); ++split) {
    size_t left = 0, right = 0;
    for (size_t i = 0; i < rows.size(); ++i) (i < split ? left : right) += rows[i];
    if (std::max(left, right) < tallest) {
      tallest = std::max(left, right);
      best = split;
    }
  }
  std::vector<std::vector<const Json*>> cols(2);
  for (size_t i = 0; i < sections.size(); ++i) cols[i < best ? 0 : 1].push_back(sections[i]);
  return cols;
}

View full_board(const Json& menu, const Json& style, Vec2 size, Millis shown) {
  const FullLook l = full_look(style);
  const bool portrait = size.y > size.x;
  const float k = portrait ? std::min(size.x / 720, size.y / 1280) : std::min(size.x / 1280, size.y / 720);
  const auto featured = featured_of(menu, style);
  const size_t turn = turn_of(style, featured.size(), shown);
  const std::string up = featured.empty() ? std::string() : featured[turn].id;

  // Row height: the taller column's rows and headings fill the list's height.
  const auto cols = columns_of(menu);
  size_t most = 0;
  for (const auto& col : cols) {
    size_t rows = 0;
    for (const Json* s : col) rows += list(*s, "items").size() + 2;
    most = std::max(most, rows);
  }
  const float list_height = portrait ? 1280 * k - 620 * k : 720 * k - 110 * k;
  const float row_h = std::clamp(list_height / static_cast<float>(std::max<size_t>(most, 1)), 30 * k, 46 * k);
  const float row_size = row_h * 0.52f;

  View columns{.width = fill, .axis = Axis::row, .gap = 44 * k};
  for (const auto& col : cols) {
    View c{.width = fill, .gap = row_h * 0.6f};
    for (const Json* s : col) {
      View section{.width = fill, .children = {full_heading(str(*s, "name"), l, k)}};
      for (const Json& item : list(*s, "items"))
        if (item.is_object())
          section.children.push_back(full_row(item, l, row_h, row_size, id_of(item) == up, k));
      c.children.push_back(std::move(section));
    }
    columns.children.push_back(std::move(c));
  }

  View board{.width = size.x, .height = size.y, .axis = Axis::overlay, .fill = l.background, .clips = true};
  board.children.push_back(
      {.left = 48 * k,
       .top = 40 * k,
       .children = {words(str(menu, "name"), 22 * k, Weight::black, l.ink, Align::start, 1)}});

  if (!featured.empty()) {
    const Json& item = *featured[turn].item;
    const std::string key = std::to_string(turn) + "-" + featured[turn].id;
    const Vec2 stage = portrait ? Vec2{size.x - 60 * k, 350 * k} : Vec2{440 * k, 340 * k};
    View hero{
        .id = "hero-" + key,
        .width = stage.x,
        .height = stage.y,
        .left = portrait ? 30 * k : 20 * k,
        .top = portrait ? 100 * k : 92 * k,
        .align = Place::centre,
        .justify = Place::centre,
        .breathe = 6,
        .enter =
            Enter{.duration = Millis(800), .curve = settle, .from_offset = {0, 60 * k}, .from_scale = 0.92f},
        .children = {photo(image_of(item), stage.x - 40 * k, stage.y - 10 * k, 0, false, Fit::contain)}};
    hero.children[0].clips = false;
    board.children.push_back(std::move(hero));

    View caption{
        .id = "caption-" + key,
        .width = portrait ? size.x - 88 * k : 400 * k,
        .left = 44 * k,
        .top = portrait ? 466 * k : 452 * k,
        .gap = 8 * k,
        .enter =
            Enter{.delay = Millis(150), .duration = Millis(700), .curve = settle, .from_offset = {0, 24 * k}},
        .children = {
            words(str(item, "name"), 44 * k, Weight::black, l.ink, Align::start, 1, -44 * k * 0.04f, 1.05f)}};
    caption.children[0].style.shrink = true;
    caption.children[0].width = fill;
    if (const std::string d = str(item, "description"); !d.empty())
      caption.children.push_back(words(d, 18 * k, Weight::regular, l.muted, Align::start, 2, 0, 1.35f));
    caption.children.push_back(
        words(price_of(item), 76 * k, Weight::black, l.accent, Align::start, 1, -76 * k * 0.05f, 1));
    board.children.push_back(std::move(caption));
  }

  columns.left = portrait ? 44 * k : 490 * k;
  columns.right = 44 * k;
  columns.top = portrait ? 620 * k : 40 * k;
  columns.width = fit;
  board.children.push_back(std::move(columns));
  if (const std::string foot = str(style, "footnote"); !foot.empty())
    board.children.push_back({.left = portrait ? 44 * k : 490 * k,
                              .bottom = 22 * k,
                              .children = {words(foot, 13 * k, Weight::regular, l.muted, Align::start, 1)}});
  return board;
}

// The spot's colours, a scene each: the style's list, else the accent, black
// and yellow, as on the approved board.
std::vector<Color> scene_colours(const Json& style) {
  std::vector<Color> out;
  for (const Json& c : list(style, "scene_colors")) out.push_back(hex_or(c, Color::hex(0x111111)));
  if (out.empty())
    out = {hex_at(style, "accent", Color::hex(0xFF5F1F)), Color::hex(0x111111), Color::hex(0xFFD23F)};
  return out;
}

// A kinetic spot: one featured item a scene. The new colour grows from the
// product over the last scene's, the name sweeps in, the product drops and
// lands, then the price arrives. Transforms and fades only.
View spot_board(const Json& menu, const Json& style, Vec2 size, Millis shown) {
  const auto featured = featured_of(menu, style);
  const bool portrait = size.y > size.x;
  const float k = portrait ? std::min(size.x / 720, size.y / 1280) : std::min(size.x / 1280, size.y / 720);
  const auto colours = scene_colours(style);
  View board{.width = size.x, .height = size.y, .axis = Axis::overlay, .fill = colours.back(), .clips = true};
  if (featured.empty()) return board;
  const size_t turn = turn_of(style, featured.size(), shown);
  const Color now = colours[turn % colours.size()];
  const Color before = colours[(turn + featured.size() - 1) % featured.size() % colours.size()];
  const Color ink = on_accent(now);
  const Json& item = *featured[turn].item;
  const std::string key = std::to_string(turn) + "-" + featured[turn].id;

  // Wide enough to cover the farthest corner from where it grows.
  const Vec2 from{size.x / 2, size.y * 0.6f};
  const float d = 2.1f * std::hypot(std::max(from.x, size.x - from.x), std::max(from.y, size.y - from.y));
  board.children.push_back(
      {.id = "under-" + key, .left = 0, .right = 0, .top = 0, .bottom = 0, .fill = before});
  board.children.push_back(
      {.id = "wipe-" + key,
       .width = d,
       .height = d,
       .left = from.x - d / 2,
       .top = from.y - d / 2,
       .fill = now,
       .radius = d / 2,
       .enter = Enter{.duration = Millis(900), .curve = curves::ease_in_out, .from_scale = 0.01f}});

  board.children.push_back({.left = 56 * k,
                            .top = 50 * k,
                            .children = {words(upper(str(menu, "name")), 22 * k, Weight::semibold, ink,
                                               Align::start, 1, 22 * k * 0.14f)}});

  View word{
      .id = "word-" + key,
      .left = 40 * k,
      .right = 40 * k,
      .top = (portrait ? 120 : 70) * k,
      .enter =
          Enter{.delay = Millis(250), .duration = Millis(900), .curve = settle, .from_offset = {-260 * k, 0}},
      .children = {words(str(item, "name") + ".", (portrait ? 200 : 170) * k, Weight::black, ink,
                         portrait ? Align::centre : Align::start, 1, -0.06f * (portrait ? 200 : 170) * k,
                         1.1f)}};
  word.children[0].style.shrink = true;
  word.children[0].width = fill;
  board.children.push_back(std::move(word));

  const Vec2 box = portrait ? Vec2{size.x - 160 * k, 600 * k} : Vec2{620 * k, 560 * k};
  View product{.id = "product-" + key,
               .width = box.x,
               .height = box.y,
               .left = portrait ? 80 * k : size.x - box.x - 40 * k,
               .top = portrait ? 440 * k : 130 * k,
               .align = Place::centre,
               .justify = Place::centre,
               .enter = Enter{.delay = Millis(450),
                              .duration = Millis(900),
                              .curve = land,
                              .from_offset = {0, -size.y * 0.8f}},
               .children = {photo(image_of(item), box.x, box.y, 0, false, Fit::contain)}};
  product.children[0].clips = false;
  board.children.push_back(std::move(product));

  View price{
      .id = "price-" + key,
      .left = 56 * k,
      .bottom = (portrait ? 60 : 56) * k,
      .gap = 6 * k,
      .enter = Enter{.delay = Millis(900), .duration = Millis(700), .curve = settle, .from_scale = 1.6f},
      .children = {}};
  if (const std::string desc = str(item, "description"); !desc.empty())
    price.children.push_back(words(desc, 24 * k, Weight::medium, ink, Align::start, 2, 0, 1.3f));
  price.children.push_back(words(price_of(item), (portrait ? 120 : 140) * k, Weight::black, ink, Align::start,
                                 1, -0.06f * 130 * k, 0.9f));
  board.children.push_back(std::move(price));
  return board;
}

std::string choice(const Json& style, const char* key, std::initializer_list<const char*> allowed,
                   const std::string& otherwise) {
  const std::string v = str(style, key);
  for (const char* a : allowed) {
    if (v == a) return v;
  }
  return otherwise;
}

}  // namespace

MenuLook menu_look(const Json& raw) {
  const Json style = raw.is_object() ? raw : Json::object();
  const std::string preset = str(style, "preset");
  MenuLook base;
  base.photo = "left";
  base.price = "trailing";
  base.name_style = "plain";
  base.card = "plain";
  if (preset == "deals") {
    base.background = Color::hex(0x141414);
    base.accent = Color::hex(0xF5C518);
    base.ink = Color::hex(0xFFFFFF);
    base.muted = Color::hex(0xC8C8C8);
    base.columns = 3;
    base.photo = "top";
    base.price = "chip";
    base.section = "none";
  } else if (preset == "columns") {
    base.background = Color::hex(0xF4F7F5);
    base.accent = Color::hex(0x1B8F3A);
    base.ink = Color::hex(0x142016);
    base.muted = Color::hex(0x3D4A40);
    base.columns = 2;
    base.section = "bar";
    base.radius = 0;
    base.density = 0.9f;
  } else if (preset == "cards") {
    base.background = Color::hex(0xF6F1E7);
    base.accent = Color::hex(0xF5C518);
    base.ink = Color::hex(0x1A1A1A);
    base.muted = Color::hex(0x5C5346);
    base.columns = 3;
    base.photo = "top";
    base.price = "below";
    base.name_style = "banner";
    base.section = "none";
    base.centered = true;
  } else {
    base.background = Color::hex(0x121214);
    base.accent = Color::hex(0xFFB020);
    base.ink = Color::hex(0xFFFFFF);
    base.muted = Color::white(0xB3 / 255.0f);
    base.section = "text";
  }
  base.card_color = base.background;
  base.nutrition = base.section == "text" || base.section == "bar";

  MenuLook look = base;
  const float columns = num(style, "columns", 0);
  if (columns > 0) look.columns = std::clamp(static_cast<int>(std::lround(columns)), 1, 3);
  look.background = hex_at(style, "background", base.background);
  look.accent = hex_at(style, "accent", base.accent);
  look.ink = hex_at(style, "ink", base.ink);
  look.muted = hex_at(style, "muted", base.muted);
  look.card_color = hex_at(style, "card_color", base.card_color);
  look.photo = choice(style, "photo", {"left", "top", "circle", "wide", "none", "cutout"}, base.photo);
  look.price = choice(style, "price", {"trailing", "chip", "banner", "below"}, base.price);
  look.name_style = choice(style, "name_style", {"plain", "banner", "upper"}, base.name_style);
  look.card = choice(style, "card", {"plain", "filled", "outline"}, base.card);
  const std::string radius = str(style, "radius");
  if (radius == "sharp") look.radius = 0;
  if (radius == "round") look.radius = 28;
  if (radius == "soft") look.radius = 12;
  const std::string density = str(style, "density");
  if (density == "compact") look.density = 0.85f;
  if (density == "roomy") look.density = 1.2f;
  if (density == "regular") look.density = 1;
  look.section = choice(style, "section", {"text", "bar", "pill", "none"}, base.section);
  const auto align = style.find("align");
  look.centered =
      str(style, "align") == "center" || ((align == style.end() || align->is_null()) && base.centered);
  if (const auto it = style.find("show_photos"); it != style.end() && it->is_boolean()) look.photos = *it;
  if (const auto it = style.find("show_description"); it != style.end() && it->is_boolean())
    look.description = *it;
  if (const auto it = style.find("show_nutrition"); it != style.end() && it->is_boolean())
    look.nutrition = *it;
  look.pad = positive(style, "pad", 28);
  look.gap = positive(style, "gap", 16);
  look.name_size = positive(style, "name_size", 22);
  look.price_size = positive(style, "price_size", 0);
  look.body_size = positive(style, "body_size", 15);
  look.weight = weight_of(style, "weight");
  look.tracking = num(style, "tracking", 0);
  return look;
}

std::string money(int cents_in, const std::string& currency) {
  char amount[32];
  std::snprintf(amount, sizeof amount, "%.2f", cents_in / 100.0);
  if (currency == "GBP") return std::string("£") + amount;
  if (currency == "USD") return std::string("$") + amount;
  if (currency == "EUR") return std::string("€") + amount;
  return std::string(amount) + " " + currency;
}

std::optional<int> sale_price(const Json& item) {
  const auto offer = item.find("offer");
  if (offer == item.end() || !offer->is_object()) return std::nullopt;
  const auto amount = offer->find("amount");
  if (amount == offer->end() || !amount->is_number()) return std::nullopt;
  const int price = cents(item, "price_cents");
  const long off = std::lround(amount->get<double>());
  const std::string kind = str(*offer, "kind");
  if (kind == "percent")
    return static_cast<int>(std::lround(static_cast<double>(price * (100 - off)) / 100.0));
  if (kind == "amount") return static_cast<int>(std::max(0L, price - off));
  return std::nullopt;
}

View menu_board(const Json& menu, Vec2 size, Millis shown) {
  const Json& style = menu.contains("style") && menu["style"].is_object() ? menu["style"] : Json::object();
  if (str(style, "preset") == "full") return full_board(menu, style, size, shown);
  if (str(style, "preset") == "spot") return spot_board(menu, style, size, shown);
  const MenuLook look = menu_look(menu.value("style", Json::object()));
  const Json& elements = elements_of(menu);
  if (!elements.empty()) return designed_board(menu, look, elements, size, shown);
  return listed_board(menu, look, size);
}

std::string menu_pages_key(const Json& menu, Millis shown) {
  const auto style = menu.find("style");
  if (style != menu.end() && style->is_object()) {
    const std::string preset = str(*style, "preset");
    if (preset == "full" || preset == "spot")
      return preset + std::to_string(turn_of(*style, featured_of(menu, *style).size(), shown));
  }
  std::string key;
  for (const Json& el : elements_of(menu)) {
    if (el.is_object() && str(el, "kind") == "products") {
      const Pages p = pages_of(el, menu, shown, false);
      key += std::to_string(p.page) + (p.leaving ? "~," : ",");
    }
  }
  return key;
}

}  // namespace nexiq
