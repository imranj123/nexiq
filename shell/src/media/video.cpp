#include "media/video.h"

#include <gst/app/gstappsink.h>
#include <gst/gst.h>
#include <gst/video/video.h>

#include <algorithm>
#include <cstdio>
#include <fstream>
#include <iterator>
#include <map>
#include <mutex>
#include <set>
#include <utility>

#if defined(NEXIQ_EGL)
#include <gst/allocators/gstdmabuf.h>
#endif

#include "render/dmabuf.h"

namespace nexiq {
namespace {

void start_gstreamer() {
  static std::once_flag once;
  std::call_once(once, [] { gst_init(nullptr, nullptr); });
}

bool has_element(const char* name) {
  GstElementFactory* factory = gst_element_factory_find(name);
  if (factory) gst_object_unref(factory);
  return factory != nullptr;
}

// VC4 copies a frame to a texture on the GPU only when its rows are packed as
// the ISP packs them (64 bytes); otherwise the CPU does, on the render thread.
constexpr int isp_width_step = 16;

struct FrameFit {
  GstElement* filter;
  Size cap;
  int step;
};

// Asks for the exact size once the clip's own is known. Left with a range,
// GStreamer stretches a clip whose fitted size isn't a whole even number.
GstPadProbeReturn fit_frames(GstPad*, GstPadProbeInfo* info, gpointer data) {
  GstEvent* event = GST_PAD_PROBE_INFO_EVENT(info);
  if (GST_EVENT_TYPE(event) != GST_EVENT_CAPS) return GST_PAD_PROBE_OK;
  GstCaps* caps = nullptr;
  gst_event_parse_caps(event, &caps);
  GstVideoInfo video;
  if (!gst_video_info_from_caps(&video, caps)) return GST_PAD_PROBE_OK;
  const auto* fit = static_cast<const FrameFit*>(data);
  const int width = static_cast<int>(gst_util_uint64_scale_int(
      static_cast<guint64>(GST_VIDEO_INFO_WIDTH(&video)), GST_VIDEO_INFO_PAR_N(&video),
      GST_VIDEO_INFO_PAR_D(&video)));
  const Size size = video_fit({width, GST_VIDEO_INFO_HEIGHT(&video)}, fit->cap, fit->step);
  GstCaps* old = nullptr;
  g_object_get(fit->filter, "caps", &old, nullptr);
  GstCaps* exact = gst_caps_copy(old);
  gst_caps_set_simple(exact, "width", G_TYPE_INT, size.width, "height", G_TYPE_INT, size.height, nullptr);
  g_object_set(fit->filter, "caps", exact, nullptr);
  gst_caps_unref(exact);
  gst_caps_unref(old);
  return GST_PAD_PROBE_OK;
}

// Clips that needed NV12, so they open straight away the next time round.
// Used on the render thread.
std::set<std::filesystem::path>& nv12_clips() {
  static std::set<std::filesystem::path> clips;
  return clips;
}

VideoRoute route_for(const std::filesystem::path& file) {
  return nv12_clips().contains(file) ? VideoRoute::isp_nv12 : VideoSource::first_route();
}

}  // namespace

std::optional<size_t> due_frame(std::span<const Nanos> times, Nanos display) {
  std::optional<size_t> due;
  for (size_t i = 0; i < times.size() && times[i] <= display; ++i) due = i;
  return due;
}

Size video_cap(const std::filesystem::path& model) {
  std::ifstream in(model);
  const std::string name{std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>()};
  const bool small =
      name.find("Raspberry Pi 3") != std::string::npos || name.find("Zero 2") != std::string::npos;
  if (small) return {1280, 720};
  return name.empty() ? Size{3840, 2160} : Size{1920, 1080};
}

Size video_cap_for(Size panel, Size board) {
  if (panel.width <= 0 || panel.height <= 0) return board;
  if (panel.height > panel.width && board.width > board.height) std::swap(board.width, board.height);
  return {std::min(panel.width, board.width), std::min(panel.height, board.height)};
}

Size video_fit(Size video, Size cap, int step) {
  if (video.width <= 0 || video.height <= 0) return cap;
  constexpr int smallest = 32;  // the ISP's
  const int64_t w = video.width, h = video.height;
  int width = static_cast<int>(std::min({w, int64_t{cap.width}, cap.height * w / h}));
  width = std::max(width / step * step, smallest);
  const int height = static_cast<int>(std::min<int64_t>((2 * width * h + w) / (2 * w), cap.height));
  return {width, std::max(height / 2 * 2, smallest)};
}

std::optional<VideoAttempt> next_attempt(VideoRoute route, bool stalled, bool lowered, bool smaller) {
  if (route == VideoRoute::isp_nv12) return VideoAttempt{VideoRoute::software, true};
  if (route == VideoRoute::isp && !stalled) return VideoAttempt{VideoRoute::isp_nv12, lowered};
  if (!lowered && (stalled || smaller)) return VideoAttempt{route, true};
  return std::nullopt;
}

VideoRoute VideoSource::first_route() {
  start_gstreamer();
  return has_element("v4l2convert") ? VideoRoute::isp : VideoRoute::software;
}

VideoSource::VideoSource(const std::filesystem::path& file, Size cap, bool paused, VideoRoute route)
    : paused_(paused) {
  start_gstreamer();
  const bool isp = route != VideoRoute::software;
  const std::string convert =
      std::string(route == VideoRoute::isp_nv12 ? "video/x-raw,format=NV12 ! " : "") +
      (isp ? "v4l2convert name=convert output-io-mode=dmabuf-import capture-io-mode=dmabuf ! "
             "capsfilter name=fit caps=\"video/x-raw,format=BGRx"
           : "videoconvert name=convert ! videoscale method=lanczos ! "
             "capsfilter name=fit caps=\"video/x-raw,format=RGBA");
  const std::string description =
      "uridecodebin name=source caps=video/x-raw(ANY) expose-all-streams=false ! " + convert + ",width=[2," +
      std::to_string(cap.width) + "],height=[2," + std::to_string(cap.height) +
      "],pixel-aspect-ratio=1/1\" ! appsink name=sink sync=false max-buffers=1 drop=false "
      "enable-last-sample=false";
  GError* failure = nullptr;
  pipeline_ = gst_parse_launch(description.c_str(), &failure);
  if (failure) {
    error_ = failure->message;
    g_error_free(failure);
    state_ = State::failed;
    return;
  }
  GstElement* source = gst_bin_get_by_name(GST_BIN(pipeline_), "source");
  gchar* uri = gst_filename_to_uri(file.c_str(), nullptr);
  g_object_set(source, "uri", uri, nullptr);
  g_free(uri);
  gst_object_unref(source);
  GstElement* converter = gst_bin_get_by_name(GST_BIN(pipeline_), "convert");
  GstPad* frames = gst_element_get_static_pad(converter, "sink");
  gst_pad_add_probe(
      frames, GST_PAD_PROBE_TYPE_EVENT_DOWNSTREAM, fit_frames,
      new FrameFit{gst_bin_get_by_name(GST_BIN(pipeline_), "fit"), cap, isp ? isp_width_step : 2},
      [](gpointer data) {
        auto* fit = static_cast<FrameFit*>(data);
        gst_object_unref(fit->filter);
        delete fit;
      });
  gst_object_unref(frames);
  gst_object_unref(converter);
  sink_ = gst_bin_get_by_name(GST_BIN(pipeline_), "sink");
  if (gst_element_set_state(pipeline_, paused ? GST_STATE_PAUSED : GST_STATE_PLAYING) ==
      GST_STATE_CHANGE_FAILURE) {
    error_ = "cannot play " + file.string();
    state_ = State::failed;
  }
}

VideoSource::~VideoSource() {
  for (const Queued& q : queue_) gst_sample_unref(q.sample);
  if (pipeline_) gst_element_set_state(pipeline_, GST_STATE_NULL);
  if (sink_) gst_object_unref(sink_);
  if (pipeline_) gst_object_unref(pipeline_);
}

void VideoSource::read_bus() {
  GstBus* bus = gst_element_get_bus(pipeline_);
  while (GstMessage* message =
             gst_bus_pop_filtered(bus, static_cast<GstMessageType>(GST_MESSAGE_ERROR | GST_MESSAGE_EOS))) {
    if (GST_MESSAGE_TYPE(message) == GST_MESSAGE_EOS) {
      end_of_stream_ = true;
    } else {
      GError* failure = nullptr;
      gst_message_parse_error(message, &failure, nullptr);
      error_ = failure ? failure->message : "video error";
      if (failure) g_error_free(failure);
      state_ = State::failed;
    }
    gst_message_unref(message);
  }
  gst_object_unref(bus);
}

void VideoSource::fill_queue() {
  while (queue_.size() < 2) {
    GstSample* sample = gst_app_sink_try_pull_sample(GST_APP_SINK(sink_), 0);
    if (!sample) return;
    const GstBuffer* buffer = gst_sample_get_buffer(sample);
    const GstSegment* segment = gst_sample_get_segment(sample);
    const guint64 running = gst_segment_to_running_time(segment, GST_FORMAT_TIME, GST_BUFFER_PTS(buffer));
    const Nanos time = GST_CLOCK_TIME_IS_VALID(running) ? Nanos(running)
                       : queue_.empty()                 ? Nanos(0)
                                                        : queue_.back().time;
    queue_.push_back({sample, time});
  }
}

std::optional<Nanos> VideoSource::running_time_at(Clock::time_point display) const {
  GstClock* clock = gst_element_get_clock(pipeline_);
  if (!clock) return std::nullopt;
  const auto now = static_cast<int64_t>(gst_clock_get_time(clock));
  gst_object_unref(clock);
  const auto base = static_cast<int64_t>(gst_element_get_base_time(pipeline_));
  return Nanos(now - base) + std::chrono::duration_cast<Nanos>(display - Clock::now());
}

void VideoSource::play() {
  if (!paused_ || state_ == State::failed) return;
  paused_ = false;
  gst_element_set_state(pipeline_, GST_STATE_PLAYING);
}

std::optional<Nanos> VideoSource::remaining() const {
  gint64 duration = 0, position = 0;
  if (!pipeline_ || !gst_element_query_duration(pipeline_, GST_FORMAT_TIME, &duration) ||
      !gst_element_query_position(pipeline_, GST_FORMAT_TIME, &position) || duration <= 0) {
    return std::nullopt;
  }
  return Nanos(std::max<gint64>(0, duration - position));
}

GstSample* VideoSource::frame_for(Clock::time_point display) {
  if (state_ == State::failed || state_ == State::ended) return nullptr;
  read_bus();
  if (state_ == State::failed) return nullptr;
  if (paused_) {
    if (preroll_shown_) return nullptr;
    GstSample* first = gst_app_sink_try_pull_preroll(GST_APP_SINK(sink_), 0);
    preroll_shown_ = first != nullptr;
    return first;
  }
  fill_queue();
  if (queue_.empty()) {
    if (end_of_stream_) state_ = State::ended;
    return nullptr;
  }

  std::optional<size_t> due = 0;
  if (state_ == State::playing) {
    Nanos times[2];
    for (size_t i = 0; i < queue_.size(); ++i) times[i] = queue_[i].time;
    if (const auto running = running_time_at(display)) due = due_frame({times, queue_.size()}, *running);
  }
  if (!due) return nullptr;
  state_ = State::playing;
  for (size_t i = 0; i < *due; ++i) {
    gst_sample_unref(queue_.front().sample);
    queue_.pop_front();
  }
  GstSample* sample = queue_.front().sample;
  queue_.pop_front();
  return sample;
}

#if defined(NEXIQ_EGL)
struct VideoTexture::Imports {
  // A decoder reuses a few buffers, so each is imported once.
  std::map<int, std::shared_ptr<Texture>> by_fd;

