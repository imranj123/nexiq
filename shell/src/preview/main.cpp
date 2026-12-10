#include <cstdio>
#include <fstream>
#include <iostream>
#include <iterator>
#include <string>
#include <string_view>

#include "platform/display.h"
#include "preview/api.h"
#include "preview/mcp.h"
#include "preview/preview.h"

namespace {

using namespace nexiq;

constexpr const char* usage = R"(usage:
  nexiq-preview list
  nexiq-preview render [scene.json | -] [--screen id] [--fixture name] [--state json] [--focus id]
                       [--time ms] [--size WxH] [--board pi3|pi4|pi5|cm5|zero2w] [--reduced-motion]
                       [--png out.png] [--tree out.json]
  nexiq-preview serve [--address 127.0.0.1] [--port 8091] [--token T]
  nexiq-preview mcp [--remote http://screen:8091 --token T]

render writes a PNG and the layer tree (protocol/shell-preview). Without --tree the tree goes to
standard output. serve answers the same over HTTP, with sessions that keys and time move
(shell/PREVIEW.md); off this machine it needs a token, made up when none is given. mcp offers the
calls as MCP tools on standard input and output, here or against a server.
)";

[[noreturn]] void fail(const std::string& message) {
  std::fprintf(stderr, "nexiq-preview: %s\n\n%s", message.c_str(), usage);
  std::exit(2);
}

Json read_json(const std::string& path) {
  if (path == "-") return Json::parse(std::cin);
  std::ifstream in(path);
  if (!in) fail("cannot read " + path);
  return Json::parse(in);
}

std::unique_ptr<Display> open_offscreen() {
#if defined(NEXIQ_HEADLESS)
  return open_display(Backend::headless, {16, 16});
#else
  return open_display(Backend::window, {16, 16}, Visibility::hidden);
#endif
}

int render_command(int argc, char** argv) {
  Json scene_json = Json::object();
  std::string png_path = "preview.png";
  std::string tree_path;
  for (int i = 2; i < argc; ++i) {
    const std::string_view arg = argv[i];
    const auto value = [&]() -> std::string {
      if (i + 1 >= argc) fail(std::string(arg) + " needs a value");
      return argv[++i];
    };
    if (arg == "--screen") {
      scene_json["screen"] = value();
    } else if (arg == "--fixture") {
      scene_json["fixture"] = value();
    } else if (arg == "--state") {
      scene_json["state"] = Json::parse(value());
    } else if (arg == "--focus") {
      scene_json["focus"] = value();
    } else if (arg == "--time") {
      scene_json["time_ms"] = std::stoi(value());
    } else if (arg == "--size") {
      int w = 0, h = 0;
      if (std::sscanf(value().c_str(), "%dx%d", &w, &h) != 2) fail("--size is WxH");
      scene_json["size"] = {{"width", w}, {"height", h}};
    } else if (arg == "--board") {
      scene_json["board"] = value();
    } else if (arg == "--reduced-motion") {
      scene_json["reduced_motion"] = true;
    } else if (arg == "--png") {
      png_path = value();
    } else if (arg == "--tree") {
      tree_path = value();
    } else if (!arg.starts_with("--")) {
      const Json file = read_json(std::string(arg));
      for (const auto& [key, v] : file.items()) {
        if (!scene_json.contains(key)) scene_json[key] = v;
      }
    } else {
      fail("unknown option " + std::string(arg));
    }
  }
  if (!scene_json.contains("screen")) fail("which screen? (--screen id, or a scene file)");

  const Scene scene = scene_from(scene_json);
  auto display = open_offscreen();
  const Rendered rendered = render(scene);
  std::ofstream(png_path, std::ios::binary)
      .write(reinterpret_cast<const char*>(rendered.png.data()),
             static_cast<std::streamsize>(rendered.png.size()));
  const std::string tree = rendered.tree.dump(2) + "\n";
  if (tree_path.empty()) {
    std::fputs(tree.c_str(), stdout);
  } else {
    std::ofstream(tree_path) << tree;
  }
  return 0;
}

int serve_command(int argc, char** argv) {
  std::string address = "127.0.0.1";
  int port = 8091;
  std::string token;
  for (int i = 2; i < argc; ++i) {
    const std::string_view arg = argv[i];
    if (i + 1 >= argc) fail(std::string(arg) + " needs a value");
    if (arg == "--address") {
      address = argv[++i];
    } else if (arg == "--port") {
      port = std::stoi(argv[++i]);
    } else if (arg == "--token") {
      token = argv[++i];
    } else {
      fail("unknown option " + std::string(arg));
    }
  }
  // Anyone who can reach it could drive it: off this machine it has a token.
  if (address != "127.0.0.1" && token.empty()) token = random_token();
  auto display = open_offscreen();
  HttpServer server(address, port);
  PreviewApi api(token, default_daemon_fixtures());
  std::fprintf(stderr, "nexiq-preview: serving on http://%s:%d%s%s\n", address.c_str(), server.port(),
               token.empty() ? "" : " with token ", token.c_str());
  // The display poll is where a window hears that it should quit (SIGTERM, on a Mac).
  while (display->poll())
    server.serve(std::chrono::milliseconds(250), [&](const Request& r) { return api.handle(r); });
  return 0;
}

int mcp_command(int argc, char** argv) {
  std::string remote;
  std::string token;
  for (int i = 2; i < argc; ++i) {
    const std::string_view arg = argv[i];
    if (i + 1 >= argc) fail(std::string(arg) + " needs a value");
    if (arg == "--remote") {
      remote = argv[++i];
    } else if (arg == "--token") {
      token = argv[++i];
    } else {
      fail("unknown option " + std::string(arg));
    }
  }
  std::unique_ptr<Display> display;
  std::unique_ptr<PreviewApi> api;
  if (remote.empty()) {
    display = open_offscreen();
    api = std::make_unique<PreviewApi>("", default_daemon_fixtures());
  }
  McpServer mcp([&](const Request& r) { return api ? api->handle(r) : remote_call(remote, token, r); });
  std::string line;
  while (std::getline(std::cin, line)) {
    if (line.empty()) continue;
    Json reply;
    try {
      const auto out = mcp.handle(Json::parse(line));
      if (!out) continue;
      reply = *out;
    } catch (const Json::exception&) {
      reply = {
          {"jsonrpc", "2.0"}, {"id", nullptr}, {"error", {{"code", -32700}, {"message", "parse error"}}}};
    }
    std::cout << reply.dump() << "\n" << std::flush;
  }
  return 0;
}

}  // namespace

int main(int argc, char** argv) {
  try {
    if (argc >= 2 && std::string_view(argv[1]) == "list") {
      std::printf("%s\n", list_screens().dump(2).c_str());
      return 0;
    }
    if (argc >= 2 && std::string_view(argv[1]) == "render") return render_command(argc, argv);
    if (argc >= 2 && std::string_view(argv[1]) == "serve") return serve_command(argc, argv);
    if (argc >= 2 && std::string_view(argv[1]) == "mcp") return mcp_command(argc, argv);
    std::fputs(usage, stderr);
    return 2;
  } catch (const std::exception& error) {
    std::fprintf(stderr, "nexiq-preview: %s\n", error.what());
    return 1;
  }
}
