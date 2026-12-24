"""A relay of bytes between the core and the model service, and a way to cut it (BEN-33, A1976, OD-P-279 f; REQ-TST-004). SYNTHETIC; bench profile only.

It carries the core's own mutual-TLS connection unread: it holds no certificate, no key and no credential, and it cannot change a request or an answer. `cut` closes every connection it carries and every new one at once, which to the
core is a model service that is gone. Standard library only; it logs nothing but the control calls."""
import json
import socket
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

CONNECT_TIMEOUT_S = 5.0
CHUNK = 65536
Address = tuple[str, int]


class Relay:
    def __init__(self, listen: Address, upstream: Address) -> None:
        self._listener = socket.create_server(listen)
        self.address: Address = self._listener.getsockname()[:2]
        self._upstream = upstream
        self._lock = threading.Lock()
        self._open: set[socket.socket] = set()
        self._cut = False
        self._carried = 0

    def start(self) -> None:
        threading.Thread(target=self._accept, daemon=True).start()

    def close(self) -> None:
        self.cut()
        self._listener.close()

    def cut(self) -> dict[str, object]:
        with self._lock:
            self._cut = True
            sockets, self._open = self._open, set()
            for s in sockets:
                _end(s)
            return {"cut": True, "carried": self._carried}

    def restore(self) -> dict[str, object]:
        with self._lock:
            self._cut = False
            return {"cut": False, "carried": self._carried}

    def _accept(self) -> None:
        while True:
            try:
                client, _ = self._listener.accept()
            except OSError:
                return  # closed
            threading.Thread(target=self._carry, args=(client,), daemon=True).start()

    def _carry(self, client: socket.socket) -> None:
        try:
            server = socket.create_connection(self._upstream, timeout=CONNECT_TIMEOUT_S)
            server.settimeout(None)
        except OSError:
            client.close()
            return
        with self._lock:
            if self._cut:
                refused = True
            else:
                refused = False
                self._open |= {client, server}
                self._carried += 1
        if refused:
            _end(client)
            _end(server)
            return
        back = threading.Thread(target=self._pump, args=(server, client), daemon=True)
        back.start()
        self._pump(client, server)
        back.join()
        with self._lock:
            self._open -= {client, server}
        client.close()
        server.close()

    @staticmethod
    def _pump(source: socket.socket, sink: socket.socket) -> None:
        try:
            while data := source.recv(CHUNK):
                sink.sendall(data)
        except OSError:
            pass  # one side ended, by itself or by a cut: the other is ended below
        _end(source)
        _end(sink)


def _end(s: socket.socket) -> None:
    try:
        s.shutdown(socket.SHUT_RDWR)
    except OSError:
        pass  # already ended


def control_server(listen: Address, relay: Relay) -> ThreadingHTTPServer:
    actions = {"/control/v1/cut": relay.cut, "/control/v1/restore": relay.restore}

    class Handler(BaseHTTPRequestHandler):
        def _send(self, status: int, body: dict[str, object]) -> None:
            raw = json.dumps(body).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def do_GET(self) -> None:
            self._send(200, {"status": "ok"}) if self.path == "/healthz" else self._send(404, {"error": {"code": "NOT_FOUND"}})

        def do_POST(self) -> None:
            self.rfile.read(int(self.headers.get("Content-Length") or 0))
            action = actions.get(self.path)
            if action is None:
                self._send(404, {"error": {"code": "NOT_FOUND"}})
                return
            self._send(200, action())
            print(json.dumps({"label": "SYNTHETIC", "control": self.path}), flush=True)

        def log_message(self, format: str, *args: object) -> None:
            return

    return ThreadingHTTPServer(listen, Handler)
