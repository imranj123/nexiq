#include "app/content.h"

#include "media/images.h"
#include "ui/screens.h"

namespace nexiq {

ContentApp::ContentApp(Layer& stage, Fonts& fonts, Images& images, Icons& icons, Animator& animator,
                       DaemonActions* daemon)
    : slides_layer_(stage.add("slides")),
      host_(stage.add("pages"), fonts, images, icons, animator),
      images_(images),
      fonts_(fonts),
      icons_(icons),
      animator_(animator),
      daemon_(daemon) {}

ContentApp::~ContentApp() {
  end_play("played");
  report(Clock::now(), true);
}

void ContentApp::resize(Vec2 design, float density) {
  design_ = design;
  density_ = density;
  slides_layer_.set_frame({0, 0, design.x, design.y});
  host_.layer().set_frame({0, 0, design.x, design.y});
  host_.resize(design, density);
}

void ContentApp::start(std::vector<Slide> slides) {
  end_play("played");
  playlist_.reset();
  slides_ = std::move(slides);
  if (slides_.empty()) return;
  std::vector<PlaylistItem> items;
  for (const Slide& s : slides_) {
    PlaylistItem item{.kind = s.kind == "video" ? PlaylistItem::Kind::video : PlaylistItem::Kind::image,
                      .file = s.path,
                      .duration = Millis(s.duration_ms)};
    if (s.kind == "layout") {
      item.kind = PlaylistItem::Kind::layout;
      item.layout = expand_layout(s.layout, program_.value_or(ContentProgram{}));
    }
    items.push_back(std::move(item));
  }
  const auto panel = [this] {
    return Size{static_cast<int>(design_.x * density_), static_cast<int>(design_.y * density_)};
  };
  const bool alone = items.size() == 1;
  OpenMedia media = [this, alone,
                     plain = open_media(images_, panel)](const PlaylistItem& item) -> std::unique_ptr<Media> {
    if (item.kind != PlaylistItem::Kind::layout) return plain(item);
    return std::make_unique<LayoutMedia>(
        item.layout, LayoutMedia::Kit{images_, fonts_, icons_, animator_, density_}, item.duration, alone);
  };
  playlist_ =
      std::make_unique<Playlist>(slides_layer_, animator_, std::move(media), std::move(items), Millis(600));
}

void ContentApp::news(const DaemonNews& news, Clock::time_point) {
  if (news.state) state_ = news.state;
  if (news.program) program_ = news.program;
  for (const DaemonCommand& c : news.commands) {
    if (c.name == "refresh") known_ = false;
  }
  if (!state_ || !state_->setup_complete) return;
  const ContentProgram program = program_.value_or(ContentProgram{});
  const std::string signature = signature_of(program);
  if (!known_ || signature != signature_) {
    known_ = true;
    signature_ = signature;
    auto next = playable(slides_of(program));
    if (!(slides_.empty() && next.empty())) start(std::move(next));
  }
  show_page();
}

void ContentApp::show_page() {
  Page next;
  if (!playlist_ || playlist_->unavailable()) {
    const DeviceState& s = *state_;
    Json state{{"claimed", s.claimed},
               {"org", s.org},
               {"device_id", s.device_id},
               {"name", s.name},
               {"unavailable",
                (playlist_ && playlist_->unavailable()) || (program_ && !slides_of(*program_).empty())}};
    if (!s.claim_rejected.empty()) state["rejected"] = s.claim_rejected;
    if (s.pairing && s.cloud_online) {
      state.update({{"code", s.pairing->code},
                    {"claim_url", s.pairing->claim_url},
                    {"expires_at", s.pairing->expires_at}});
    }
    next = {"content.empty", state};
  }
  if (next.screen == shown_.screen && next.state == shown_.state) return;
  shown_ = next;
  if (next.screen.empty()) {
    host_.clear();
  } else if (const Screen* screen = screens().find(next.screen)) {
    host_.show(*screen, next.state);
  }
}

void ContentApp::end_play(const std::string& outcome) {
  if (!current_) return;
  current_->duration_ms = static_cast<int>(std::chrono::duration_cast<std::chrono::milliseconds>(
                                               std::chrono::system_clock::now() - current_->started)
                                               .count());
  current_->outcome = outcome;
  plays_.push_back(*current_);
  current_.reset();
}

void ContentApp::report(Clock::time_point now, bool all) {
  if (plays_.empty() || !daemon_ || (!all && now - reported_at_ < report_every)) return;
  reported_at_ = now;
  Json batch = Json::array();
  for (const PlayRecord& p : plays_) batch.push_back(to_json(p));
  daemon_->report_plays(batch);
  plays_.clear();
}

void ContentApp::press(Key key) { host_.press(key); }

void ContentApp::update(Clock::time_point display) {
  if (playlist_) {
    playlist_->update(display);
    for (const Playlist::Event& e : playlist_->take_events()) {
      if (e.index >= slides_.size()) continue;
      if (e.interrupted) {
        end_play("error");
        continue;
      }
      const Slide& s = slides_[e.index];
      PlayRecord play{.started = std::chrono::system_clock::now(),
                      .playlist_id = s.playlist_id,
                      .item_id = s.item_id,
                      .layout_id = s.layout_id,
                      .asset_id = s.asset_id};
      if (e.shown) {
        end_play("played");
        current_ = play;
      } else {
        play.outcome = "error";
        plays_.push_back(play);
      }
    }
  }
  if (state_ && state_->setup_complete) show_page();
  report(display, false);
  host_.update();
}

}  // namespace nexiq
