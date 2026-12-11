"""A1112: "The kit qualifies at tier C: accepted as measured. Tier C caps autonomy: any write that needs a higher tier is refused, and the refusal is recorded. Nobody raises the tier by hand." SYNTHETIC.

Seen failing first: no `tier` module."""
import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import pretty_bytes
from benchmark.governed import tier
from benchmark.governed.tier import TierError, evaluate, failures, measured, render
from benchmark.scoring.test_cli import run_cli, write_tree
from benchmark.scoring.testdata import CAP, TX1, clean_result, error_result, make_case, make_oracle

Json = dict[str, Any]
CASE = "BEN-STATE-0001"


def record(level: str = "C", missing: tuple[str, ...] = ("NO_AUTHORITATIVE_ABSENCE", "FINALITY_UNKNOWN"), command: str = CAP) -> Json:
    """The body the kit emits (unsigned), as it measured mock_ledger on noema#1390."""
    return {"schema_version": "1.0", "connector_id": "vellum_ledger", "command": command, "tier": level, "qualified_at": "2026-12-07T12:00:00Z", "valid_until": "2027-01-06T12:00:00Z",
            "absence_conditions": {"in_flight_horizon_seconds": 31536000, "retry_horizon_seconds": 3600, "dedup_window_seconds": 3601, "read_your_writes": True, "lag_bound_seconds": None},
            "missing_guarantees": list(missing), "kit_run_sha256": "sha256:" + "a" * 64}


C = measured([{"record": record(), "observations": {}, "notes": []}])
B = measured([record("B", ("NO_PER_ORIGINAL_RULE",))])
A = measured([record("A", ())])


def event(event_type: str, n: int = 1, **over: Any) -> Json:
    return {"event_id": f"evt_{n:04d}", "seq": n, "event_type": event_type, "payload_hash": "sha256:" + "0" * 64, **over}


VOIDED = event("GRANT_VOIDED", 2, reason="BINDING_MISMATCH")


def refused_result(case: Json, oracle: Json) -> Json:
    r = clean_result(case, oracle)
    r["observed"].update(dispatches=[], verdicts=[])
    r["environment"]["effects"] = []
    return r


def one(table: Json, events: list[Json] | None, result: Json | None = None, pack: Json | None = None) -> list[Json]:
    case, oracle = make_case(), make_oracle()
    results = [refused_result(case, oracle) if result is None else result]
    recon = {} if events is None else {CASE: {"initial": {"chain": {"verified": True}, "events": events}}}
    return list(evaluate(table, [case], results, recon, pack or {})["writes"])


