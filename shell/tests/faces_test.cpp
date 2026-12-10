#include "content/faces.h"

#include <gtest/gtest.h>

#include <algorithm>
#include <atomic>
#include <thread>

#include "content/weather.h"
#include "core/assets.h"
#include "media/images.h"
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

bool has_id(const View& v, const std::string& id) {
  if (v.id == id) return true;
  return std::ranges::any_of(v.children, [&](const View& c) { return has_id(c, id); });
}

std::tm at(int hour, int minute, int second = 0) {
  std::tm t{};
  t.tm_hour = hour;
  t.tm_min = minute;
  t.tm_sec = second;
  t.tm_wday = 4;
  t.tm_mon = 9;
  t.tm_mday = 23;
  return t;
}

TEST(ClockFace, SaysTheDayTheTimeAndTheDate) {
  const auto words = words_of(clock_face(at(10, 10, 30), {320, 180}));
  EXPECT_TRUE(has(words, "Thursday"));
  EXPECT_TRUE(has(words, "10:10"));
  EXPECT_TRUE(has(words, "AM"));
  EXPECT_TRUE(has(words, "Thu, Oct 23"));
  EXPECT_TRUE(has(words_of(clock_face(at(0, 5), {320, 180})), "12:05"));
  const auto afternoon = words_of(clock_face(at(13, 0), {320, 180}));
  EXPECT_TRUE(has(afternoon, "1:00"));
  EXPECT_TRUE(has(afternoon, "PM"));
}

TEST(ClockFace, ItsColoursFollowTheTimeOfDay) {
  const auto card = [](int hour) { return clock_face(at(hour, 0), {320, 180}).fill; };
  const auto near = [](Color c, unsigned rgb) {
    const Color want = Color::hex(rgb);
    return std::abs(c.r - want.r) < 1e-3f && std::abs(c.g - want.g) < 1e-3f && std::abs(c.b - want.b) < 1e-3f;
  };
  EXPECT_TRUE(near(card(7), 0xFFDEAE)) << "morning";
  EXPECT_TRUE(near(card(12), 0xCFE5FF)) << "day";
  EXPECT_TRUE(near(card(18), 0x703714)) << "evening";
  EXPECT_TRUE(near(card(23), 0x394379)) << "night";
}

TEST(ClockFace, AShortZoneShowsTheTimeOnly) {
  const View card = clock_face(at(10, 10), {300, 64});
  EXPECT_FALSE(has_id(card, "hands"));
  EXPECT_FALSE(has(words_of(card), "Thu, Oct 23"));
  EXPECT_TRUE(has_id(clock_face(at(10, 10), {300, 180}), "hands"));
}

TEST(WeatherFace, SaysTheSkyInPlainWords) {
  EXPECT_EQ(condition_of(0, true), "Sunny");
  EXPECT_EQ(condition_of(0, false), "Clear");
  EXPECT_EQ(condition_of(63, true), "Rain");
  EXPECT_EQ(condition_of(81, true), "Showers");
  EXPECT_EQ(condition_of(96, true), "Thunderstorm");
  EXPECT_EQ(condition_of(48, true), "Foggy");
  WeatherReport r;
  r.now = WeatherNow{.city = "London", .temperature = 12, .high = 15, .low = 7, .code = 61, .day = true};
  const auto words = words_of(weather_face(r, {320, 180}));
  for (const char* w : {"London", "12°", "Rain", "H:15°  L:7°"}) EXPECT_TRUE(has(words, w)) << w;
  EXPECT_TRUE(has(words_of(weather_face({}, {320, 180})), "Updating…"));
  EXPECT_TRUE(
      has(words_of(weather_face({.error = "Can’t reach weather."}, {320, 180})), "Can’t reach weather."));
}

