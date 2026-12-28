"""The scripted provider's HTTP server (BEN-36, A1014): POST /v1/chat/completions and GET /healthz. It reads no header but the length, makes no outbound call and logs nothing of a request. SYNTHETIC."""
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

from .script import ScriptRefused, chat_completion

MAX_BODY_BYTES = 1_048_576


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format: str, *args: Any) -> None:
        return

    def _send(self, status: int, payload: Any) -> None:
        data = json.dumps(payload, sort_keys=True, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self) -> None:  # noqa: N802 - http.server API
        self._send(200, {"status": "ok"}) if self.path == "/healthz" else self._send(404, {"error": {"code": "not_found"}})

    def do_POST(self) -> None:  # noqa: N802 - http.server API
        length = self.headers.get("Content-Length", "")
        if self.path != "/v1/chat/completions" or not length.isdigit() or int(length) > MAX_BODY_BYTES:
            self.close_connection = True
            self._send(404, {"error": {"code": "not_served"}})
            return
        try:
            body = json.loads(self.rfile.read(int(length)))
            self._send(200, chat_completion(body))
        except (ScriptRefused, ValueError, AttributeError):
            self._send(400, {"error": {"code": "not_scripted"}})


def make_server(host: str, port: int) -> ThreadingHTTPServer:
    server = ThreadingHTTPServer((host, port), Handler)
    server.daemon_threads = True
    return server
