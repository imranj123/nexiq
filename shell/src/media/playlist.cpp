#include "media/playlist.h"

#include <algorithm>
#include <cmath>

#include "media/images.h"
#if defined(NEXIQ_VIDEO)
#include "media/video.h"
#endif

namespace nexiq {
namespace {

class Still final : public Media {
 public:
  Still(Images& images, ImageRequest request, Millis duration)
      : images_(images), request_(std::move(request)), duration_(duration) {
    images_.get(request_);
  }

  bool ready() const override { return texture_ != nullptr; }
  bool failed() const override { return images_.failed(request_); }
  void start(Clock::time_point at) override { started_ = at; }
  bool update(Clock::time_point) override {
    if (texture_) return false;
    texture_ = images_.get(request_);
    return texture_ != nullptr;
  }
  std::optional<Nanos> remaining(Clock::time_point display) const override {
    if (!started_) return std::nullopt;
    return std::max(Nanos(0), std::chrono::duration_cast<Nanos>(*started_ + duration_ - display));
  }
  bool finished(Clock::time_point display) const override {
    return started_ && display >= *started_ + duration_;
  }
  std::shared_ptr<const Texture> texture() const override { return texture_; }

 private:
  Images& images_;
  ImageRequest request_;
  Millis duration_;
  std::shared_ptr<const Texture> texture_;
  std::optional<Clock::time_point> started_;
};

#if defined(NEXIQ_VIDEO)
class Clip final : public Media {
 public:
  Clip(const std::filesystem::path& file, Size cap) : video_(file, cap, true) {}

  bool ready() const override { return video_.texture() != nullptr; }
  bool failed() const override { return video_.state() == VideoSource::State::failed; }
  void start(Clock::time_point) override {
    started_ = true;
    video_.play();
  }
  bool update(Clock::time_point display) override { return video_.update(display); }
  std::optional<Nanos> remaining(Clock::time_point) const override {
    return started_ ? video_.remaining() : std::nullopt;
  }
  bool finished(Clock::time_point) const override { return video_.state() == VideoSource::State::ended; }
  std::shared_ptr<const Texture> texture() const override { return video_.texture(); }

