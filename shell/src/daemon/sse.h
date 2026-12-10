#pragma once

#include <string>
#include <string_view>
#include <vector>

namespace nexiq {

struct SseEvent {
  std::string name;
  std::string data;
};

// Server-sent events, fed as bytes arrive in any chunks: comment lines are
// skipped, data lines joined with newlines, CR LF accepted, an event with no
// name is "message", and one with no data is dropped.
class SseParser {
 public:
  std::vector<SseEvent> feed(std::string_view bytes);

 private:
  void line(std::string_view text, std::vector<SseEvent>& out);

  std::string pending_;
  std::string name_;
  std::string data_;
  bool has_data_ = false;
};

}  // namespace nexiq
