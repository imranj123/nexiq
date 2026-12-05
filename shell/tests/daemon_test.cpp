#include <arpa/inet.h>
#include <gtest/gtest.h>
#include <netinet/in.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

#include <atomic>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <mutex>
#include <thread>

#include "daemon/client.h"
#include "daemon/sse.h"

namespace nexiq {
namespace {

using namespace std::chrono_literals;

const std::filesystem::path fixtures =
    std::filesystem::path(NEXIQ_ASSET_DIR) / "../../protocol/player-fixtures";

std::string read(const std::string& name) {
  std::ifstream in(fixtures / name, std::ios::binary);
  return {std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>()};
}

TEST(Sse, EventsCommentsMultiLineDataAndCrLf) {
  SseParser parser;
  const auto events = parser.feed(read("events.sse"));
  ASSERT_EQ(events.size(), 3u);
  EXPECT_EQ(events[0].name, "state");
  EXPECT_NE(events[0].data.find("\n\"network_ssid\""), std::string::npos) << "data lines join with a newline";
  EXPECT_EQ(events[1].name, "command");
  EXPECT_EQ(events[1].data, R"({"name":"refresh"})");
  EXPECT_EQ(events[2].name, "message");
  EXPECT_EQ(events[2].data, "plain");
}

TEST(Sse, ByteByByteIsTheSame) {
  SseParser whole, bytes;
  const std::string stream = read("events.sse");
  std::vector<SseEvent> a = whole.feed(stream), b;
  for (const char c : stream) {
    for (auto& e : bytes.feed(std::string_view(&c, 1))) b.push_back(std::move(e));
  }
  ASSERT_EQ(a.size(), b.size());
  for (size_t i = 0; i < a.size(); ++i) EXPECT_EQ(a[i].data, b[i].data);
}

TEST(Models, AFullStateAndAnUnclaimedOne) {
  const auto full = Json::parse(read("state-full.json")).get<DeviceState>();
  EXPECT_EQ(full.name, "Lobby");
  EXPECT_EQ(full.org, "Harbour Cafe");
  EXPECT_EQ(full.timezone, "Europe/London");
  EXPECT_FALSE(full.display_on);
  EXPECT_TRUE(full.power_low);
  EXPECT_TRUE(full.home.show_home);
  EXPECT_FALSE(full.home.show_top_shelf);
  EXPECT_EQ(full.power, "reboot");
  ASSERT_TRUE(full.about && full.about->wifi);
  EXPECT_EQ(full.about->wifi->signal, 72);
  EXPECT_EQ(full.about->uptime_seconds, 18000);
  EXPECT_EQ(full.about->memory_total_mb, 906);
  ASSERT_TRUE(full.ota);
  EXPECT_DOUBLE_EQ(*full.ota->progress, 0.42);
  EXPECT_EQ(full.ota->install_window, "02:00–04:00");
  ASSERT_TRUE(full.last_update);
  EXPECT_EQ(full.last_update->phase, "rolled_back");
  EXPECT_FALSE(full.setup);

  const auto fresh = Json::parse(read("state-unclaimed.json")).get<DeviceState>();
  EXPECT_FALSE(fresh.claimed);
  ASSERT_TRUE(fresh.setup && fresh.pairing && fresh.ble);
  EXPECT_EQ(fresh.setup->pin, "482915");
  EXPECT_EQ(fresh.pairing->code, "KX4D-92PL");
  EXPECT_EQ(fresh.ble->code, "4821");
  EXPECT_EQ(fresh.ble->until, "2026-11-08T08:01:00Z");
  EXPECT_TRUE(fresh.display_on);
  EXPECT_TRUE(fresh.home.show_home) << "shown until someone hides it";
}

TEST(Models, ManagementStatusIsAdditiveAndNeverCarriesCredentials) {
  auto s = Json::parse(read("state-management.json")).get<DeviceState>();
  EXPECT_TRUE(s.can_boot_recovery);
  EXPECT_TRUE(s.can_factory_reset);
  ASSERT_TRUE(s.management);
  EXPECT_TRUE(s.management->required);
  EXPECT_FALSE(s.management->unlocked);
  EXPECT_TRUE(s.management->pin_configured);
  EXPECT_EQ(s.management->retry_after_s, 420);
  EXPECT_EQ(s.management->challenge_nonce.size(), 43u);
  from_json(Json::object(), s);
  EXPECT_FALSE(s.management) << "legacy state does not retain stale authority";
  EXPECT_FALSE(s.can_boot_recovery);
  EXPECT_FALSE(s.can_factory_reset);
}

TEST(Models, AProgramAndACommand) {
  const auto p = Json::parse(read("program-playlist.json")).get<ContentProgram>();
  EXPECT_EQ(p.manifest_version, 2);
  EXPECT_EQ(p.target_kind, "playlist");
  EXPECT_EQ(p.target_ref, "pl");
  EXPECT_EQ(p.playlists["pl"]["items"].size(), 2u);
  EXPECT_TRUE(p.assets.at("a1").cached);
  EXPECT_EQ(p.assets.at("a1").path, "/data/nexiq/cache/a1");
  EXPECT_FALSE(p.assets.at("v1").cached);
  EXPECT_EQ(Json::object().get<ContentProgram>().target_kind, "none");

  const auto c = Json::parse(read("command-identify.json")).get<DaemonCommand>();
  EXPECT_EQ(c.name, "identify");
  EXPECT_EQ(c.args["seconds"], 30);
}

TEST(Models, PhysicalOutputsSelectTheirOwnProgramWithoutChangingLegacyPlayback) {
  auto doc = Json::parse(read("program-playlist.json"));
  doc["schedule_id"] = "breakfast";
  doc["outputs"] = {{"HDMI-A-2", {{"kind", "layout"}, {"ref", "window"}}}, {"HDMI-A-3", {{"kind", "none"}}}};
  auto legacy = doc.get<ContentProgram>();
  auto secondary = legacy;
  auto idle = legacy;
  select_output(legacy, "HDMI-A-1", true);
  select_output(secondary, "HDMI-A-2", false);
  select_output(idle, "HDMI-A-3", true);
  EXPECT_EQ(legacy.target_ref, "pl");
  EXPECT_EQ(legacy.schedule_id, "breakfast");
  EXPECT_EQ(secondary.target_kind, "layout");
  EXPECT_EQ(secondary.target_ref, "window");
  EXPECT_TRUE(secondary.schedule_id.empty());
  EXPECT_EQ(idle.target_kind, "none");
  EXPECT_TRUE(idle.target_ref.empty());
  select_output(secondary, "HDMI-A-4", false);
  EXPECT_EQ(secondary.target_kind, "none");
  EXPECT_TRUE(secondary.target_ref.empty());
}

// Enough of nexiqd to test against: one event stream at a time, and POSTs
// recorded (the first `refuse` of them answered 503).
class FakeDaemon {
 public:
  using Reply = std::function<std::pair<int, std::string>(const std::string&, const std::string&)>;
  explicit FakeDaemon(int refuse = 0, std::string path = {}, Reply reply = {})
      : refuse_(refuse), socket_path_(std::move(path)), reply_(std::move(reply)) {
    listener_ = socket(socket_path_.empty() ? AF_INET : AF_UNIX, SOCK_STREAM, 0);
    const int yes = 1;
    setsockopt(listener_, SOL_SOCKET, SO_REUSEADDR, &yes, sizeof yes);
    sockaddr_in addr{};
    addr.sin_family = AF_INET;
    addr.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    if (socket_path_.empty()) {
      if (bind(listener_, reinterpret_cast<sockaddr*>(&addr), sizeof addr) != 0)
        throw std::runtime_error("test TCP bind failed");
    } else {
      sockaddr_un local{};
      local.sun_family = AF_UNIX;
      std::snprintf(local.sun_path, sizeof local.sun_path, "%s", socket_path_.c_str());
      if (bind(listener_, reinterpret_cast<sockaddr*>(&local), sizeof local) != 0)
        throw std::runtime_error("test Unix bind failed");
    }
    socklen_t len = sizeof addr;
    getsockname(listener_, reinterpret_cast<sockaddr*>(&addr), &len);
    port_ = ntohs(addr.sin_port);
    listen(listener_, 8);
    thread_ = std::thread([this] { serve(); });
  }