  static uint32_t format_of(GstVideoFormat format) {
    switch (format) {
      case GST_VIDEO_FORMAT_BGRx:
        return fourcc('X', 'R', '2', '4');
      case GST_VIDEO_FORMAT_BGRA:
        return fourcc('A', 'R', '2', '4');
      case GST_VIDEO_FORMAT_RGBx:
        return fourcc('X', 'B', '2', '4');
      case GST_VIDEO_FORMAT_RGBA:
        return fourcc('A', 'B', '2', '4');
      default:
        return 0;
    }
  }

  std::shared_ptr<Texture> import(GstBuffer* buffer, const GstVideoInfo& info) {
    GstMemory* memory = gst_buffer_peek_memory(buffer, 0);
    const uint32_t format = format_of(GST_VIDEO_INFO_FORMAT(&info));
    if (!gst_is_dmabuf_memory(memory) || !format) return nullptr;
    const int fd = gst_dmabuf_memory_get_fd(memory);
    if (const auto found = by_fd.find(fd); found != by_fd.end()) return found->second;
    if (by_fd.size() >= 16) by_fd.clear();
    const GstVideoMeta* meta = gst_buffer_get_video_meta(buffer);
    const auto offset = static_cast<uint32_t>(
        (meta ? meta->offset[0] : GST_VIDEO_INFO_PLANE_OFFSET(&info, 0)) + memory->offset);
    const auto stride = static_cast<uint32_t>(meta ? meta->stride[0] : GST_VIDEO_INFO_PLANE_STRIDE(&info, 0));
    auto texture = import_dmabuf(fd, {GST_VIDEO_INFO_WIDTH(&info), GST_VIDEO_INFO_HEIGHT(&info)}, format,
                                 stride, offset, 0x00ffffffffffffffULL);
    if (texture) by_fd[fd] = texture;
    return texture;
  }
};
#else
struct VideoTexture::Imports {
  std::shared_ptr<Texture> import(GstBuffer*, const GstVideoInfo&) { return nullptr; }
};
#endif

VideoTexture::VideoTexture() : imports_(std::make_unique<Imports>()) {}

VideoTexture::~VideoTexture() {
  texture_.reset();
  imports_.reset();
  if (shown_) gst_sample_unref(shown_);
  if (previous_) gst_sample_unref(previous_);
}

bool VideoTexture::show(GstSample* sample) {
  GstBuffer* buffer = gst_sample_get_buffer(sample);
  GstVideoInfo info;
  if (!buffer || !gst_video_info_from_caps(&info, gst_sample_get_caps(sample))) {
    gst_sample_unref(sample);
    return false;
  }
  if (auto imported = imports_->import(buffer, info)) {
    texture_ = std::move(imported);
    zero_copy_ = true;
  } else {
    GstVideoFrame frame;
    if (!gst_video_frame_map(&frame, &info, buffer, GST_MAP_READ)) {
      gst_sample_unref(sample);
      return false;
    }
    const Size size{GST_VIDEO_INFO_WIDTH(&info), GST_VIDEO_INFO_HEIGHT(&info)};
    const auto* pixels = static_cast<const uint8_t*>(GST_VIDEO_FRAME_PLANE_DATA(&frame, 0));
    const auto stride = static_cast<size_t>(GST_VIDEO_FRAME_PLANE_STRIDE(&frame, 0));
    const auto row = static_cast<size_t>(size.width) * 4;
    const bool bgr = GST_VIDEO_INFO_FORMAT(&info) == GST_VIDEO_FORMAT_BGRx ||
                     GST_VIDEO_INFO_FORMAT(&info) == GST_VIDEO_FORMAT_BGRA;
    scratch_.resize(row * static_cast<size_t>(size.height));
    for (int y = 0; y < size.height; ++y) {
      const uint8_t* from = pixels + stride * static_cast<size_t>(y);
      uint8_t* to = &scratch_[row * static_cast<size_t>(y)];
      if (!bgr) {
        std::copy_n(from, row, to);
        continue;
      }
      for (size_t x = 0; x < row; x += 4) {
        to[x] = from[x + 2], to[x + 1] = from[x + 1], to[x + 2] = from[x], to[x + 3] = 255;
      }
    }
    gst_video_frame_unmap(&frame);
    if (!uploaded_ || uploaded_->size().width != size.width || uploaded_->size().height != size.height) {
      uploaded_ = std::make_shared<Texture>(size);
    }
    glBindTexture(GL_TEXTURE_2D, uploaded_->id());
    glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
    glTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, size.width, size.height, GL_RGBA, GL_UNSIGNED_BYTE,
                    scratch_.data());
    texture_ = uploaded_;
    zero_copy_ = false;
  }
  if (previous_) gst_sample_unref(previous_);
  previous_ = shown_;
  shown_ = sample;
  return true;
}

