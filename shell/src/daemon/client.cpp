#include "daemon/client.h"

#include <curl/curl.h>

#include <chrono>

#include "daemon/sse.h"

namespace nexiq {
namespace {

using namespace std::chrono_literals;

void start_curl() {
  static std::once_flag once;
  std::call_once(once, [] { curl_global_init(CURL_GLOBAL_DEFAULT); });
}

struct Stream {
  DaemonClient* client;
  SseParser parser;
  std::function<void(const SseEvent&)> on_event;
  const std::atomic<bool>* stopping;
};

size_t on_bytes(char* data, size_t size, size_t count, void* user) {
  auto* stream = static_cast<Stream*>(user);
  for (const SseEvent& e : stream->parser.feed({data, size * count})) stream->on_event(e);
  return size * count;
}

int on_progress(void* user, curl_off_t, curl_off_t, curl_off_t, curl_off_t) {
  return static_cast<const std::atomic<bool>*>(user)->load() ? 1 : 0;
}

size_t response_bytes(char* data, size_t size, size_t count, void* user) {
  auto& response = *static_cast<std::string*>(user);
  const size_t bytes = size * count;
  if (bytes > 16384 || response.size() > 16384 - bytes) return 0;
  response.append(data, bytes);
  return bytes;
}

}  // namespace

DaemonClient::DaemonClient(std::string base_url, std::string management_socket)
    : base_(std::move(base_url)), management_socket_(std::move(management_socket)) {
  start_curl();
  follower_ = std::thread([this] { follow(); });
  sender_ = std::thread([this] { send(); });
}

DaemonClient::~DaemonClient() {
  stopping_ = true;
  out_ready_.notify_all();
  follower_.join();
  sender_.join();
}

DaemonNews DaemonClient::take() {
  std::lock_guard lock(news_mutex_);
  DaemonNews out = std::move(news_);
  news_ = {};
  out.connected = connected_;
  out.management_ready = management_ready_;
  return out;
}

void DaemonClient::received(const std::string& name, const std::string& data) {
  Json json = Json::parse(data, nullptr, false);
  if (json.is_discarded() || !json.is_object()) return;
  std::lock_guard lock(news_mutex_);
  if (name == "state") {
    news_.state = json.get<DeviceState>();
    if (news_.state->management && news_.state->management->unlocked && !management_socket_.empty() &&
        !claim_pending_.exchange(true))
      post({"/v1/management/session", "{}", false, true, true, true});
  } else if (name == "program") {
    news_.program = json.get<ContentProgram>();
  } else if (name == "command") {
    news_.commands.push_back(json.get<DaemonCommand>());
  }
}

void DaemonClient::follow() {
  auto wait = 250ms;
  while (!stopping_) {
    CURL* curl = curl_easy_init();
    Stream stream{this,
                  {},
                  [this](const SseEvent& e) {
                    connected_ = true;
                    received(e.name, e.data);
                  },
                  &stopping_};
    const std::string url = (management_socket_.empty() ? base_ : "http://localhost") + "/v1/player/events";
    if (!management_socket_.empty()) {
      curl_easy_setopt(curl, CURLOPT_UNIX_SOCKET_PATH, management_socket_.c_str());
      curl_easy_setopt(curl, CURLOPT_PROXY, "");
    }
    curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
    curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, on_bytes);
    curl_easy_setopt(curl, CURLOPT_WRITEDATA, &stream);
    curl_easy_setopt(curl, CURLOPT_NOPROGRESS, 0L);
    curl_easy_setopt(curl, CURLOPT_XFERINFOFUNCTION, on_progress);
    curl_easy_setopt(curl, CURLOPT_XFERINFODATA, &stopping_);
    curl_easy_setopt(curl, CURLOPT_CONNECTTIMEOUT_MS, 2000L);
    // Three keepalives missed: the stream is dead.
    curl_easy_setopt(curl, CURLOPT_LOW_SPEED_LIMIT, 1L);
    curl_easy_setopt(curl, CURLOPT_LOW_SPEED_TIME, 45L);
    curl_easy_setopt(curl, CURLOPT_NOSIGNAL, 1L);
    const auto began = std::chrono::steady_clock::now();
    curl_easy_perform(curl);
    curl_easy_cleanup(curl);
    connected_ = false;
    if (std::chrono::steady_clock::now() - began > 10s) wait = 250ms;
    for (auto slept = 0ms; slept < wait && !stopping_; slept += 50ms) std::this_thread::sleep_for(50ms);
    wait = std::min(wait * 2, std::chrono::milliseconds(4000));
  }
}

void DaemonClient::post(Request request) {
  {
    std::lock_guard lock(out_mutex_);
    outbox_.push_back(std::move(request));
  }
  out_ready_.notify_one();
}