  ~FakeDaemon() {
    stopping_ = true;
    shutdown(listener_, SHUT_RDWR);
    close(listener_);
    drop_stream();
    thread_.join();
    if (!socket_path_.empty()) unlink(socket_path_.c_str());
  }

  std::string url() const { return "http://127.0.0.1:" + std::to_string(port_); }
  int streams() const { return streams_; }

  void send(const std::string& event, const std::string& data) {
    std::lock_guard lock(mutex_);
    const std::string text = "event: " + event + "\ndata: " + data + "\n\n";
    if (stream_ >= 0) ::send(stream_, text.data(), text.size(), 0);
  }

  void drop_stream() {
    std::lock_guard lock(mutex_);
    if (stream_ >= 0) {
      shutdown(stream_, SHUT_RDWR);
      close(stream_);
      stream_ = -1;
    }
  }

  std::vector<std::pair<std::string, std::string>> posts() {
    std::lock_guard lock(mutex_);
    return posts_;
  }

 private:
  void serve() {
    while (!stopping_) {
      const int c = accept(listener_, nullptr, nullptr);
      if (c < 0) return;
      std::string request;
      char buffer[4096];
      while (request.find("\r\n\r\n") == std::string::npos) {
        const ssize_t n = recv(c, buffer, sizeof buffer, 0);
        if (n <= 0) break;
        request.append(buffer, static_cast<size_t>(n));
      }
      const size_t head_end = request.find("\r\n\r\n");
      if (head_end == std::string::npos) {
        close(c);
        continue;
      }
      const std::string path = request.substr(
          request.find(' ') + 1, request.find(' ', request.find(' ') + 1) - request.find(' ') - 1);
      if (request.starts_with("GET ")) {
        const std::string head = "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n\r\n";
        ::send(c, head.data(), head.size(), 0);
        std::lock_guard lock(mutex_);
        stream_ = c;
        ++streams_;
        continue;
      }
      size_t length = 0;
      if (const size_t at = request.find("Content-Length: "); at != std::string::npos) {
        length = std::stoul(request.substr(at + 16));
      }
      std::string body = request.substr(head_end + 4);
      while (body.size() < length) {
        const ssize_t n = recv(c, buffer, sizeof buffer, 0);
        if (n <= 0) break;
        body.append(buffer, static_cast<size_t>(n));
      }
      std::string reply;
      {
        std::lock_guard lock(mutex_);
        posts_.emplace_back(path, body);
        if (reply_) {
          const auto [code, payload] = reply_(path, request);
          reply = "HTTP/1.1 " + std::to_string(code) +
                  " Result\r\nContent-Length: " + std::to_string(payload.size()) + "\r\n\r\n" + payload;
        } else
          reply = refuse_-- > 0 ? "HTTP/1.1 503 Busy\r\nContent-Length: 0\r\n\r\n"
                                : "HTTP/1.1 200 OK\r\nContent-Length: 11\r\n\r\n{\"ok\":true}";
      }
      ::send(c, reply.data(), reply.size(), 0);
      close(c);
    }
  }

