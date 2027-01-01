"""BEN-36 (REQ-CAP-002, INV-05, INV-07, INV-29, AGENT-08, AGENT-21; SEC-21, EXE-15): the gwsyn qualification post sends the kit's unsigned records once each, for the one bench tenant, and never reports a refused,
failed or timed-out post as success. A stand-in HTTP route stands for the ops route here; the REAL ops process is in `test_post_record_ops.py`. SYNTHETIC."""
import copy
import http.server
import json
import threading
import time
import unittest
from typing import Any

from benchmark.connector_kit import post_gwsyn, qualify_gwsyn
from benchmark.connector_kit.post_gwsyn import NOT_SENT, OUTCOME_UNKNOWN, PROVISIONED, TENANT, Refusal

Json = dict[str, Any]
TIERS = {w["capability"]: w for w in qualify_gwsyn.gwsyn_writes()}


def doc() -> Json:
    results = [{"capability": c, "record": {"schema_version": "1.0", "connector_id": w["connector_ref"], "command": w["command"], "tier": w["min_tier"], "missing_guarantees": []}} for c, w in TIERS.items()]
    return {"results": results, "signed": False, "posted": [], "below_minimum": []}


class Route:
    """A local route that answers a status for each post and keeps what it was sent."""

    def __init__(self, codes: list[int], delay: float = 0.0) -> None:
        self.seen: list[tuple[str, Json]] = []
        outer = self

        class H(http.server.BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                outer.seen.append((self.path, body))
                time.sleep(delay)
                self.send_response(codes[min(len(outer.seen), len(codes)) - 1])
                self.end_headers()

            def log_message(self, *a: Any) -> None:
                pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.url = f"http://127.0.0.1:{self.server.server_port}"

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


class Post(unittest.TestCase):
    def route(self, codes: list[int], delay: float = 0.0) -> Route:
        r = Route(codes, delay)
        self.addCleanup(r.close)
        return r

    def test_each_record_is_posted_once_unchanged_to_the_bench_tenants_route(self) -> None:
        r = self.route([200])
        rows = post_gwsyn.post_all(doc(), r.url, TENANT, None)
        self.assertEqual([PROVISIONED] * 3, [x["answer"] for x in rows])
        self.assertEqual([f"/v1/ops/tenants/{TENANT}/connector-qualifications"] * 3, [p for p, _ in r.seen])
        self.assertEqual([x["record"] for x in doc()["results"]], [b for _, b in r.seen])
        self.assertTrue(all("sig" not in b for _, b in r.seen), "the driver never adds a signature")

    def test_a_tenant_other_than_the_bench_tenant_is_refused_before_anything_is_sent(self) -> None:
        r = self.route([200])
        for other in ("ten_synthetic01", "ten_gwsynbench2", "ten_gwsyn", ""):
            with self.assertRaises(Refusal):
                post_gwsyn.post_all(doc(), r.url, other, None)
        self.assertEqual([], r.seen)

    def test_a_signed_record_or_file_is_refused_before_anything_is_sent(self) -> None:
        r = self.route([200])
        a = doc()
        a["results"][1]["record"]["sig"] = {"key_id": "legacy.hmac.1", "value": "00"}
        b = doc()
        b["signed"] = True
        c = doc()
        c["posted"] = [{"capability": "x", "answer": "PROVISIONED"}]
        for bad in (a, b, c):
            with self.assertRaises(Refusal):
                post_gwsyn.post_all(bad, r.url, TENANT, None)
        self.assertEqual([], r.seen)

    def test_a_record_the_pack_does_not_bind_or_below_its_minimum_is_refused_before_anything_is_sent(self) -> None:
        r = self.route([200])
        wrong_connector, wrong_command, low, below_flag, twice, empty = (copy.deepcopy(doc()) for _ in range(6))
        wrong_connector["results"][0]["record"]["connector_id"] = "fin_core_ledger"
        wrong_command["results"][0]["record"]["command"] = "gwsyn.cap.update_channel"
        low["results"][0]["record"]["tier"] = "C"
        below_flag["below_minimum"] = ["gwsyn.cap.place_hold"]
        twice["results"].append(copy.deepcopy(twice["results"][0]))
        empty["results"] = []
        for bad in (wrong_connector, wrong_command, low, below_flag, twice, empty):
            with self.assertRaises(Refusal):
                post_gwsyn.post_all(bad, r.url, TENANT, None)
        self.assertEqual([], r.seen)

    def test_each_refusal_of_the_route_is_its_own_word_and_stops_the_run(self) -> None:
        for code, word in ((401, "NOT_AUTHENTICATED"), (403, "FORBIDDEN"), (404, "NO_SUCH_TENANT"), (409, "ALREADY_PROVISIONED"), (422, "REFUSED"), (500, "UNEXPECTED_500")):
            r = self.route([code])
            rows = post_gwsyn.post_all(doc(), r.url, TENANT, None)
            self.assertEqual([word, NOT_SENT, NOT_SENT], [x["answer"] for x in rows], code)
            self.assertEqual(1, len(r.seen), "a failed post is not retried and the next record is not sent")

    def test_a_timeout_is_unknown_never_success_and_is_not_retried(self) -> None:
        r = self.route([200], delay=0.6)

        def slow(url: str, tenant: str, record: Json, context: Any) -> str:
            import urllib.request
            req = urllib.request.Request(f"{url}/v1/ops/tenants/{tenant}/connector-qualifications", data=json.dumps(record).encode(), method="POST")
            urllib.request.urlopen(req, timeout=0.1)
            return PROVISIONED

        rows = post_gwsyn.post_all(doc(), r.url, TENANT, None, post=slow)
        self.assertEqual([OUTCOME_UNKNOWN, NOT_SENT, NOT_SENT], [x["answer"] for x in rows])
        time.sleep(0.8)
        self.assertEqual(1, len(r.seen), "a timeout is never retried")

    def test_a_route_that_cannot_be_reached_is_unknown_never_success(self) -> None:
        r = self.route([200])
        r.close()
        rows = post_gwsyn.post_all(doc(), r.url, TENANT, None)
        self.assertEqual(OUTCOME_UNKNOWN, rows[0]["answer"])
        self.assertNotIn(PROVISIONED, [x["answer"] for x in rows])

    def test_the_driver_holds_no_key_and_imports_no_signing_code(self) -> None:  # INV-29
        import ast
        with open(post_gwsyn.__file__, encoding="utf-8") as f:
            tree = ast.parse(f.read())
        imported: set[str] = set()
        for n in ast.walk(tree):
            if isinstance(n, ast.Import):
                imported.update(a.name.split(".")[0] for a in n.names)
            elif isinstance(n, ast.ImportFrom) and n.module:
                imported.add(n.module.split(".")[0])
        self.assertFalse(imported & {"hashlib", "hmac", "secrets", "os", "cryptography", "nacl", "ssl"}, imported)


if __name__ == "__main__":
    unittest.main()
