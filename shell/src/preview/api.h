#pragma once

#include <filesystem>
#include <map>
#include <memory>

#include "preview/http.h"
#include "preview/session.h"

namespace nexiq {

// The preview's calls, as HTTP (nexiq-preview serve; the MCP tools make the
// same requests). JSON in and out, PNGs as image/png:
//
//   GET    /screens                       every screen and its fixtures
//   POST   /render          {scene}       a PNG of the scene (?tree=1: its layer tree)
//   POST   /sessions        {scene} or {"app": {"fixture": name} | {"state": {...}}}
//   POST   /sessions/{id}/keys  {"keys": ["down", "select"], "settle_ms": 600}
//   POST   /sessions/{id}/time  {"ms": 500}
//   GET    /sessions/{id}/screenshot      a PNG of what it shows now
//   GET    /sessions/{id}/tree            its layer tree
//   GET    /sessions/{id}/daemon          what the app's fake nexiqd holds (what Setup saved)
//   DELETE /sessions/{id}
//
// With a token, every call needs "Authorization: Bearer <token>".
class PreviewApi {
 public:
  // `fixtures` holds nexiqd states an app session can start from by name.
  explicit PreviewApi(std::string token = {}, std::filesystem::path fixtures = {});
  ~PreviewApi();

  Response handle(const Request& request);

 private:
  Response route(const Request& request);
  Session& session(const std::string& id);
  Json about(const std::string& id);

  std::string token_;
  std::filesystem::path fixtures_;
  std::map<std::string, std::unique_ptr<Session>> sessions_;
  int opened_ = 0;
};

// Where nexiqd's sample states are in a checkout (protocol/player-fixtures).
std::filesystem::path default_daemon_fixtures();

}  // namespace nexiq
