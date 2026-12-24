"""ENV-21, REQ-ENV-011, REQ-ENV-012, AGENT-12: where each FaultPlan v3 kind runs (annex governed-writes-tests section 7). The proxy produces the wire kinds; the rail mocks' bench control produces two;
a kind nothing can produce refuses the run, never passes it over. SYNTHETIC; no oracle and no held-out data (INV-22)."""
import json
import re
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any

from benchmark.environment import target_faults as tf

ROOT = Path(__file__).resolve().parents[1]
CONTRACT = ROOT.parent / "contracts" / "schemas" / "fault-plan.v3.json"
ANNEX_KINDS = ["commit_then_drop", "refuse_before_commit", "apply_partial", "lying_ack", "outside_writer", "late_original_success", "duplicate_command", "reorder_events", "stale_read", "status_lag",
               "target_db_unavailable", "contradictory_settlement", "verification_flaps"]


def fault(kind: str, target: str = "mock-switch", **extra: Any) -> dict[str, Any]:
    return {"target": target, "operation": "read_state", "kind": kind, "match": {"ref": "TX-1"}, **extra}


def plan(*faults: dict[str, Any]) -> dict[str, Any]:
    return {"fault_plan_id": "fp_t", "scenario_id": "SCN-T", "seed": 1, "deterministic": True, "source": "PROXY", "faults": list(faults)}


class Control(BaseHTTPRequestHandler):
    posted: list[tuple[str, str, dict[str, Any]]] = []

    def log_message(self, *a: Any) -> None:
        return

    def _send(self, body: dict[str, Any]) -> None:
        raw = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self) -> None:
        self._send({"clock": "2026-10-01T09:00:00Z", "events": []})

    def do_POST(self) -> None:
        Control.posted.append((self.path, self.headers.get("Authorization", ""), json.loads(self.rfile.read(int(self.headers["Content-Length"])))))
        self._send({"result": "ADDED"})


class WhereKindsRun(unittest.TestCase):
    def test_every_kind_of_the_annex_has_one_place_and_the_readme_says_it(self) -> None:
        self.assertEqual(sorted(ANNEX_KINDS), sorted(tf.WHERE))
        readme = (ROOT / "environment" / "README.md").read_text(encoding="utf-8")
        for kind, where in tf.WHERE.items():
            self.assertRegex(readme, rf"\| `{kind}` \| {re.escape(where)} \|", kind)

    def test_the_proxys_list_is_the_proxys(self) -> None:
        source = (ROOT / "hostility_proxy" / "internal" / "plan" / "plan.go").read_text(encoding="utf-8")
        produced = re.search(r"var proxyKinds = map\[string\]bool\{(.*?)\}", source).group(1)  # type: ignore[union-attr]
        names = dict(re.findall(r"(\w+)\s*=\s*\"([a-z_]+)\"", source))
        self.assertEqual({names[n] for n in re.findall(r"(\w+): true", produced)}, {k for k, w in tf.WHERE.items() if w == tf.PROXY})


class Split(unittest.TestCase):
    def test_the_proxy_gets_its_faults_and_the_rail_gets_its_own(self) -> None:
        proxy, rail = tf.split(plan(fault("commit_then_drop", "mock-ledger"), fault("status_lag", params={"delay_ms": 1500})))
        self.assertEqual(["commit_then_drop"], [f["kind"] for f in proxy["faults"]])
        self.assertEqual(["status_lag"], [f["kind"] for f in rail])

    def test_a_kind_nothing_produces_refuses_the_run(self) -> None:
        for kind, target in (("lying_ack", "mock-ledger"), ("apply_partial", "mock-ledger"), ("status_lag", "mock-ledger"), ("status_lag", "connector-target")):
            with self.assertRaises(tf.Unrunnable):
                tf.split(plan(fault(kind, target, params={"delay_ms": 1})))


class A937(unittest.TestCase):
    def test_none_of_the_seven_target_kinds_is_ever_given_to_the_proxy_or_to_fineract(self) -> None:
        """A937: the proxy keeps six kinds. A target kind on a connector target (Fineract) or on the proxy's own mock target is refused, never passed on."""
        seven = [k for k, where in tf.WHERE.items() if where != tf.PROXY]
        self.assertEqual(len(seven), 7)
        for kind in seven:
            for target in ("connector-target", "fineract", "mock-ledger"):
                with self.assertRaises(tf.Unrunnable, msg=f"{kind} on {target}"):
                    tf.split({"faults": [{"kind": kind, "target": target, "match": {"ref": "TRF-1"}, "params": {"delay_ms": 1000}}]})


class Rail(unittest.TestCase):
    def setUp(self) -> None:
        Control.posted = []
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Control)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        base = f"http://127.0.0.1:{self.server.server_port}"
        self.controls = {"mock-switch": (base + "/switch", "SYNTHETIC-s"), "mock-destination": (base + "/destination", "SYNTHETIC-d")}

    def tearDown(self) -> None:
        self.server.shutdown()
        self.server.server_close()

    def test_status_lag_is_a_final_status_that_becomes_visible_only_later(self) -> None:
        tf.drive([fault("status_lag", params={"delay_ms": 1500})], self.controls)
        self.assertEqual(1, len(Control.posted))
        path, auth, event = Control.posted[0]
        self.assertEqual(("/switch/control/v1/events", "Bearer SYNTHETIC-s"), (path, auth))
        self.assertEqual({"ref": "TX-1", "event_id": "fp-status_lag-0", "kind": "STATUS", "status": "SETTLED", "effective_at": "2026-10-01T09:00:00Z", "visible_at": "2026-10-01T09:00:02Z"}, event)

    def test_contradictory_settlement_is_settled_at_the_switch_and_not_received_at_the_destination(self) -> None:
        tf.drive([fault("contradictory_settlement")], self.controls)
        self.assertEqual([("/switch/control/v1/events", "SETTLED"), ("/destination/control/v1/events", "NOT_RECEIVED")], [(p, e["status"]) for p, _, e in Control.posted])

    def test_a_rail_fault_without_a_transfer_reference_is_refused(self) -> None:
        with self.assertRaises(tf.Unrunnable):
            tf.drive([{"target": "mock-switch", "operation": "read_state", "kind": "contradictory_settlement"}], self.controls)
        self.assertEqual([], Control.posted)


if __name__ == "__main__":
    unittest.main()
