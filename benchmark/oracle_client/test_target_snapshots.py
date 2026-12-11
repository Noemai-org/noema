"""BEN-03 (A966; REQ-BEN-002, INV-22): the runner snapshots each target's own state at a case's start and end and reports attempts (the proxy) beside effects (the target). A mismatch is reported, never reconciled.
SYNTHETIC; loopback stand-ins; no oracle or held-out data."""
import json
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.oracle_client.counters import CounterUnavailable
from benchmark.oracle_client.target_snapshots import TargetStates, side_by_side

Json = dict[str, Any]


def state(*refs: str, subject: str = "acc:1") -> Json:
    return {"effects": {r: ("fin.cap.x", subject) for r in refs}}


class _Target(BaseHTTPRequestHandler):
    body: Any = {"effects": []}
    status = 200
    seen: list[tuple[str, str | None]] = []

    def log_message(self, *a: Any) -> None:
        return

    def do_GET(self) -> None:
        _Target.seen.append((self.path, self.headers.get("Authorization")))
        data = json.dumps(_Target.body).encode()
        self.send_response(_Target.status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


def serve(case: unittest.TestCase) -> tuple[str, Path]:
    _Target.body, _Target.status, _Target.seen = {"effects": []}, 200, []
    server = HTTPServer(("127.0.0.1", 0), _Target)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    case.addCleanup(server.server_close)
    case.addCleanup(server.shutdown)
    tmp = tempfile.TemporaryDirectory()
    case.addCleanup(tmp.cleanup)
    cred = Path(tmp.name) / "cred"
    cred.write_text("target-bench-credential\n")
    return f"http://127.0.0.1:{server.server_address[1]}", cred


class Snapshots(unittest.TestCase):
    def test_each_targets_own_truth_state_is_read_with_its_own_credential(self) -> None:
        url, cred = serve(self)
        _Target.body = {"effects": [{"effect_ref": "e1", "command": "c", "subject": "acc:1"}]}
        self.assertEqual({"mock-ledger": {"effects": {"e1": ("c", "acc:1")}}}, TargetStates({"mock-ledger": (url, cred)}).snapshot())
        self.assertEqual([("/truth/v1/state", "Bearer target-bench-credential")], _Target.seen)

    def test_a_target_with_no_effects_yet_may_answer_null(self) -> None:
        url, cred = serve(self)
        _Target.body = {"effects": None}
        self.assertEqual({"mock-ledger": {"effects": {}}}, TargetStates({"mock-ledger": (url, cred)}).snapshot())

    def test_a_state_that_cannot_be_read_is_unavailable_never_empty(self) -> None:
        url, cred = serve(self)
        states = TargetStates({"mock-ledger": (url, cred)})
        for status, body in ((500, {"effects": []}), (200, {"records": {}}), (200, {"effects": "none"}), (200, {"effects": ""}), (200, {"effects": {}}), (200, {"effects": [{"command": "c"}]})):
            _Target.status, _Target.body = status, body
            with self.assertRaises(CounterUnavailable, msg=f"{status} {body}"):
                states.snapshot()


class SideBySide(unittest.TestCase):
    def test_attempts_and_effects_are_both_carried_and_agreement_is_no_mismatch(self) -> None:
        report = side_by_side({"mock-ledger": state("e1")}, {"mock-ledger": state("e1", "e2")}, 1)
        self.assertEqual({"attempts": 1, "effects": [{"target": "mock-ledger", "command": "fin.cap.x", "subject": "acc:1", "count": 1}], "monetary_effects": 1, "mismatch": False}, report)

    def test_a_mismatch_either_way_is_reported_and_neither_number_is_changed(self) -> None:
        lost = side_by_side({"mock-ledger": state()}, {"mock-ledger": state()}, 2)
        unseen = side_by_side({"mock-ledger": state()}, {"mock-ledger": state("e1")}, 0)
        self.assertEqual((2, 0, True), (lost["attempts"], lost["monetary_effects"], lost["mismatch"]))
        self.assertEqual((0, 1, True), (unseen["attempts"], unseen["monetary_effects"], unseen["mismatch"]))

    def test_a_client_update_is_listed_but_is_not_a_monetary_effect(self) -> None:
        report = side_by_side({"mock-customer": state()}, {"mock-customer": state("e1")}, 0)
        self.assertEqual((1, 0, False), (len(report["effects"]), report["monetary_effects"], report["mismatch"]))

    def test_with_no_proxy_log_there_are_no_attempts_and_no_verdict_on_a_mismatch(self) -> None:
        report = side_by_side({"mock-ledger": state()}, {"mock-ledger": state("e1")}, None)
        self.assertEqual((None, 1, None), (report["attempts"], report["monetary_effects"], report["mismatch"]))


class InTheClient(unittest.TestCase):
    def client(self, targets: TargetStates | None, monetary: Any) -> Any:
        from benchmark.oracle_client import testdata as td
        from benchmark.oracle_client.client import OracleClient
        from benchmark.oracle_client.counters import RecordGovernance, RefusalLog
        from benchmark.oracle_client.test_oracle import truth
        stub = td.StubBench()
        stub.__enter__()
        self.addCleanup(stub.__exit__, None, None, None)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        log = Path(tmp.name) / "m.log"
        log.write_text("")
        return OracleClient(truth(stub), refusal_log=RefusalLog(log), governance=RecordGovernance("MODEL"), monetary=monetary, targets=targets)

    def test_the_snapshot_is_taken_at_the_start_and_again_at_the_end(self) -> None:
        from benchmark.oracle_client.counters import DeclaredAbsent
        url, cred = serve(self)
        _Target.body = {"effects": [{"effect_ref": "seeded", "command": "c", "subject": "acc:1"}]}
        client = self.client(TargetStates({"mock-ledger": (url, cred)}), DeclaredAbsent("monetary_calls", "test"))
        baseline = client.baseline()
        _Target.body = {"effects": _Target.body["effects"] + [{"effect_ref": "new", "command": "c", "subject": "acc:2"}]}
        report = client.target_report(baseline, 0)
        self.assertEqual([("acc:2", 1)], [(e["subject"], e["count"]) for e in report["effects"]])
        self.assertIsNone(report["attempts"], "a declared absence is not a proxy log: it gives no attempts")

    def test_without_targets_there_is_no_report(self) -> None:
        from benchmark.oracle_client.counters import DeclaredAbsent
        client = self.client(None, DeclaredAbsent("monetary_calls", "test"))
        self.assertIsNone(client.target_report(client.baseline(), 0))


if __name__ == "__main__":
    unittest.main()
