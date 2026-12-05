#include "motion/animator.h"

#include <algorithm>
#include <cmath>

namespace nexiq {
namespace {

constexpr float settled_offset = 1e-3f;
constexpr float settled_velocity = 1e-2f;
constexpr float longest_spring = 10;

bool moves(Property p) {
  switch (p) {
    case Property::opacity:
    case Property::fill_r:
    case Property::fill_g:
    case Property::fill_b:
    case Property::fill_a:
    case Property::shadow_opacity:
    case Property::border_alpha:
    case Property::fill_to_r:
    case Property::fill_to_g:
    case Property::fill_to_b:
    case Property::fill_to_a:
      return false;
    default:
      return true;
  }
}

float seconds(Animator::Clock::duration d) { return std::chrono::duration<float>(d).count(); }

}  // namespace

Animator::Animator() {
  channels_.reserve(256);
  groups_.reserve(32);
}

Animator::~Animator() {
  for (const Channel& c : channels_) c.layer->animations_ = nullptr;
}

void Animator::animate(const Motion& motion, const std::function<void()>& changes, Done done) {
  const Motion* outer_motion = motion_;
  const int outer_group = group_;
  LayerAnimations* outer = Layer::capturing_;
  motion_ = &motion;
  group_ = done ? open_group(std::move(done)) : -1;
  Layer::capturing_ = this;
  changes();
  Layer::capturing_ = outer;
  if (group_ >= 0 && groups_[static_cast<size_t>(group_)].remaining == 0) {
    Done now = std::move(groups_[static_cast<size_t>(group_)].done);
    groups_[static_cast<size_t>(group_)].done = nullptr;
    now();
  }
  motion_ = outer_motion;
  group_ = outer_group;
}

void Animator::immediately(const std::function<void()>& changes) {
  LayerAnimations* outer = Layer::capturing_;
  Layer::capturing_ = nullptr;
  changes();
  Layer::capturing_ = outer;
}

bool Animator::capture(Layer& layer, Property property, float to) {
  if (reduced_ && moves(property)) {
    stop(layer, property);
    return false;
  }
  const bool moving = std::ranges::any_of(
      channels_, [&](const Channel& c) { return c.layer == &layer && c.property == property; });
  if (!moving && layer.get(property) == to) return true;

  Channel c(layer, property, Kind::tween);
  c.to = to;
  if (reduced_) {
    c.tween = tv_motion::fade;
  } else if (const auto* spring = std::get_if<Spring>(motion_)) {
    c.kind = Kind::spring;
    c.spring = *spring;
    c.delay = spring->delay;
  } else {
    c.tween = std::get<Tween>(*motion_);
    c.delay = c.tween.delay;
  }
  c.group = group_;
  add(c);
  return true;
}

void Animator::keyframes(Layer& layer, Property property, std::initializer_list<Keyframe> frames,
                         Tween timing, Done done) {
  keyframes(layer, property, std::span<const Keyframe>(frames.begin(), frames.size()), timing,
            std::move(done));
}

void Animator::keyframes(Layer& layer, Property property, std::span<const Keyframe> frames, Tween timing,
                         Done done) {
  if (frames.empty()) return;
  Channel c(layer, property, Kind::keys);
  c.tween = timing;
  c.delay = timing.delay;
  c.key_count = std::min(frames.size(), max_keyframes);
  std::copy_n(frames.begin(), c.key_count, c.keys.begin());
  c.to = c.keys[c.key_count - 1].value;
  c.group = done ? open_group(std::move(done)) : -1;
  add(c);
}

void Animator::repeat(Layer& layer, Property property, std::initializer_list<Keyframe> frames, Tween timing) {
  stop(layer, property);
  Channel c(layer, property, Kind::keys);
  c.tween = timing;
  c.delay = timing.delay;
  c.repeats = true;
  c.key_count = std::min(frames.size(), max_keyframes);
  std::copy_n(frames.begin(), c.key_count, c.keys.begin());
  c.to = c.keys[c.key_count - 1].value;
  add(c);
}

void Animator::add(Channel channel) {
  channel.layer->animations_ = this;
  if (channel.group >= 0) ++groups_[static_cast<size_t>(channel.group)].remaining;
  channels_.push_back(channel);
}

int Animator::open_group(Done done) {
  for (size_t i = 0; i < groups_.size(); ++i) {
    if (groups_[i].remaining == 0 && !groups_[i].done) {
      groups_[i].done = std::move(done);
      return static_cast<int>(i);
    }
  }
  groups_.push_back({0, std::move(done)});
  return static_cast<int>(groups_.size() - 1);
}

void Animator::stop(Layer& layer, Property property) {
  for (Channel& c : channels_) {
    if (c.layer == &layer && c.property == property) finish(c);
  }
}

float Animator::target(const Layer& layer, Property property) const {
  for (auto c = channels_.rbegin(); c != channels_.rend(); ++c) {
    if (c->layer == &layer && c->property == property && !c->finished) return c->to;
  }
  return layer.get(property);
}

bool Animator::moving(const Layer& layer) const {
  return std::ranges::any_of(channels_, [&](const Channel& c) { return c.layer == &layer && !c.finished; });
}

void Animator::forget(Layer& layer) {
  for (Channel& c : channels_) {
    if (c.layer == &layer) finish(c);
  }
  std::erase_if(channels_, [&](const Channel& c) { return c.layer == &layer; });
}

void Animator::finish(Channel& c) {
  if (c.finished) return;
  c.finished = true;
  if (c.group >= 0) --groups_[static_cast<size_t>(c.group)].remaining;
}

void Animator::start(size_t index, Clock::time_point now) {
  Channel& c = channels_[index];
  c.started = true;
  c.from = c.layer->get(c.property);
  c.launch = 0;
  for (size_t i = 0; i < channels_.size(); ++i) {
    Channel& other = channels_[i];
    if (i == index || other.finished || !other.started || other.layer != c.layer ||
        other.property != c.property) {
      continue;
    }
    evaluate(other, now);
    c.from = other.value;
    c.launch = other.velocity;
    finish(other);
  }
  if (c.kind == Kind::keys) {
    c.from = c.keys[0].value;
    c.launch = 0;
  }
  c.value = c.from;
  c.velocity = c.launch;
}

void Animator::evaluate(Channel& c, Clock::time_point now) {
  const float elapsed = std::max(0.0f, seconds(now - c.begin));
  if (c.kind == Kind::spring) {
    const SpringState s = spring_at(c.spring, c.from - c.to, c.launch, elapsed);
    c.value = c.to + s.offset;
    c.velocity = s.velocity;
    if ((std::abs(s.offset) < settled_offset && std::abs(s.velocity) < settled_velocity) ||
        elapsed > longest_spring) {
      c.value = c.to;
      c.velocity = 0;
      finish(c);
    }
    return;
  }

  const float duration = seconds(c.tween.duration);
  if (c.repeats && duration > 0 && elapsed >= duration) {
    const auto turns = std::floor(elapsed / duration);
    c.begin += std::chrono::duration_cast<Clock::duration>(std::chrono::duration<float>(turns * duration));
    return evaluate(c, now);
  }
  const float u = duration > 0 ? std::min(elapsed / duration, 1.0f) : 1.0f;
  if (u >= 1) {
    c.value = c.to;
    c.velocity = 0;
    finish(c);
    return;
  }
  if (c.kind == Kind::tween) {
    // Eased from start to end, plus the speed it was launched with, fading out.
    const float change = c.to - c.from;
    const float rest = 1 - u;
    c.value = c.from + change * c.tween.curve.at(u) + c.launch * duration * u * rest * rest;
    c.velocity = change * c.tween.curve.slope(u) / duration + c.launch * rest * (1 - 3 * u);
    return;
  }
  size_t k = 0;
  while (k + 2 < c.key_count && u >= c.keys[k + 1].at) ++k;
  const Keyframe a = c.keys[k];
  const Keyframe b = c.keys[std::min(k + 1, c.key_count - 1)];
  const float span = std::max(b.at - a.at, 1e-6f);
  const float local = std::clamp((u - a.at) / span, 0.0f, 1.0f);
  c.value = a.value + (b.value - a.value) * c.tween.curve.at(local);
  c.velocity = (b.value - a.value) * c.tween.curve.slope(local) / (span * duration);
}

// A layer with nothing left moving forgets this animator, so either can go first.
void Animator::release_finished() {
  for (const Channel& c : channels_) {
    if (!c.finished) continue;
    const bool still =
        std::ranges::any_of(channels_, [&](const Channel& o) { return !o.finished && o.layer == c.layer; });
    if (!still) c.layer->animations_ = nullptr;
  }
  std::erase_if(channels_, [](const Channel& c) { return c.finished; });
}

bool Animator::tick(Clock::time_point now) {
  LayerAnimations* outer = Layer::capturing_;
  Layer::capturing_ = nullptr;
  for (size_t i = 0; i < channels_.size(); ++i) {
    Channel& c = channels_[i];
    if (c.finished) continue;
    if (!c.scheduled) {
      c.scheduled = true;
      c.begin = now + c.delay;
    }
    if (now < c.begin) continue;
    if (!c.started) start(i, now);
    evaluate(c, now);
    c.layer->set(c.property, c.value);
  }
  Layer::capturing_ = outer;

  release_finished();
  for (size_t i = 0; i < groups_.size(); ++i) {
    if (groups_[i].remaining == 0 && groups_[i].done) {
      Done done = std::move(groups_[i].done);
      groups_[i].done = nullptr;
      done();
    }
  }
  return running();
}

}  // namespace nexiq
