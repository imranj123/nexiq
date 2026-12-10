#include "media/playlist.h"

#include <gtest/gtest.h>

#include <algorithm>

namespace nexiq {
namespace {

using namespace std::chrono_literals;
using Clock = Media::Clock;

// A stand-in item: ready after `prepare` frames, lasting `length`.
struct FakeMedia final : Media {
  int prepare = 1;
  Clock::duration length = 1s;
  bool broken = false;
  int frames = 0;
  std::optional<Clock::time_point> started;

  bool ready() const override { return !broken && frames >= prepare; }
  bool failed() const override { return broken; }
  void start(Clock::time_point at) override { started = at; }
  bool update(Clock::time_point) override { return ++frames == prepare; }
  std::optional<Nanos> remaining(Clock::time_point now) const override {
    if (!started) return std::nullopt;
    return std::max(Nanos(0), std::chrono::duration_cast<Nanos>(*started + length - now));
  }
  bool finished(Clock::time_point now) const override { return started && now >= *started + length; }
  std::shared_ptr<const Texture> texture() const override { return nullptr; }
};

class PlaylistTest : public testing::Test {
 protected:
  PlaylistTest() { stage_.set_frame({0, 0, 1280, 720}); }

  OpenMedia open(std::function<void(const PlaylistItem&, FakeMedia&)> tweak = {}) {
    return [this, tweak](const PlaylistItem& item) {
      auto m = std::make_unique<FakeMedia>();
      if (tweak) tweak(item, *m);
      opened_.push_back(item.file.string());
      return m;
    };
  }

  void run_for(Playlist& p, Clock::duration d) {
    for (const auto end = now_ + d; now_ < end;) {
      now_ += 16667us;
      animator_.tick(now_);
      p.update(now_);
      if (p.showing()) shown_.push_back(*p.showing());
    }
  }

  std::vector<PlaylistItem> items(std::initializer_list<const char*> names) {
    std::vector<PlaylistItem> out;
    for (const char* n : names) out.push_back({PlaylistItem::Kind::image, n});
    return out;
  }

  Clock::time_point now_{};
  Animator animator_;
  Layer stage_;
  std::vector<std::string> opened_;
  std::vector<size_t> shown_;
};

TEST_F(PlaylistTest, PlaysInOrderAndLoops) {
  Playlist p(stage_, animator_, open(), items({"a", "b", "c"}));
  run_for(p, 3500ms);
  ASSERT_FALSE(shown_.empty());
  std::vector<size_t> order{shown_.front()};
  for (size_t s : shown_) {
    if (s != order.back()) order.push_back(s);
  }
  EXPECT_EQ(order, (std::vector<size_t>{0, 1, 2, 0}));
}

TEST_F(PlaylistTest, ACutIsGaplessBecauseTheNextIsReadyFirst) {
  Playlist p(stage_, animator_, open([](const PlaylistItem&, FakeMedia& m) { m.prepare = 30; }),
             items({"a", "b"}));
  run_for(p, 5s);
  const auto switches = std::ranges::count_if(shown_, [&, last = shown_.front()](size_t s) mutable {
    const bool changed = s != last;
    last = s;
    return changed;
  });
  EXPECT_GE(switches, 4) << "half a second to prepare never delays a one-second item";
}

TEST_F(PlaylistTest, PreparesTheNextOnlyNearTheEnd) {
  Playlist p(stage_, animator_, open([](const PlaylistItem&, FakeMedia& m) { m.length = 10s; }),
             items({"a", "b"}));
  run_for(p, 5s);
  EXPECT_EQ(opened_, (std::vector<std::string>{"a"})) << "one decoder at a time until the last two seconds";
  run_for(p, 4s);
  EXPECT_EQ(opened_, (std::vector<std::string>{"a", "b"}));
}

TEST_F(PlaylistTest, ABrokenItemIsSkipped) {
  Playlist p(stage_, animator_,
             open([](const PlaylistItem& item, FakeMedia& m) { m.broken = item.file == "b"; }),
             items({"a", "b", "c"}));
  run_for(p, 2500ms);
  EXPECT_EQ(std::ranges::count(shown_, 1u), 0);
  EXPECT_GT(std::ranges::count(shown_, 2u), 0);
}

TEST_F(PlaylistTest, APlaybackErrorKeepsThePictureUntilTheNextItemIsReady) {
  FakeMedia* playing = nullptr;
  Playlist p(stage_, animator_, open([&](const PlaylistItem& item, FakeMedia& m) {
               if (item.file == "a") {
                 playing = &m;
                 m.length = 1min;
               } else {
                 m.prepare = 10;
               }
             }),
             items({"a", "b"}));
  run_for(p, 50ms);
  ASSERT_NE(playing, nullptr);
  ASSERT_EQ(p.showing(), 0u);
  playing->broken = true;
  run_for(p, 50ms);
  EXPECT_EQ(p.showing(), 0u);
  const auto events = p.take_events();
  ASSERT_EQ(events.size(), 2u);
  EXPECT_TRUE(events.back().interrupted);
  run_for(p, 500ms);
  EXPECT_EQ(p.showing(), 1u);
}

TEST_F(PlaylistTest, RetriesAfterACooldownWhenEveryItemFails) {
  bool broken = true;
  Playlist p(stage_, animator_, open([&](const PlaylistItem&, FakeMedia& m) { m.broken = broken; }),
             items({"a", "b"}));
  run_for(p, 2s);
  EXPECT_EQ(opened_, (std::vector<std::string>{"a", "b"}));
  EXPECT_FALSE(p.showing());
  broken = false;
  run_for(p, 1500ms);
  EXPECT_EQ(p.showing(), 0u);
}

TEST_F(PlaylistTest, ACrossfadeLaysTheNextOverTheCurrent) {
  Playlist p(stage_, animator_, open(), items({"a", "b"}), 400ms);
  run_for(p, 1200ms);
  std::vector<const Layer*> visible;
  for (const auto& c : stage_.children()) {
    if (c->opacity() > 0) visible.push_back(c.get());
  }
  ASSERT_EQ(visible.size(), 2u) << "both on screen during the fade";
  EXPECT_EQ(visible[0]->opacity(), 1) << "the current stays solid underneath";
  EXPECT_GT(visible[1]->opacity(), 0);
  EXPECT_LT(visible[1]->opacity(), 1);
  run_for(p, 400ms);
  EXPECT_EQ(std::ranges::count_if(stage_.children(), [](const auto& c) { return c->opacity() == 1; }), 1);
}

TEST_F(PlaylistTest, GoingAwayMidFadeIsSafe) {
  {
    Playlist p(stage_, animator_, open(), items({"a", "b"}), 400ms);
    run_for(p, 1100ms);
  }
  EXPECT_TRUE(stage_.children().empty());
  for (int i = 0; i < 60; ++i) animator_.tick(now_ += 16667us);
}

TEST(MatchingRefresh, FiftyHertzForPalAndTwentyFourForFilm) {
  const double rates[] = {60, 50, 24};
  EXPECT_EQ(matching_refresh(25, 60, rates), 50);
  EXPECT_EQ(matching_refresh(50, 60, rates), 50);
  EXPECT_EQ(matching_refresh(23.976, 60, rates), 24);
  EXPECT_FALSE(matching_refresh(30, 60, rates)) << "30 is even on 60 already";
  EXPECT_FALSE(matching_refresh(25, 50, rates));
  EXPECT_EQ(matching_refresh(30, 50, rates), 60);
  const double only_sixty[] = {60};
  EXPECT_FALSE(matching_refresh(25, 60, only_sixty));
}

}  // namespace
}  // namespace nexiq