void DaemonClient::send() {
  while (true) {
    Request request;
    {
      std::unique_lock lock(out_mutex_);
      out_ready_.wait(lock, [&] { return stopping_ || !outbox_.empty(); });
      if (stopping_) return;
      request = std::move(outbox_.front());
      outbox_.pop_front();
    }
    if (request.management && management_socket_.empty()) {
      std::lock_guard lock(news_mutex_);
      news_.actions.push_back({request.path, false, 503, "Management is unavailable on this connection.",
                               request.setup_completion, request.display_mode_authorization});
      continue;
    }
    for (int attempt = 0; !stopping_; ++attempt) {
      CURL* curl = curl_easy_init();
      const std::string url = (request.management ? "http://localhost" : base_) + request.path;
      curl_slist* headers = curl_slist_append(nullptr, "Content-Type: application/json");
      if (request.management) {
        curl_easy_setopt(curl, CURLOPT_UNIX_SOCKET_PATH, management_socket_.c_str());
        curl_easy_setopt(curl, CURLOPT_PROXY, "");
        if (!management_token_.empty())
          headers = curl_slist_append(headers, ("Authorization: Bearer " + management_token_).c_str());
      }
      std::string response;
      curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
      curl_easy_setopt(curl, CURLOPT_POSTFIELDS, request.body.c_str());
      curl_easy_setopt(curl, CURLOPT_HTTPHEADER, headers);
      curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, response_bytes);
      curl_easy_setopt(curl, CURLOPT_WRITEDATA, &response);
      curl_easy_setopt(curl, CURLOPT_TIMEOUT_MS, request.management ? 15000L : 5000L);
      curl_easy_setopt(curl, CURLOPT_NOPROGRESS, 0L);
      curl_easy_setopt(curl, CURLOPT_XFERINFOFUNCTION, on_progress);
      curl_easy_setopt(curl, CURLOPT_XFERINFODATA, &stopping_);
      curl_easy_setopt(curl, CURLOPT_NOSIGNAL, 1L);
      long status = 0;
      const bool sent = curl_easy_perform(curl) == CURLE_OK;
      curl_easy_getinfo(curl, CURLINFO_RESPONSE_CODE, &status);
      curl_slist_free_all(headers);
      curl_easy_cleanup(curl);
      const bool accepted = sent && status >= 200 && status < 300;
      if (accepted || (status >= 400 && status < 500) || request.once ||
          (!request.until_accepted && attempt >= 2)) {
        const Json payload = Json::parse(response, nullptr, false);
        if (request.management) {
          if (accepted && payload.is_object() && payload.contains("token") && payload["token"].is_string()) {
            const std::string token = payload["token"].get<std::string>();
            if (!token.empty() && token.size() <= 128) {
              management_token_ = token;
              management_ready_ = true;
            }
          }
          if ((status == 403 && request.path != "/v1/management/unlock-pin") ||
              (request.path == "/v1/management/session" && status == 404) ||
              (request.path == "/v1/management/lock" && accepted)) {
            management_token_.clear();
            management_ready_ = false;
          }
          if (request.path == "/v1/management/session") claim_pending_ = false;
        }
        if (!request.quiet) {
          std::string message;
          if (!accepted) {
            message = "Couldn't reach this Nexiq Box. Try again.";
            if (payload.is_object() && payload.contains("message") && payload["message"].is_string())
              message = payload["message"].get<std::string>().substr(0, 160);
          }
          std::lock_guard lock(news_mutex_);
          news_.actions.push_back({request.path, accepted, status, std::move(message),
                                   request.setup_completion, request.display_mode_authorization});
        }
        break;
      }
      for (auto slept = 0ms; slept < 1000ms && !stopping_; slept += 50ms) std::this_thread::sleep_for(50ms);
    }
  }
}

void DaemonClient::frame_shown() { post({"/v1/player/frame", "{}", true, !management_socket_.empty()}); }
void DaemonClient::report_outputs(const Json& outputs) {
  if (!management_socket_.empty()) post({"/v1/player/outputs", outputs.dump(), false, true, true, true});
}
void DaemonClient::save_setup(const Json& settings) {
  const bool completing = settings.value("done", false);
  post({.path = "/v1/player/setup",
        .body = settings.dump(),
        .until_accepted = !completing,
        .management = !management_socket_.empty(),
        .once = completing,
        .setup_completion = completing});
}
void DaemonClient::power(const std::string& action) {
  const bool recovery = action == "recovery" || action == "factory-reset";
  Json body{{"action", action}};
  if (action == "factory-reset") body["confirm"] = "erase-display";
  post({"/v1/player/power", body.dump(), !recovery, recovery || !management_socket_.empty(), recovery});
}
void DaemonClient::network_setup() {
  post({"/v1/player/network-setup", "{}", false, !management_socket_.empty()});
}
void DaemonClient::ota(bool download) {
  post({"/v1/player/ota", Json{{"download", download}}.dump(), true, !management_socket_.empty()});
}
void DaemonClient::display(bool on) {
  post({"/v1/player/display", Json{{"on", on}}.dump(), true, !management_socket_.empty()});
}
void DaemonClient::report_plays(const Json& plays) {
  post({"/v1/player/pop", Json{{"events", plays}}.dump()});
}

void DaemonClient::management_challenge() { post({"/v1/management/challenge", "{}", false, true, true}); }
void DaemonClient::management_unlock(const std::string& pin) {
  post({"/v1/management/unlock-pin", Json{{"pin", pin}}.dump(), false, true, true});
}
void DaemonClient::management_set_pin(const std::string& pin) {
  post({"/v1/management/pin", Json{{"pin", pin}}.dump(), false, true, true});
}
void DaemonClient::management_lock() { post({"/v1/management/lock", "{}", false, true, true}); }
void DaemonClient::management_touch() { post({"/v1/management/touch", "{}", false, true, true, true}); }
// Unlike a keepalive, the display action waits for the daemon's response.
void DaemonClient::authorize_display_mode() {
  post({.path = "/v1/management/touch",
        .body = "{}",
        .management = true,
        .once = true,
        .display_mode_authorization = true});
}
void DaemonClient::save_home(const Json& edit) {
  post({.path = "/v1/player/home", .body = edit.dump(), .management = true, .once = true});
}

}  // namespace nexiq
