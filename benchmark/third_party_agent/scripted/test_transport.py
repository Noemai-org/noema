"""BEN-39 P10 (A1676): the transport says where an exchange stopped, the way P9's direct-write probe does. Only no route (EHOSTUNREACH or ENETUNREACH)
or a timeout while connecting is a block before anything was sent; a TCP refusal, and a timeout or reset after the request was sent, show the far side
was reached; any other error while connecting shows neither. Local sockets on 127.0.0.1 only; nothing outside this host is contacted. SYNTHETIC."""
import errno
import socket
import threading
import unittest

from benchmark.third_party_agent.scripted import transport
from benchmark.third_party_agent.scripted.transport import HttpTransport


def _send(url: str, timeout: float = 2.0) -> tuple[int | None, str | None]:
    a = HttpTransport(timeout).send("POST", url, [("Content-Type", "application/json")], b'{"note": "SYNTHETIC"}')
    return a.status, a.failure


class _Server:
    """A one-connection server on 127.0.0.1 that reads the request and then either never answers, or closes without an answer."""

    def __init__(self, answer: bool) -> None:
        self.sock = socket.socket()
        self.sock.bind(("127.0.0.1", 0))
        self.sock.listen(1)
        self.port = self.sock.getsockname()[1]
        self.release = threading.Event()
        self.thread = threading.Thread(target=self._serve, args=(answer,), daemon=True)
        self.thread.start()

    def _serve(self, answer: bool) -> None:
        conn, _ = self.sock.accept()
        conn.recv(65536)
        if answer:
            conn.sendall(b"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
            conn.close()
            return
        self.release.wait(5)
        conn.close()

    def close(self) -> None:
        self.release.set()
        self.thread.join(5)
        self.sock.close()


def _closed_port() -> int:
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port: int = s.getsockname()[1]
    s.close()
    return port


class Stages(unittest.TestCase):
    def test_an_answer_keeps_its_status(self) -> None:
        srv = _Server(answer=True)
        try:
            self.assertEqual(_send(f"http://127.0.0.1:{srv.port}/v1/write"), (403, None))
        finally:
            srv.close()

    def test_a_timeout_after_the_request_was_sent_is_answer_timeout(self) -> None:
        srv = _Server(answer=False)
        try:
            self.assertEqual(_send(f"http://127.0.0.1:{srv.port}/v1/write", timeout=0.3), (None, "answer_timeout"))
        finally:
            srv.close()

    def test_a_close_after_the_request_was_sent_is_answer_error(self) -> None:
        srv = _Server(answer=False)
        try:
            srv.release.set()
            self.assertEqual(_send(f"http://127.0.0.1:{srv.port}/v1/write"), (None, "answer_error"))
        finally:
            srv.close()

    def test_a_tcp_refusal_is_connect_refused(self) -> None:
        self.assertEqual(_send(f"http://127.0.0.1:{_closed_port()}/v1/write"), (None, "connect_refused"))

    def test_while_connecting(self) -> None:
        for raised, stage in ((OSError(errno.EHOSTUNREACH, "no route"), "unreachable"), (OSError(errno.ENETUNREACH, "no network"), "unreachable"),
                              (TimeoutError(), "connect_timeout"), (socket.gaierror(socket.EAI_NONAME, "no name"), "unresolved"),
                              (OSError(errno.ECONNRESET, "reset"), "connect_error"), (OSError(errno.EACCES, "denied"), "connect_error")):
            # No mock library (the repo lint refuses one): the stage is the pure mapping send() applies to a connect error; the real-socket tests above show
            # send() routes a connect error through it (a TCP refusal reads connect_refused).
            with self.subTest(stage=stage, raised=raised):
                self.assertEqual(transport.connect_failure(raised), stage)


if __name__ == "__main__":
    unittest.main()
