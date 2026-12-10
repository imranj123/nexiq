#pragma once

#include <functional>
#include <vector>

#include "input/keys.h"
#include "preview/http.h"
#include "ui/screens.h"

namespace nexiq {

class Animator;
class Layer;

// The preview on a development screen, on the LAN behind a token (the journal
// and Settings › About say it). It speaks the preview API (preview/api.h)
// with one session, "panel", that is the screen itself, so the same calls and
// MCP tools drive a screen as drive nexiq-preview serve:
//
//   GET  /screens, GET /sessions
//   POST /sessions/panel/keys        {"keys": ["down", "select"]}, as from the remote
//   GET  /sessions/panel/screenshot  the frame on the panel, as a PNG
//   GET  /sessions/panel/tree        its layer tree
//
// Only a development image starts the shell with it.
class LivePreview {
 public:
  LivePreview(int port, std::string token);

  const std::string& token() const { return token_; }
  int port() const { return server_.port(); }
  // A client waits: draw a frame, then `serve` right after it.
  bool waiting() const { return server_.waiting(); }

  struct Panel {
    const Layer& root;
    Size pixels;
    const Animator& animator;
    Json state;  // the app's mode, screen and focus
    std::string focused;
  };
  // Answers one waiting client from the frame just drawn (still bound);
  // keys it was sent go to `keys`.
  void serve(const Panel& panel, std::vector<Key>& keys);

 private:
  HttpServer server_;
  std::string token_;
};

}  // namespace nexiq
