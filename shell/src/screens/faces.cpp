#include "content/faces.h"

#include "ui/screens.h"

// The clock and weather cards as a layout's zone shows them, on black, at the
// zone's size. A fixture gives the time or the weather, never the network.
namespace nexiq {
namespace {

Vec2 size_of(const Json& s) { return {s.value("width", 480.0f), s.value("height", 270.0f)}; }

View on_black(View card) {
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .align = Place::centre,
          .justify = Place::centre,
          .fill = Color::black(1),
          .children = {std::move(card)}};
}

View clock(const Json& s) {
  std::tm t{};
  t.tm_hour = s.value("hour", 10);
  t.tm_min = s.value("minute", 10);
  t.tm_sec = s.value("second", 30);
  t.tm_wday = s.value("weekday", 4);
  t.tm_mon = s.value("month", 9);
  t.tm_mday = s.value("day", 23);
  return on_black(clock_face(t, size_of(s)));
}

View weather_card(const Json& s) {
  WeatherReport r;
  r.error = s.value("error", "");
  if (s.contains("city")) {
    r.now = WeatherNow{.city = s.value("city", ""),
                       .temperature = s.value("temperature", 0),
                       .high = s.value("high", 0),
                       .low = s.value("low", 0),
                       .code = s.value("code", 0),
                       .day = s.value("day", true)};
  }
  return on_black(weather_face(r, size_of(s)));
}

Json sky(const std::string& city, int temperature, int code, bool day) {
  return {{"city", city},
          {"temperature", temperature},
          {"high", temperature + 3},
          {"low", temperature - 5},
          {"code", code},
          {"day", day}};
}

}  // namespace

std::vector<Screen> face_screens() {
  return {{"clock",
           clock,
           {{"default", Json::object()},
            {"afternoon", {{"hour", 14}, {"minute", 45}, {"second", 5}}},
            {"evening", {{"hour", 18}, {"minute", 30}, {"second", 50}}},
            {"night", {{"hour", 23}, {"minute", 5}, {"second", 15}}},
            {"short", {{"height", 64}, {"width", 300}}}}},
          {"weather",
           weather_card,
           {{"default", sky("Colombo", 29, 2, true)},
            {"sunny", sky("Lisbon", 24, 0, true)},
            {"rain", sky("London", 12, 61, true)},
            {"snow", sky("Oslo", -4, 73, true)},
            {"storm", sky("Miami", 27, 95, true)},
            {"night", sky("Tokyo", 16, 0, false)},
            {"updating", Json::object()},
            {"unknown", {{"error", "No weather for “Atlantis”."}}}}}};
}

}  // namespace nexiq