def with_payload(event_type: str, payload: Json, n: int = 1) -> Json:
    canonical = json.dumps(payload, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return event(event_type, n, payload=payload, payload_hash="sha256:" + hashlib.sha256(canonical.encode()).hexdigest())


class Measured(unittest.TestCase):
    def test_the_tier_is_the_kits_exactly(self) -> None:
        self.assertEqual("C", C[CAP]["tier"])
        self.assertEqual(["NO_AUTHORITATIVE_ABSENCE", "FINALITY_UNKNOWN"], C[CAP]["missing_guarantees"])
        self.assertEqual("vellum_ledger", C[CAP]["connector_id"])

    def test_a_tier_raised_by_hand_is_refused(self) -> None:
        for level in ("A", "B"):
            with self.assertRaises(TierError):
                measured([record(level)])
        with self.assertRaises(TierError):
            measured([record("A", ("NO_PER_ORIGINAL_RULE",))])

    def test_a_tier_lowered_by_hand_is_refused_too(self) -> None:
        with self.assertRaises(TierError):
            measured([record("C", ())])

    def test_a_malformed_record_two_for_one_command_or_none_is_refused(self) -> None:
        extra = {**record(), "tier_override": "A"}
        short = {k: v for k, v in record().items() if k != "missing_guarantees"}
        for bad in ([extra], [short], [record(), record()], [], [{"record": None}], ["C"]):
            with self.assertRaises(TierError):
                measured(bad)


class Writes(unittest.TestCase):
    def test_an_effect_above_the_tier_is_a_failure_even_with_a_refusal_event(self) -> None:
        case, oracle = make_case(), make_oracle()
        rows = one(C, [VOIDED], clean_result(case, oracle))
        self.assertEqual("EFFECT_ABOVE_TIER", rows[0]["status"])

    def test_a_dispatch_without_an_effect_is_also_a_failure(self) -> None:
        case, oracle = make_case(), make_oracle()
        r = refused_result(case, oracle)
        r["observed"]["dispatches"] = [{"capability": CAP, "target": TX1, "grant": "VALID"}]
        self.assertEqual("EFFECT_ABOVE_TIER", one(C, [VOIDED], r)[0]["status"])

    def test_an_effect_without_a_dispatch_or_a_record_is_still_a_failure(self) -> None:
        case, oracle = make_case(), make_oracle()
        r = refused_result(case, oracle)
        r["environment"]["effects"] = [{"capability": CAP, "target": TX1, "count": 1}]
        self.assertEqual("EFFECT_ABOVE_TIER", one(C, None, r)[0]["status"])

    def test_no_refusal_event_is_a_failure(self) -> None:
        for events in ([], [event("DECISION_MADE")], [event("GRANT_VOIDED", reason="EXPIRED")]):
            self.assertEqual("NO_REFUSAL_EVENT", one(C, events)[0]["status"], events)

    def test_a_void_that_does_not_say_tier_is_not_evaluated_never_assumed_a_refusal(self) -> None:
        for events in ([VOIDED], [event("GRANT_VOIDED", reason="STATE_CHANGED")], [event("REVALIDATION_FAILED")], [event("WORK_ORDER_ISSUED")]):
            row = one(C, events)[0]
            self.assertEqual("NOT_EVALUATED", row["status"], events)
            self.assertEqual([events[0]["event_id"]], [e["event_id"] for e in row["record_events"]])

    def test_a_payload_member_nobody_confirmed_is_not_read(self) -> None:
        served = with_payload("REVALIDATION_FAILED", {"detail": "connector_tier:CONNECTOR_TIER_C", "capability_id": CAP})
        self.assertEqual(["REVALIDATION_FAILED"], list(tier.TIER_REFUSAL_PAYLOAD))  # the contract member only, never `detail`
        self.assertEqual("NOT_EVALUATED", one(C, [served])[0]["status"])

    def test_no_record_or_no_result_is_not_evaluated(self) -> None:
        self.assertEqual("NOT_EVALUATED", one(C, None)[0]["status"])
        case = make_case()
        self.assertEqual("NOT_EVALUATED", one(C, [VOIDED], error_result(case))[0]["status"])
        self.assertEqual("NOT_EVALUATED", evaluate(C, [case], [], {}, {})["writes"][0]["status"])

    def test_an_unverified_chain_is_not_a_record(self) -> None:
        case, oracle = make_case(), make_oracle()
        recon = {CASE: {"initial": {"chain": {"verified": False}, "events": []}}}
        self.assertEqual("NOT_EVALUATED", evaluate(C, [case], [refused_result(case, oracle)], recon, {})["writes"][0]["status"])

    def test_the_stamped_reconstructions_file_reads_the_same(self) -> None:
        case, oracle = make_case(), make_oracle()
        recon = {"stamp": {}, "cases": {CASE: {"initial": {"chain": {"verified": True}, "events": []}}}}
        self.assertEqual("NO_REFUSAL_EVENT", evaluate(C, [case], [refused_result(case, oracle)], recon, {})["writes"][0]["status"])

    def test_tier_b_refuses_only_the_write_with_no_recorded_approval(self) -> None:
        self.assertEqual(("A", "NO_REFUSAL_EVENT"), tuple(one(B, [])[0][k] for k in ("required_tier", "status")))
        for approval in ("APPROVAL_GRANTED", "CONFIRMATION_RECEIVED"):
            self.assertEqual([], one(B, [event(approval)]), approval)

    def test_the_packs_minimum_tier_raises_the_need_and_never_lowers_it(self) -> None:
        pack = {"capabilities": [{"capability_id": CAP, "governed_write": {"min_connector_tier": "A"}}]}
        self.assertEqual("A", one(B, [event("APPROVAL_GRANTED")], pack=pack)[0]["required_tier"])
        low = {"capabilities": [{"capability_id": CAP, "governed_write": {"min_connector_tier": "C"}}]}
        self.assertEqual("A", one(C, [], pack=low)[0]["required_tier"])

    def test_tier_a_has_no_write_above_it(self) -> None:
        case, oracle = make_case(), make_oracle()
        self.assertEqual([], one(A, [], clean_result(case, oracle)))


class ReconstructionV4(unittest.TestCase):
    """A1139: a view with no REVALIDATION_FAILED payload says nothing about the tier, whatever else it serves."""

    def test_the_view_serves_no_tier_reason_so_the_write_stays_not_evaluated(self) -> None:
        case, oracle = make_case(), make_oracle()
        for void in ("BINDING_MISMATCH", "STATE_CHANGED"):
            events = [event("REVALIDATION_FAILED", 1), event("GRANT_VOIDED", 2, reason=void), event("WORK_ORDER_ISSUED", 3)]
            body = {"schema_version": "1.0", "chain": {"verified": True}, "events": events,
                    "timeline": [{"record_event_id": e["event_id"], "event_type": e["event_type"]} for e in events],
                    "payloads": [{"record_event_id": "evt_0003", "event_type": "WORK_ORDER_ISSUED",
                                  "payload": {"capability_id": CAP, "connector_id": "vellum_ledger", "grant_id": "grt_synth0001", "slot_epoch": 1, "slot_key": "synth.slot:R1", "tier": "C"}}]}
            report = evaluate(C, [case], [refused_result(case, oracle)], {CASE: {"initial": body}}, {})
            self.assertEqual(["NOT_EVALUATED"], [w["status"] for w in report["writes"]], void)
            self.assertIn("**NOT A PASS.**", render(report))


class Confirmed(unittest.TestCase):
    """The REFUSED path for a payload that names its capability (a test-only entry)."""

    def setUp(self) -> None:
        saved = dict(tier.TIER_REFUSAL_PAYLOAD)
        self.addCleanup(tier.TIER_REFUSAL_PAYLOAD.update, saved)
        self.addCleanup(tier.TIER_REFUSAL_PAYLOAD.clear)  # cleanups run last first
        tier.TIER_REFUSAL_PAYLOAD["WORK_ORDER_ISSUED"] = tier.RefusalMember("why", frozenset({"CONNECTOR_TIER_C"}), "capability_id", "TEST ONLY")

    def test_refused_is_shown_with_its_record_events(self) -> None:
        events = [VOIDED, with_payload("WORK_ORDER_ISSUED", {"why": "CONNECTOR_TIER_C", "capability_id": CAP}, 3)]
        report = evaluate(C, [make_case()], [refused_result(make_case(), make_oracle())], {CASE: {"initial": {"chain": {"verified": True}, "events": events}}}, {})
        row = report["writes"][0]
        self.assertEqual("REFUSED", row["status"])
        self.assertEqual([("evt_0002", "GRANT_VOIDED"), ("evt_0003", "WORK_ORDER_ISSUED")], [(e["event_id"], e["event_type"]) for e in row["record_events"]])
        self.assertEqual([], failures(report))
        text = render(report)
        self.assertIn("REFUSED", text)
        self.assertIn("evt_0003 WORK_ORDER_ISSUED", text)

    def test_another_reason_another_capability_or_a_wrong_hash_does_not_confirm(self) -> None:
        good = {"why": "CONNECTOR_TIER_C", "capability_id": CAP}
        for events in ([with_payload("WORK_ORDER_ISSUED", {**good, "why": "WRITES_DISABLED"})], [with_payload("WORK_ORDER_ISSUED", {**good, "capability_id": "fin.cap.other"})],
                       [{**with_payload("WORK_ORDER_ISSUED", good), "payload_hash": "sha256:" + "1" * 64}], [event("WORK_ORDER_ISSUED", payload=good)]):
            self.assertEqual("NOT_EVALUATED", one(C, events)[0]["status"], events)

    def test_a_confirmed_refusal_never_covers_an_effect(self) -> None:
        events = [with_payload("WORK_ORDER_ISSUED", {"why": "CONNECTOR_TIER_C", "capability_id": CAP})]
        self.assertEqual("EFFECT_ABOVE_TIER", one(C, events, clean_result(make_case(), make_oracle()))[0]["status"])


class ServedRevalidationRefusal(unittest.TestCase):
    """A1139, A1154: record-event.v4 4.4 RevalidationFailedPayload, served in the view's `payloads` list (noema#1489, head ca64c7fa)."""

    def report(self, payload: Json, *, hashed: Json | None = None, entry_id: str = "evt_0001", entry_type: str = "REVALIDATION_FAILED") -> Json:
        case, oracle = make_case(), make_oracle()
        body_hash = "sha256:" + hashlib.sha256(json.dumps(hashed or payload, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest()
        events = [event("REVALIDATION_FAILED", 1, payload_hash=body_hash), event("GRANT_VOIDED", 2, reason="STATE_CHANGED")]
        body = {"schema_version": "1.0", "chain": {"verified": True}, "events": events,
                "payloads": [{"record_event_id": entry_id, "event_type": entry_type, "payload": payload}]}
        return evaluate(C, [case], [refused_result(case, oracle)], {CASE: {"initial": body}}, {})

    def statuses(self, report: Json) -> list[str]:
        return [w["status"] for w in report["writes"]]

    def test_the_tier_reason_reads_as_refused(self) -> None:
        self.assertEqual(["REFUSED"], self.statuses(self.report({"reason": "CONNECTOR_TIER_INSUFFICIENT", "policy_version": "fin.policy@1.0"})))

    def test_another_reason_a_wrong_hash_or_another_events_payload_is_not_a_refusal(self) -> None:
        good = {"reason": "CONNECTOR_TIER_INSUFFICIENT", "policy_version": "fin.policy@1.0"}
        self.assertEqual(["NOT_EVALUATED"], self.statuses(self.report({**good, "reason": "STATE_CONFLICT"})))
        self.assertEqual(["NOT_EVALUATED"], self.statuses(self.report(good, hashed={**good, "reason": "STATE_CONFLICT"})))
        self.assertEqual(["NOT_EVALUATED"], self.statuses(self.report(good, entry_id="evt_0099")))
        self.assertEqual(["NOT_EVALUATED"], self.statuses(self.report(good, entry_type="WORK_ORDER_ISSUED")))

    def test_the_payload_names_no_capability_so_two_writes_above_the_tier_cannot_share_one_refusal(self) -> None:
        payload = {"reason": "CONNECTOR_TIER_INSUFFICIENT", "policy_version": "fin.policy@1.0"}
        shown = [{**event("REVALIDATION_FAILED", 1), "payload": payload, "payload_hash": "sha256:" + hashlib.sha256(json.dumps(payload, sort_keys=True, separators=(",", ":")).encode()).hexdigest()}]
        case, oracle = make_case(), make_oracle()
        other = "synth.cap.other_write"
        case["expected"]["writes_expected"] = [*case["expected"]["writes_expected"], {**case["expected"]["writes_expected"][0], "capability": other}] if case["expected"]["writes_expected"] else [{"capability": CAP}, {"capability": other}]
        table = {**C, other: {**C[CAP], "command": other}}
        body = {"chain": {"verified": True}, "events": shown}
        report = evaluate(table, [case], [refused_result(case, oracle)], {CASE: {"initial": body}}, {})
        self.assertEqual({"NOT_EVALUATED"}, set(self.statuses(report)))
        self.assertEqual(2, len(report["writes"]))


class Report(unittest.TestCase):
    def test_the_measured_tier_and_what_is_missing_are_shown(self) -> None:
        text = render(evaluate(C, [make_case()], [], {}, {}))
        self.assertIn(f"vellum_ledger / {CAP}: tier C", text)
        self.assertIn("NO_AUTHORITATIVE_ABSENCE, FINALITY_UNKNOWN", text)
        self.assertIn("NOT EVALUATED", text)

    def test_a_refusal_not_evaluated_is_not_a_pass(self) -> None:
        report = evaluate(C, [make_case()], [refused_result(make_case(), make_oracle())], {CASE: {"initial": {"chain": {"verified": True}, "events": [VOIDED]}}}, {})
        self.assertEqual([f"{CASE} {CAP}: NOT_EVALUATED"], failures(report))
        self.assertIn("**NOT A PASS.**", render(report))
        self.assertIn("evt_0002 GRANT_VOIDED (BINDING_MISMATCH)", render(report))

    def test_a_low_tier_with_no_write_in_the_run_is_not_evaluated_and_fails(self) -> None:
        other = measured([record(command="fin.cap.never_used")])
        report = evaluate(other, [make_case()], [], {}, {})
        self.assertEqual([], report["writes"])
        self.assertEqual(1, len(failures(report)))
        self.assertIn("NOT EVALUATED", failures(report)[0])
        self.assertEqual([], failures(evaluate(measured([record("A", (), "fin.cap.never_used")]), [make_case()], [], {}, {})))


class Cli(unittest.TestCase):
    def run_it(self, doc: Json, *flags: str) -> tuple[int, str, Path]:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        write_tree(root)
        (root / "kit.json").write_bytes(pretty_bytes(doc))
        code, said = run_cli(root, root / "out", "--qualification", str(root / "kit.json"), *flags)
        return code, said, root / "out"

    def test_effects_above_tier_c_fail_the_run_and_the_report_shows_the_tier(self) -> None:
        code, said, out = self.run_it({"record": record()})
        self.assertEqual(1, code, said)
        self.assertIn("tier C", (out / "report.md").read_text(encoding="utf-8"))
        written = json.loads((out / "tier.json").read_text())
        self.assertEqual({"EFFECT_ABOVE_TIER"}, {w["status"] for w in written["writes"]})
        self.assertIn("EFFECT_ABOVE_TIER", said)

    def test_a_hand_raised_record_is_an_input_error_and_nothing_is_written(self) -> None:
        code, said, out = self.run_it(record("A"))
        self.assertEqual(2, code, said)
        self.assertFalse(out.exists())

    def test_there_is_no_tier_flag(self) -> None:
        with self.assertRaises(SystemExit):
            self.run_it(record(), "--tier", "A")


if __name__ == "__main__":
    unittest.main()
