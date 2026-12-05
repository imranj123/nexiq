#include "ui/focus.h"

#include <gtest/gtest.h>

#include "core/assets.h"
#include "input/keys.h"
#include "media/images.h"
#include "ui/view.h"

namespace nexiq {
namespace {

std::vector<Focusable> grid(int columns, int rows, const std::string& group = {}) {
  std::vector<Focusable> items;
  for (int r = 0; r < rows; ++r) {
    for (int c = 0; c < columns; ++c) {
      items.push_back({std::to_string(r) + std::to_string(c),
                       {static_cast<float>(c) * 220, static_cast<float>(r) * 140, 200, 120},
                       group});
    }
  }
  return items;
}

TEST(Focus, MovesThroughAGrid) {
  const auto items = grid(3, 3);
  Focus f;
  f.update(items);
  EXPECT_EQ(f.current(), "00");
  EXPECT_TRUE(f.move(Key::right, items));
  EXPECT_EQ(f.current(), "01");
  f.move(Key::down, items);
  EXPECT_EQ(f.current(), "11");
  f.move(Key::down, items);
  f.move(Key::left, items);
  EXPECT_EQ(f.current(), "20");
}

TEST(Focus, StopsAtTheEdge) {
  const auto items = grid(3, 1);
  Focus f;
  f.update(items);
  EXPECT_FALSE(f.move(Key::left, items));
  EXPECT_FALSE(f.move(Key::up, items));
  EXPECT_EQ(f.current(), "00");
  EXPECT_FALSE(f.move(Key::select, items)) << "only arrows move focus";
}

TEST(Focus, AListAndARow) {
  std::vector<Focusable> list;
  for (int i = 0; i < 5; ++i)
    list.push_back({"row" + std::to_string(i), {100, static_cast<float>(i) * 60, 600, 52}});
  Focus f;
  f.update(list);
  for (int i = 0; i < 4; ++i) f.move(Key::down, list);
  EXPECT_EQ(f.current(), "row4");
  EXPECT_FALSE(f.move(Key::right, list));
}

TEST(Focus, PrefersWhatIsInLine) {
  const std::vector<Focusable> items{
      {"here", {0, 300, 100, 100}}, {"in-line", {600, 300, 100, 100}}, {"near-but-off", {200, 0, 100, 100}}};
  Focus f;
  f.update(items);
  f.move(Key::right, items);
  EXPECT_EQ(f.current(), "in-line");
}

TEST(Focus, UnreachableItemsAreNeverChosen) {
  const std::vector<Focusable> items{{"a", {0, 0, 100, 100}}, {"b", {0, 200, 100, 100}}};
  Focus f;
  f.update(items);
  EXPECT_FALSE(f.move(Key::right, items));
  EXPECT_EQ(f.current(), "a");
}

TEST(Focus, ARowRemembersItsLastItem) {
  auto items = grid(4, 1, "top");
  auto shelf = grid(4, 1, "shelf");
  for (auto& s : shelf) {
    s.id = "s" + s.id;
    s.bounds.y += 300;
  }
  items.insert(items.end(), shelf.begin(), shelf.end());
  Focus f;
  f.update(items);
  f.move(Key::right, items);
  f.move(Key::right, items);
  EXPECT_EQ(f.current(), "02");
  f.move(Key::down, items);
  EXPECT_EQ(f.current(), "s02");
  f.move(Key::left, items);
  f.move(Key::left, items);
  EXPECT_EQ(f.current(), "s00");
  f.move(Key::up, items);
  EXPECT_EQ(f.current(), "02") << "back to the row's last item, not the one above";
}

TEST(Focus, KeepsItsItemAcrossRendersAndFallsBack) {
  auto items = grid(3, 1);
  Focus f;
  f.update(items);
  f.set("02", items);
  f.update(items);
  EXPECT_EQ(f.current(), "02");
  items.pop_back();
  f.update(items);
  EXPECT_EQ(f.current(), "00");
}

TEST(Keys, NamesAndCodes) {
  EXPECT_EQ(key_named("ok"), Key::select);
  EXPECT_EQ(key_named("settings"), Key::menu);
  EXPECT_FALSE(key_named("volume"));
  EXPECT_EQ(key_for_code(103), Key::up);
  EXPECT_EQ(key_for_code(352), Key::select);
  EXPECT_EQ(key_for_code(158), Key::back);
  EXPECT_FALSE(key_for_code(30)) << "letters are not remote keys";
  for (const Key k : {Key::up, Key::select, Key::home}) EXPECT_EQ(key_named(name_of(k)), k);
}

TEST(Focus, TheTreeReportsFocusablesOnScreen) {
  Layer host;
  Images images(1 << 20);
  static Fonts fonts(assets_dir());
  Icons icons(assets_dir() / "icons");
  Tree tree(host, fonts, images, icons);
  tree.show({.width = fill,
             .height = fill,
             .axis = Axis::row,
             .gap = 20,
             .padding = Insets::all(40),
             .children = {{.id = "a", .focusable = true, .width = 100, .height = 50},
                          {.id = "b", .focusable = true, .group = "g", .width = 100, .height = 50},
                          {.id = "c", .width = 100, .height = 50}}},
            {1280, 720});
  const auto& f = tree.focusables();
  ASSERT_EQ(f.size(), 2u);
  EXPECT_EQ(f[1].id, "b");
  EXPECT_EQ(f[1].bounds.x, 160);
  EXPECT_EQ(f[1].bounds.y, 40);
  EXPECT_EQ(f[1].group, "g");
}

}  // namespace
}  // namespace nexiq
