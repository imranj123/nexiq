#include "content/menu_board.h"

#include <gtest/gtest.h>

#include <cmath>

#include "content/layout.h"
#include "core/assets.h"
#include "media/images.h"
#include "motion/animator.h"
#include "platform/display.h"
#include "render/target.h"
#include "ui/compositor.h"

namespace nexiq {
namespace {

void words_in(const View& v, std::vector<std::string>& out) {
  if (!v.text.empty()) out.push_back(v.text);
  for (const View& c : v.children) words_in(c, out);
}

std::vector<std::string> words_of(const View& v) {
  std::vector<std::string> out;
  words_in(v, out);
  return out;
}

bool has(const std::vector<std::string>& words, const std::string& w) {
  return std::ranges::find(words, w) != words.end();
}

const Json& fixture(const std::string& name) { return screens().find("menu")->fixtures.at(name); }

TEST(MenuBoard, ASoldOutItemStaysOnTheBoard) {
  const Json menu{{"name", "Lunch"},
                  {"sections",
                   {{{"name", "Mains"},
                     {"items",
                      {{{"name", "Burger"},
                        {"price_cents", 899},
                        {"currency", "GBP"},
                        {"sold_out", true},
                        {"offer", {{"label", "Lunch"}, {"kind", "percent"}, {"amount", 10}}}}}}}}}};
  const auto words = words_of(menu_board(menu, {1280, 720}, Millis(0)));
  EXPECT_TRUE(has(words, "Burger"));
  EXPECT_TRUE(has(words, "Sold out"));
  EXPECT_EQ(std::ranges::count(words, "Lunch"), 2) << "the board's name and the offer";
  EXPECT_TRUE(has(words, "£8.09"));
}

TEST(MenuBoard, PricesAndOffers) {
  EXPECT_EQ(money(420, "GBP"), "£4.20");
  EXPECT_EQ(money(1999, "USD"), "$19.99");
  EXPECT_EQ(money(5, "EUR"), "€0.05");
  EXPECT_EQ(money(1000, "JPY"), "10.00 JPY");
  EXPECT_EQ(sale_price({{"price_cents", 899}, {"offer", {{"kind", "percent"}, {"amount", 10}}}}), 809);
  EXPECT_EQ(sale_price({{"price_cents", 300}, {"offer", {{"kind", "amount"}, {"amount", 500}}}}), 0);
  EXPECT_EQ(sale_price({{"price_cents", 300}, {"offer", {{"label", "New"}}}}), std::nullopt);
  EXPECT_EQ(sale_price({{"price_cents", 300}}), std::nullopt);
}

TEST(MenuBoard, LooksStartFromAPresetAndTakeTheStyle) {
  const MenuLook cards = menu_look({{"preset", "cards"}});
  EXPECT_EQ(cards.name_style, "banner");
  EXPECT_TRUE(cards.centered);
  EXPECT_EQ(cards.columns, 3);
  const MenuLook list = menu_look(Json());
  EXPECT_EQ(list.section, "text");
  EXPECT_TRUE(list.nutrition);
  const MenuLook styled = menu_look({{"preset", "deals"},
                                     {"columns", 5},
                                     {"accent", "#112233"},
                                     {"photo", "sideways"},
                                     {"radius", "round"},
                                     {"align", "center"},
                                     {"show_photos", false}});
  EXPECT_EQ(styled.columns, 3);
  EXPECT_NEAR(styled.accent.r, 0x11 / 255.0f, 1e-4);
  EXPECT_EQ(styled.photo, "top") << "an unknown choice keeps the preset's";
  EXPECT_EQ(styled.radius, 28);
  EXPECT_TRUE(styled.centered);
  EXPECT_FALSE(styled.photos);
}

// menu_board_design.png at 1920x1080, here at 1280x720: the same boxes.
TEST(MenuBoard, ADesignedBoardPlacesItsPiecesAsTheGoldenDoes) {
  Fonts fonts(assets_dir());
  const View board = menu_board(fixture("default")["menu"], {1280, 720}, Millis(0));
  const Placed placed = lay_out(board, {1280, 720}, fonts);
  std::map<std::string, Rect> at;
  for (size_t i = 0; i < board.children.size(); ++i) at[board.children[i].id] = placed.children[i].frame;
  const auto near = [](Rect r, Rect want) {
    return std::abs(r.x - want.x) < 0.5f && std::abs(r.y - want.y) < 0.5f &&
           std::abs(r.width - want.width) < 0.5f && std::abs(r.height - want.height) < 0.5f;
  };
  EXPECT_TRUE(near(at["element:bar"], {0, 144, 1280, 50.4f}));
  EXPECT_TRUE(near(at["element:card"], {844.8f, 216, 358.4f, 460.8f}));
  EXPECT_TRUE(near(at["element:t"], {64, 36, 768, 86.4f}));
  const auto words = words_of(board);
  EXPECT_TRUE(has(words, "Today's specials"));
  EXPECT_TRUE(has(words, "Croissant"));
  EXPECT_GE(std::ranges::count(words, "Flat white"), 2) << "in the list and on the card";
}

TEST(MenuBoard, PagedProductsTurnTheirPagesWithTime) {
  const Json menu = fixture("paged")["menu"];
  const auto page = [&](long ms) { return words_of(menu_board(menu, {1280, 720}, Millis(ms))); };
  EXPECT_TRUE(has(page(0), "Flat white"));
  EXPECT_FALSE(has(page(0), "Mocha"));
  EXPECT_TRUE(has(page(6000), "Mocha"));
  EXPECT_TRUE(has(page(12000), "Pain au chocolat"));
  EXPECT_TRUE(has(page(18000), "Flat white")) << "and round again";
  EXPECT_EQ(menu_pages_key(menu, Millis(1000)), menu_pages_key(menu, Millis(5000)));
  EXPECT_NE(menu_pages_key(menu, Millis(5000)), menu_pages_key(menu, Millis(6000)));
}

TEST(MenuBoard, PicturesComeFromCachedAssets) {
  const Json menu{
      {"sections",
       {{{"items", {{{"name", "Tea"}, {"media_id", "a1"}}, {{"name", "Pie"}, {"media_id", "a2"}}}}}}},
      {"style", {{"elements", {{{"kind", "image"}, {"media_id", "a1"}}}}}}};
  const auto p =
      Json{{"layouts",
            {{"ly", {{"zones", {{{"id", "z"}, {"content", {{"kind", "widget"}, {"ref", "m"}}}}}}}}}},
           {"widgets", {{"m", {{"type", "menu"}, {"config", {{"menu", menu}}}}}}},
           {"assets",
            {{"a1", {{"kind", "image"}, {"path", "/c/a1.jpg"}, {"cached", true}}},
             {"a2", {{"kind", "image"}, {"path", "/c/a2.jpg"}, {"cached", false}}}}}}
          .get<ContentProgram>();
  const Json zones = expand_layout(p.layouts.at("ly"), p)["zones"];
  const Json& m = zones[0]["widget"]["config"]["menu"];
  EXPECT_EQ(m["sections"][0]["items"][0]["image_path"], "/c/a1.jpg");
  EXPECT_FALSE(m["sections"][0]["items"][1].contains("image_path")) << "not cached yet";
  EXPECT_EQ(m["style"]["elements"][0]["image_path"], "/c/a1.jpg");
}

const View* child(const View& v, const std::string& id) {
  for (const View& c : v.children) {
    if (c.id == id) return &c;
  }
  return nullptr;
}

TEST(MenuBoard, PiecesArriveAsTheDesignerSet) {
  Json menu = fixture("default")["menu"];
  Json& title = menu["style"]["elements"][0];
  title["enter"] = "rise";
  title["delay"] = 200;
  title["duration"] = 20;
  title["ease"] = "linear";
  menu["style"]["elements"][1]["enter"] = "pop";
  const View board = menu_board(menu, {1280, 720}, Millis(0));
  const View* t = child(board, "element:t");
  ASSERT_TRUE(t && t->enter);
  EXPECT_EQ(t->enter->delay, Millis(200));
  EXPECT_EQ(t->enter->duration, Millis(80)) << "at least 80 ms";
  EXPECT_NEAR(t->enter->from_offset.y, 28 / 1.5f, 1e-3);
  EXPECT_EQ(child(board, "element:b")->enter->from_scale, 0.86f);
  EXPECT_FALSE(child(board, "element:bar")->enter) << "none: it is simply there";
}

TEST(MenuBoard, ANewPageArrivesAsTheOldOneLeaves) {
  const Json menu = fixture("paged")["menu"];
  const auto pages = [&](long ms) {
    const View board = menu_board(menu, {1280, 720}, Millis(ms));
    const View* list = child(board, "element:list");
    std::vector<std::pair<std::string, float>> out;
    for (const View& c : list->children) out.emplace_back(c.id, c.opacity);
    return out;
  };
  using Pages = std::vector<std::pair<std::string, float>>;
  EXPECT_EQ(pages(3000), (Pages{{"page:0", 1.0f}}));
  EXPECT_EQ(pages(6100), (Pages{{"page:0", 0.0f}, {"page:1", 1.0f}}));
  EXPECT_EQ(pages(6500), (Pages{{"page:1", 1.0f}}));
  const View board = menu_board(menu, {1280, 720}, Millis(6100));
  EXPECT_TRUE(child(board, "element:list")->children[1].enter) << "the new page arrives";
  const View first = menu_board(menu, {1280, 720}, Millis(0));
  EXPECT_FALSE(child(first, "element:list")->children[0].enter) << "the first page is simply there";
  EXPECT_NE(menu_pages_key(menu, Millis(6100)), menu_pages_key(menu, Millis(6500)))
      << "drawn again once the old page has gone";
}

TEST(Tree, ANodeArrivesTheFirstTimeOnly) {
  Fonts fonts(assets_dir());
  Images images(1u << 20);
  Icons icons(assets_dir() / "icons");
  Animator animator;
  Layer root;
  root.set_frame({0, 0, 400, 300});
  Tree tree(root, fonts, images, icons);
  tree.set_animator(&animator);
  const auto view = [](float y) {
    return View{.width = 400,
                .height = 300,
                .axis = Axis::overlay,
                .children = {{.id = "piece",
                              .width = 100,
                              .height = 50,
                              .left = 20,
                              .top = y,
                              .enter = Enter{.duration = Millis(100), .from_offset = {0, 30}}}}};
  };
  auto now = Animator::Clock::now();
  animator.tick(now);
  tree.show(view(40), {400, 300}, &animator);
  Layer* piece = tree.find("piece");
  ASSERT_TRUE(piece);
  EXPECT_EQ(piece->get(Property::opacity), 0);
  EXPECT_EQ(piece->get(Property::y), 70) << "below where it lands";
  animator.tick(now += Millis(16));
  animator.tick(now += Millis(200));
  EXPECT_EQ(piece->get(Property::opacity), 1);
  EXPECT_EQ(piece->get(Property::y), 40);
  tree.show(view(40), {400, 300}, &animator);
  EXPECT_EQ(piece->get(Property::opacity), 1) << "drawn again, it does not arrive again";
}

const View* with_id(const View& v, const std::string& prefix) {
  if (v.id.rfind(prefix, 0) == 0) return &v;
  for (const View& c : v.children)
    if (const View* found = with_id(c, prefix)) return found;
  return nullptr;
}

const Json& menu_of(const std::string& name) { return fixture(name).at("menu"); }

TEST(FullMenu, ListsEveryItemAndFeaturesTheStylesItemsInTurn) {
  const Json menu = menu_of("full");
  const View first = menu_board(menu, {1280, 720}, Millis(0));
  const auto words = words_of(first);
  for (const char* name : {"The Classic", "Kids Burger", "Slaw", "Still Water"})
    EXPECT_TRUE(has(words, name)) << name;
  EXPECT_EQ(std::ranges::count(words, "The Smokehouse"), 2) << "its row and the featured caption";
  EXPECT_TRUE(has(words, "£8.99"));
  ASSERT_NE(with_id(first, "dot-b2"), nullptr) << "the dot marks the featured row";
  EXPECT_EQ(with_id(first, "dot-b1"), nullptr);

  const View second = menu_board(menu, {1280, 720}, Millis(6000));
  EXPECT_EQ(std::ranges::count(words_of(second), "The Classic"), 2);
  ASSERT_NE(with_id(second, "dot-b1"), nullptr);
  EXPECT_EQ(with_id(second, "dot-b2"), nullptr);
  ASSERT_NE(with_id(second, "hero-1-b1"), nullptr) << "a new id, so the hero arrives again";
  EXPECT_TRUE(with_id(second, "hero-1-b1")->enter.has_value());
}

TEST(FullMenu, RedrawsOnlyWhenTheFeaturedItemTurns) {
  const Json menu = menu_of("full");
  EXPECT_EQ(menu_pages_key(menu, Millis(0)), menu_pages_key(menu, Millis(5999)));
  EXPECT_NE(menu_pages_key(menu, Millis(5999)), menu_pages_key(menu, Millis(6000)));
  EXPECT_EQ(menu_pages_key(menu, Millis(0)), menu_pages_key(menu, Millis(18000)))
      << "three items, then round again";
}

TEST(FullMenu, WithoutAListItFeaturesTheFirstPicturedItemsOnSale) {
  Json menu = menu_of("full");
  menu["style"].erase("featured");
  menu["sections"][0]["items"][1]["sold_out"] = true;  // The Smokehouse
  const View board = menu_board(menu, {1280, 720}, Millis(0));
  EXPECT_NE(with_id(board, "dot-b1"), nullptr) << "The Classic: pictured and on sale";
  EXPECT_EQ(menu_pages_key(menu, Millis(6000)), "full1") << "the loaded fries next; no third";
  EXPECT_EQ(menu_pages_key(menu, Millis(12000)), "full0");
}

TEST(FullMenu, SplitsSectionsSoTheTallerColumnIsShortest) {
  const View board = menu_board(menu_of("full"), {1280, 720}, Millis(0));
  const auto words = words_of(board);
  const auto at = [&](const char* w) { return std::ranges::find(words, w) - words.begin(); };
  EXPECT_LT(at("BURGERS"), at("SIDES"));
  EXPECT_LT(at("SIDES"), at("DRINKS & SHAKES"));
  EXPECT_TRUE(has(words, "SOLD OUT"));
}

TEST(FullMenu, AMenuWithNothingToFeatureStillListsItsItems) {
  const Json menu = Json::parse(R"({"name": "Plain", "style": {"preset": "full"},
    "sections": [{"name": "Mains", "items": [{"name": "Soup", "price_cents": 450}]}]})");
  const View board = menu_board(menu, {1280, 720}, Millis(0));
  EXPECT_TRUE(has(words_of(board), "Soup"));
  EXPECT_EQ(with_id(board, "hero-"), nullptr);
}

TEST(Spot, EachSceneShowsOneItemAndArrivesInOrder) {
  const Json menu = menu_of("spot");
  const View first = menu_board(menu, {1280, 720}, Millis(0));
  const auto words = words_of(first);
  EXPECT_TRUE(has(words, "Fudge."));
  EXPECT_FALSE(has(words, "Berry."));
  EXPECT_TRUE(has(words, "£3.49"));
  const View* wipe = with_id(first, "wipe-0");
  const View* product = with_id(first, "product-0");
  const View* cost = with_id(first, "price-0");
  ASSERT_TRUE(wipe && product && cost);
  EXPECT_LT(wipe->enter->delay, product->enter->delay) << "the colour first";
  EXPECT_LT(product->enter->delay, cost->enter->delay) << "the price last";
  EXPECT_FLOAT_EQ(wipe->fill.r, Color::hex(0x4A2C1D).r);

  const View second = menu_board(menu, {1280, 720}, Millis(5000));
  EXPECT_TRUE(has(words_of(second), "Berry."));
  ASSERT_NE(with_id(second, "under-1"), nullptr);
  EXPECT_FLOAT_EQ(with_id(second, "under-1")->fill.r, Color::hex(0x4A2C1D).r)
      << "the last colour stays under the new one";
}

TEST(Spot, TheWipeCoversTheWholeBoard) {
  for (const Vec2 size : {Vec2{1280, 720}, Vec2{405, 720}}) {
    const View board = menu_board(menu_of("spot"), size, Millis(0));
    const View* wipe = with_id(board, "wipe-0");
    ASSERT_NE(wipe, nullptr);
    const float r = wipe->width / 2, cx = *wipe->left + r, cy = *wipe->top + r;
    for (const Vec2 corner : {Vec2{0, 0}, Vec2{size.x, 0}, Vec2{0, size.y}, Vec2{size.x, size.y}})
      EXPECT_LT(std::hypot(corner.x - cx, corner.y - cy), r) << size.x << "x" << size.y;
  }
}

#if defined(NEXIQ_HEADLESS)
// menu_board_paint.png: a gradient from the top, a white edge and a shadow.
TEST(MenuBoard, ABoardShapePaintsItsGradientAndEdge) {
  auto display = open_display(Backend::headless, {16, 16});
  Fonts fonts(assets_dir());
  Images images(8u << 20);
  Icons icons(assets_dir() / "icons");
  std::vector<uint8_t> px(1280 * 720 * 4);
  {
    Layer root;
    root.set_frame({0, 0, 1280, 720});
    Tree tree(root, fonts, images, icons);
    tree.show(menu_board(fixture("paint")["menu"], {1280, 720}, Millis(0)), {1280, 720});
    auto compositor = std::make_unique<Compositor>();
    Target target;
    target.begin({1280, 720});
    compositor->draw(root, {1280, 720}, target.framebuffer());
    glReadPixels(0, 0, 1280, 720, GL_RGBA, GL_UNSIGNED_BYTE, px.data());
    compositor.reset();
  }
  const auto at = [&](int x, int y) { return &px[(static_cast<size_t>(719 - y) * 1280 + x) * 4]; };
  EXPECT_NEAR(at(512, 150)[0], 0xf5, 12) << "orange at the top";
  EXPECT_NEAR(at(512, 425)[2], 0x3f, 14) << "wine at the bottom";
  uint8_t edge = 0;
  for (int x = 254; x <= 259; ++x) edge = std::max(edge, at(x, 288)[1]);
  EXPECT_GT(edge, 220) << "the white edge";
  EXPECT_NEAR(at(100, 600)[0], 0x12, 3) << "the board";
}
#endif

}  // namespace
}  // namespace nexiq
