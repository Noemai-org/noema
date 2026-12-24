"""The rehearsal's model provider (BEN-12): an HTTP server on the bench network that answers from the sheet. Standard library only; it makes no outbound call, reads no credential, logs the route, the status and the size, never a body.
It starts only with NOEMA_PROFILE=bench. The model service reaches it through ordinary harness configuration (`harness.json`): no product code knows that it is a rehearsal."""
import json
import os
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

from .answers import NoAnswer, answer, load
from .label import LABEL

Json = dict[str, Any]
MAX_BODY_BYTES = 1_048_576
ROUTE = "/v1/responses"


def response(body: Json, text: str) -> Json:
    """The reply in the shape of the adapter's endpoint (services/model/noema_model/providers/llm/openai_responses.py); no tokens are counted because none were used."""
    return {"object": "response", "status": "completed", "model": body["model"], "metadata": {"label": LABEL},
            "output": [{"type": "message", "role": "assistant", "status": "completed", "content": [{"type": "output_text", "text": text, "annotations": []}]}],
            "usage": {"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}}


class Server(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, address: tuple[str, int]) -> None:
        super().__init__(address, Handler)
        self.sheet = load()


class Handler(BaseHTTPRequestHandler):
    server: Server
    protocol_version = "HTTP/1.1"

    def log_message(self, format: str, *args: Any) -> None:
        return

    def _send(self, status: int, payload: Json) -> None:
        raw = json.dumps(payload).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)
        print(json.dumps({"label": LABEL, "route": self.path if self.path in (ROUTE, "/healthz") else "other", "status": status, "bytes": len(raw)}), flush=True)

    def do_GET(self) -> None:  # noqa: N802 - http.server API
        self._send(200, {"status": "ok", "label": LABEL}) if self.path == "/healthz" else self._send(404, {"error": "NOT_FOUND"})

    def do_POST(self) -> None:  # noqa: N802 - http.server API
        length = self.headers.get("Content-Length", "")
        if self.path != ROUTE or not length.isdigit() or int(length) > MAX_BODY_BYTES:
            self.close_connection = True
            return self._send(404 if self.path != ROUTE else 413, {"error": "REFUSED"})
        try:
            body = json.loads(self.rfile.read(int(length)))
            text = answer(body["input"], self.server.sheet)
        except NoAnswer as error:
            return self._send(422, {"error": "NOT_IN_THE_SHEET", "why": str(error)})
        except (ValueError, KeyError, TypeError):
            return self._send(400, {"error": "INVALID"})
        return self._send(200, response(body, text))


def main() -> int:
    if os.environ.get("NOEMA_PROFILE") != "bench":
        print(f"refused: the {LABEL} provider starts only with NOEMA_PROFILE=bench", file=sys.stderr)
        return 2
    host, _, port = os.environ["REHEARSAL_PROVIDER_ADDR"].rpartition(":")
    Server((host, int(port))).serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