  int listener_ = -1;
  int stream_ = -1;
  int port_ = 0;
  int refuse_;
  std::string socket_path_;
  Reply reply_;
  std::atomic<int> streams_{0};
  std::atomic<bool> stopping_{false};
  std::mutex mutex_;
  std::vector<std::pair<std::string, std::string>> posts_;
  std::thread thread_;
};

template <class F>
bool eventually(F&& done) {
  for (int i = 0; i < 300; ++i) {
    if (done()) return true;
    std::this_thread::sleep_for(20ms);
  }
  return false;
}

TEST(DaemonClient, FollowsTheStreamAndReconnects) {
  FakeDaemon daemon;
  DaemonClient client(daemon.url());
  ASSERT_TRUE(eventually([&] { return daemon.streams() == 1; }));
  daemon.send("state", R"({"device_id":"d","name":"Lobby","claimed":true})");
  daemon.send("command", R"({"name":"identify"})");
  DaemonNews news;
  ASSERT_TRUE(eventually([&] {
    auto n = client.take();
    if (n.state) news.state = n.state;
    for (auto& c : n.commands) news.commands.push_back(c);
    return news.state && !news.commands.empty();
  }));
  EXPECT_EQ(news.state->name, "Lobby");
  EXPECT_EQ(news.commands[0].name, "identify");

  daemon.drop_stream();
  ASSERT_TRUE(eventually([&] { return daemon.streams() == 2; })) << "reconnects after the stream ends";
  daemon.send("program", R"({"manifest_version":3,"target":{"kind":"none"}})");
  ASSERT_TRUE(eventually([&] {
    const auto n = client.take();
    return n.program && n.program->manifest_version == 3;
  }));
}

TEST(DaemonClient, StartsBeforeTheDaemon) {
  DaemonClient client("http://127.0.0.1:1");
  std::this_thread::sleep_for(300ms);
  EXPECT_FALSE(client.take().connected);
}

TEST(DaemonClient, TheFrameIsSentUntilAccepted) {
  FakeDaemon daemon(2);
  DaemonClient client(daemon.url());
  client.frame_shown();
  client.power("reboot");
  ASSERT_TRUE(eventually([&] { return daemon.posts().size() >= 4; }));
  const auto posts = daemon.posts();
  EXPECT_EQ(posts[0].first, "/v1/player/frame");
  EXPECT_EQ(posts[2].first, "/v1/player/frame") << "two refusals, then accepted";
  EXPECT_EQ(posts[3].first, "/v1/player/power");
  EXPECT_EQ(Json::parse(posts[3].second)["action"], "reboot");
}

TEST(DaemonClient, ManagementCredentialsUseOnlyThePrivateSocketAndPINIsNotRetried) {
  char directory[] = "/tmp/nx-mgmt-XXXXXX";
  ASSERT_NE(mkdtemp(directory), nullptr);
  const auto path = std::string(directory) + "/management.sock";
  {
    FakeDaemon public_api;
    std::atomic<bool> bearer_seen = false;
    FakeDaemon private_api(
        0, path, [&](const std::string& route, const std::string& request) -> std::pair<int, std::string> {
          if (route == "/v1/management/unlock-pin") return {200, R"({"token":"private-bearer"})"};
          if (route == "/v1/player/power") {
            bearer_seen = request.find("Authorization: Bearer private-bearer") != std::string::npos;
            return {403, R"({"message":"Unlock management."})"};
          }
          return {204, ""};
        });
    DaemonClient client(public_api.url(), path);
    client.management_unlock("12345678");
    ASSERT_TRUE(eventually([&] { return client.take().management_ready; }));
    client.power("reboot");
    client.report_plays(Json::array());
    ASSERT_TRUE(eventually([&] { return public_api.posts().size() == 1; }));
    EXPECT_TRUE(bearer_seen);
    EXPECT_FALSE(client.take().management_ready);
    ASSERT_EQ(private_api.posts().size(), 2u) << "403 ends retries";
    EXPECT_EQ(public_api.posts()[0].first, "/v1/player/pop");
  }
  rmdir(directory);
}

TEST(DaemonClient, PINFailureDoesNotConsumeMoreThanOneAttemptOrLeakToTCP) {
  char directory[] = "/tmp/nx-mgmt-XXXXXX";
  ASSERT_NE(mkdtemp(directory), nullptr);
  {
    FakeDaemon public_api;
    FakeDaemon private_api(
        0, std::string(directory) + "/management.sock",
        [](const std::string&, const std::string&) { return std::pair{503, std::string("{}")}; });
    DaemonClient client(public_api.url(), std::string(directory) + "/management.sock");
    client.management_unlock("12345678");
    client.report_plays(Json::array());
    ASSERT_TRUE(eventually([&] { return public_api.posts().size() == 1; }));
    EXPECT_EQ(private_api.posts().size(), 1u);
    EXPECT_EQ(public_api.posts()[0].first, "/v1/player/pop");
    DaemonClient no_socket(public_api.url());
    no_socket.management_unlock("87654321");
    ASSERT_TRUE(eventually([&] { return !no_socket.take().actions.empty(); }));
    EXPECT_EQ(public_api.posts().size(), 1u);
  }
  rmdir(directory);
}

}  // namespace
}  // namespace nexiq
