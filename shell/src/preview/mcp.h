#pragma once

#include <functional>
#include <optional>

#include "preview/http.h"
#include "ui/screens.h"

namespace nexiq {

// nexiq-preview's calls as MCP tools, over stdio (JSON-RPC 2.0, a message a
// line). Each tool is one preview API request (preview/api.h), answered in
// this process or by a server (a development screen on the LAN).
class McpServer {
 public:
  using Call = std::function<Response(const Request&)>;
  explicit McpServer(Call call) : call_(std::move(call)) {}

  // One message in; the reply, or nothing for a notification.
  std::optional<Json> handle(const Json& message);

 private:
  Json call_tool(const std::string& name, const Json& arguments);
  Call call_;
};

// Sends a preview API request to a server, with its token.
Response remote_call(const std::string& base_url, const std::string& token, const Request& request);

}  // namespace nexiq
