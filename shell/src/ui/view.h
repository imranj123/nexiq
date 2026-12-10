#pragma once

#include <filesystem>
#include <functional>
#include <optional>
#include <string>
#include <vector>

#include "media/picture.h"
#include "motion/animator.h"
#include "render/icons.h"
#include "text/text.h"
#include "ui/focus.h"
#include "ui/layer.h"

namespace nexiq {

class Animator;
class Images;

// How a node arrives the first time it appears (a menu board's pieces and
// pages): from these, to where the view puts it.
struct Enter {
  Millis delay{};
  Millis duration{700};
  Bezier curve = curves::ease_out;
  Vec2 from_offset;
  float from_scale = 1;
  std::optional<Spring> spring;
};

struct Travel {
  float distance;
  Millis duration;
  Millis delay{};
  bool alternate = false;
  bool operator==(const Travel&) const = default;
};

// Finite artwork choreography, played once on mount. Position values are offsets
// from the laid-out frame; other values are absolute. Refreshes do not restart it.
// The View's normal values describe its final/reduced-motion appearance.
struct ArrivalTrack {
  Property property;
  std::vector<Keyframe> frames;
  Tween timing;
};

// Sizes: a number of design pixels, or one of these.
inline constexpr float fit = -1;   // as large as the content
inline constexpr float fill = -2;  // the space left

enum class Axis : uint8_t { column, row, overlay };
enum class Place : uint8_t { start, centre, end };

struct Border {
  float width = 0;
  float alpha = 0;
  Color color = Color::white(1);  // white in the system design; menus colour theirs
};

struct Insets {
  float top = 0, right = 0, bottom = 0, left = 0;
  static constexpr Insets all(float v) { return {v, v, v, v}; }
  static constexpr Insets xy(float x, float y) { return {y, x, y, x}; }
};

// One node of a screen. Write it with designated initialisers, in the order
// the fields are declared:
//
//   View{.width = fill, .gap = 24, .align = Place::centre, .children = {...}}
//
// A node with text draws it; one with an image shows it; any node can have a
// fill, corners, a shadow and children laid out along its axis.
struct View {
  std::string id;
  // The remote can focus it (it needs an id); rows and lists share a group.
  bool focusable = false;
  std::string group;
  float width = fit;
  float height = fit;
  // In an overlay: pinned to the parent's edges, like CSS absolute positions.
  std::optional<float> left, right, top, bottom;
  Axis axis = Axis::column;
  float gap = 0;
  Insets padding;
  Place align = Place::start;    // across the axis
  Place justify = Place::start;  // along the axis
  Color fill;
  // With a second colour the fill is a linear gradient, at a CSS angle.
  std::optional<Color> fill_to;
  float gradient = 180;
  float radius = 0;
  Border border;
  Shadow shadow;
  // Frosted glass: what is behind it, blurred this much and more saturated.
  float backdrop = 0;
  float saturation = 1.6f;
  float opacity = 1;
  float scale = 1;
  // Degrees clockwise, about the centre.
  float rotate = 0;
  // Children are cut to its corners (and drawn into its cache).
  bool clips = false;
  // Drawn this many times larger, so it stays sharp when focus scales it up.
  float raster_scale = 1;
  // Seconds a turn: keeps rotating while shown (activity rings).
  float spin = 0;
  // Seconds a ripple: grows and fades over and over, after `pulse_delay`.
  float pulse = 0;
  float pulse_delay = 0;
  // Opacity-only wave for staged status graphics.
  float wave = 0;
  float wave_delay = 0;
  // Seconds a breath: grows 4%, shrinks 4% and back, over and over.
  float breathe = 0;
  std::optional<Enter> enter;
  std::optional<Travel> travel;
  std::vector<ArrivalTrack> arrival;
  std::optional<FlowStroke> flow_stroke;
  std::string text;
  TextStyle style;
  // A line icon from assets/icons, in the style's colour.
  std::string icon;
  float icon_stroke = 1.8f;
  std::filesystem::path image;
  Fit image_fit = Fit::cover;
  // Drawing of its own, in the node's box (a ring, a QR code).
  Layer::Paint paint;
  // Hosted toolkits draw through the same font service as native screens.
  std::function<void(Painter&, Vec2, Fonts&, Icons&)> host_paint;
  // Text exposed to previews when a hosted toolkit paints the visible glyphs.
  std::string semantic_text;
  std::vector<View> children;
};

inline View text(std::string words, TextStyle style, float width = fit) {
  return {.width = width, .text = std::move(words), .style = style};
}

inline View spacer() { return {.width = fill, .height = fill}; }

inline View icon(std::string name, float size, Color color, float stroke = 1.8f) {
  return {.width = size,
          .height = size,
          .style = {.color = color},
          .icon = std::move(name),
          .icon_stroke = stroke};
}

// Where layout put a node, relative to its parent, and its shaped text.
struct Placed {
  Rect frame;
  TextLayout text;
  std::vector<Placed> children;
};

Placed lay_out(const View& view, Vec2 size, const Fonts& fonts);

// Keeps a layer tree in step with a view: rendering again reuses the layers
// of nodes that are still there (matched by id, or by position), so changes
// can animate; nodes that went are removed and new ones appear in place.
class Tree {
 public:
  Tree(Layer& host, Fonts& fonts, Images& images, Icons& icons);
  ~Tree();
  Tree(const Tree&) = delete;
  Tree& operator=(const Tree&) = delete;

  // With an animator, changes to existing layers move with tv_motion::focus;
  // new layers start where they belong.
  void show(const View& view, Vec2 size, Animator* animator = nullptr);
  // Screen pixels to a design pixel, so pictures decode at the size shown.
  void set_density(float density) { density_ = density; }
  // Spinning nodes need an animator to turn them.
  void set_animator(Animator* animator) { spinner_ = animator; }
  // Once a frame: pictures that finished loading go on screen.
  void update();
  // Every picture is on screen (show the first frame only then).
  bool complete() const;
  Layer* find(std::string_view id) const;
  // What the remote can focus, where layout put it on screen.
  const std::vector<Focusable>& focusables() const { return focusables_; }

 private:
  struct Node;
  void mount(Node& node, const View& view, const Placed& placed, bool fresh, Vec2 origin);
  Node make(Layer& parent, const View& view);

  Layer& host_;
  Fonts& fonts_;
  Images& images_;
  Icons& icons_;
  std::unique_ptr<Node> root_;
  Animator* animator_ = nullptr;
  Animator* spinner_ = nullptr;
  float density_ = 1;
  std::vector<Focusable> focusables_;
};

}  // namespace nexiq
