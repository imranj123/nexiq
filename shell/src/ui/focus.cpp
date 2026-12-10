#include "ui/focus.h"

#include <algorithm>
#include <cmath>
#include <limits>

namespace nexiq {
namespace {

struct Edge {
  float along;   // how far it is in the direction
  float across;  // how far off the line it is
};

// Distance from `from` to `to`, measured edge to edge along the direction and
// centre to centre across it; empty when `to` is not in that direction.
std::optional<Edge> toward(const Rect& from, const Rect& to, Key direction) {
  const float fcx = from.x + from.width / 2, fcy = from.y + from.height / 2;
  const float tcx = to.x + to.width / 2, tcy = to.y + to.height / 2;
  switch (direction) {
    case Key::right:
      if (tcx <= fcx + 1) return std::nullopt;
      return Edge{std::max(0.0f, to.x - (from.x + from.width)), std::abs(tcy - fcy)};
    case Key::left:
      if (tcx >= fcx - 1) return std::nullopt;
      return Edge{std::max(0.0f, from.x - (to.x + to.width)), std::abs(tcy - fcy)};
    case Key::down:
      if (tcy <= fcy + 1) return std::nullopt;
      return Edge{std::max(0.0f, to.y - (from.y + from.height)), std::abs(tcx - fcx)};
    case Key::up:
      if (tcy >= fcy - 1) return std::nullopt;
      return Edge{std::max(0.0f, from.y - (to.y + to.height)), std::abs(tcx - fcx)};
    default:
      return std::nullopt;
  }
}

const Focusable* find(std::span<const Focusable> items, const std::string& id) {
  const auto it = std::ranges::find(items, id, &Focusable::id);
  return it == items.end() ? nullptr : &*it;
}

}  // namespace

void Focus::update(std::span<const Focusable> items) {
  if (items.empty()) {
    current_.clear();
    return;
  }
  if (!find(items, current_)) current_ = items.front().id;
  remember(items);
}

void Focus::set(const std::string& id, std::span<const Focusable> items) {
  if (!find(items, id)) return;
  current_ = id;
  remember(items);
}

void Focus::remember(std::span<const Focusable> items) {
  if (const Focusable* f = find(items, current_); f && !f->group.empty()) last_in_group_[f->group] = current_;
}

bool Focus::move(Key direction, std::span<const Focusable> items) {
  const Focusable* from = find(items, current_);
  if (!from) {
    update(items);
    return !current_.empty();
  }
  const Focusable* best = nullptr;
  float best_score = std::numeric_limits<float>::max();
  for (const Focusable& f : items) {
    if (&f == from) continue;
    const auto edge = toward(from->bounds, f.bounds, direction);
    if (!edge) continue;
    // Being out of line costs twice what distance does: a row's neighbour
    // wins over something nearer but off to the side.
    const float score = edge->along + 2 * edge->across;
    if (score < best_score) {
      best_score = score;
      best = &f;
    }
  }
  if (!best) return false;
  if (!best->group.empty() && best->group != from->group) {
    if (const auto it = last_in_group_.find(best->group); it != last_in_group_.end()) {
      if (const Focusable* remembered = find(items, it->second);
          remembered && toward(from->bounds, remembered->bounds, direction)) {
        best = remembered;
      }
    }
  }
  current_ = best->id;
  remember(items);
  return true;
}

}  // namespace nexiq
