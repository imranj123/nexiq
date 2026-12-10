#include "preview/live.h"

#include "preview/preview.h"
#include "render/gl.h"
#include "ui/layer.h"

namespace nexiq {

LivePreview::LivePreview(int port, std::string token) : server_("0.0.0.0", port), token_(std::move(token)) {}

void LivePreview::serve(const Panel& panel, std::vector<Key>& keys) {
  server_.serve(std::chrono::milliseconds(0), [&](const Request& r) -> Response {
    if (!same_secret(r.authorization, "Bearer " + token_)) {
      return {401, "application/json",
              R"json({"error":"this screen's preview needs its token (Settings › About)"})json"};
    }
    try {
      const Json about{
          {"id", "panel"}, {"screen", panel.state.value("screen", "")}, {"focused", panel.focused}};
      if (r.method == "GET" && r.path == "/screens") return {200, "application/json", list_screens().dump()};
      if (r.method == "GET" && r.path == "/sessions") {
        return {200, "application/json", Json{{"sessions", {about}}}.dump()};
      }
      if (r.method == "GET" && r.path == "/sessions/panel/screenshot") {
        const Size px = panel.pixels;
        std::vector<uint8_t> bottom_up(static_cast<size_t>(px.width) * px.height * 4);
        glPixelStorei(GL_PACK_ALIGNMENT, 1);
        glReadPixels(0, 0, px.width, px.height, GL_RGBA, GL_UNSIGNED_BYTE, bottom_up.data());
        std::vector<uint8_t> top_down(bottom_up.size());
        const size_t row = static_cast<size_t>(px.width) * 4;
        for (int y = 0; y < px.height; ++y) {
          std::copy_n(&bottom_up[row * static_cast<size_t>(px.height - 1 - y)], row,
                      &top_down[row * static_cast<size_t>(y)]);
        }
        const auto png = encode_png(px, top_down);
        return {200, "image/png", std::string(png.begin(), png.end())};
      }
      if (r.method == "GET" && r.path == "/sessions/panel/tree") {
        return {200, "application/json",
                Json{{"size", {{"width", panel.pixels.width}, {"height", panel.pixels.height}}},
                     {"state", panel.state},
                     {"root", describe_layers(panel.root, panel.focused, panel.animator)}}
                    .dump()};
      }
      if (r.method == "POST" && r.path == "/sessions/panel/keys") {
        const Json body = Json::parse(r.body);
        for (const Json& name : body.at("keys")) {
          const auto key = key_named(name.get<std::string>());
          if (!key)
            return {400, "application/json", Json{{"error", "no key " + name.get<std::string>()}}.dump()};
          keys.push_back(*key);
        }
        // They reach the screen on the next frame: ask for a screenshot to see them.
        return {200, "application/json", about.dump()};
      }
      if (r.path.starts_with("/sessions") || r.path == "/render") {
        return {404, "application/json",
                R"json({"error":"a screen previews itself: its one session is panel"})json"};
      }
    } catch (const std::exception& e) {
      return {400, "application/json", Json{{"error", e.what()}}.dump()};
    }
    return {404, "application/json", R"({"error":"no such call"})"};
  });
}

}  // namespace nexiq
