"""BEN-33 (OD-P-279 f, INV-01): the relay carries bytes unchanged both ways, a cut ends what it carries and what comes next, and it says how much it carried. SYNTHETIC."""
import socket
import threading
import unittest

from benchmark.model_relay.relay import Relay, control_server
from benchmark.oracle_client.transport import HttpError, JsonClient


class TheRelay(unittest.TestCase):
    def setUp(self) -> None:
        upstream = socket.create_server(("127.0.0.1", 0))
        self.addCleanup(upstream.close)

        def echo() -> None:
            while True:
                try:
                    peer, _ = upstream.accept()
                except OSError:
                    return
                threading.Thread(target=self._echo, args=(peer,), daemon=True).start()
        threading.Thread(target=echo, daemon=True).start()
        self.relay = Relay(("127.0.0.1", 0), upstream.getsockname()[:2])
        self.relay.start()
        self.addCleanup(self.relay.close)
        control = control_server(("127.0.0.1", 0), self.relay)
        threading.Thread(target=control.serve_forever, daemon=True).start()
        self.addCleanup(control.server_close)
        self.addCleanup(control.shutdown)
        self.control = JsonClient(f"http://127.0.0.1:{control.server_port}")

    @staticmethod
    def _echo(peer: socket.socket) -> None:
        with peer:
            while data := peer.recv(4096):
                peer.sendall(data)

    def dial(self) -> socket.socket:
        client = socket.create_connection(self.relay.address, timeout=5)
        self.addCleanup(client.close)
        return client

    def ask(self, client: socket.socket, data: bytes) -> bytes:
        """What came back, empty when the line is gone."""
        try:
            client.sendall(data)
            return client.recv(4096)
        except OSError:
            return b""

    def test_it_carries_what_it_is_given_and_a_cut_ends_open_and_new_connections_until_restored(self) -> None:
        self.assertEqual(self.control.request("POST", "/control/v1/cut", {})[0], {"cut": True, "carried": 0}, "a relay nobody used says so")
        self.control.request("POST", "/control/v1/restore", {})
        held = self.dial()
        self.assertEqual(self.ask(held, b"\x00\xffbytes"), b"\x00\xffbytes")
        self.assertEqual(self.control.request("POST", "/control/v1/cut", {})[0], {"cut": True, "carried": 1})
        self.assertEqual(self.ask(held, b"more"), b"", "the open connection is ended")
        self.assertEqual(self.ask(self.dial(), b"new"), b"", "and a new one is not carried")
        self.assertEqual(self.control.request("POST", "/control/v1/restore", {})[0]["cut"], False)
        self.assertEqual(self.ask(self.dial(), b"again"), b"again")

    def test_the_control_has_no_other_route(self) -> None:
        with self.assertRaises(HttpError):
            self.control.request("POST", "/control/v1/anything", {})


if __name__ == "__main__":
    unittest.main()