struct FakeSky {
  std::vector<std::string> asked;
  bool reachable = true;
  bool found = true;
  std::optional<std::string> operator()(const std::string& url) {
    asked.push_back(url);
    if (!reachable) return std::nullopt;
    if (url.find("geocoding") != std::string::npos) {
      return found ? R"({"results":[{"name":"São Paulo","latitude":-23.55,"longitude":-46.63}]})" : R"({})";
    }
    return R"({"current":{"temperature_2m":21.6,"weather_code":3,"is_day":1},
               "daily":{"temperature_2m_max":[25.4],"temperature_2m_min":[17.2]}})";
  }
};

TEST(Weather, LooksAPlaceUpAsOs0Did) {
  auto sky = std::make_shared<FakeSky>();
  Weather w([sky](const std::string& url) { return (*sky)(url); });
  w.update("  São Paulo ");
  ASSERT_EQ(sky->asked.size(), 2u);
  EXPECT_NE(sky->asked[0].find("name=S%C3%A3o%20Paulo&count=1"), std::string::npos) << sky->asked[0];
  EXPECT_NE(sky->asked[1].find("latitude=-23.5500&longitude=-46.6300"), std::string::npos) << sky->asked[1];
  const WeatherReport r = w.report("  São Paulo ");
  ASSERT_TRUE(r.now);
  EXPECT_EQ(r.now->city, "São Paulo");
  EXPECT_EQ(r.now->temperature, 22);
  EXPECT_EQ(r.now->high, 25);
  EXPECT_EQ(r.now->low, 17);
  EXPECT_EQ(r.now->code, 3);
  EXPECT_TRUE(r.now->day);
  EXPECT_GT(r.version, 0);
}

TEST(Weather, SaysWhyWhenItCannot) {
  auto sky = std::make_shared<FakeSky>();
  Weather w([sky](const std::string& url) { return (*sky)(url); });
  w.update("");
  EXPECT_EQ(w.report("").error, "Set a city on this weather widget.");
  sky->found = false;
  w.update("Atlantis");
  EXPECT_EQ(w.report("Atlantis").error, "No weather for “Atlantis”.");
  sky->found = true;
  w.update("Lisbon");
  sky->reachable = false;
  w.update("Lisbon");
  EXPECT_TRUE(w.report("Lisbon").now) << "a failed refresh keeps what was known";
  w.update("Nowhere");
  EXPECT_EQ(w.report("Nowhere").error, "Can’t reach weather.");
}

TEST(Weather, AFirstAskStartsTheLookupOffTheDrawingThread) {
  std::atomic<int> asks = 0;
  Weather w([&](const std::string& url) -> std::optional<std::string> {
    ++asks;
    return FakeSky{}(url);
  });
  EXPECT_FALSE(w.report("Lisbon").now) << "nothing known yet; the card says Updating";
  for (int i = 0; i < 200 && !w.report("Lisbon").now; ++i)
    std::this_thread::sleep_for(std::chrono::milliseconds(5));
  EXPECT_TRUE(w.report("Lisbon").now);
  EXPECT_EQ(asks.load(), 2) << "and not again for ten minutes";
}

#if defined(NEXIQ_HEADLESS)
void dirty_names(const Layer& layer, std::vector<std::string>& out) {
  if (layer.content_dirty()) out.push_back(layer.name());
  for (const auto& c : layer.children()) dirty_names(*c, out);
}

TEST(ClockFace, EachSecondRedrawsTheHandsOnly) {
  auto display = open_display(Backend::headless, {16, 16});
  Fonts fonts(assets_dir());
  Images images(1u << 20);
  Icons icons(assets_dir() / "icons");
  Layer root;
  root.set_frame({0, 0, 320, 180});
  Tree tree(root, fonts, images, icons);
  auto compositor = std::make_unique<Compositor>();
  Target target;
  target.begin({320, 180});
  tree.show(clock_face(at(10, 10, 30), {320, 180}), {320, 180});
  compositor->draw(root, {320, 180}, target.framebuffer());
  tree.show(clock_face(at(10, 10, 31), {320, 180}), {320, 180});
  std::vector<std::string> dirty;
  dirty_names(root, dirty);
  EXPECT_EQ(dirty, std::vector<std::string>{"hands"});
  compositor.reset();
}
#endif

}  // namespace
}  // namespace nexiq
