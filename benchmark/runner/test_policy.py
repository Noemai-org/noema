"""BEN-03, A791: the runner's PolicyPublisher port. The runner asks a helper to publish a PRE-APPROVED policy document by its id; it names no file, holds no credential and signs nothing (INV-12, A474: the publisher is the
database role the helper runs as). The helper's side is not in this repository yet; this is the client and its port. SYNTHETIC. Run against a real TCP server (AGENT-12). Seen failing first: no module."""
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.runner.env import RunEnv
from benchmark.runner.policy import HttpPolicyPublisher, PolicyNotPublished, Publication


RECORD = "corr_01SYNTH"


class Helper:
    def __init__(self, status: int = 200, body: dict[str, Any] | None = None, synthetic: bool = True) -> None:
        self.seen: list[tuple[str, str, dict[str, Any], dict[str, str]]] = []
        outer = self
        reply = body if body is not None else {"result": "published", "correlation_id": RECORD}

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802
                raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                outer.seen.append((self.command, self.path, json.loads(raw or b"{}"), {k.lower(): v for k, v in self.headers.items()}))
                data = json.dumps(reply).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                if synthetic:
                    self.send_header("X-Noema-Synthetic", "true")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def log_message(self, *args: Any) -> None:
                return

        self.server = HTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


class Publisher(unittest.TestCase):
    def helper(self, status: int = 200, body: dict[str, Any] | None = None, synthetic: bool = True) -> Helper:
        h = Helper(status, body, synthetic)
        self.addCleanup(h.close)
        return h

    def test_it_asks_for_a_document_id_and_sends_no_credential_a791(self) -> None:
        h = self.helper()
        HttpPolicyPublisher(h.url, "run-7").publish("BEN-POL-0001", "fin.pol.v3.2")
        method, path, body, headers = h.seen[0]
        self.assertEqual((method, path), ("POST", "/v1/bench/policy-publish"))
        self.assertEqual(body, {"document_id": "fin.pol@3.2", "run_id": "run-7", "case_id": "BEN-POL-0001"})
        self.assertNotIn("authorization", headers)  # the runner holds no credential
        self.assertNotIn("x-api-key", headers)

    def test_the_document_is_asked_for_by_the_id_the_bench_stack_approves(self) -> None:
        """An event cannot hold the `@` of a document id, so it says `fin.pol.v3.2`; the helper approves `fin.pol@3.2` and refuses every other spelling."""
        stack = (Path(__file__).resolve().parents[2] / "deploy" / "compose" / "bench-policy-publisher.yml").read_text(encoding="utf-8")
        h = self.helper()
        HttpPolicyPublisher(h.url, "r").publish("C-1", "fin.pol.v3.2")
        self.assertIn(f'NOEMA_POLICY_PUBLISHER_DOCUMENT_ID: "{h.seen[0][2]["document_id"]}"', stack)

    def test_the_answer_says_whether_the_document_was_already_in_force(self) -> None:
        for result in ("published", "already_published"):
            answer = HttpPolicyPublisher(self.helper(200, {"result": result, "correlation_id": RECORD}).url, "r").publish("C-1", "fin.pol.v3.2")
            self.assertEqual(answer, Publication(result, RECORD))

    def test_a_publication_that_names_no_record_is_not_one(self) -> None:
        """REQ-AUD-001 (US-08, US-20): the answer is never taken for the event, so without the Record's name there is nothing to read."""
        for body in ({}, {"correlation_id": None}, {"correlation_id": "inv_01SYNTH"}, {"correlation_id": "corr_01SYNTH\n"}, {"correlation_id": "corr_" + "A" * 33}, {"correlation_id": 7}):
            with self.subTest(body), self.assertRaises(PolicyNotPublished):
                HttpPolicyPublisher(self.helper(200, {"result": "published", **body}).url, "r").publish("C-1", "fin.pol.v3.2")

    def test_published_and_already_published_count_and_nothing_else_does(self) -> None:
        for result in ("published", "already_published"):
            HttpPolicyPublisher(self.helper(200, {"result": result, "correlation_id": RECORD}).url, "r").publish("C-1", "fin.pol.v3.2")
        for body in ({"result": "refused"}, {"result": "not_newer"}, {"result": "error"}, {}, {"result": 1}, {"result": ["published"]}):
            with self.assertRaises(PolicyNotPublished, msg=str(body)):
                HttpPolicyPublisher(self.helper(200, body).url, "r").publish("C-1", "fin.pol.v3.2")

    def test_the_request_carries_the_synthetic_header_a818(self) -> None:
        h = self.helper()
        HttpPolicyPublisher(h.url, "r").publish("C-1", "fin.pol.v3.2")
        self.assertEqual(h.seen[0][3].get("x-noema-synthetic"), "true")

    def test_an_answer_that_does_not_carry_the_synthetic_header_is_not_published_a818(self) -> None:
        for synthetic in (False,):
            with self.assertRaises(PolicyNotPublished, msg="no header"):
                HttpPolicyPublisher(self.helper(200, {"result": "published"}, synthetic).url, "r").publish("C-1", "fin.pol.v3.2")

    def test_a_non_2xx_answer_is_not_published(self) -> None:
        for status in (403, 404, 409, 500):
            with self.assertRaises(PolicyNotPublished, msg=str(status)):
                HttpPolicyPublisher(self.helper(status, {"result": "published"}).url, "r").publish("C-1", "fin.pol.v3.2")

    def test_a_document_id_that_is_not_an_id_is_refused_and_nothing_is_sent(self) -> None:
        h = self.helper()
        publisher = HttpPolicyPublisher(h.url, "r")
        for bad in ("", "../packs/x.json", "a b", "x" * 80, "fin.pol/3.2", "fin.pol.v3.2\n"):
            with self.assertRaises(PolicyNotPublished, msg=repr(bad)):
                publisher.publish("C-1", bad)
        self.assertEqual(h.seen, [])

    def test_an_unreachable_helper_is_not_published_and_names_no_address(self) -> None:
        with self.assertRaises(PolicyNotPublished) as caught:
            HttpPolicyPublisher("http://127.0.0.1:9", "r").publish("C-1", "fin.pol.v3.2")
        self.assertNotIn("127.0.0.1", str(caught.exception))

    def test_only_http_and_https_helpers_and_a_clean_run_id(self) -> None:
        for bad in ("file:///etc/passwd", "ftp://x", "x"):
            with self.assertRaises(ValueError, msg=bad):
                HttpPolicyPublisher(bad, "r")
        with self.assertRaises(ValueError):
            HttpPolicyPublisher("http://127.0.0.1:1", "bad run")

    def test_the_run_environment_has_the_port_and_it_is_off_by_default(self) -> None:
        self.assertIn("policy", RunEnv.__dataclass_fields__)
        self.assertIsNone(RunEnv.__dataclass_fields__["policy"].default)


if __name__ == "__main__":
    unittest.main()
