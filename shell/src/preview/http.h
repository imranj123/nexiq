#pragma once

#include <chrono>
#include <functional>
#include <map>
#include <optional>
#include <string>

namespace nexiq {

struct Request {
  std::string method;
  std::string path;
  std::map<std::string, std::string> query;
  std::string authorization;
  std::string body;
};

struct Response {
  int status = 200;
  std::string type = "application/json";
  std::string body;
};

// A small HTTP/1.1 server for one client at a time, run from a loop that owns
// the GL context (rendering happens in the handler): `serve` waits up to
// `wait` for a request and answers it. Bodies are capped at 1 MiB and a slow
// client is dropped after 5 s.
class HttpServer {
 public:
  using Handler = std::function<Response(const Request&)>;

  // Port 0 picks a free one.
  HttpServer(const std::string& address, int port);
  ~HttpServer();
  HttpServer(const HttpServer&) = delete;
  HttpServer& operator=(const HttpServer&) = delete;

  int port() const { return port_; }
  // True when a request was answered.
  bool serve(std::chrono::milliseconds wait, const Handler& handle);
  // A client is waiting to be answered.
  bool waiting() const;

 private:
  int socket_ = -1;
  int port_ = 0;
};

// Parses one request's head and body (exposed for tests); nullopt if malformed.
std::optional<Request> parse_request(const std::string& head, std::string body);
std::string base64(const std::string& bytes);
// Same length and bytes, in time that doesn't depend on where they differ.
bool same_secret(const std::string& a, const std::string& b);
// 128 random bits as hex, for a server's token.
std::string random_token();

}  // namespace nexiq
