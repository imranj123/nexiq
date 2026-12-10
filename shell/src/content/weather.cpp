#include "content/weather.h"

#include <curl/curl.h>

#include <cmath>
#include <nlohmann/json.hpp>

namespace nexiq {
namespace {

using Json = nlohmann::json;
constexpr auto every = std::chrono::minutes(10);

std::string escaped(const std::string& s) {
  std::string out;
  for (unsigned char c : s) {
    if (std::isalnum(c) || c == '-' || c == '_' || c == '.' || c == '~') {
      out += static_cast<char>(c);
    } else {
      char hex[4];
      std::snprintf(hex, sizeof hex, "%%%02X", c);
      out += hex;
    }
  }
  return out;
}

int rounded(const Json& j, const char* key) {
  const auto it = j.find(key);
  return it != j.end() && it->is_number() ? static_cast<int>(std::lround(it->get<double>())) : 0;
}

int first_rounded(const Json& j, const char* key) {
  const auto it = j.find(key);
  if (it == j.end() || !it->is_array() || it->empty() || !(*it)[0].is_number()) return 0;
  return static_cast<int>(std::lround((*it)[0].get<double>()));
}

// What a place's lookup comes to: the weather, or what to say instead.
WeatherReport look_up(const std::string& place, const Weather::Fetch& fetch) {
  std::string query = place;
  query.erase(0, query.find_first_not_of(" \t"));
  query.erase(query.find_last_not_of(" \t") + 1);
  if (query.empty()) return {.error = "Set a city on this weather widget."};
  const auto unreachable = WeatherReport{.error = "Can’t reach weather."};
  try {
    const auto geo_body =
        fetch("https://geocoding-api.open-meteo.com/v1/search?name=" + escaped(query) + "&count=1");
    if (!geo_body) return unreachable;
    const Json geo = Json::parse(*geo_body);
    const Json hits = geo.value("results", Json::array());
    if (!hits.is_array() || hits.empty()) return {.error = "No weather for “" + query + "”."};
    const Json& hit = hits[0];
    char where[96];
    std::snprintf(where, sizeof where, "latitude=%.4f&longitude=%.4f", hit.value("latitude", 0.0),
                  hit.value("longitude", 0.0));
    const auto body = fetch(std::string("https://api.open-meteo.com/v1/forecast?") + where +
                            "&current=temperature_2m,weather_code,is_day"
                            "&daily=temperature_2m_max,temperature_2m_min&forecast_days=1&timezone=auto");
    if (!body) return unreachable;
    const Json forecast = Json::parse(*body);
    const Json current = forecast.value("current", Json::object());
    const Json daily = forecast.value("daily", Json::object());
    const auto city = hit.find("name");
    return {.now =
                WeatherNow{.city = city != hit.end() && city->is_string() ? city->get<std::string>() : query,
                           .temperature = rounded(current, "temperature_2m"),
                           .high = first_rounded(daily, "temperature_2m_max"),
                           .low = first_rounded(daily, "temperature_2m_min"),
                           .code = rounded(current, "weather_code"),
                           .day = rounded(current, "is_day") != 0}};
  } catch (const std::exception&) {
    return unreachable;
  }
}

size_t on_bytes(char* data, size_t size, size_t count, void* out) {
  auto* body = static_cast<std::string*>(out);
  if (body->size() > (1u << 20)) return 0;
  body->append(data, size * count);
  return size * count;
}

}  // namespace

Weather::Weather(Fetch fetch) : fetch_(std::move(fetch)) {}

Weather::~Weather() {
  {
    std::lock_guard lock(mutex_);
    stopping_ = true;
  }
  wake_.notify_all();
  if (worker_.joinable()) worker_.join();
}

WeatherReport Weather::report(const std::string& place) {
  std::lock_guard lock(mutex_);
  const auto [it, added] = places_.try_emplace(place);
  if (added) {
    if (!worker_.joinable()) worker_ = std::thread([this] { run(); });
    wake_.notify_all();
  }
  return it->second.report;
}

void Weather::update(const std::string& place) {
  WeatherReport next = look_up(place, fetch_);
  std::lock_guard lock(mutex_);
  Place& p = places_[place];
  // A failed lookup keeps what was known; the card says so only when it knows nothing.
  if (next.now || !p.report.now) {
    next.version = ++versions_;
    p.report = std::move(next);
  }
  p.due = std::chrono::steady_clock::now() + every;
}

void Weather::run() {
  std::unique_lock lock(mutex_);
  while (!stopping_) {
    const auto now = std::chrono::steady_clock::now();
    std::string due;
    auto next = now + every;
    for (const auto& [place, p] : places_) {
      if (p.due <= now) {
        due = place;
        break;
      }
      next = std::min(next, p.due);
    }
    if (due.empty()) {
      wake_.wait_until(lock, next);
      continue;
    }
    // Not looked at again until this lookup is done.
    places_[due].due = now + every;
    lock.unlock();
    update(due);
    lock.lock();
  }
}

std::optional<std::string> Weather::http_get(const std::string& url) {
  CURL* curl = curl_easy_init();
  if (!curl) return std::nullopt;
  std::string body;
  curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
  curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, on_bytes);
  curl_easy_setopt(curl, CURLOPT_WRITEDATA, &body);
  curl_easy_setopt(curl, CURLOPT_TIMEOUT_MS, 8000L);
  curl_easy_setopt(curl, CURLOPT_NOSIGNAL, 1L);
  curl_easy_setopt(curl, CURLOPT_PROTOCOLS_STR, "https");
  const CURLcode done = curl_easy_perform(curl);
  long status = 0;
  curl_easy_getinfo(curl, CURLINFO_RESPONSE_CODE, &status);
  curl_easy_cleanup(curl);
  if (done != CURLE_OK || status != 200) return std::nullopt;
  return body;
}

Weather& weather() {
  static Weather w(Weather::http_get);
  return w;
}

}  // namespace nexiq
