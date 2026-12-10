#include "ui/layer.h"

#include <gtest/gtest.h>

namespace nexiq {
namespace {

TEST(Layer, StartsOpaqueAtNaturalScale) {
  const Layer layer;
  EXPECT_EQ(layer.opacity(), 1);
  EXPECT_EQ(layer.scale(), 1);
  EXPECT_EQ(layer.fill().a, 0);
}

TEST(Layer, SettersChainAndReadBack) {
  Layer layer;
  layer.set_frame({10, 20, 300, 160}).set_radius(12).set_fill(Color::white(0.12f)).set_shadow({0.4f, 30, 12});
  EXPECT_EQ(layer.frame().x, 10);
  EXPECT_EQ(layer.frame().height, 160);
  EXPECT_EQ(layer.radius(), 12);
  EXPECT_FLOAT_EQ(layer.fill().a, 0.12f);
  EXPECT_EQ(layer.shadow().blur, 30);
}

TEST(Layer, FindsByNameAndHandsOverOnRemove) {
  Layer root("root");
  Layer& row = root.add("row");
  row.add("tile");
  ASSERT_EQ(root.find("tile")->parent(), &row);

  auto removed = row.remove();
  EXPECT_EQ(removed.get(), &row);
  EXPECT_EQ(removed->parent(), nullptr);
  EXPECT_TRUE(root.children().empty());
  EXPECT_EQ(root.find("tile"), nullptr);
}

TEST(Layer, AnyChangeAsksTheRootForAFrame) {
  Layer root;
  Layer& tile = root.add().add();
  EXPECT_TRUE(root.needs_frame());
  tile.set_opacity(0.5f);
  EXPECT_TRUE(root.needs_frame());
}

}  // namespace
}  // namespace nexiq