 private:
  Video video_;
  bool started_ = false;
};
#endif

}  // namespace

OpenMedia open_media(Images& images, std::function<Size()> panel_size) {
  return [&images, panel_size](const PlaylistItem& item) -> std::unique_ptr<Media> {
    const Size panel = panel_size();
#if defined(NEXIQ_VIDEO)
    if (item.kind == PlaylistItem::Kind::video)
      return std::make_unique<Clip>(item.file, video_cap_for(panel));
#endif
    return std::make_unique<Still>(images, ImageRequest{item.file, panel, item.fit.value_or(Fit::cover)},
                                   item.duration);
  };
}

Playlist::Playlist(Layer& stage, Animator& animator, OpenMedia open, std::vector<PlaylistItem> items,
                   Millis crossfade)
    : stage_(stage),
      animator_(animator),
      open_(std::move(open)),
      items_(std::move(items)),
      crossfade_(crossfade) {}

Playlist::~Playlist() {
  for (Slot* slot : {current_ ? &*current_ : nullptr, next_ ? &*next_ : nullptr}) {
    if (slot) drop(*slot);
  }
  for (Slot& slot : leaving_) drop(slot);
}

// The media first: a layout's zones live inside the slot's layer.
void Playlist::drop(Slot& slot) {
  slot.media.reset();
  slot.layer->remove();
}

std::optional<size_t> Playlist::showing() const {
  if (!current_) return std::nullopt;
  return current_->index;
}

void Playlist::prepare_next(Clock::time_point display) {
  if (next_ || items_.empty() || display < retry_at_) return;
  if (current_ && !current_->failed) {
    const auto left = current_->media->remaining(display);
    if (left && *left > lead) return;
  }
  const size_t index = upcoming_;
  upcoming_ = (upcoming_ + 1) % items_.size();
  Layer& layer =
      stage_.add("item").set_frame({0, 0, stage_.frame().width, stage_.frame().height}).set_opacity(0);
  next_ = Slot{index, open_(items_[index]), &layer};
  next_->media->attach(layer);
}

// Keeps a picture's or clip's shape: contain fits it inside the stage, cover
// fills the stage and crops what overflows.
void Playlist::place(Slot& slot) {
  const Rect stage{0, 0, stage_.frame().width, stage_.frame().height};
  const auto texture = slot.media->texture();
  if (!texture || stage.width <= 0 || stage.height <= 0) {
    slot.layer->set_frame(stage);
    return;
  }
  const PlaylistItem& item = items_[slot.index];
  const Fit how = item.fit.value_or(item.kind == PlaylistItem::Kind::video ? Fit::contain : Fit::cover);
  const float tw = static_cast<float>(texture->size().width);
  const float th = static_cast<float>(texture->size().height);
  const float stage_aspect = stage.width / stage.height;
  const float aspect = tw / th;
  if (how == Fit::contain) {
    const float s = std::min(stage.width / tw, stage.height / th);
    slot.layer->set_frame({(stage.width - tw * s) / 2, (stage.height - th * s) / 2, tw * s, th * s});
    slot.layer->set_image_crop({0, 0, 1, 1});
  } else {
    slot.layer->set_frame(stage);
    if (aspect > stage_aspect) {
      const float w = stage_aspect / aspect;
      slot.layer->set_image_crop({(1 - w) / 2, 0, w, 1});
    } else {
      const float h = aspect / stage_aspect;
      slot.layer->set_image_crop({0, (1 - h) / 2, 1, h});
    }
  }
}

bool Playlist::next_is_due(Clock::time_point display) const {
  if (!next_ || !next_->media->ready()) return false;
  return !current_ || current_->failed || current_->media->finished(display);
}

void Playlist::switch_to_next(Clock::time_point display) {
  Slot next = std::move(*next_);
  next_.reset();
  next.media->start(display);
  next.layer->set_image(next.media->texture());
  place(next);
  next.layer->raise();
  if (current_ && crossfade_ > Millis(0)) {
    animator_.animate(Tween{crossfade_, curves::ease_in_out}, [&] { next.layer->set_opacity(1); });
    leaving_.push_back(std::move(*current_));
    Layer* gone = leaving_.back().layer;
    animator_.animate(
        Tween{Millis(0), curves::linear, crossfade_}, [&] { gone->set_opacity(0); },
        [this, alive = std::weak_ptr<bool>(alive_), gone] {
          if (alive.expired()) return;
          std::erase_if(leaving_, [gone](Slot& s) {
            if (s.layer != gone) return false;
            drop(s);
            return true;
          });
        });
  } else {
    next.layer->set_opacity(1);
    if (current_) drop(*current_);
  }
  events_.push_back({next.index, true});
  current_ = std::move(next);
  failures_in_a_row_ = 0;
}

bool Playlist::update(Clock::time_point display) {
  if (items_.empty()) return false;
  bool changed = false;
  for (Slot* slot : {current_ ? &*current_ : nullptr, next_ ? &*next_ : nullptr}) {
    if (!slot || slot->failed) continue;
    if (slot->media->update(display)) {
      // Uploaded video can keep the same texture object while its pixels change.
      slot->layer->set_image(slot->media->texture()).invalidate();
      changed = true;
    }
    place(*slot);
  }
  for (Slot& slot : leaving_) slot.media->update(display);

  if (current_ && !current_->failed && current_->media->failed()) {
    current_->failed = true;
    events_.push_back({current_->index, false, true});
  }
  prepare_next(display);
  if (next_ && next_->media->failed()) {
    events_.push_back({next_->index, false});
    drop(*next_);
    next_.reset();
    if (++failures_in_a_row_ >= static_cast<int>(items_.size())) {
      retry_at_ = display + std::chrono::seconds(3);
      failures_in_a_row_ = 0;
    } else {
      prepare_next(display);
    }
  }
  if (next_is_due(display)) {
    switch_to_next(display);
    changed = true;
  }
  return changed;
}

std::optional<double> matching_refresh(double fps, double current, std::span<const double> available) {
  const auto near = [](double a, double b) { return std::abs(a - b) < 0.1; };
  const auto offered = [&](double rate) {
    return std::ranges::any_of(available, [&](double r) { return near(r, rate); });
  };
  for (const double rate : {50.0, 24.0, 60.0}) {
    const double cycles = rate / fps;
    if (std::abs(cycles - std::round(cycles)) > 0.01 || std::round(cycles) < 1) continue;
    if (near(current, rate)) return std::nullopt;
    if (offered(rate)) return rate;
  }
  return std::nullopt;
}

}  // namespace nexiq
