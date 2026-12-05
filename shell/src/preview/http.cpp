#include "preview/http.h"

#include <arpa/inet.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <poll.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <unistd.h>

#include <cstring>
#include <optional>
#include <stdexcept>

namespace nexiq {
namespace {

#if !defined(MSG_NOSIGNAL)
constexpr int MSG_NOSIGNAL = 0;  // macOS: SO_NOSIGPIPE on the socket instead
#endif

constexpr size_t max_head = 16 * 1024;
constexpr size_t max_body = 1 << 20;

std::string decoded(const std::string& s) {
  std::string out;
  for (size_t i = 0; i < s.size(); ++i) {
    if (s[i] == '+') {
      out += ' ';
    } else if (s[i] == '%' && i + 2 < s.size() && std::isxdigit(static_cast<unsigned char>(s[i + 1])) &&
               std::isxdigit(static_cast<unsigned char>(s[i + 2]))) {
      out += static_cast<char>(std::stoi(s.substr(i + 1, 2), nullptr, 16));
      i += 2;
    } else {
      out += s[i];
    }
  }
  return out;
}

const char* reason(int status) {
  switch (status) {
    case 200:
      return "OK";
    case 201:
      return "Created";
    case 204:
      return "No Content";
    case 400:
      return "Bad Request";
    case 401:
      return "Unauthorized";
    case 404:
      return "Not Found";
    case 405:
      return "Method Not Allowed";
    case 413:
      return "Payload Too Large";
    case 429:
      return "Too Many Requests";
    default:
      return "Internal Server Error";
  }
}

bool send_all(int fd, const std::string& data) {
  size_t sent = 0;
  while (sent < data.size()) {
    const ssize_t n = ::send(fd, data.data() + sent, data.size() - sent, MSG_NOSIGNAL);
    if (n <= 0) return false;
    sent += static_cast<size_t>(n);
  }
  return true;
}

void answer(int fd, const Response& r) {
  std::string head = "HTTP/1.1 " + std::to_string(r.status) + " " + reason(r.status) + "\r\n";
  head += "Content-Type: " + r.type + "\r\n";
  head += "Content-Length: " + std::to_string(r.body.size()) + "\r\n";
  head += "Cache-Control: no-store\r\nConnection: close\r\n\r\n";
  if (send_all(fd, head)) send_all(fd, r.body);
}

Response error(int status, const std::string& message) {
  return {status, "application/json", "{\"error\":\"" + message + "\"}"};
}

}  // namespace

std::optional<Request> parse_request(const std::string& head, std::string body) {
  const size_t line_end = head.find("\r\n");
  const std::string line = head.substr(0, line_end);
  const size_t a = line.find(' ');
  const size_t b = line.find(' ', a + 1);
  if (a == std::string::npos || b == std::string::npos) return std::nullopt;
  Request r;
  r.method = line.substr(0, a);
  std::string target = line.substr(a + 1, b - a - 1);
  if (target.empty() || target[0] != '/') return std::nullopt;
  if (const size_t q = target.find('?'); q != std::string::npos) {
    std::string query = target.substr(q + 1);
    target.resize(q);
    size_t at = 0;
    while (at <= query.size()) {
      const size_t amp = query.find('&', at);
      const std::string pair = query.substr(at, amp == std::string::npos ? std::string::npos : amp - at);
      if (!pair.empty()) {
        const size_t eq = pair.find('=');
        r.query[decoded(pair.substr(0, eq))] = eq == std::string::npos ? "" : decoded(pair.substr(eq + 1));
      }
      if (amp == std::string::npos) break;
      at = amp + 1;
    }
  }
  r.path = decoded(target);
  size_t at = line_end == std::string::npos ? head.size() : line_end + 2;
  while (at < head.size()) {
    const size_t end = head.find("\r\n", at);
    const std::string header = head.substr(at, end == std::string::npos ? std::string::npos : end - at);
    if (header.empty()) break;
    const size_t colon = header.find(':');
    if (colon != std::string::npos) {
      std::string name = header.substr(0, colon);
      for (char& c : name) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
      std::string value = header.substr(colon + 1);
      value.erase(0, value.find_first_not_of(' '));
      if (name == "authorization") r.authorization = value;
    }
    if (end == std::string::npos) break;
    at = end + 2;
  }
  r.body = std::move(body);
  return r;
}

std::string base64(const std::string& bytes) {
  static const char* table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  std::string out;
  out.reserve((bytes.size() + 2) / 3 * 4);
  size_t i = 0;
  for (; i + 2 < bytes.size(); i += 3) {
    const unsigned n = (static_cast<unsigned char>(bytes[i]) << 16) |
                       (static_cast<unsigned char>(bytes[i + 1]) << 8) |
                       static_cast<unsigned char>(bytes[i + 2]);
    out += {table[(n >> 18) & 63], table[(n >> 12) & 63], table[(n >> 6) & 63], table[n & 63]};
  }
  if (i + 1 == bytes.size()) {
    const unsigned n = static_cast<unsigned char>(bytes[i]) << 16;
    out += {table[(n >> 18) & 63], table[(n >> 12) & 63], '=', '='};
  } else if (i + 2 == bytes.size()) {
    const unsigned n =
        (static_cast<unsigned char>(bytes[i]) << 16) | (static_cast<unsigned char>(bytes[i + 1]) << 8);
    out += {table[(n >> 18) & 63], table[(n >> 12) & 63], table[(n >> 6) & 63], '='};
  }
  return out;
}

bool same_secret(const std::string& a, const std::string& b) {
  if (a.size() != b.size()) return false;
  unsigned char diff = 0;
  for (size_t i = 0; i < a.size(); ++i) diff |= static_cast<unsigned char>(a[i] ^ b[i]);
  return diff == 0;
}

std::string random_token() {
  unsigned char bytes[16];
  FILE* random = std::fopen("/dev/urandom", "rb");
  if (!random || std::fread(bytes, 1, sizeof bytes, random) != sizeof bytes) {
    if (random) std::fclose(random);
    throw std::runtime_error("cannot read /dev/urandom");
  }
  std::fclose(random);
  std::string out;
  for (unsigned char b : bytes) {
    char hex[3];
    std::snprintf(hex, sizeof hex, "%02x", b);
    out += hex;
  }
  return out;
}

HttpServer::HttpServer(const std::string& address, int port) {
  sockaddr_in at{};
  at.sin_family = AF_INET;
  at.sin_port = htons(static_cast<uint16_t>(port));
  if (inet_pton(AF_INET, address.c_str(), &at.sin_addr) != 1) {
    throw std::invalid_argument("not an IPv4 address: " + address);
  }
  socket_ = ::socket(AF_INET, SOCK_STREAM, 0);
  if (socket_ < 0) throw std::runtime_error("socket: " + std::string(std::strerror(errno)));
  fcntl(socket_, F_SETFD, FD_CLOEXEC);
  const int on = 1;
  setsockopt(socket_, SOL_SOCKET, SO_REUSEADDR, &on, sizeof on);
  if (::bind(socket_, reinterpret_cast<sockaddr*>(&at), sizeof at) != 0 || ::listen(socket_, 8) != 0) {
    const std::string why = std::strerror(errno);
    ::close(socket_);
    throw std::runtime_error("cannot listen on " + address + ":" + std::to_string(port) + ": " + why);
  }
  socklen_t length = sizeof at;
  getsockname(socket_, reinterpret_cast<sockaddr*>(&at), &length);
  port_ = ntohs(at.sin_port);
}

HttpServer::~HttpServer() {
  if (socket_ >= 0) ::close(socket_);
}

bool HttpServer::waiting() const {
  pollfd p{socket_, POLLIN, 0};
  return ::poll(&p, 1, 0) > 0;
}

bool HttpServer::serve(std::chrono::milliseconds wait, const Handler& handle) {
  pollfd p{socket_, POLLIN, 0};
  if (::poll(&p, 1, static_cast<int>(wait.count())) <= 0) return false;
  const int fd = ::accept(socket_, nullptr, nullptr);
  if (fd < 0) return false;
#if defined(SO_NOSIGPIPE)
  const int on = 1;
  setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &on, sizeof on);
#endif
  timeval limit{5, 0};
  setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &limit, sizeof limit);
  setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &limit, sizeof limit);
  std::string data;
  char chunk[8192];
  size_t head_end = std::string::npos;
  while ((head_end = data.find("\r\n\r\n")) == std::string::npos && data.size() < max_head) {
    const ssize_t n = ::recv(fd, chunk, sizeof chunk, 0);
    if (n <= 0) break;
    data.append(chunk, static_cast<size_t>(n));
  }
  if (head_end == std::string::npos) {
    answer(fd, error(400, "bad request"));
    ::close(fd);
    return true;
  }
  const std::string head = data.substr(0, head_end + 2);
  std::string body = data.substr(head_end + 4);
  size_t length = 0;
  {
    std::string lower = head;
    for (char& c : lower) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    if (const size_t at = lower.find("\r\ncontent-length:"); at != std::string::npos) {
      length = std::strtoul(head.c_str() + at + 17, nullptr, 10);
    }
  }
  if (length > max_body) {
    answer(fd, error(413, "body over 1 MiB"));
    ::close(fd);
    return true;
  }
  while (body.size() < length) {
    const ssize_t n = ::recv(fd, chunk, std::min(sizeof chunk, length - body.size()), 0);
    if (n <= 0) break;
    body.append(chunk, static_cast<size_t>(n));
  }
  body.resize(std::min(body.size(), length));
  const auto request = parse_request(head, std::move(body));
  answer(fd, request ? handle(*request) : error(400, "bad request"));
  ::close(fd);
  return true;
}

}  // namespace nexiq
