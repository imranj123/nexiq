#include <gtest/gtest.h>

#include <fstream>
#include <thread>

#include "core/assets.h"
#include "motion/animator.h"
#include "platform/display.h"
#include "preview/api.h"
#include "preview/live.h"
#include "preview/mcp.h"
#include "render/target.h"
#include "ui/compositor.h"

namespace nexiq {
namespace {

Request get(const std::string& path) { return {.method = "GET", .path = path}; }
Request post(const std::string& path, const Json& body) {
  return {.method = "POST", .path = path, .body = body.dump()};
}

TEST(PreviewHttp, ReadsARequest) {
  const auto r = parse_request(
      "POST /sessions/s1/keys?tree=1&name=S%C3%A3o+Paulo HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer "
      "abc\r\n",
      "{}");
  ASSERT_TRUE(r);
  EXPECT_EQ(r->method, "POST");
  EXPECT_EQ(r->path, "/sessions/s1/keys");
  EXPECT_EQ(r->query.at("tree"), "1");
  EXPECT_EQ(r->query.at("name"), "São Paulo");
  EXPECT_EQ(r->authorization, "Bearer abc");
  EXPECT_FALSE(parse_request("nonsense\r\n", ""));
  EXPECT_FALSE(parse_request("GET relative HTTP/1.1\r\n", ""));
}

TEST(PreviewHttp, Base64AndSecrets) {
  EXPECT_EQ(base64(""), "");
  EXPECT_EQ(base64("f"), "Zg==");
  EXPECT_EQ(base64("fo"), "Zm8=");
  EXPECT_EQ(base64("foo"), "Zm9v");
  EXPECT_EQ(base64("foobar"), "Zm9vYmFy");
  EXPECT_TRUE(same_secret("abc", "abc"));
  EXPECT_FALSE(same_secret("abc", "abd"));
  EXPECT_FALSE(same_secret("abc", "abcd"));
  EXPECT_EQ(random_token().size(), 32u);
  EXPECT_NE(random_token(), random_token());
}

TEST(PreviewHttp, AnswersOverASocket) {
  HttpServer server("127.0.0.1", 0);
  std::thread serving([&] {
    server.serve(std::chrono::seconds(5), [](const Request& r) {
      return Response{200, "application/json", Json{{"path", r.path}, {"body", r.body}}.dump()};
    });
  });
  const Response out = remote_call("http://127.0.0.1:" + std::to_string(server.port()), "t",
                                   post("/sessions", {{"screen", "boot"}}));
  serving.join();
  EXPECT_EQ(out.status, 200);
  EXPECT_EQ(out.type, "application/json");
  const Json j = Json::parse(out.body);
  EXPECT_EQ(j["path"], "/sessions");
  EXPECT_EQ(Json::parse(j["body"].get<std::string>())["screen"], "boot");
}

TEST(PreviewApi, ATokenGuardsEveryCall) {
  PreviewApi api("s3cret");
  EXPECT_EQ(api.handle(get("/screens")).status, 401);
  Request with = get("/screens");
  with.authorization = "Bearer wrong";
  EXPECT_EQ(api.handle(with).status, 401);
  with.authorization = "Bearer s3cret";
  const Response ok = api.handle(with);
  EXPECT_EQ(ok.status, 200);
  EXPECT_TRUE(Json::parse(ok.body)["screens"].is_array());
}

TEST(PreviewApi, SaysWhatWentWrong) {
  PreviewApi api("", default_daemon_fixtures());
  EXPECT_EQ(api.handle(get("/nowhere")).status, 404);
  EXPECT_EQ(api.handle(get("/sessions/s9/tree")).status, 404);
  EXPECT_EQ(api.handle({.method = "POST", .path = "/sessions", .body = "{not json"}).status, 400);
  EXPECT_EQ(api.handle(post("/sessions", {{"app", {{"fixture", "../../etc/passwd"}}}})).status, 400);
  EXPECT_EQ(api.handle(post("/sessions", {{"app", {{"fixture", "no-such-state"}}}})).status, 400);
  EXPECT_EQ(api.handle(post("/sessions", {{"screen", "no.such.screen"}})).status, 400);
}

TEST(PreviewMcp, OffersThePreviewAsTools) {
  PreviewApi api;
  McpServer mcp([&](const Request& r) { return api.handle(r); });
  const auto init = mcp.handle({{"jsonrpc", "2.0"},
                                {"id", 1},
                                {"method", "initialize"},
                                {"params", {{"protocolVersion", "2025-03-26"}}}});
  ASSERT_TRUE(init);
  EXPECT_EQ((*init)["result"]["protocolVersion"], "2025-03-26");
  EXPECT_TRUE((*init)["result"]["capabilities"].contains("tools"));
  EXPECT_FALSE(mcp.handle({{"jsonrpc", "2.0"}, {"method", "notifications/initialized"}})) << "no reply";
  const auto list = mcp.handle({{"jsonrpc", "2.0"}, {"id", 2}, {"method", "tools/list"}});
  std::vector<std::string> names;
  for (const Json& t : (*list)["result"]["tools"]) {
    names.push_back(t["name"]);
    EXPECT_EQ(t["inputSchema"]["type"], "object");
  }
  EXPECT_EQ(names, (std::vector<std::string>{"list_screens", "render_screen", "open_session", "press_keys",
                                             "advance_time", "screenshot", "layer_tree", "daemon_state",
                                             "close_session"}));
  const auto screens = mcp.handle(
      {{"jsonrpc", "2.0"}, {"id", 3}, {"method", "tools/call"}, {"params", {{"name", "list_screens"}}}});
  const Json& result = (*screens)["result"];
  EXPECT_FALSE(result["isError"]);
  EXPECT_TRUE(Json::parse(result["content"][0]["text"].get<std::string>())["screens"].is_array());
  const auto missing = mcp.handle({{"jsonrpc", "2.0"},
                                   {"id", 4},
                                   {"method", "tools/call"},
                                   {"params", {{"name", "screenshot"}, {"arguments", {{"session", "s7"}}}}}});
  EXPECT_TRUE((*missing)["result"]["isError"]);
  const auto unknown = mcp.handle({{"jsonrpc", "2.0"}, {"id", 5}, {"method", "resources/list"}});
  EXPECT_EQ((*unknown)["error"]["code"], -32601);
}

#if defined(NEXIQ_HEADLESS)
TEST(LivePreview, ShowsThePanelAndTakesKeysBehindItsToken) {
  auto display = open_display(Backend::headless, {16, 16});
  Animator animator;
  Layer root;
  root.set_frame({0, 0, 64, 36});
  root.set_fill(Color::hex(0x336699));
  Target target;
  target.begin({64, 36});
  Compositor compositor;
  compositor.draw(root, {64, 36}, target.framebuffer());
  LivePreview live(0, "tok");
  const std::string url = "http://127.0.0.1:" + std::to_string(live.port());
  std::vector<Key> keys;
  const auto ask = [&](const Request& r, const std::string& token) {
    Response out;
    std::thread client([&] { out = remote_call(url, token, r); });
    while (!live.waiting()) std::this_thread::sleep_for(std::chrono::milliseconds(2));
    live.serve({root, {64, 36}, animator, Json{{"screen", "home"}}, ""}, keys);
    client.join();
    return out;
  };
  EXPECT_EQ(ask(get("/sessions"), "").status, 401);
  EXPECT_EQ(ask(get("/sessions"), "nope").status, 401);
  EXPECT_EQ(Json::parse(ask(get("/sessions"), "tok").body)["sessions"][0]["screen"], "home");
  EXPECT_EQ(ask(post("/sessions/panel/keys", {{"keys", {"down", "ok"}}}), "tok").status, 200);
  EXPECT_EQ(keys, (std::vector<Key>{Key::down, Key::select}));
  EXPECT_EQ(ask(post("/sessions/panel/keys", {{"keys", {"jump"}}}), "tok").status, 400);
  const Response shot = ask(get("/sessions/panel/screenshot"), "tok");
  EXPECT_EQ(shot.type, "image/png");
  EXPECT_EQ(shot.body.substr(1, 3), "PNG");
  const Json tree = Json::parse(ask(get("/sessions/panel/tree"), "tok").body);
  EXPECT_EQ(tree["root"]["fill"], "#336699FF");
  EXPECT_EQ(ask(post("/sessions", Json::object()), "tok").status, 404) << "a screen has one session";
}

// What an agent with only curl does: the whole Setup Assistant, a picture a step.
TEST(PreviewApi, AnAgentWalksTheSetupAssistant) {
  auto display = open_display(Backend::headless, {16, 16});
  PreviewApi api("", default_daemon_fixtures());
  std::ifstream in(default_daemon_fixtures() / "state-unclaimed.json");
  Json state = Json::parse(in);
  state.erase("ble");
  state["network_ssid"] = "Harbour";
  const Response opened = api.handle(post("/sessions", {{"app", {{"state", state}}}}));
  ASSERT_EQ(opened.status, 201) << opened.body;
  const std::string id = Json::parse(opened.body)["id"];
  EXPECT_EQ(Json::parse(opened.body)["screen"], "setup.chooser");
  const auto keys = [&](const Json& k) {
    const Response r = api.handle(post("/sessions/" + id + "/keys", {{"keys", k}, {"settle_ms", 400}}));
    EXPECT_EQ(r.status, 200) << r.body;
    return Json::parse(r.body)["screen"].get<std::string>();
  };
  const auto shot = [&] {
    const Response r = api.handle(get("/sessions/" + id + "/screenshot"));
    EXPECT_EQ(r.type, "image/png");
    EXPECT_EQ(r.body.substr(1, 3), "PNG");
  };
  shot();
  EXPECT_EQ(keys({"down", "select"}), "setup.region");
  shot();
  EXPECT_EQ(keys({"select"}), "setup.language");
  EXPECT_EQ(keys({"select"}), "setup.pair");
  EXPECT_EQ(keys({"select"}), "setup.wifi");
  EXPECT_EQ(keys({"select"}), "setup.name");
  EXPECT_EQ(keys({"select"}), "setup.add");
  EXPECT_EQ(keys({"down", "select"}), "setup.welcome");
  shot();
  const Json tree = Json::parse(api.handle(get("/sessions/" + id + "/tree")).body);
  EXPECT_EQ(tree["scene"]["screen"], "setup.welcome");
  EXPECT_EQ(tree["scene"]["focus"], "Get Started");
  EXPECT_EQ(keys({"select"}), "content.empty") << "set up; not yet added to an account";
  const Json saved = Json::parse(api.handle(get("/sessions/" + id + "/daemon")).body);
  EXPECT_TRUE(saved["setup_complete"]);
  EXPECT_EQ(saved["region"], "GB");
  EXPECT_EQ(api.handle({.method = "DELETE", .path = "/sessions/" + id}).status, 204);
}
#endif

}  // namespace
}  // namespace nexiq
