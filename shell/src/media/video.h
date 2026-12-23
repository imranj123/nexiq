#pragma once

#include <chrono>
#include <deque>
#include <filesystem>
#include <memory>
#include <optional>
#include <span>
#include <string>

#include "motion/curve.h"
#include "render/texture.h"

typedef struct _GstElement GstElement;
typedef struct _GstSample GstSample;

namespace nexiq {

// Of frames waiting with these times, the one to show at `display`: the newest
// whose time has come, so late frames are skipped and early ones wait. Empty
// when none is due yet.
std::optional<size_t> due_frame(std::span<const Nanos> times, Nanos display);

// The largest picture a clip is decoded to on this board: a Pi 3 or Zero 2 W
// can't move 1080p through the ISP and still draw the interface at 60 fps.
Size video_cap(const std::filesystem::path& model = "/proc/device-tree/model");
// No larger than the panel either: a clip is decoded at most at the size it is shown.
Size video_cap_for(Size panel, Size board = video_cap());
// The size a clip is decoded to: its own shape inside the cap, never enlarged,
// with a width that is a multiple of `step`.
Size video_fit(Size video, Size cap, int step);

// How frames get from the decoder to the screen. The Pi's decoder pads rows to
// 32 bytes and its ISP takes planar frames only in rows of 64, so a clip whose
// width falls between them (720, a 9:16 clip) needs NV12, where both use 32.
enum class VideoRoute { isp, isp_nv12, software };

struct VideoAttempt {
  VideoRoute route;
  bool lower;  // at the 720p budget
  bool operator==(const VideoAttempt&) const = default;
};
// What to try after an attempt failed or stalled; nothing when it is time to
// give up. `lowered` says the 720p budget was tried, `smaller` that it is less
// than the clip's own cap.
std::optional<VideoAttempt> next_attempt(VideoRoute route, bool stalled, bool lowered, bool smaller);

// A clip decoding through GStreamer: the Pi's decoder and ISP (v4l2convert,
// dmabufs) where there is one, software elsewhere. Frames are fitted inside
// the cap with square pixels and shown by timestamp against the display's
// clock. Audio is not decoded.
class VideoSource {
 public:
  using Clock = std::chrono::steady_clock;
  enum class State { starting, playing, ended, failed };

  // Paused, it decodes only its first frame and waits for play().
  VideoSource(const std::filesystem::path& file, Size cap, bool paused = false,
              VideoRoute route = first_route());
  ~VideoSource();
  VideoSource(const VideoSource&) = delete;
  VideoSource& operator=(const VideoSource&) = delete;

  // The frame to show at `display`, if it differs from the last one. The
  // caller owns the returned reference (gst_sample_unref).
  GstSample* frame_for(Clock::time_point display);
  void play();
  // How long is left, once the clip's length is known.
  std::optional<Nanos> remaining() const;
  State state() const { return state_; }
  const std::string& error() const { return error_; }
  // The ISP where there is one.
  static VideoRoute first_route();

 private:
  struct Queued {
    GstSample* sample;
    Nanos time;
  };

  void read_bus();
  void fill_queue();
  std::optional<Nanos> running_time_at(Clock::time_point display) const;

  GstElement* pipeline_ = nullptr;
  GstElement* sink_ = nullptr;
  std::deque<Queued> queue_;
  State state_ = State::starting;
  bool end_of_stream_ = false;
  bool paused_ = false;
  bool preroll_shown_ = false;
  std::string error_;
};

// Turns frames into a texture: a dmabuf frame is imported as an EGLImage (no
// copy); anything else is uploaded.
class VideoTexture {
 public:
  VideoTexture();
  ~VideoTexture();
  VideoTexture(const VideoTexture&) = delete;
  VideoTexture& operator=(const VideoTexture&) = delete;

  // Takes the sample's reference and keeps it while it is on screen.
  bool show(GstSample* sample);
  std::shared_ptr<const Texture> texture() const { return texture_; }
  bool zero_copy() const { return zero_copy_; }

 private:
  struct Imports;
  std::unique_ptr<Imports> imports_;
  std::shared_ptr<Texture> texture_;
  std::shared_ptr<Texture> uploaded_;
  GstSample* shown_ = nullptr;
  GstSample* previous_ = nullptr;
  std::vector<uint8_t> scratch_;
  bool zero_copy_ = false;
};

// A clip on screen. A failed pipeline tries the next route; a stalled clip or
// a failed higher-resolution pipeline is retried once, within the 720p budget.
class Video {
 public:
  using Clock = VideoSource::Clock;
  static constexpr auto stall_after = std::chrono::seconds(3);

  explicit Video(std::filesystem::path file, Size cap = video_cap(), bool paused = false);
  void play();
  std::optional<Nanos> remaining() const { return source_ ? source_->remaining() : std::nullopt; }

  // Once a frame on the render thread. True when the picture changed.
  bool update(Clock::time_point display);
  std::shared_ptr<const Texture> texture() const { return texture_.texture(); }
  VideoSource::State state() const { return source_ ? source_->state() : VideoSource::State::failed; }
  bool reopened() const { return reopened_; }

 private:
  void retry(bool stalled);

  std::filesystem::path file_;
  Size cap_;
  VideoRoute route_;
  std::unique_ptr<VideoSource> source_;
  VideoTexture texture_;
  Clock::time_point last_picture_ = Clock::now();
  bool paused_;
  bool preroll_ready_ = false;
  bool reopened_ = false;
  bool learning_ = false;
};

}  // namespace nexiq
