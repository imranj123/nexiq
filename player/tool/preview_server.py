#!/usr/bin/env python3
"""Serve the player's web build and nexiqd's player API from one origin.

The player calls http://127.0.0.1:8090/v1/... (lib/services/daemon.dart). On
the device that is nexiqd itself. For a desktop preview the page and the API
must share that origin — nexiqd's player API deliberately sends no CORS headers
(it is localhost-only on the device) — so this server listens on 8090, serves
the web build, and forwards /v1/* to a nexiqd running elsewhere.

Usage: preview_server.py WEB_DIR DAEMON_URL [PORT]
"""
import functools
import sys
import urllib.error
import urllib.request
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer


class Handler(SimpleHTTPRequestHandler):
    daemon = ""

    def _proxy(self):
        body = None
        length = int(self.headers.get("Content-Length") or 0)
        if length:
            body = self.rfile.read(length)
        req = urllib.request.Request(
            self.daemon + self.path, data=body, method=self.command,
            headers={"Content-Type": self.headers.get("Content-Type", "application/json")})
        try:
            with urllib.request.urlopen(req, timeout=10) as r:
                status, data, ctype = r.status, r.read(), r.headers.get("Content-Type", "")
        except urllib.error.HTTPError as e:
            status, data, ctype = e.code, e.read(), e.headers.get("Content-Type", "")
        except (urllib.error.URLError, OSError) as e:
            status, data, ctype = 502, f"nexiqd unreachable: {e}".encode(), "text/plain"
        self.send_response(status)
        if ctype:
            self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path.startswith("/v1/"):
            return self._proxy()
        return super().do_GET()

    def do_POST(self):
        if self.path.startswith("/v1/"):
            return self._proxy()
        self.send_error(405)

    def log_message(self, fmt, *args):
        if self.path.startswith("/v1/"):
            super().log_message(fmt, *args)


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    web_dir, daemon = sys.argv[1], sys.argv[2].rstrip("/")
    port = int(sys.argv[3]) if len(sys.argv) > 3 else 8090
    Handler.daemon = daemon
    handler = functools.partial(Handler, directory=web_dir)
    server = ThreadingHTTPServer(("127.0.0.1", port), handler)
    print(f"player preview on http://127.0.0.1:{port}/  (API -> {daemon})", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
