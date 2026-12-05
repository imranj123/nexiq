#pragma once

#include <ctime>
#include <optional>
#include <string>

#include "ui/view.h"

namespace nexiq {

// What Open-Meteo says now for a place (content/weather.h fetches it).
struct WeatherNow {
  std::string city;
  int temperature = 0, high = 0, low = 0;
  int code = 2;  // WMO weather code
  bool day = true;
};

struct WeatherReport {
  std::optional<WeatherNow> now;
  std::string error;  // said instead, in the TV's words
  int version = 0;    // goes up with each answer
};

// OS 0's clock and weather cards (clock_face.dart, weather_face.dart): Material
// 3 colours that follow the time of day or the sky, filling their zone.
View clock_face(const std::tm& local, Vec2 size);
View weather_face(const WeatherReport& report, Vec2 size);
std::string condition_of(int code, bool day);

}  // namespace nexiq
