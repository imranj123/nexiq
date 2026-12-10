#include "preview/mcp.h"

#include <curl/curl.h>

namespace nexiq {
namespace {

Json schema(Json properties, std::vector<std::string> required = {}) {
  return {{"type", "object"}, {"properties", std::move(properties)}, {"required", std::move(required)}};
}

const Json& scene_properties() {
  static const Json p = {
      {"screen", {{"type", "string"}, {"description", "Screen id (list_screens), e.g. setup.region"}}},
      {"fixture", {{"type", "string"}, {"description", "A sample state of the screen; default: default"}}},
      {"state", {{"type", "object"}, {"description", "The screen's state itself, instead of a fixture"}}},
      {"focus", {{"type", "string"}, {"description", "Id of the item to focus"}}},
      {"time_ms", {{"type", "integer"}, {"description", "Milliseconds after the screen appeared"}}},
      {"size", {{"type", "object"}, {"description", "{width, height} in pixels; default 1280x720"}}},
      {"reduced_motion", {{"type", "boolean"}}}};
  return p;
}

const Json session_id = {{"type", "string"}, {"description", "From open_session"}};

Json tools() {
  return Json::array({
      {{"name", "list_screens"},
       {"description", "Every NEXIQ OS screen and its sample states (fixtures)."},
       {"inputSchema", schema(Json::object())}},
      {{"name", "render_screen"},
       {"description", "A picture of one screen in a state, as the TV draws it."},
       {"inputSchema", schema(scene_properties(), {"screen"})}},
      {{"name", "open_session"},
       {"description",
        "Keeps a screen, or the whole TV, on so keys and time can move it. Give a screen (and fixture or "
        "state), or app: {fixture: \"state-unclaimed\"} or app: {state: {...}} to run the real system "
        "interface on a fake nexiqd, from the Setup Assistant on."},
       {"inputSchema", schema([] {
          Json p = scene_properties();
          p["app"] = {{"type", "object"}, {"description", "{fixture: name} or {state: nexiqd's state}"}};
          return p;
        }())}},
      {{"name", "press_keys"},
       {"description",
        "Presses remote keys in a session: up, down, left, right, select, back, home, menu. Then "
        "waits settle_ms (default 600) for the screen to settle."},
       {"inputSchema", schema({{"session", session_id},
                               {"keys", {{"type", "array"}, {"items", {{"type", "string"}}}}},
                               {"settle_ms", {{"type", "integer"}}}},
                              {"session", "keys"})}},
      {{"name", "advance_time"},
       {"description", "Lets time pass in a session (animations, timers)."},
       {"inputSchema", schema({{"session", session_id}, {"ms", {{"type", "integer"}}}}, {"session", "ms"})}},
      {{"name", "screenshot"},
       {"description", "A picture of what a session shows now."},
       {"inputSchema", schema({{"session", session_id}}, {"session"})}},
      {{"name", "layer_tree"},
       {"description", "What a session shows now, as facts: each layer's id, bounds, text, focus, motion."},
       {"inputSchema", schema({{"session", session_id}}, {"session"})}},
      {{"name", "daemon_state"},
       {"description", "In an app session, what the fake nexiqd holds now: what Setup saved."},
       {"inputSchema", schema({{"session", session_id}}, {"session"})}},
      {{"name", "close_session"},
       {"description", "Ends a session."},
       {"inputSchema", schema({{"session", session_id}}, {"session"})}},
  });
}

Json text_content(const std::string& text, bool is_error = false) {
  return {{"content", {{{"type", "text"}, {"text", text}}}}, {"isError", is_error}};
}

size_t on_bytes(char* data, size_t size, size_t count, void* out) {
  static_cast<std::string*>(out)->append(data, size * count);
  return size * count;
}

size_t on_header(char* data, size_t size, size_t count, void* out) {
  std::string line(data, size * count);
  std::string lower = line;
  for (char& c : lower) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
  if (lower.starts_with("content-type:")) {
    std::string type = line.substr(13);
    type.erase(0, type.find_first_not_of(' '));
    type.erase(type.find_last_not_of("\r\n ") + 1);
    *static_cast<std::string*>(out) = type;
  }
  return size * count;
}

}  // namespace

std::optional<Json> McpServer::handle(const Json& message) {
  const auto id = message.find("id");
  const std::string method = message.value("method", "");
  if (id == message.end()) return std::nullopt;  // a notification
  const auto reply = [&](Json result) {
    return Json{{"jsonrpc", "2.0"}, {"id", *id}, {"result", std::move(result)}};
  };
  if (method == "initialize") {
    const std::string asked = message.value("params", Json::object()).value("protocolVersion", "");
    const bool known = asked == "2025-06-18" || asked == "2025-03-26" || asked == "2024-11-05";
    return reply({{"protocolVersion", known ? asked : "2025-06-18"},
                  {"capabilities", {{"tools", Json::object()}}},
                  {"serverInfo", {{"name", "nexiq-preview"}, {"version", "1.0.0"}}},
                  {"instructions",
                   "See NEXIQ OS screens without a TV. list_screens, then render_screen; or open_session "
                   "(a screen, or app: {fixture: \"state-unclaimed\"} for the whole TV) and drive it with "
                   "press_keys, looking with screenshot and layer_tree."}});
  }
  if (method == "ping") return reply(Json::object());
  if (method == "tools/list") return reply({{"tools", tools()}});
  if (method == "tools/call") {
    const Json params = message.value("params", Json::object());
    try {
      return reply(call_tool(params.value("name", ""), params.value("arguments", Json::object())));
    } catch (const std::exception& e) {
      return reply(text_content(e.what(), true));
    }
  }
  return Json{
      {"jsonrpc", "2.0"}, {"id", *id}, {"error", {{"code", -32601}, {"message", "no method " + method}}}};
}

Json McpServer::call_tool(const std::string& name, const Json& args) {
  Request r;
  const std::string session = args.value("session", "");
  if (name == "list_screens") {
    r = {.method = "GET", .path = "/screens"};
  } else if (name == "render_screen") {
    r = {.method = "POST", .path = "/render", .body = args.dump()};
  } else if (name == "open_session") {
    r = {.method = "POST", .path = "/sessions", .body = args.dump()};
  } else if (name == "press_keys") {
    Json body{{"keys", args.at("keys")}};
    if (args.contains("settle_ms")) body["settle_ms"] = args["settle_ms"];
    r = {.method = "POST", .path = "/sessions/" + session + "/keys", .body = body.dump()};
  } else if (name == "advance_time") {
    r = {.method = "POST",
         .path = "/sessions/" + session + "/time",
         .body = Json{{"ms", args.at("ms")}}.dump()};
  } else if (name == "screenshot") {
    r = {.method = "GET", .path = "/sessions/" + session + "/screenshot"};
  } else if (name == "layer_tree") {
    r = {.method = "GET", .path = "/sessions/" + session + "/tree"};
  } else if (name == "daemon_state") {
    r = {.method = "GET", .path = "/sessions/" + session + "/daemon"};
  } else if (name == "close_session") {
    r = {.method = "DELETE", .path = "/sessions/" + session};
  } else {
    return text_content("no tool called " + name, true);
  }
  const Response out = call_(r);
  if (out.status >= 400) return text_content(out.body, true);
  if (out.type == "image/png") {
    return {{"content", {{{"type", "image"}, {"data", base64(out.body)}, {"mimeType", "image/png"}}}},
            {"isError", false}};
  }
  return text_content(out.body.empty() ? "done" : out.body);
}

Response remote_call(const std::string& base_url, const std::string& token, const Request& request) {
  CURL* curl = curl_easy_init();
  if (!curl) return {500, "application/json", R"({"error":"curl"})"};
  std::string url = base_url;
  while (!url.empty() && url.back() == '/') url.pop_back();
  url += request.path;
  Response out;
  curl_slist* headers = curl_slist_append(nullptr, "Content-Type: application/json");
  if (!token.empty()) headers = curl_slist_append(headers, ("Authorization: Bearer " + token).c_str());
  curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
  curl_easy_setopt(curl, CURLOPT_CUSTOMREQUEST, request.method.c_str());
  if (request.method == "POST") curl_easy_setopt(curl, CURLOPT_POSTFIELDS, request.body.c_str());
  curl_easy_setopt(curl, CURLOPT_HTTPHEADER, headers);
  curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, on_bytes);
  curl_easy_setopt(curl, CURLOPT_WRITEDATA, &out.body);
  curl_easy_setopt(curl, CURLOPT_HEADERFUNCTION, on_header);
  curl_easy_setopt(curl, CURLOPT_HEADERDATA, &out.type);
  curl_easy_setopt(curl, CURLOPT_TIMEOUT, 120L);
  curl_easy_setopt(curl, CURLOPT_NOSIGNAL, 1L);
  const CURLcode done = curl_easy_perform(curl);
  long status = 0;
  curl_easy_getinfo(curl, CURLINFO_RESPONSE_CODE, &status);
  curl_slist_free_all(headers);
  curl_easy_cleanup(curl);
  if (done != CURLE_OK) {
    return {
        502, "application/json",
        Json{{"error", std::string("cannot reach ") + base_url + ": " + curl_easy_strerror(done)}}.dump()};
  }
  out.status = static_cast<int>(status);
  return out;
}

}  // namespace nexiq