Video::Video(std::filesystem::path file, Size cap, bool paused)
    : file_(std::move(file)),
      cap_(cap),
      route_(route_for(file_)),
      source_(std::make_unique<VideoSource>(file_, cap_, paused, route_)),
      paused_(paused) {}

void Video::play() {
  if (!paused_ || !source_) return;
  paused_ = false;
  preroll_ready_ = false;
  last_picture_ = Clock::now();
  source_->play();
}

void Video::retry(bool stalled) {
  const Size lower = video_cap_for(cap_, {1280, 720});
  const bool smaller = lower.width < cap_.width || lower.height < cap_.height;
  const auto next = next_attempt(route_, stalled, reopened_, smaller);
  std::fprintf(stderr, "video %s: %s; %s\n", file_.filename().c_str(),
               stalled ? "stalled" : source_->error().c_str(), next ? "trying again" : "giving up");
  source_.reset();
  if (!next) return;
  route_ = next->route;
  learning_ = route_ == VideoRoute::isp_nv12;
  reopened_ = next->lower;
  source_ = std::make_unique<VideoSource>(file_, next->lower ? lower : cap_, paused_, route_);
  last_picture_ = Clock::now();
}

bool Video::update(Clock::time_point display) {
  if (!source_) return false;
  if (GstSample* sample = source_->frame_for(display)) {
    if (texture_.show(sample)) {
      last_picture_ = Clock::now();
      preroll_ready_ = paused_;
      if (std::exchange(learning_, false)) nv12_clips().insert(file_);
      return true;
    }
  }
  const auto now = Clock::now();
  const bool failed = source_->state() == VideoSource::State::failed;
  const bool stalled =
      !preroll_ready_ && state() != VideoSource::State::ended && now - last_picture_ > stall_after;
  if (failed || stalled) retry(!failed);
  return false;
}

}  // namespace nexiq
