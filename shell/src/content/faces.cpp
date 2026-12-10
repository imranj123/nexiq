#include "content/faces.h"

#include <algorithm>
#include <array>
#include <cmath>
#include <numbers>

#include "render/painter.h"

namespace nexiq {
namespace {

// OS 0 sized the cards in pixels of a 1080-line screen; the design has 720.
constexpr float px = 1 / 1.5f;

// ColorScheme.fromSeed's roles for each seed the cards use (Material colour
// utilities 0.11.1, tonal spot, as Flutter 3.29 makes them).
struct Scheme {
  unsigned primary, tertiary, primary_container, on_primary_container, secondary_container,
      on_secondary_container;
};

struct Seeded {
  unsigned seed;
  bool dark;
  Scheme scheme;
};

constexpr std::array<Seeded, 9> schemes{{
    {0x1565C0, true, {0xA9C7FF, 0xDCBCE1, 0x274777, 0xD6E3FF, 0x3E4758, 0xDAE2F9}},
    {0x3D4A8F, true, {0xBAC3FF, 0xE5BAD8, 0x394379, 0xDEE0FF, 0x434659, 0xDFE1F9}},
    {0x3D8FD4, false, {0x32628D, 0x695779, 0xCFE5FF, 0x134A74, 0xD6E4F7, 0x3A4857}},
    {0x5A7A90, false, {0x216487, 0x62597C, 0xC7E7FF, 0x004C6C, 0xD2E5F5, 0x374955}},
    {0x5B4B9A, true, {0xCBBEFF, 0xEEB8CB, 0x4A3E76, 0xE7DEFF, 0x484458, 0xE6DFF9}},
    {0x6B8CA8, true, {0x97CCF8, 0xD0BFE8, 0x014B71, 0xCBE6FF, 0x394956, 0xD4E4F6}},
    {0x7A8894, false, {0x246488, 0x64597C, 0xC8E6FF, 0x004C6E, 0xD3E5F5, 0x384956}},
    {0xE07A3D, true, {0xFFB68F, 0xCEC891, 0x703714, 0xFFDBCA, 0x5C4132, 0xFFDBCA}},
    {0xE8A317, false, {0x7D570E, 0x4F6442, 0xFFDEAE, 0x604100, 0xF9DFBB, 0x55442A}},
}};

const Scheme& scheme_for(unsigned seed, bool dark) {
  for (const Seeded& s : schemes) {
    if (s.seed == seed && s.dark == dark) return s.scheme;
  }
  return schemes[1].scheme;
}

Color colour(unsigned rgb, float alpha = 1) { return Color::hex(rgb, alpha); }

// The card's sizes, from its zone (OS 0's clamps, in its pixels).
struct Card {
  float w, h, m, radius, pad, label, big, small;
  bool short_zone;
};

Card card_for(Vec2 size) {
  const float w = size.x / px;
  const float h = size.y / px;
  const float m = std::min(w, h);
  return {w,
          h,
          m,
          std::clamp(m * 0.22f, 20.0f, 40.0f),
          std::clamp(m * 0.1f, 12.0f, 28.0f),
          std::clamp(m * 0.12f, 13.0f, 22.0f),
          std::clamp(h * 0.42f, 32.0f, 96.0f),
          std::clamp(m * 0.09f, 11.0f, 18.0f),
          h < 110};
}

// Two soft circles behind the words, in the scheme's colours.
std::vector<View> blobs(const Card& c, const Scheme& s, float a_alpha, float b_alpha, float a_size,
                        float b_size, Vec2 a_at, Vec2 b_at) {
  const auto blob = [&](Vec2 at, float radius, Color color) {
    const float d = radius * 2 * px;
    return View{.width = d,
                .height = d,
                .left = at.x * c.w * px - d / 2,
                .top = at.y * c.h * px - d / 2,
                .fill = color,
                .radius = d / 2};
  };
  return {blob(a_at, std::min(c.w, c.h) * a_size, colour(s.primary, a_alpha)),
          blob(b_at, std::min(c.w, c.h) * b_size, colour(s.tertiary, b_alpha))};
}

View chip(const std::string& words, const Card& c, const Scheme& s) {
  return {.padding = Insets::xy(c.small * 0.7f * px, c.small * 0.28f * px),
          .fill = colour(s.secondary_container),
          .radius = 999,
          .children = {text(words, {.size = c.small * 0.92f * px,
                                    .weight = Weight::medium,
                                    .color = colour(s.on_secondary_container)})}};
}

// The card: its colour, the blobs cut to its corners (drawn once), and what
// changes over them unclipped, so a tick redraws only what moved.
View card_frame(const Card& c, const Scheme& s, std::vector<View> blobs, std::vector<View> above) {
  View card{.width = c.w * px,
            .height = c.h * px,
            .axis = Axis::overlay,
            .fill = colour(s.primary_container),
            .radius = c.radius * px};
  card.children.push_back({.width = fill,
                           .height = fill,
                           .axis = Axis::overlay,
                           .radius = c.radius * px,
                           .clips = true,
                           .children = std::move(blobs)});
  for (View& v : above) card.children.push_back(std::move(v));
  return card;
}

// A round-ended line from `from`, `length` long, at `angle` (radians, clockwise from 3 o'clock).
void stroke(Painter& painter, Vec2 from, float angle, float start, float length, float width, Color color) {
  const float mid = start + length / 2;
  painter.fill(
      Mat4::translate(from.x + std::cos(angle) * mid, from.y + std::sin(angle) * mid) * Mat4::rotate_z(angle),
      {length + width, width}, width / 2, color);
}

const char* const weekdays[] = {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"};
const char* const short_days[] = {"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"};
const char* const months[] = {"Jan", "Feb", "Mar", "Apr", "May", "Jun",
                              "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"};

unsigned clock_seed(int hour) {
  if (hour >= 5 && hour < 11) return 0xE8A317;
  if (hour >= 11 && hour < 17) return 0x3D8FD4;
  if (hour >= 17 && hour < 20) return 0xE07A3D;
  return 0x3D4A8F;
}

unsigned weather_seed(int code, bool day) {
  if (!day) return 0x3D4A8F;
  if (code >= 95) return 0x5B4B9A;
  if (code >= 71) return 0x6B8CA8;
  if (code >= 51) return 0x1565C0;
  if (code == 45 || code == 48) return 0x7A8894;
  if (code >= 3) return 0x5A7A90;
  if (code == 2) return 0x3D8FD4;
  return 0xE8A317;
}

const char* weather_icon(int code, bool day) {
  if (code >= 95) return "weather-storm";
  if (code >= 71) return "weather-snow";
  if (code >= 51) return "weather-rain";
  if (code == 45 || code == 48) return "weather-fog";
  if (code >= 3) return "weather-cloud";
  if (code == 2) return "weather-partly";
  return day ? "weather-sun" : "weather-moon";
}

}  // namespace

std::string condition_of(int code, bool day) {
  if (code == 0) return day ? "Sunny" : "Clear";
  if (code == 1) return "Mostly clear";
  if (code == 2) return "Partly cloudy";
  if (code == 3) return "Overcast";
  if (code == 45 || code == 48) return "Foggy";
  if (code >= 51 && code <= 67) return "Rain";
  if (code >= 71 && code <= 77) return "Snow";
  if (code >= 80 && code <= 82) return "Showers";
  if (code >= 85 && code <= 86) return "Snow showers";
  if (code >= 95) return "Thunderstorm";
  return "Cloudy";
}

View clock_face(const std::tm& t, Vec2 size) {
  const Card c = card_for(size);
  const bool dark = !(t.tm_hour >= 5 && t.tm_hour < 17);
  const Scheme& s = scheme_for(clock_seed(t.tm_hour), dark);
  const Color ink = colour(s.on_primary_container);
  const Color mute = colour(s.on_primary_container, 0.72f);
  const float analog = std::clamp(c.m * 0.72f, 56.0f, 140.0f) * px;
  const int hour12 = t.tm_hour % 12 == 0 ? 12 : t.tm_hour % 12;
  char time[8];
  std::snprintf(time, sizeof time, "%d:%02d", hour12, t.tm_min);

  std::vector<View> back = blobs(c, s, 0.16f, 0.2f, 0.52f, 0.46f, {0.88f, 0.16f}, {0.1f, 0.94f});
  std::vector<View> layers;
  if (!c.short_zone) {
    const float hour = static_cast<float>(t.tm_hour % 12) + static_cast<float>(t.tm_min) / 60;
    const float minute = static_cast<float>(t.tm_min) + static_cast<float>(t.tm_sec) / 60;
    const float second = static_cast<float>(t.tm_sec);
    const Color ring = colour(s.primary, 0.35f);
    const Color hand_minute = colour(s.primary);
    const Color hand_second = colour(s.tertiary);
    // The one layer drawn again each second.
    layers.push_back(
        {.id = "hands",
         .width = analog,
         .height = analog,
         .right = c.pad * 0.35f * px,
         .top = (c.h * px - analog) / 2,
         .paint = [=](Painter& painter, Vec2 box) {
           constexpr float turn = 2 * std::numbers::pi_v<float>;
           const Vec2 mid{box.x / 2, box.y / 2};
           const float r = std::min(box.x, box.y) / 2;
           const float outer = r * 0.99f;
           painter.arc({mid.x - outer, mid.y - outer, outer * 2, outer * 2}, r * 0.06f, 0, 1, ring);
           for (int i = 0; i < 12; ++i) {
             const float a = static_cast<float>(i) / 12 * turn - turn / 4;
             const bool major = i % 3 == 0;
             const float inner = r * (major ? 0.78f : 0.84f);
             stroke(painter, mid, a, inner, r * 0.9f - inner, major ? r * 0.045f : r * 0.028f,
                    {ink.r, ink.g, ink.b, major ? 0.9f : 0.4f});
           }
           stroke(painter, mid, hour / 12 * turn - turn / 4, 0, r * 0.48f, r * 0.08f, ink);
           stroke(painter, mid, minute / 60 * turn - turn / 4, 0, r * 0.7f, r * 0.055f, hand_minute);
           stroke(painter, mid, second / 60 * turn - turn / 4, 0, r * 0.78f, r * 0.03f, hand_second);
           painter.fill({mid.x - r * 0.08f, mid.y - r * 0.08f, r * 0.16f, r * 0.16f}, r * 0.08f, ink);
         }});
  }
  View words{
      .width = fill,
      .height = fill,
      .padding = Insets::all(c.pad * px),
      .children = {
          text(weekdays[t.tm_wday],
               {.size = c.label * px, .weight = Weight::medium, .color = ink, .max_lines = 1}),
          spacer(),
          {.id = "time",
           .text = time,
           .style = {.size = c.big * px, .weight = Weight::medium, .color = ink, .line_height = 0.95f}},
          {.width = 1, .height = c.label * 0.2f * px},
          text(t.tm_hour < 12 ? "AM" : "PM", {.size = c.small * px, .color = mute})}};
  if (!c.short_zone) {
    words.children.push_back({.width = 1, .height = c.pad * 0.45f * px});
    words.children.push_back(
        chip(std::string(short_days[t.tm_wday]) + ", " + months[t.tm_mon] + " " + std::to_string(t.tm_mday),
             c, s));
  }
  layers.push_back(std::move(words));
  return card_frame(c, s, std::move(back), std::move(layers));
}

View weather_face(const WeatherReport& report, Vec2 size) {
  const Card c = card_for(size);
  const int code = report.now ? report.now->code : 2;
  const bool day = report.now ? report.now->day : true;
  const bool dark = !day || code >= 51;
  const Scheme& s = scheme_for(weather_seed(code, day), dark);
  const Color ink = colour(s.on_primary_container);
  const Color mute = colour(s.on_primary_container, 0.72f);
  const float glyph = std::clamp(c.m * 0.62f, 48.0f, 128.0f) * px;

  std::vector<View> back = blobs(c, s, 0.18f, 0.22f, 0.55f, 0.48f, {0.86f, 0.18f}, {0.12f, 0.92f});
  std::vector<View> layers;
  if (!c.short_zone) {
    // Inside the card (OS 0 let it run off the edge): it breathes on its own
    // layer, and clipping it would redraw the card each frame.
    layers.push_back({.id = "glyph",
                      .width = glyph,
                      .height = glyph,
                      .right = c.pad * 0.4f * px,
                      .top = c.pad * 0.4f * px,
                      .breathe = 8,
                      .style = {.color = colour(s.primary, 0.88f)},
                      .icon = weather_icon(code, day)});
  }
  View words{.width = fill, .height = fill, .padding = Insets::all(c.pad * px)};
  if (!report.now) {
    words.justify = Place::end;
    words.children.push_back(
        text(report.error.empty() ? "Updating…" : report.error, {.size = c.small * px, .color = mute}));
  } else {
    const WeatherNow& w = *report.now;
    words.children = {
        text(w.city, {.size = c.label * px, .weight = Weight::medium, .color = ink, .max_lines = 1}),
        spacer(),
        {.id = "temperature",
         .text = std::to_string(w.temperature) + "°",
         .style = {.size = c.big * px, .weight = Weight::medium, .color = ink, .line_height = 0.95f}},
        {.width = 1, .height = c.label * 0.2f * px},
        text(condition_of(w.code, w.day), {.size = c.small * px, .color = mute, .max_lines = 1})};
    if (!c.short_zone) {
      words.children.push_back({.width = 1, .height = c.pad * 0.45f * px});
      words.children.push_back(
          chip("H:" + std::to_string(w.high) + "°  L:" + std::to_string(w.low) + "°", c, s));
    }
  }
  layers.push_back(std::move(words));
  return card_frame(c, s, std::move(back), std::move(layers));
}

}  // namespace nexiq
