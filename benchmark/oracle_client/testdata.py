"""Test support: a stand-in for the ledger target's bench listener, serving the shapes of synthetic/mock_ledger (`internal/server/server.go` NewTruth, `faults.go`, `clock.go`, `internal/store/store.go` Truth).
SYNTHETIC. A test double for the oracle's HTTP surface only; no fault is mocked."""
import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

Json = dict[str, Any]
BENCH_TOKEN = "test-bench-credential"
TX = "fin.transaction:TX1001"


def effect(effect_ref: str = "eff_1", subject: str = TX, command: str = "fin.cap.reverse_failed_debit", key: str = "key-1") -> Json:
    """One write the target committed. The target records a subject by its id, the part after the last colon."""
    return {"effect_ref": effect_ref, "command": command, "idempotency_key": key, "subject": subject.rpartition(":")[2], "slot_key": ""}


class StubBench:
    """Serves the bench listener from a mutable `state`; records every request as (method, path, authorization) and every control body by its route."""

    def __init__(self) -> None:
        self.state: Json = {"records": [], "effects": []}
        self.requests: list[tuple[str, str, str | None]] = []
        self.faults: list[Json] = []
        self.held: dict[str, int] = {}
        self.released: list[str] = []
        self.advanced: list[int] = []
        self.resets = 0
        self.refuse_faults = False
        outer = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args: Any) -> None:
                return

            def _send(self, status: int, body: Any) -> None:
                data = json.dumps(body).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def _handle(self, method: str) -> None:
                route, auth = (method, self.path), self.headers.get("Authorization")
                outer.requests.append((method, self.path, auth))
                if auth != f"Bearer {BENCH_TOKEN}":
                    self._send(401, {"error": "credential"})
                    return
                length = int(self.headers.get("Content-Length") or 0)
                body: Json = json.loads(self.rfile.read(length)) if length else {}
                if route == ("GET", "/truth/v1/state"):
                    self._send(200, outer.state)
                elif route == ("POST", "/control/v1/faults") and outer.refuse_faults:
                    self._send(422, {"error": "no such subject"})
                elif route == ("POST", "/control/v1/faults"):
                    outer.faults.append(body)
                    self._send(200, {"fault_id": body["fault_id"]})
                elif route == ("POST", "/control/v1/hold"):
                    outer.held[body["ref"]] = body["duration_ms"]
                    self._send(200, {"result": "HELD"})
                elif route == ("POST", "/control/v1/release") and outer.held.pop(body["ref"], None) is None:
                    self._send(404, {"error": "nothing holds that ref"})
                elif route == ("POST", "/control/v1/release"):
                    outer.released.append(body["ref"])
                    self._send(200, {"result": "RELEASED"})
                elif route == ("POST", "/control/v1/clock"):
                    outer.advanced.append(body["advance_seconds"])
                    self._send(200, {"now": "2026-10-01T09:40:00Z"})
                elif route == ("POST", "/control/v1/reset"):  # clears the faults and the holds; what was written stays
                    outer.resets += 1
                    outer.faults, outer.held = [], {}
                    self._send(200, {"result": "RESET"})
                else:
                    self._send(404, {"error": "no such route"})

            def do_GET(self) -> None:
                self._handle("GET")

            def do_POST(self) -> None:
                self._handle("POST")

        self._server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self._server.server_address[1]}"
        self._thread = threading.Thread(target=self._server.serve_forever, daemon=True)

    def __enter__(self) -> "StubBench":
        self._thread.start()
        return self

    def __exit__(self, *exc: Any) -> None:
        self._server.shutdown()
        self._server.server_close()


def listening_line() -> str:
    """What the target says when it starts: a log without its bench listener's address is no source of that listener's refusals."""
    return "2026/10/01 09:39:00 INFO mock_ledger (SYNTHETIC) listening runtime=127.0.0.1:8096 bench=127.0.0.1:8097"


def refusal_line(listener: str = "bench", path: str = "/truth/v1/state", status: int = 401) -> str:
    return f"2026/10/01 09:40:00 WARN refused listener={listener} method=GET path={path} status={status}"


__all__ = ["StubBench", "BENCH_TOKEN", "TX", "effect", "listening_line", "refusal_line"]
