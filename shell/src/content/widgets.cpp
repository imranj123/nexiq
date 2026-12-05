#include <ctime>
#include <map>

#include "content/faces.h"
#include "content/layout.h"
#include "content/menu_board.h"
#include "content/weather.h"
#include "ui/kit.h"

// What a layout's widget zones draw, as OS 0's layout_slide.dart chose.
namespace nexiq {
namespace {

View label_of(const std::string& words, bool faint) {
  return {.width = fill,
          .height = fill,
          .padding = Insets::all(24),
          .align = Place::centre,
          .justify = Place::centre,
          .children = {text(words, {.size = 28,
                                    .weight = Weight::medium,
                                    .color = Color::white(faint ? 0.35f : 0.92f),
                                    .align = Align::centre})}};
}

Json config_of(const Json& widget) {
  const auto it = widget.find("config");
  return it != widget.end() && it->is_object() ? *it : Json::object();
}

std::string name_of(const Json& widget, const std::string& otherwise = "") {
  const auto it = widget.find("name");
  return it != widget.end() && it->is_string() ? it->get<std::string>() : otherwise;
}

View label(const Json& widget, const WidgetContext&) {
  return label_of(name_of(widget), widget.value("faint", false));
}

View text_widget(const Json& widget, const WidgetContext&) {
  const Json config = config_of(widget);
  const auto it = config.find("text");
  return label_of(it != config.end() && it->is_string() ? it->get<std::string>() : name_of(widget), false);
}

View url_widget(const Json& widget, const WidgetContext&) {
  const Json config = config_of(widget);
  const auto it = config.find("url");
  return label_of(it != config.end() && it->is_string() ? it->get<std::string>() : name_of(widget), false);
}

View menu_widget(const Json& widget, const WidgetContext& c) {
  const Json config = config_of(widget);
  const auto menu = config.find("menu");
  if (menu == config.end() || !menu->is_object()) return label_of(name_of(widget, "Menu"), true);
  return menu_board(*menu, c.size, c.shown);
}

std::string menu_key(const Json& widget, const WidgetContext& c) {
  const Json config = config_of(widget);
  const auto menu = config.find("menu");
  return menu == config.end() || !menu->is_object() ? "" : menu_pages_key(*menu, c.shown);
}

std::tm local(std::chrono::system_clock::time_point now) {
  const std::time_t t = std::chrono::system_clock::to_time_t(now);
  std::tm out{};
  localtime_r(&t, &out);
  return out;
}

View clock_widget(const Json&, const WidgetContext& c) { return clock_face(local(c.now), c.size); }

// Each second, for the hands; a card too short for them changes each minute.
std::string clock_key(const Json&, const WidgetContext& c) {
  const auto seconds = std::chrono::duration_cast<std::chrono::seconds>(c.now.time_since_epoch()).count();
  return std::to_string(c.size.y * 1.5f < 110 ? seconds / 60 : seconds);
}

std::string place_of(const Json& widget) {
  const Json config = config_of(widget);
  const auto it = config.find("location");
  std::string place = it != config.end() && it->is_string() ? it->get<std::string>() : "";
  place.erase(0, place.find_first_not_of(" \t"));
  place.erase(place.find_last_not_of(" \t") + 1);
  return place.empty() ? name_of(widget) : place;
}

View weather_widget(const Json& widget, const WidgetContext& c) {
  return weather_face(weather().report(place_of(widget)), c.size);
}

std::string weather_key(const Json& widget, const WidgetContext&) {
  return std::to_string(weather().report(place_of(widget)).version);
}

}  // namespace

Widget widget_for(const std::string& type) {
  static const std::map<std::string, Widget> widgets{{"label", {label}},
                                                     {"text", {text_widget}},
                                                     {"rss", {url_widget}},
                                                     {"webpage", {url_widget}},
                                                     {"menu", {menu_widget, menu_key}},
                                                     {"clock", {clock_widget, clock_key}},
                                                     {"weather", {weather_widget, weather_key}}};
  const auto it = widgets.find(type);
  return it == widgets.end() ? widgets.at("label") : it->second;
}

}  // namespace nexiq
