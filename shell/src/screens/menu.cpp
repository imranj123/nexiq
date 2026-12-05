#include "content/menu_board.h"
#include "ui/screens.h"

// A menu board full screen, as a layout's menu zone draws it. The fixtures are
// OS 0's golden boards (player/test/menu_board_design_test.dart) and each preset.
namespace nexiq {
namespace {

Json piece(const std::string& id, const std::string& kind, const Json& extra) {
  Json p{{"id", id}, {"kind", kind}, {"x", 5},     {"y", 5},
         {"w", 20},  {"h", 12},      {"size", 28}, {"enter", "none"}};
  p.update(extra);
  return p;
}

Json part(const std::string& id, const std::string& kind, const Json& extra) {
  Json p{{"id", id}, {"kind", kind}, {"x", 0}, {"y", 0}, {"w", 100}, {"h", 100}, {"align", "start"}};
  p.update(extra);
  return p;
}

Json item(const std::string& id, const std::string& name, int cents, const Json& extra = Json::object()) {
  Json i{{"id", id}, {"product_id", id}, {"name", name}, {"price_cents", cents}, {"currency", "GBP"}};
  i.update(extra);
  return i;
}

Json lunch() {
  return {{"name", "Lunch"},
          {"sections",
           {{{"name", "Coffee"},
             {"items",
              {item("p1", "Flat white", 420, {{"description", "Double shot, steamed milk"}}),
               item("p2", "Latte", 450,
                    {{"offer", {{"label", "Happy hour"}, {"kind", "percent"}, {"amount", 20}}}}),
               item("p3", "Mocha", 490, {{"sold_out", true}})}}},
            {{"name", "Bakery"},
             {"items",
              {item("p4", "Croissant", 310, {{"calories", 231}, {"allergens", {"Gluten", "Milk"}}}),
               item("p5", "Pain au chocolat", 340, {{"compare_at_cents", 380}})}}}}}};
}

Json designed() {
  Json menu = lunch();
  menu["style"] = {
      {"preset", "list"},
      {"elements",
       {piece("t", "text",
              {{"x", 5}, {"y", 5}, {"w", 60}, {"h", 12}, {"text", "Today's specials"}, {"size", 64}}),
        piece("b", "badge", {{"x", 75}, {"y", 6}, {"w", 18}, {"h", 9}, {"text", "NEW"}, {"size", 36}}),
        piece("bar", "bar", {{"x", 0}, {"y", 20}, {"w", 100}, {"h", 7}, {"text", "COFFEE"}, {"size", 32}}),
        piece("list", "products", {{"x", 5}, {"y", 30}, {"w", 55}, {"h", 64}}),
        piece("card", "product",
              {{"x", 66},
               {"y", 30},
               {"w", 28},
               {"h", 64},
               {"product_id", "p1"},
               {"parts",
                {part("bg", "shape", {{"shape", "round"}, {"color", "#f5a623"}}),
                 part("name", "text",
                      {{"field", "name"}, {"x", 8}, {"y", 60}, {"w", 84}, {"h", 14}, {"size", 36}}),
                 part("price", "text",
                      {{"field", "price"}, {"x", 8}, {"y", 76}, {"w", 50}, {"h", 12}, {"size", 30}})}}})}}};
  return {{"menu", menu}};
}

Json painted() {
  Json menu = lunch();
  menu["style"] = {{"preset", "list"},
                   {"elements",
                    {piece("s", "shape",
                           {{"x", 20},
                            {"y", 20},
                            {"w", 40},
                            {"h", 40},
                            {"shape", "round"},
                            {"color", "#f5a623"},
                            {"fill_to", "#8b1e3f"},
                            {"fill_angle", 90},
                            {"radius", 12},
                            {"stroke", "#ffffff"},
                            {"stroke_width", 2},
                            {"shadow", {{"x", 4}, {"y", 8}, {"blur", 16}, {"color", "#00000080"}}}})}}};
  return {{"menu", menu}};
}

Json preset(const std::string& name) {
  Json menu = lunch();
  menu["style"] = {{"preset", name}};
  return {{"menu", menu}};
}

Json paged() {
  Json menu = lunch();
  menu["style"] = {
      {"elements",
       {piece("list", "products",
              {{"x", 5}, {"y", 10}, {"w", 90}, {"h", 80}, {"page_size", 2}, {"page_every", 6}})}}};
  return {{"menu", menu}, {"shown_ms", 7000}};
}

std::string sample(const std::string& name) {
  return std::string(NEXIQ_SAMPLE_DIR) + "/menu/" + name + ".webp";
}

Json pictured(const std::string& id, const std::string& name, int cents, const std::string& picture,
              const std::string& description, Json extra = Json::object()) {
  extra["image_path"] = sample(picture);
  extra["description"] = description;
  return item(id, name, cents, extra);
}

// The approved full menu (design canvas, Round 5, board 5).
Json burgers() {
  return {
      {"name", "Ember & Bun"},
      {"sections",
       {{{"name", "Burgers"},
         {"items",
          {pictured("b1", "The Classic", 649, "burger-plate", "Beef, cheddar, pickles. Shown as a meal"),
           pictured("b2", "The Smokehouse", 899, "bacon-burger",
                    "Smoked bacon, onion jam, house cheese sauce", {{"tags", {"New"}}}),
           item("b3", "Double Smash", 749), item("b4", "Crispy Chicken", 699),
           item("b5", "Hot Honey Chicken", 729, {{"tags", {"Hot"}}}),
           item("b6", "Halloumi & Pepper", 679, {{"tags", {"V"}}}), item("b7", "Kids Burger", 449)}}},
        {{"name", "Sides"},
         {"items",
          {item("s1", "Fries", 249),
           pictured("s2", "Loaded Fries", 429, "fries-wire", "Chilli salt, spring onion, smoky mayo"),
           item("s3", "Wings × 6", 599), item("s4", "Onion Rings", 299),
           item("s5", "Mac Bites", 349, {{"sold_out", true}}), item("s6", "Slaw", 199, {{"tags", {"V"}}})}}},
        {{"name", "Drinks & shakes"},
         {"items",
          {item("d1", "Cola", 199), item("d2", "Lemonade", 229), item("d3", "Iced Latte", 299),
           item("d4", "Fudge Shake", 349), item("d5", "Berry Shake", 349), item("d6", "Orange Juice", 199),
           item("d7", "Still Water", 129)}}}}}};
}

Json full(Millis shown) {
  Json menu = burgers();
  menu["style"] = {
      {"preset", "full"},
      {"accent", "#FF6A1F"},
      {"featured", {"b2", "b1", "s2"}},
      {"footnote", "V vegetarian · Adults need around 2,000 kcal a day · Ask us about allergens"}};
  return {{"menu", menu}, {"shown_ms", shown.count()}};
}

Json cafe() {
  Json menu{{"name", "Halden"},
            {"sections",
             {{{"name", "Coffee"},
               {"items",
                {item("c1", "Espresso", 220), item("c2", "Cortado", 290),
                 pictured("c3", "Flat White", 320, "cappuccino-top", "Double ristretto, silky whole milk"),
                 item("c4", "Cappuccino", 310), item("c5", "Latte", 320), item("c6", "Mocha", 350)}}},
              {{"name", "Bakery & brunch"},
               {"items",
                {pictured("k1", "Butter Croissant", 260, "croissant", "Laminated in-house, baked from 7:00"),
                 item("k2", "Pain au Chocolat", 290), item("k3", "Cinnamon Bun", 320),
                 item("k4", "Banana Bread", 300)}}}}}};
  menu["style"] = {{"preset", "full"}, {"background", "#F3E9DC"}, {"accent", "#8A4B22"}};
  return {{"menu", menu}};
}

// The approved kinetic spot (design canvas, Round 5, boards 1 and 4).
Json spot(Millis shown, bool portrait) {
  Json menu{{"name", "Ember & Bun"},
            {"sections",
             {{{"name", "Shakes"},
               {"items",
                {pictured("f1", "Fudge", 349, "choc-shake", "Dark chocolate, fudge ripple"),
                 pictured("f2", "Berry", 349, "smoothie", "Strawberries blended thick"),
                 pictured("f3", "Iced", 349, "iced-splash", "Iced latte, shaken over ice")}}}}}};
  menu["style"] = {{"preset", "spot"}, {"cycle", 5}, {"scene_colors", {"#4A2C1D", "#E8436A", "#2F5FA8"}}};
  Json state{{"menu", menu}, {"shown_ms", shown.count()}};
  if (portrait) state["size"] = {405, 720};  // design pixels are 720 to the height
  return state;
}

View board(const Json& s) {
  Vec2 size{1280, 720};
  if (const auto it = s.find("size"); it != s.end() && it->is_array() && it->size() == 2)
    size = {(*it)[0].get<float>(), (*it)[1].get<float>()};
  return menu_board(s.value("menu", Json::object()), size, Millis(s.value("shown_ms", 0)));
}

}  // namespace

Screen menu_screen() {
  return {"menu",
          board,
          {{"default", designed()},
           {"paint", painted()},
           {"list", preset("list")},
           {"cards", preset("cards")},
           {"deals", preset("deals")},
           {"columns", preset("columns")},
           {"paged", paged()},
           {"full", full(Millis(2000))},
           {"full-second", full(Millis(8000))},
           {"full-light", cafe()},
           {"spot", spot(Millis(2500), false)},
           {"spot-portrait", spot(Millis(7500), true)}}};
}

}  // namespace nexiq
