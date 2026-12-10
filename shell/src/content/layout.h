#pragma once

#include <memory>
#include <vector>

#include "daemon/models.h"
#include "media/playlist.h"
#include "render/icons.h"
#include "text/text.h"
#include "ui/view.h"

namespace nexiq {

class Images;

// A layout as content draws it: its zones, each with what it shows inlined
// from the program (OS 0's Program._expandLayout): a widget, a picture or
// clip, or a playlist that plays in place.
Json expand_layout(const Json& layout, const ContentProgram& program);

// What a widget zone draws (clock, weather, text, a menu board…), registered
// in content/widgets.cpp.
struct WidgetContext {
  std::chrono::system_clock::time_point now;
  Millis shown;  // since the zone came up
  Vec2 size;     // the zone, in design pixels
};
struct Widget {
  View (*view)(const Json& widget, const WidgetContext&) = nullptr;
  // The zone draws again only when this changes (a clock's second, a menu's
  // page); without it, once.
  std::string (*key)(const Json& widget, const WidgetContext&) = nullptr;
};
Widget widget_for(const std::string& type);

// A layout slide: zones placed by percentage and stacked by z, each a stage
// for its own playlist or a tree for its widget. It stays up as long as it is
// the only slide.
class LayoutMedia final : public Media {
 public:
  struct Kit {
    Images& images;
    Fonts& fonts;
    Icons& icons;
    Animator& animator;
    float density;
  };

  LayoutMedia(Json layout, Kit kit, Millis duration, bool alone);
  ~LayoutMedia() override;

  void attach(Layer& slot) override;
  bool ready() const override { return true; }
  bool failed() const override { return false; }
  void start(Clock::time_point at) override { started_ = at; }
  bool update(Clock::time_point display) override;
  std::optional<Nanos> remaining(Clock::time_point display) const override;
  bool finished(Clock::time_point display) const override;
  std::shared_ptr<const Texture> texture() const override { return nullptr; }

 private:
  struct Zone;
  void lay_out();

  Json layout_;
  Kit kit_;
  Millis duration_;
  bool alone_;
  Layer* slot_ = nullptr;
  std::vector<std::unique_ptr<Zone>> zones_;
  std::optional<Clock::time_point> started_;
  Clock::time_point attached_at_{};
};

}  // namespace nexiq
