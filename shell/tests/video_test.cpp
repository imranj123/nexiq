#include "media/video.h"

#include <gtest/gtest.h>

#if defined(NEXIQ_VIDEO)
#include <gst/app/gstappsink.h>
#include <gst/gst.h>
#include <gst/video/video.h>

#include <filesystem>
#include <fstream>
#include <thread>

namespace nexiq {
namespace {

using namespace std::chrono_literals;

TEST(DueFrame, NewestFrameWhoseTimeHasCome) {
  const Nanos times[] = {0ms, 33ms, 66ms};
  EXPECT_EQ(due_frame(times, 10ms), 0u);
  EXPECT_EQ(due_frame(times, 40ms), 1u);
  EXPECT_EQ(due_frame(times, 500ms), 2u) << "late frames are skipped";
  const Nanos later[] = {100ms};
  EXPECT_FALSE(due_frame(later, 90ms)) << "early frames wait";
}

TEST(DueFrame, FilmOnSixtyHertzKeepsAnEvenCadence) {
  // 24 frames a second on a 60 Hz panel: each frame for 3 vsyncs, then 2.
  std::vector<int> shown(24, 0);
  for (int vsync = 0; vsync < 60; ++vsync) {
    const Nanos display = Nanos(vsync * 16'666'667LL);
    std::vector<Nanos> times;
    for (int f = 0; f < 24; ++f) times.push_back(Nanos(f * 41'666'667LL));
    ++shown[*due_frame(times, display)];
  }
  for (int f = 0; f < 24; ++f) EXPECT_TRUE(shown[f] == 2 || shown[f] == 3) << f << ": " << shown[f];
}

TEST(VideoCap, SmallPisPlayAt720p) {
  const auto dir = std::filesystem::temp_directory_path();
  std::ofstream(dir / "model-pi3") << "Raspberry Pi 3 Model B Plus Rev 1.3";
  std::ofstream(dir / "model-pi5") << "Raspberry Pi 5 Model B Rev 1.0";
  EXPECT_EQ(video_cap(dir / "model-pi3").height, 720);
  EXPECT_EQ(video_cap(dir / "model-pi5").height, 1080);
  EXPECT_EQ(video_cap(dir / "no-such-model").height, 2160) << "off a Pi only the panel limits it";
}

TEST(VideoCap, NeverLargerThanThePanel) {
  EXPECT_EQ(video_cap_for({1280, 720}, {1920, 1080}).width, 1280);
  EXPECT_EQ(video_cap_for({2560, 1440}, {1920, 1080}).width, 1920);
  EXPECT_EQ(video_cap_for({2560, 1440}, {3840, 2160}).height, 1440);
  const auto portrait = video_cap_for({1080, 1920}, {1280, 720});
  EXPECT_EQ(portrait.width, 720);
  EXPECT_EQ(portrait.height, 1280);
}

TEST(VideoFit, KeepsTheClipsShapeInsideTheCap) {
  const auto fit = [](Size video, Size cap, int step) {
    const Size s = video_fit(video, cap, step);
    return std::pair{s.width, s.height};
  };
  EXPECT_EQ(fit({1280, 720}, {1280, 720}, 16), std::pair(1280, 720));
  EXPECT_EQ(fit({1920, 1080}, {1280, 720}, 16), std::pair(1280, 720));
  EXPECT_EQ(fit({640, 360}, {1280, 720}, 16), std::pair(640, 360)) << "never enlarged";
  EXPECT_EQ(fit({720, 1280}, {1280, 720}, 16), std::pair(400, 710)) << "a 9:16 clip on a landscape TV";
  EXPECT_EQ(fit({720, 1280}, {720, 1280}, 16), std::pair(720, 1280)) << "and on a portrait one";
  // Every zone width: a whole step wide, inside the zone, the clip's own shape.
  for (const Size video : {Size{1280, 720}, Size{720, 1280}, Size{1080, 1080}}) {
    for (int width = 200; width <= 1280; ++width) {
      const Size s = video_fit(video, {width, 720}, 16);
      ASSERT_EQ(s.width % 16, 0) << width;
      ASSERT_EQ(s.height % 2, 0) << width;
      ASSERT_LE(s.width, width);
      ASSERT_LE(s.height, 720);
      const double stretch =
          static_cast<double>(s.width) * video.height / (static_cast<double>(s.height) * video.width);
      ASSERT_NEAR(stretch, 1, 0.02) << video.width << " wide clip in " << width;
    }
  }
}

TEST(VideoAttempt, TriesTheOtherRoutesBeforeGivingUp) {
  using enum VideoRoute;
  // A 9:16 clip on a Pi: its rows don't fit the ISP, NV12's do.
  EXPECT_EQ(next_attempt(isp, false, false, false), (VideoAttempt{isp_nv12, false}));
  EXPECT_EQ(next_attempt(isp_nv12, false, false, false), (VideoAttempt{software, true}));
  EXPECT_EQ(next_attempt(isp_nv12, true, false, false), (VideoAttempt{software, true}));
  EXPECT_EQ(next_attempt(software, false, true, true), std::nullopt);
  // A stall is retried once, at the lower budget.
  EXPECT_EQ(next_attempt(isp, true, false, false), (VideoAttempt{isp, true}));
  EXPECT_EQ(next_attempt(isp, true, true, false), std::nullopt);
}

// Encodes a short clip with whatever encoder this machine has.
std::filesystem::path make_clip(int seconds_tenths, Size size = {640, 360}) {
  gst_init(nullptr, nullptr);
  const auto path = std::filesystem::temp_directory_path() /
                    ("nexiq-clip-" + std::to_string(size.width) + "x" + std::to_string(size.height) + ".mp4");
  for (const char* encoder : {"x264enc", "avenc_mpeg4", "vtenc_h264"}) {
    GstElementFactory* factory = gst_element_factory_find(encoder);
    if (!factory) continue;
    gst_object_unref(factory);
    const std::string description = "videotestsrc num-buffers=" + std::to_string(seconds_tenths * 3) +
                                    " ! video/x-raw,width=" + std::to_string(size.width) +
                                    ",height=" + std::to_string(size.height) +
                                    ",framerate=30/1 ! videoconvert ! " + encoder +
                                    " ! mp4mux ! filesink location=" + path.string();
    GstElement* pipeline = gst_parse_launch(description.c_str(), nullptr);
    if (!pipeline) continue;
    gst_element_set_state(pipeline, GST_STATE_PLAYING);
    GstBus* bus = gst_element_get_bus(pipeline);
    GstMessage* done = gst_bus_timed_pop_filtered(
        bus, 20 * GST_SECOND, static_cast<GstMessageType>(GST_MESSAGE_EOS | GST_MESSAGE_ERROR));
    const bool ok = done && GST_MESSAGE_TYPE(done) == GST_MESSAGE_EOS;
    if (done) gst_message_unref(done);
    gst_object_unref(bus);
    gst_element_set_state(pipeline, GST_STATE_NULL);
    gst_object_unref(pipeline);
    if (ok) return path;
  }
  return {};
}

TEST(VideoSource, PlaysAClipFittedInsideTheCapToTheEnd) {
  const auto clip = make_clip(10);
  if (clip.empty()) GTEST_SKIP() << "no H.264 or MPEG-4 encoder here";
  VideoSource source(clip, {320, 320});
  int frames = 0;
  Size size;
  const auto deadline = VideoSource::Clock::now() + 10s;
  while (source.state() != VideoSource::State::ended && source.state() != VideoSource::State::failed &&
         VideoSource::Clock::now() < deadline) {
    if (GstSample* sample = source.frame_for(VideoSource::Clock::now())) {
      GstVideoInfo info;
      gst_video_info_from_caps(&info, gst_sample_get_caps(sample));
      size = {GST_VIDEO_INFO_WIDTH(&info), GST_VIDEO_INFO_HEIGHT(&info)};
      gst_sample_unref(sample);
      ++frames;
    }
    std::this_thread::sleep_for(16ms);
  }
  EXPECT_EQ(source.state(), VideoSource::State::ended) << source.error();
  EXPECT_GE(frames, 25) << "about a second at 30 fps, taken at vsync";
  EXPECT_EQ(size.width, 320);
  EXPECT_EQ(size.height, 180) << "its own shape, square pixels";
}

TEST(VideoSource, AnUprightClipKeepsItsShape) {
  const auto clip = make_clip(5, {360, 640});
  if (clip.empty()) GTEST_SKIP() << "no H.264 or MPEG-4 encoder here";
  VideoSource source(clip, {500, 180}, false, VideoRoute::software);
  Size size;
  const auto deadline = VideoSource::Clock::now() + 10s;
  while (size.width == 0 && source.state() != VideoSource::State::failed &&
         VideoSource::Clock::now() < deadline) {
    if (GstSample* sample = source.frame_for(VideoSource::Clock::now())) {
      GstVideoInfo info;
      gst_video_info_from_caps(&info, gst_sample_get_caps(sample));
      size = {GST_VIDEO_INFO_WIDTH(&info), GST_VIDEO_INFO_HEIGHT(&info)};
      gst_sample_unref(sample);
    }
    std::this_thread::sleep_for(10ms);
  }
  EXPECT_EQ(size.width, 100) << source.error();
  EXPECT_EQ(size.height, 178);
}

TEST(VideoSource, AMissingFileFails) {
  VideoSource source("/no/such/clip.mp4", {320, 320});
  const auto deadline = VideoSource::Clock::now() + 5s;
  while (source.state() != VideoSource::State::failed && VideoSource::Clock::now() < deadline) {
    source.frame_for(VideoSource::Clock::now());
    std::this_thread::sleep_for(10ms);
  }
  EXPECT_EQ(source.state(), VideoSource::State::failed);
  EXPECT_FALSE(source.error().empty());
}

TEST(Video, AFailedLargerPipelineRetriesOnceAtTheLowerBudget) {
  Video large("/no/such/clip.mp4", {1920, 1080});
  Video small("/no/such/clip.mp4", {1280, 720});
  const auto deadline = Video::Clock::now() + 5s;
  while (Video::Clock::now() < deadline) {
    large.update(Video::Clock::now());
    small.update(Video::Clock::now());
    if (large.state() == VideoSource::State::failed && small.state() == VideoSource::State::failed) break;
    std::this_thread::sleep_for(10ms);
  }
  EXPECT_TRUE(large.reopened());
  EXPECT_FALSE(small.reopened());
  EXPECT_EQ(large.state(), VideoSource::State::failed);
  EXPECT_EQ(small.state(), VideoSource::State::failed);
}

}  // namespace
}  // namespace nexiq
#endif
