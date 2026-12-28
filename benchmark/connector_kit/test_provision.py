"""GW1 (A1332): the ops-route driver posts the kit's record as it is and nothing else. SYNTHETIC."""
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import Any

from benchmark.connector_kit.provision import Refused, post_record

RECORD: dict[str, Any] = {"schema_version": "1.0", "connector_id": "fin_core_ledger", "command": "place_dispute_hold", "tier": "A", "missing_guarantees": []}


class Route(unittest.TestCase):
    def serve(self, code: int) -> tuple[HTTPServer, list[tuple[str, dict[str, Any]]]]:
        seen: list[tuple[str, dict[str, Any]]] = []

        class H(BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                seen.append((self.path, body))
                self.send_response(code)
                self.end_headers()

            def log_message(self, *a: Any) -> None:
                pass

        server = HTTPServer(("127.0.0.1", 0), H)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.shutdown)
        return server, seen

    def test_the_record_is_posted_unchanged_to_the_tenants_route(self) -> None:
        server, seen = self.serve(200)
        self.assertEqual("PROVISIONED", post_record(f"http://127.0.0.1:{server.server_port}", "ten_alpha", RECORD, None))
        self.assertEqual([("/v1/ops/tenants/ten_alpha/connector-qualifications", RECORD)], seen)

    def test_each_answer_of_the_route_is_its_own_word_and_an_unknown_one_is_never_success(self) -> None:
        for code, word in ((401, "NOT_AUTHENTICATED"), (403, "FORBIDDEN"), (404, "NO_SUCH_TENANT"), (409, "ALREADY_PROVISIONED"), (422, "REFUSED"), (500, "UNEXPECTED_500")):
            server, _ = self.serve(code)
            self.assertEqual(word, post_record(f"http://127.0.0.1:{server.server_port}", "ten_alpha", RECORD, None), code)

    def test_a_signed_or_tierless_record_is_refused_before_anything_is_sent(self) -> None:
        server, seen = self.serve(200)
        for bad in ({**RECORD, "sig": {"key_id": "x", "value": "y"}}, {k: v for k, v in RECORD.items() if k != "tier"}):
            with self.assertRaises(Refused):
                post_record(f"http://127.0.0.1:{server.server_port}", "ten_alpha", bad, None)
        self.assertEqual([], seen)


if __name__ == "__main__":
    unittest.main()
