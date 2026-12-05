#pragma once

#include <condition_variable>
#include <functional>
#include <map>
#include <mutex>
#include <thread>

#include "content/faces.h"

namespace nexiq {

// The weather for the places weather widgets name, from Open-Meteo as OS 0
// asked it (weather_face.dart): looked up on its own thread when a place is
// first asked for, and again every ten minutes. Drawing never waits for it.
class Weather {
 public:
  // GET a URL; the body, or nothing when it could not be reached.
  using Fetch = std::function<std::optional<std::string>(const std::string& url)>;

  explicit Weather(Fetch fetch);
  ~Weather();
  Weather(const Weather&) = delete;
  Weather& operator=(const Weather&) = delete;

  // What is known now; the first ask starts following the place.
  WeatherReport report(const std::string& place);
  // Looks the place up on the caller's thread (the worker, and tests).
  void update(const std::string& place);

  static std::optional<std::string> http_get(const std::string& url);

 private:
  void run();

  Fetch fetch_;
  std::mutex mutex_;
  std::condition_variable wake_;
  struct Place {
    WeatherReport report;
    std::chrono::steady_clock::time_point due{};
  };
  std::map<std::string, Place> places_;
  int versions_ = 0;
  bool stopping_ = false;
  std::thread worker_;
};

// The content process's weather.
Weather& weather();

}  // namespace nexiq
