#include "app/content.h"

#include <gtest/gtest.h>
#include <turbojpeg.h>

#include <filesystem>
#include <fstream>
#include <thread>

#include "content/slides.h"
#include "core/assets.h"
#include "media/images.h"
#include "platform/display.h"
#include "render/target.h"
#include "ui/compositor.h"

namespace nexiq {
namespace {

using namespace std::chrono_literals;

ContentProgram program(const Json& j) { return j.get<ContentProgram>(); }

Json playlist(std::vector<Json> items, Json assets) {
  return {{"manifest_version", 2},
          {"target", {{"kind", "playlist"}, {"ref", "pl"}}},
          {"playlists", {{"pl", {{"name", "Lunch menu"}, {"items", items}}}}},
          {"assets", assets}};
}

TEST(Slides, APlaylistBecomesItsSlides) {
  const auto p = program(
      playlist({{{"item_id", "i1"}, {"kind", "image"}, {"asset", "a1"}, {"duration_ms", 8000}},
                {{"item_id", "i2"}, {"kind", "video"}, {"asset", "v1"}},
                {{"item_id", "i3"}, {"slide", {{"title", "Hi"}}}, {"duration_ms", 200}}},
               {{"a1", {{"kind", "image"}, {"name", "a"}, {"url", "u"}, {"path", "/c/a1"}, {"cached", true}}},
                {"v1", {{"kind", "video"}, {"name", "v"}, {"url", "u"}, {"cached", false}}}}));
  const auto slides = slides_of(p);
  ASSERT_EQ(slides.size(), 3u);
  EXPECT_EQ(slides[0].path, "/c/a1");
  EXPECT_EQ(slides[0].duration_ms, 8000);
  EXPECT_EQ(slides[1].duration_ms, 10000) << "the default";
  EXPECT_EQ(slides[2].kind, "layout");
  EXPECT_EQ(slides[2].duration_ms, 1000) << "at least a second";
  const auto ready = playable(slides);
  ASSERT_EQ(ready.size(), 2u) << "the clip waits for its file";
  EXPECT_EQ(ready[1].kind, "layout");
}

TEST(Slides, ALayoutIsOneSlideAndNothingIsNothing) {
  const auto layout = program({{"target", {{"kind", "layout"}, {"ref", "ly"}}},
                               {"layouts", {{"ly", {{"name", "Board"}, {"zones", Json::array()}}}}}});
  ASSERT_EQ(slides_of(layout).size(), 1u);
  EXPECT_EQ(slides_of(layout)[0].layout_id, "ly");
  EXPECT_TRUE(slides_of(program(Json::object())).empty());
  EXPECT_TRUE(slides_of(program({{"target", {{"kind", "playlist"}, {"ref", "gone"}}}})).empty());
}

TEST(Slides, TheSignatureFollowsWhatPlays) {
  Json j = playlist({{{"item_id", "i1"}, {"asset", "a1"}}}, {{"a1", {{"kind", "image"}, {"path", "/c/a1"}}}});
  const auto a = signature_of(program(j));
  j["manifest_version"] = 3;
  EXPECT_EQ(signature_of(program(j)), a) << "a new manifest, the same playlist";
  j["playlists"]["pl"]["items"][0]["duration_ms"] = 5000;
  EXPECT_NE(signature_of(program(j)), a);
}

TEST(Slides, TheSignatureFollowsWhatALayoutsZonesShow) {
  const auto board = [](Json content) {
    return Json{{"target", {{"kind", "layout"}, {"ref", "ly"}}},
                {"layouts", {{"ly", {{"name", "Board"}, {"zones", {{{"id", "z1"}, {"content", content}}}}}}}},
                {"assets",
                 {{"v1", {{"kind", "video"}, {"url", "u"}, {"cached", false}}},
                  {"a1", {{"kind", "image"}, {"url", "u"}, {"path", "/c/a1"}, {"cached", true}}}}}};
  };

  Json media = board({{"kind", "media"}, {"ref", "v1"}});
  auto before = signature_of(program(media));
  media["manifest_version"] = 3;
  EXPECT_EQ(signature_of(program(media)), before) << "a new manifest, the same layout";
  media["assets"]["v1"]["path"] = "/c/v1";
  media["assets"]["v1"]["cached"] = true;
  EXPECT_NE(signature_of(program(media)), before) << "the zone's file arrived";

  Json list = board({{"kind", "playlist"}, {"ref", "pl"}});
  list["playlists"] = {{"pl", {{"name", "Specials"}, {"items", {{{"asset", "a1"}}}}}}};
  before = signature_of(program(list));
  list["playlists"]["pl"]["items"][0]["duration_ms"] = 4000;
  EXPECT_NE(signature_of(program(list)), before) << "the zone's playlist changed";

  Json menu = board({{"kind", "widget"}, {"ref", "w"}});
  menu["widgets"] = {{"w", {{"type", "menu"}, {"config", {{"menu", {{"name", "Lunch"}}}}}}}};
  before = signature_of(program(menu));
  menu["widgets"]["other"] = {{"type", "clock"}};
  EXPECT_EQ(signature_of(program(menu)), before) << "a widget this layout doesn't show";
  menu["widgets"]["w"]["config"]["menu"]["name"] = "Dinner";
  EXPECT_NE(signature_of(program(menu)), before) << "the zone's menu changed";
}

TEST(Slides, PlaysAreReportedAsTheApiSays) {
  PlayRecord p{.started = std::chrono::system_clock::from_time_t(1792670400),
               .duration_ms = 8000,
               .playlist_id = "pl",
               .item_id = "i1",
               .asset_id = "a1"};
  const Json j = to_json(p);
  EXPECT_EQ(j["started_at"], "2026-10-22T12:00:00Z");
  EXPECT_EQ(j["outcome"], "played");
  EXPECT_FALSE(j.contains("layout_id"));
}

TEST(Layouts, ZonesGetWhatTheyShowInlined) {
  const auto p = program(
      {{"target", {{"kind", "layout"}, {"ref", "ly"}}},
       {"layouts",
        {{"ly",
          {{"name", "Board"},
           {"zones",
            {{{"id", "z1"},
              {"x", 0},
              {"y", 0},
              {"w", 50},
              {"h", 100},
              {"z", 1},
              {"content", {{"kind", "widget"}, {"ref", "w"}}}},
             {{"id", "z2"}, {"x", 50}, {"w", 50}, {"h", 50}, {"content", {{"kind", "media"}, {"ref", "a1"}}}},
             {{"id", "z3"},
              {"x", 50},
              {"y", 50},
              {"w", 50},
              {"h", 50},
              {"content", {{"kind", "playlist"}, {"ref", "pl"}}}}}}}}}},
       {"widgets", {{"w", {{"name", "Clock"}, {"type", "clock"}, {"config", Json::object()}}}}},
       {"playlists",
        {{"pl",
          {{"name", "Specials"},
           {"items", {{{"asset", "a1"}, {"duration_ms", 4000}}, {{"asset", "missing"}}}}}}}},
       {"assets", {{"a1", {{"kind", "image"}, {"path", "/c/a1"}, {"cached", true}}}}}});
  const Json layout = expand_layout(slides_of(p)[0].layout, p);
  const auto& zones = layout["zones"];
  ASSERT_EQ(zones.size(), 3u);
  EXPECT_EQ(zones[0]["widget"]["type"], "clock");
  EXPECT_EQ(zones[1]["media"]["path"], "/c/a1");
  EXPECT_EQ(zones[1]["y"], 0) << "missing numbers default";
  EXPECT_EQ(zones[2]["playlist"]["name"], "Specials");
  EXPECT_EQ(zones[2]["playlist"]["items"].size(), 1u) << "only cached items play";
  EXPECT_EQ(zones[2]["playlist"]["items"][0]["duration_ms"], 4000);
}

#if defined(NEXIQ_HEADLESS)
struct Recorder final : DaemonActions {
  std::vector<Json> plays;
  void frame_shown() override {}
  void save_setup(const Json&) override {}
  void power(const std::string&) override {}
  void network_setup() override {}
  void ota(bool) override {}
  void report_plays(const Json& p) override {
    for (const auto& x : p) plays.push_back(x);
  }
  void display(bool) override {}
};

std::filesystem::path picture(const std::string& name, uint8_t shade) {
  const auto path = std::filesystem::temp_directory_path() / name;
  std::vector<uint8_t> rgba(64 * 36 * 4, shade);
  tjhandle tj = tjInitCompress();
  unsigned char* data = nullptr;
  unsigned long size = 0;
  tjCompress2(tj, rgba.data(), 64, 0, 36, TJPF_RGBA, &data, &size, TJSAMP_444, 90, 0);
  std::ofstream(path, std::ios::binary).write(reinterpret_cast<const char*>(data), static_cast<long>(size));
  tjFree(data);
  tjDestroy(tj);
  return path;
}

TEST(ContentApp, PlaysTheProgramAndReportsEachSlide) {
  auto display = open_display(Backend::headless, {16, 16});
  Fonts fonts(assets_dir());
  Images images(8u << 20);
  Icons icons(assets_dir() / "icons");
  Animator animator;
  Recorder daemon;
  Layer stage;
  auto app = std::make_unique<ContentApp>(stage, fonts, images, icons, animator, &daemon);
  app->resize({1280, 720}, 1);

  DeviceState state;
  state.setup_complete = true;
  state.claimed = true;
  DaemonNews news;
  news.state = state;
  auto now = ContentApp::Clock::now();
  app->news(news, now);
  EXPECT_FALSE(app->playing()) << "nothing assigned: the empty screen";
  EXPECT_NE(stage.find("page:content.empty"), nullptr);

  news.state.reset();
  news.program =
      program(playlist({{{"item_id", "i1"}, {"asset", "a1"}, {"duration_ms", 1000}},
                        {{"item_id", "i2"}, {"asset", "a2"}, {"duration_ms", 1000}}},
                       {{"a1", {{"kind", "image"}, {"path", picture("nexiq-a1.jpg", 40).string()}}},
                        {"a2", {{"kind", "image"}, {"path", picture("nexiq-a2.jpg", 200).string()}}}}));
  app->news(news, now);
  EXPECT_TRUE(app->playing());
  EXPECT_EQ(stage.find("page:content.updating"), nullptr) << "Only the operator overlay shows update notices";

  for (int i = 0; i < 400; ++i) {
    now += 16ms;
    animator.tick(now);
    images.upload(8u << 20);
    app->update(now);
    std::this_thread::sleep_for(1ms);
  }
  app.reset();  // the rest is reported on the way out
  ASSERT_GE(daemon.plays.size(), 3u) << "about six seconds of one-second slides";
  EXPECT_EQ(daemon.plays[0]["item_id"], "i1");
  EXPECT_EQ(daemon.plays[1]["item_id"], "i2");
  EXPECT_EQ(daemon.plays[0]["playlist_id"], "pl");
  EXPECT_EQ(daemon.plays[0]["outcome"], "played");
}
TEST(ContentApp, DrawsALayoutsZonesInPlace) {
  auto display = open_display(Backend::headless, {16, 16});
  Fonts fonts(assets_dir());
  Images images(8u << 20);
  Icons icons(assets_dir() / "icons");
  Animator animator;
  Recorder daemon;
  {
    Layer root;
    root.set_frame({0, 0, 1280, 720});
    Layer& stage = root.add();
    stage.set_frame({0, 0, 1280, 720});
    ContentApp app(stage, fonts, images, icons, animator, &daemon);
    app.resize({1280, 720}, 1);
    DeviceState state;
    state.setup_complete = true;
    DaemonNews news;
    news.state = state;
    news.program = program(
        {{"target", {{"kind", "layout"}, {"ref", "ly"}}},
         {"layouts",
          {{"ly",
            {{"name", "Board"},
             {"zones",
              {{{"id", "left"},
                {"x", 0},
                {"y", 0},
                {"w", 50},
                {"h", 100},
                {"z", 0},
                {"background", "#C83232"},
                {"content", {{"kind", "widget"}, {"ref", "t"}}}},
               {{"id", "right"},
                {"x", 50},
                {"y", 0},
                {"w", 50},
                {"h", 100},
                {"z", 0},
                {"fit", "cover"},
                {"content", {{"kind", "media"}, {"ref", "a1"}}}},
               {{"id", "badge"},
                {"x", 40},
                {"y", 40},
                {"w", 20},
                {"h", 20},
                {"z", 5},
                {"background", "#FFFFFF"}}}}}}}},
         {"widgets", {{"t", {{"name", "Hello"}, {"type", "text"}, {"config", {{"text", "Lunch"}}}}}}},
         {"assets", {{"a1", {{"kind", "image"}, {"path", picture("nexiq-zone.jpg", 30).string()}}}}}});
    auto now = ContentApp::Clock::now();
    app.news(news, now);
    for (int i = 0; i < 300; ++i) {
      now += 16ms;
      animator.tick(now);
      images.upload(8u << 20);
      app.update(now);
      std::this_thread::sleep_for(1ms);
    }
    auto compositor = std::make_unique<Compositor>();
    Target target;
    target.begin({1280, 720});
    compositor->draw(root, {1280, 720}, target.framebuffer());
    std::vector<uint8_t> px(1280 * 720 * 4);
    glReadPixels(0, 0, 1280, 720, GL_RGBA, GL_UNSIGNED_BYTE, px.data());
    const auto at = [&](int x, int y) { return &px[(static_cast<size_t>(719 - y) * 1280 + x) * 4]; };
    EXPECT_NEAR(at(100, 100)[0], 200, 3) << "the left zone's background";
    EXPECT_NEAR(at(1000, 100)[0], 30, 6) << "the right zone's picture, covering it";
    EXPECT_EQ(at(640, 360)[0], 255) << "the badge is on top";
    EXPECT_NE(root.find("left"), nullptr);
    compositor.reset();
  }
}

// The program comes before its files do: nexiqd sends it, then downloads.
TEST(ContentApp, ShowsALayoutsPictureOnceItsFileArrives) {
  auto display = open_display(Backend::headless, {16, 16});
  Fonts fonts(assets_dir());
  Images images(8u << 20);
  Icons icons(assets_dir() / "icons");
  Animator animator;
  Recorder daemon;
  {
    Layer root;
    root.set_frame({0, 0, 1280, 720});
    Layer& stage = root.add();
    stage.set_frame({0, 0, 1280, 720});
    ContentApp app(stage, fonts, images, icons, animator, &daemon);
    app.resize({1280, 720}, 1);
    auto now = ContentApp::Clock::now();
    const auto run = [&] {
      for (int i = 0; i < 150; ++i) {
        now += 16ms;
        animator.tick(now);
        images.upload(8u << 20);
        app.update(now);
        std::this_thread::sleep_for(1ms);
      }
    };
    const auto picture_shown = [&] {
      Layer* zone = root.find("left");
      return zone && zone->find("item") != nullptr;
    };
    Json j{{"target", {{"kind", "layout"}, {"ref", "ly"}}},
           {"layouts",
            {{"ly",
              {{"name", "Board"},
               {"zones", {{{"id", "left"}, {"content", {{"kind", "media"}, {"ref", "a1"}}}}}}}}}},
           {"assets", {{"a1", {{"kind", "image"}, {"url", "u"}, {"cached", false}}}}}};
    DeviceState state;
    state.setup_complete = true;
    DaemonNews news;
    news.state = state;
    news.program = program(j);
    app.news(news, now);
    run();
    EXPECT_FALSE(picture_shown()) << "still downloading";

    j["assets"]["a1"]["path"] = picture("nexiq-late.jpg", 90).string();
    j["assets"]["a1"]["cached"] = true;
    news.state.reset();
    news.program = program(j);
    app.news(news, now);
    run();
    EXPECT_TRUE(picture_shown()) << "without a refresh from the cloud";
  }
}
#endif

}  // namespace
}  // namespace nexiq
