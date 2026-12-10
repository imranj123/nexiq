#include "preview/api.h"

#include <fstream>
#include <regex>

#include "core/assets.h"
#include "input/keys.h"

namespace nexiq {
namespace {

constexpr size_t max_sessions = 8;

Response json(const Json& j, int status = 200) { return {status, "application/json", j.dump()}; }
Response error(int status, const std::string& message) { return json({{"error", message}}, status); }
Response png(const std::vector<uint8_t>& bytes) {
  return {200, "image/png", std::string(bytes.begin(), bytes.end())};
}

Json body_of(const Request& r) { return r.body.empty() ? Json::object() : Json::parse(r.body); }

}  // namespace

std::filesystem::path default_daemon_fixtures() {
  return std::filesystem::weakly_canonical(assets_dir() / ".." / ".." / "protocol" / "player-fixtures");
}

PreviewApi::PreviewApi(std::string token, std::filesystem::path fixtures)
    : token_(std::move(token)), fixtures_(std::move(fixtures)) {}

PreviewApi::~PreviewApi() = default;

Response PreviewApi::handle(const Request& request) {
  if (!token_.empty() && !same_secret(request.authorization, "Bearer " + token_)) {
    return error(401, "this preview needs its token: Authorization: Bearer <token>");
  }
  try {
    return route(request);
  } catch (const Json::exception& e) {
    return error(400, std::string("bad JSON: ") + e.what());
  } catch (const std::invalid_argument& e) {
    return error(400, e.what());
  } catch (const std::out_of_range& e) {
    return error(404, e.what());
  } catch (const std::exception& e) {
    return error(500, e.what());
  }
}

Session& PreviewApi::session(const std::string& id) {
  const auto it = sessions_.find(id);
  if (it == sessions_.end()) throw std::out_of_range("no session " + id);
  return *it->second;
}

Json PreviewApi::about(const std::string& id) {
  Session& s = session(id);
  return {{"id", id}, {"screen", s.screen()}, {"focused", s.focused()}};
}

Response PreviewApi::route(const Request& r) {
  const std::string& path = r.path;
  if (path == "/screens" && r.method == "GET") return json(list_screens());
  if (path == "/render" && r.method == "POST") {
    const Rendered out = render(scene_from(body_of(r)));
    return r.query.contains("tree") ? json(out.tree) : png(out.png);
  }
  if (path == "/sessions" && r.method == "GET") {
    Json ids = Json::array();
    for (const auto& [id, s] : sessions_) ids.push_back(about(id));
    return json({{"sessions", ids}});
  }
  if (path == "/sessions" && r.method == "POST") {
    const Json body = body_of(r);
    if (sessions_.size() >= max_sessions) return error(429, "8 sessions are open: close one first");
    std::unique_ptr<Session> s;
    if (body.contains("app")) {
      const Json& app = body.at("app");
      Json state;
      if (app.contains("state")) {
        state = app.at("state");
      } else {
        const std::string name = app.value("fixture", "state-unclaimed");
        if (!std::regex_match(name, std::regex("[a-z0-9-]+")))
          throw std::invalid_argument("bad fixture name");
        std::ifstream in(fixtures_ / (name + ".json"));
        if (!in) throw std::invalid_argument("no nexiqd fixture " + name + " in " + fixtures_.string());
        state = Json::parse(in);
      }
      Scene size;
      if (body.contains("size")) size = scene_from({{"screen", "boot"}, {"size", body.at("size")}});
      s = std::make_unique<Session>(state, size.size, body.value("reduced_motion", false));
    } else {
      s = std::make_unique<Session>(scene_from(body));
    }
    const std::string id = "s" + std::to_string(++opened_);
    sessions_[id] = std::move(s);
    return json(about(id), 201);
  }
  static const std::regex one(R"(/sessions/([A-Za-z0-9]+)(/[a-z]+)?)");
  std::smatch m;
  if (!std::regex_match(path, m, one)) return error(404, "no such call: " + r.method + " " + path);
  const std::string id = m[1];
  const std::string what = m[2];
  Session& s = session(id);
  if (what.empty() && r.method == "DELETE") {
    sessions_.erase(id);
    return {204, "application/json", ""};
  }
  if (what == "/keys" && r.method == "POST") {
    const Json body = body_of(r);
    for (const Json& name : body.at("keys")) {
      const auto key = key_named(name.get<std::string>());
      if (!key)
        throw std::invalid_argument("no key called " + name.get<std::string>() +
                                    " (up, down, left, right, select, back, home, menu)");
      s.press(*key);
    }
    s.advance(std::clamp(body.value("settle_ms", 600), 0, 10000));
    return json(about(id));
  }
  if (what == "/time" && r.method == "POST") {
    s.advance(std::clamp(body_of(r).value("ms", 0), 0, 600000));
    return json(about(id));
  }
  if (what == "/screenshot" && r.method == "GET") return png(s.render().png);
  if (what == "/tree" && r.method == "GET") return json(s.render().tree);
  if (what == "/daemon" && r.method == "GET") return json(s.daemon_state());
  return error(404, "no such call: " + r.method + " " + path);
}

}  // namespace nexiq
