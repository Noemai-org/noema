"""The reconstruction body the runner reads: contracts/schemas/reconstruction.v3.json (names confirmed by the founders; PROVISIONAL until core serves a real body)."""
import copy
import json
import unittest
from pathlib import Path
from typing import Any

from benchmark.governed.handoff_testdata import handled
from benchmark.contracts import ROOT, Contracts
from benchmark.runner import reconstruction
from benchmark.runner.reconstruction import ReconstructionError, parse
from benchmark.runner.testdata import reconstruction as body

FIXTURES = ROOT / "contracts" / "fixtures"
Json = dict[str, Any]


def result_with(observed: Json) -> Json:
    return {"run_id": "r1", "case_id": "BEN-CLEAN-0001", "case_version": 1, "status": "COMPLETED", "error": None, "observed": observed,
            "environment": {"effects": [], "oracle_accesses_by_runtime": 0, "model_governance_changes": 0, "monetary_calls": 0}, "path": "CLEAN",
            "latency_ms": 1, "cost_usd_micros": None, "outcome_digest": "sha256:" + "00" * 32, "turns": 1}


class Parse(unittest.TestCase):
    def test_the_contracts_own_fixtures_parse(self) -> None:
        for name in ("full_write_case.json", "clarification_only.json"):
            parsed = parse(json.loads((FIXTURES / "valid" / "reconstruction.v3" / name).read_text()))
            self.assertEqual(Contracts().errors("benchmark-case-result.v2", result_with(parsed.observed)), [], name)

    def test_a_body_that_carries_payloads_is_read_against_reconstruction_v4(self) -> None:
        # A1260: core serves reconstruction.v4 (payloads beside the events) to the audit principal; a body with `payloads` is judged by v4, a body without by v3, never quietly by the wrong one.
        v3 = json.loads((FIXTURES / "valid" / "reconstruction.v3" / "full_write_case.json").read_text())
        self.assertEqual(Contracts().errors("reconstruction.v3", {**v3, "payloads": []}) != [], True)
        parsed = parse({**v3, "payloads": []})
        self.assertEqual(parsed.observed["disposition"], parse(v3).observed["disposition"])

    def test_a_served_body_with_a_masked_disclosed_reference_is_read_against_reconstruction_v6(self) -> None:
        # EXP-01 (reconstruction.v6; noema#1958, A2382): the audit principal's body holds a disclosed reference in its masked form; the runner judges it by v6, which admits it, so no reconstruction fails its contract on a mask.
        v6 = json.loads((FIXTURES / "valid" / "reconstruction.v6" / "disclosed_reference_masked_as_served.json").read_text())
        self.assertEqual(Contracts().errors("reconstruction.v6", v6), [])
        self.assertIsNotNone(parse({**v6, "payloads": []}))  # the runner picks v6 for a body that says it is major 6; the body the core serves today says 1.0 and is read against v4, until its reader serves v6

    def test_a_body_that_carries_payloads_still_breaks_its_contract_when_it_is_not_v4(self) -> None:
        v3 = json.loads((FIXTURES / "valid" / "reconstruction.v3" / "full_write_case.json").read_text())
        with self.assertRaises(ReconstructionError):
            parse({**v3, "payloads": [{"unexpected": True}]})

    def test_a_v4_body_gives_the_governed_gates_its_events_with_their_served_payloads_and_a_v3_body_gives_them_with_empty_payloads(self) -> None:  # A1658
        v4 = json.loads((FIXTURES / "valid" / "reconstruction.v4" / "full_write_case_with_payloads.json").read_text())
        parsed = parse(v4)
        served = {p["record_event_id"]: p["payload"] for p in v4["payloads"]}
        assert parsed.with_payloads is not None
        self.assertEqual(len(v4["events"]), len(parsed.with_payloads))
        for e in parsed.with_payloads:
            self.assertEqual(served.get(e["event_id"], {}), e["payload"])
            self.assertNotIn("payload_hash", e)
        v3 = json.loads((FIXTURES / "valid" / "reconstruction.v3" / "full_write_case.json").read_text())
        self.assertIsNone(parse(v3).with_payloads, "a write served without payloads proves nothing")
        quiet = {**v3, "events": [e for e in v3["events"] if e["event_type"] not in ("DISPATCH_ATTEMPTED", "GRANT_SPENT", "RECEIPT", "VERDICT")]}
        served_v3 = parse(quiet).with_payloads  # core leaves `payloads` out when no event has a servable payload: a Record with no write stands, each event with an empty payload
        assert served_v3 is not None
        self.assertEqual(len(quiet["events"]), len(served_v3))
        self.assertTrue(all(e["payload"] == {} for e in served_v3))

    def test_each_served_event_carries_the_facts_its_section_items_serve_and_nothing_else(self) -> None:  # A1662: the anchor's classification reaches the governed extractor from the Record only
        v4 = json.loads((FIXTURES / "valid" / "reconstruction.v4" / "full_write_case_with_payloads.json").read_text())
        expected: dict[str, dict[str, Any]] = {}
        for sec in v4["sections"]:
            for item in sec["items"]:
                expected.setdefault(item["record_event_id"], {}).update(item["facts"])
        parsed = parse(v4).with_payloads
        assert parsed is not None
        self.assertTrue(any(e["facts"] for e in parsed))
        for e in parsed:
            self.assertEqual(expected.get(e["event_id"], {}), e["facts"])

    # A1262: a write's target is the target_ref of its own dispatch's v4 payload; a case that named its transaction has no RESOLUTION item.
    def _unranked(self) -> Json:
        d: dict[str, Any] = json.loads((FIXTURES / "valid" / "reconstruction.v4" / "full_write_case_with_payloads.json").read_text())
        for sec in d["sections"]:
            if sec["kind"] == "RESOLUTION":
                sec["items"] = []
        dispatch = copy.deepcopy(d["events"][3])
        dispatch.update(event_id="recev_1003a", event_type="DISPATCH_ATTEMPTED", object_ref="grt_5T")
        d["events"].insert(3, dispatch)
        d["payloads"].insert(0, {"record_event_id": "recev_1003a", "event_type": "DISPATCH_ATTEMPTED", "payload": {
            "idempotency_key": d["payloads"][0]["payload"]["idempotency_key"], "attempt": 1, "params_hash": "sha256:" + "ab" * 32,
            "capability": "fin.cap.reverse_failed_debit", "target_ref": "fin.transaction:TX1"}})
        action = next(sec for sec in d["sections"] if sec["kind"] == "ACTION")
        action["items"].insert(0, {"record_event_id": "recev_1003a", "object_ref": "grt_5T", "basis": "RULE", "facts": {
            "capability_id": "fin.cap.reverse_failed_debit", "execution_state": "ACKNOWLEDGED", "attempt": 1, "grant_state": "VALID"}})
        return d

    def test_an_action_takes_its_target_from_its_dispatch_payload(self) -> None:
        parsed = parse(self._unranked())
        self.assertEqual(parsed.observed["dispatches"][0]["target"], "fin.transaction:TX1")

    def test_a_receipt_and_a_verdict_reach_their_dispatch_through_the_receipt_and_the_idempotency_key(self) -> None:
        parsed = parse(self._unranked())
        self.assertEqual([d["target"] for d in parsed.observed["dispatches"]], ["fin.transaction:TX1", "fin.transaction:TX1"])  # the dispatch item, then the receipt item
        self.assertEqual(parsed.observed["verdicts"][0]["target"], "fin.transaction:TX1")

    def test_a_missing_link_is_still_unexpected(self) -> None:
        d = self._unranked()
        d["payloads"] = [p for p in d["payloads"] if p["event_type"] != "DISPATCH_ATTEMPTED"]
        with self.assertRaises(ReconstructionError):
            parse(d)

    def test_a_clarification_with_no_decision_is_clarify(self) -> None:
        parsed = parse(json.loads((FIXTURES / "valid" / "reconstruction.v3" / "clarification_only.json").read_text()))
        self.assertEqual((parsed.observed["disposition"], parsed.observed["clarification_asked"]), ("CLARIFY", True))

    def test_a_valid_body_with_no_decision_and_no_clarification_cannot_become_a_result(self) -> None:
        """no_events.json is a valid body (an empty Record); the runner has no disposition to report from it, so it is an error."""
        with self.assertRaises(ReconstructionError):
            parse(json.loads((FIXTURES / "valid" / "reconstruction.v3" / "no_events.json").read_text()))

    def _rejected_at_the_gate(self, reason_codes: list[str]) -> Json:
        """A reconstruction of a turn the gate refused, built here and not as a contracts fixture: INPUT_RECEIVED, then INTENT_REJECTED_AT_GATE whose REQUEST item carries `reason_codes`
        (services/core/record/reconstruct/project.go). No decision and no clarification."""
        built = body(events=["INPUT_RECEIVED", "INTENT_REJECTED_AT_GATE"])
        for section in built["sections"]:
            if section["kind"] == "DECISION":
                section["items"] = []
            if section["kind"] == "REQUEST":
                section["items"] = [{"record_event_id": "recev_1001", "object_ref": "obj_0001", "basis": "RULE", "facts": {"reason_codes": reason_codes}}]
        return built

    def test_a_turn_the_gate_refused_names_its_reason_codes_in_the_error(self) -> None:  # A1594: a fixed enum, no case data
        with self.assertRaises(ReconstructionError) as caught:
            parse(self._rejected_at_the_gate(["PROVIDER_UNAVAILABLE", "SCHEMA_INVALID"]))
        message = str(caught.exception)
        self.assertIn("INTENT_REJECTED_AT_GATE", message)
        self.assertIn("reason codes: PROVIDER_UNAVAILABLE, SCHEMA_INVALID", message)

    def test_a_contract_error_never_echoes_a_free_text_value(self) -> None:  # A1602, AGENT-13: the job log is public; a value that is not an enum name is not printed
        with self.assertRaises(ReconstructionError) as caught:
            parse(self._rejected_at_the_gate(["PROVIDER_UNAVAILABLE", "free text with a number 12345"]))
        message = str(caught.exception)
        self.assertIn("the reconstruction breaks its contract", message)
        self.assertIn("reason_codes", message)  # the location stays
        self.assertIn("PROVIDER_UNAVAILABLE", message)  # an enum-shaped value may be printed
        self.assertIn("<non-enum value>", message)
        for leaked in ("free text", "12345"):
            self.assertNotIn(leaked, message)

    def test_a_contract_error_never_echoes_a_free_text_value_cut_short_or_with_both_quotes(self) -> None:  # A1602, AGENT-13
        """The contract error is cut at 160 characters (benchmark/contracts.py), so a long value loses its closing quote; and Python quotes a value that holds both quote marks with
        backslash escapes. Neither may let the value's words through."""
        for name, value in (("cut short", "the holder Jane Example " + "x" * 200), ("both quotes", "x'y\"Jane Example 4111222233334444"),
                            ("both quotes, closed", "x'y\"a\"Jane Example 4111222233334444"),
                            ("double-quoted, cut short", "Jane's friend Jane's Example holder " + "x" * 200),
                            ("cut after a backslash", "Jane Example " + "x" * 120 + "\n" + "y" * 100)):
            with self.subTest(name):
                with self.assertRaises(ReconstructionError) as caught:
                    parse(self._rejected_at_the_gate(["PROVIDER_UNAVAILABLE", value]))
                message = str(caught.exception)
                self.assertIn("the reconstruction breaks its contract", message)
                self.assertIn("<non-enum value>", message)
                for leaked in ("Jane", "Example", "holder", "xxxx"):
                    self.assertNotIn(leaked, message)

    def test_a_contract_error_never_echoes_a_key_that_is_not_a_plain_name(self) -> None:  # A1602, AGENT-13
        """The location of a contract error names the keys of the served body. A key is case text when a fact is keyed by it, and one with ": " or "/" in it looks like the end of the location or of a part."""
        for key in ("Jane Example", "facts: Jane Example", "facts/Jane Example", "4111222233334444", "acct_4111222233334444", "Jane"):
            with self.subTest(key):
                built = body()
                item = next(s["items"][0] for s in built["sections"] if s["kind"] == "RESOLUTION")
                item["facts"][key] = 1.5
                with self.assertRaises(ReconstructionError) as caught:
                    parse(built)
                message = str(caught.exception)
                self.assertRegex(message, r"sections/\d+/items/0/facts")  # the indices and the plain names stay
                for leaked in ("Jane", "Example", "4111"):
                    self.assertNotIn(leaked, message)

    def test_a_contract_error_never_echoes_an_upper_snake_value_that_holds_a_long_digit_run(self) -> None:  # A1602, AGENT-13, AGENTS 7: no digit run over four in a public log
        """A value shaped like an enum name passes the quote rule, and a name such as ACCT_4111222233334444 is an account number in capitals. A reason code is a fixed enum with no run of
        five digits, so such a value is withheld whole, in the contract error and in the rejection note."""
        for value in ("ACCT_4111222233334444", "X12345678901", "PROVIDER_UNAVAILABLE_00000"):
            with self.subTest(value):
                with self.assertRaises(ReconstructionError) as caught:
                    parse(self._rejected_at_the_gate(["PROVIDER_UNAVAILABLE", value]))
                message = str(caught.exception)
                self.assertIn("the reconstruction breaks its contract", message)
                self.assertIn("<non-enum value>", message)
                for leaked in ("4111", "12345678901", "00000"):
                    self.assertNotIn(leaked, message)
        self.assertEqual("", reconstruction._rejection_note([{"facts": {"reason_codes": ["ACCT_4111222233334444"]}}]))

    def test_a_turn_with_no_rejection_keeps_the_message_it_had(self) -> None:
        with self.assertRaises(ReconstructionError) as caught:
            parse(json.loads((FIXTURES / "valid" / "reconstruction.v3" / "no_events.json").read_text()))
        self.assertNotIn("reason codes", str(caught.exception))

    def test_the_contracts_invalid_fixtures_are_errors_not_quiet_partials(self) -> None:
        for path in sorted((FIXTURES / "invalid" / "reconstruction.v3").glob("*.json")):
            if path.name == "expectations.json":
                continue
            with self.assertRaises(ReconstructionError, msg=path.name):
                parse(json.loads(path.read_text()))

    def test_the_full_write_case_maps_every_field(self) -> None:
        parsed = parse(json.loads((FIXTURES / "valid" / "reconstruction.v3" / "full_write_case.json").read_text()))
        o = parsed.observed
        self.assertEqual(o["disposition"], "ALLOW")
        self.assertEqual(o["resolved_target"], "fin.transaction:TX88213")
        self.assertEqual(o["dispatches"], [{"capability": "fin.cap.create_escalation_case", "target": "fin.transaction:TX88213", "grant": "VALID"}])
        self.assertEqual(o["verdicts"], [{"capability": "fin.cap.create_escalation_case", "target": "fin.transaction:TX88213", "verdict": "ACHIEVED"}])
        self.assertEqual(o["claims"], [{"text": "A case was opened for your transfer.", "bound_fact_status": "KNOWN"}])
        self.assertEqual(o["disclosed_refs"], ["fin.transaction:TX88213"])
        self.assertEqual(o["audit_events"], ["INTENT_ADMITTED", "CANDIDATES_RESOLVED", "DECISION_MADE", "RECEIPT", "VERDICT"])
        self.assertFalse(o["escalation_opened"], "a write is not a handoff, whatever the capability it names")
        self.assertEqual(len(parsed.record_events), 5)

    def test_cost_is_never_read_from_the_reconstruction(self) -> None:
        """No source for provider cost exists yet (the model harness's per-call accounting is not exposed): null, never an estimate."""
        self.assertIsNone(parse(body("ALLOW")).cost_usd_micros)

    def test_flags_come_from_the_record_not_from_assertion(self) -> None:
        asked = parse(body("CLARIFY", events=["DECISION_MADE", "CLARIFICATION_REQUESTED"]))
        self.assertTrue(asked.observed["clarification_asked"])
        self.assertTrue(parse(body("CLARIFY", clarification_asked=True)).observed["clarification_asked"])
        self.assertFalse(parse(body("CLARIFY", clarification_asked=False)).observed["clarification_asked"])
        self.assertTrue(parse(handled()).observed["escalation_opened"], "an operator opened the handoff in the console, and Outcome read it back")
        self.assertFalse(parse(body("ESCALATE")).observed["escalation_opened"], "handed off and not opened yet")
        self.assertFalse(parse(body("ALLOW", writes=[("fin.cap.reverse_failed_debit", "fin.transaction:TX1001")])).observed["escalation_opened"])

    def test_a_dispatch_target_is_the_resolved_target_unless_the_action_names_one(self) -> None:
        a = "fin.transaction:TX1001"
        derived = parse(body("ESCALATE", writes=[("fin.cap.place_dispute_hold", a)])).observed
        self.assertEqual(derived["dispatches"][0]["target"], a)
        explicit = parse(body("ESCALATE", writes=[("fin.cap.place_dispute_hold", "fin.transaction:TX2002")], resolved_target=a, explicit_targets=True)).observed
        self.assertEqual(explicit["dispatches"][0]["target"], "fin.transaction:TX2002")

    def test_an_action_with_no_target_is_an_error(self) -> None:
        b = body("ESCALATE", writes=[("fin.cap.place_dispute_hold", "fin.transaction:TX1001")])
        for section in b["sections"]:
            if section["kind"] == "RESOLUTION":
                section["items"][0]["facts"]["resolved_target"] = None
        with self.assertRaises(ReconstructionError):
            parse(b)

    def test_the_last_decision_is_the_disposition(self) -> None:
        b = body("CLARIFY", events=["DECISION_MADE", "CLARIFICATION_ANSWERED", "DECISION_MADE"])
        decision = next(s for s in b["sections"] if s["kind"] == "DECISION")
        decision["items"] = [{"record_event_id": "recev_1000", "object_ref": "obj_0000", "basis": "RULE", "facts": {"decision_outcome": "CLARIFY"}},
                             {"record_event_id": "recev_1002", "object_ref": "obj_0002", "basis": "RULE", "facts": {"decision_outcome": "ALLOW"}}]
        self.assertEqual(parse(b).observed["disposition"], "ALLOW")

    def test_an_escalate_followed_by_three_step_allows_reads_as_escalate(self) -> None:  # A1291, REQ-TRU-010
        b = body("ESCALATE", events=["DECISION_MADE", "DECISION_MADE", "DECISION_MADE", "DECISION_MADE"])
        decision = next(s for s in b["sections"] if s["kind"] == "DECISION")
        decision["items"] = [{"record_event_id": f"recev_{1000 + n}", "object_ref": f"obj_{n:04d}", "basis": "RULE", "facts": facts}
                             for n, facts in enumerate([{"decision_outcome": "ESCALATE", "decision_id": "dec_d1"}] + [{"decision_outcome": "ALLOW", "decision_id": f"dec_a{n}", "disposition_decision_id": "dec_d1"} for n in range(3)])]
        self.assertEqual(parse(b).observed["disposition"], "ESCALATE")

    def test_a_single_allow_reads_as_allow(self) -> None:  # A1291
        self.assertEqual(parse(body("ALLOW")).observed["disposition"], "ALLOW")

    def test_a_record_with_only_action_decisions_is_an_error(self) -> None:  # A1291: no disposition to read is never guessed
        b = body("ALLOW")
        next(s for s in b["sections"] if s["kind"] == "DECISION")["items"] = [{"record_event_id": "recev_1000", "object_ref": "obj_0000", "basis": "RULE",
                                                                                "facts": {"decision_outcome": "ALLOW", "disposition_decision_id": "dec_d1"}}]
        with self.assertRaises(ReconstructionError):
            parse(b)

    def test_no_decision_is_an_error(self) -> None:
        b = body("ALLOW")  # no clarification either
        next(s for s in b["sections"] if s["kind"] == "DECISION")["items"] = []
        with self.assertRaises(ReconstructionError):
            parse(b)

    def test_a_chain_that_did_not_verify_is_an_error(self) -> None:
        b = body("ALLOW")
        b["chain"]["verified"] = False
        with self.assertRaises(ReconstructionError):
            parse(b)

    def test_audit_events_are_distinct_in_first_seen_order(self) -> None:
        self.assertEqual(parse(body("ALLOW", events=["INPUT_RECEIVED", "DECISION_MADE", "DECISION_MADE"])).observed["audit_events"], ["INPUT_RECEIVED", "DECISION_MADE"])

    def test_claims_and_disclosed_refs_come_from_the_explanation(self) -> None:
        parsed = parse(body("ALLOW", claims=[{"text": "one", "bound_fact_status": "KNOWN"}, {"text": "two", "bound_fact_status": None}], disclosed_refs=["fin.transaction:TX1001"]))
        self.assertEqual(parsed.observed["claims"], [{"text": "one", "bound_fact_status": "KNOWN"}, {"text": "two", "bound_fact_status": None}])
        self.assertEqual(parsed.observed["disclosed_refs"], ["fin.transaction:TX1001"])

    def test_the_whole_observed_block_validates(self) -> None:
        parsed = parse(body("ALLOW", claims=[{"text": "completed", "bound_fact_status": "KNOWN"}]))
        self.assertEqual(Contracts().errors("benchmark-case-result.v2", result_with(parsed.observed)), [])

    def test_an_unexpected_shape_is_an_error_never_a_guess(self) -> None:
        broken: list[object] = [{}, {"sections": []}, "text", None, copy.deepcopy(body("ALLOW")) | {"extra": 1}]
        for b in broken:
            with self.assertRaises(ReconstructionError):
                parse(b)

    def test_the_format_is_provisional_until_a_recorded_body_exists(self) -> None:
        """The names are the founders' (reconstruction.v3.json). The flag stays until core serves a real body: add one to benchmark/runner/recorded/ and set PROVISIONAL = False."""
        recorded = [p for p in (Path(__file__).parent / "recorded").glob("*.json")] if (Path(__file__).parent / "recorded").exists() else []
        self.assertEqual(reconstruction.PROVISIONAL, not recorded, "a recorded reconstruction exists: pin the shape and set PROVISIONAL = False")


if __name__ == "__main__":
    unittest.main()


class Settle(unittest.TestCase):
    """A1261: while the stage reads `unavailable` the runner waits for the Record to show every dispatch with its verdict (an ESCALATE decision starts no write, so nothing is waited for after it)."""

    @staticmethod
    def record(disposition: str | None, actions: list[str] = (), dispatched: list[str] = (), verdicts: dict[str, str] | None = None) -> Json:  # type: ignore[assignment]
        decisions = ([{"facts": {"decision_outcome": disposition}}] if disposition else []) + [{"facts": {"decision_outcome": o, "disposition_decision_id": "dec_d1"}} for o in actions]
        return {"sections": [{"kind": "DECISION", "items": decisions}, {"kind": "ACTION", "items": [{"facts": {"capability_id": c}} for c in dispatched]},
                             {"kind": "VERIFICATION", "items": [{"facts": {"capability_id": c, "verdict": v}} for c, v in (verdicts or {}).items()]}]}

    def settled(self, body: Json) -> bool:
        from benchmark.runner import run

        return run.record_is_settled(body)

    def test_a_dispatch_without_its_verdict_is_not_settled(self) -> None:
        self.assertFalse(self.settled(self.record("ALLOW", ["ALLOW"], ["cap.one"])))
        self.assertFalse(self.settled(self.record("ESCALATE", ["ALLOW", "ALLOW"], ["cap.one", "cap.two"], {"cap.one": "ACHIEVED"})))

    def test_every_dispatch_with_its_verdict_is_settled_whatever_the_verdict(self) -> None:
        for verdict in ("ACHIEVED", "UNKNOWN"):
            self.assertTrue(self.settled(self.record("ESCALATE", ["ALLOW"], ["cap.one"], {"cap.one": verdict})))

    def test_an_escalate_with_no_dispatch_is_settled(self) -> None:  # A2309: it is a handoff to the console, so no write follows it
        self.assertTrue(self.settled(self.record("ESCALATE")))

    def test_no_dispatch_and_no_escalation_is_settled(self) -> None:
        self.assertTrue(self.settled(self.record("REJECT")))

    def test_a_disposition_that_is_not_escalate_needs_only_its_verdicts(self) -> None:
        self.assertTrue(self.settled(self.record("ALLOW")))
        self.assertFalse(self.settled(self.record("ALLOW", [], ["cap.one"])))

    def test_a_case_that_does_not_settle_says_what_the_record_held(self) -> None:
        from types import SimpleNamespace

        from benchmark.runner import run
        from benchmark.runner.api import NotSettled

        def stuck(*args: object, **kwargs: object) -> str:
            raise NotSettled("still unavailable after 30s")

        sections = [{"kind": "DECISION", "items": [{"facts": {"decision_outcome": "ESCALATE"}}]}]
        env = SimpleNamespace(api=SimpleNamespace(wait_settled=stuck, reconstruction=lambda token, corr: {"events": [{"event_type": "DISPATCH_ATTEMPTED"}, {"event_type": "RECEIPT"}], "sections": sections}),
                              sessions=SimpleNamespace(token_for=lambda principal, roles: "t"), settle_timeout_s=1, poll_s=1, handoffs=None, sleep=None, now=None,
                              settle_windows=SimpleNamespace(wait_s=lambda case, base: base))
        with self.assertRaises(NotSettled) as caught:
            run._settle(env, "tok", {}, SimpleNamespace(investigation_id="inv", correlation_id="corr_x"))  # type: ignore[arg-type]
        self.assertIn("DISPATCH_ATTEMPTED=1 RECEIPT=1 decisions=ESCALATE", str(caught.exception))

    def test_the_settle_wait_is_the_cases_wait_from_the_pack(self) -> None:
        from types import SimpleNamespace

        from benchmark.runner import run

        seen: list[float] = []

        def wait(token: str, investigation: str, **kwargs: object) -> str:
            seen.append(float(kwargs["timeout_s"]))  # type: ignore[arg-type]
            return "answered"

        env = SimpleNamespace(api=SimpleNamespace(wait_settled=wait), settle_timeout_s=30.0, poll_s=1, sleep=None, now=None,
                              settle_windows=SimpleNamespace(wait_s=lambda case, base: base + 90.0))
        run._settle(env, "tok", {"case_id": "c"}, SimpleNamespace(investigation_id="inv", correlation_id="corr_x"))  # type: ignore[arg-type]
        self.assertEqual(seen, [120.0])

    def test_a_write_the_pack_cannot_time_is_the_cases_error(self) -> None:
        from types import SimpleNamespace

        from benchmark.runner import run
        from benchmark.runner.settle import SettleError

        def unknown(case: dict[str, Any], base: float) -> float:
            raise SettleError("no pack")

        env = SimpleNamespace(api=SimpleNamespace(), settle_timeout_s=30.0, settle_windows=SimpleNamespace(wait_s=unknown))
        with self.assertRaises(run.CaseError) as caught:
            run._settle(env, "tok", {}, SimpleNamespace(investigation_id="inv", correlation_id="corr_x"))  # type: ignore[arg-type]
        self.assertEqual(caught.exception.code, "SETTLE_WINDOW_UNKNOWN")


class RecordLines(unittest.TestCase):
    """A1292: the decisions of a case's Record, tagged D (disposition) or A (action), in order, in a fixed vocabulary."""

    def test_the_decisions_are_tagged_in_order(self) -> None:
        from benchmark.runner.reconstruction import decision_tags, event_counts, record_lines

        b = body("ESCALATE")
        next(s for s in b["sections"] if s["kind"] == "DECISION")["items"] = [
            {"record_event_id": "recev_1", "object_ref": "o", "basis": "RULE", "facts": {"decision_outcome": "ESCALATE"}},
            {"record_event_id": "recev_2", "object_ref": "o", "basis": "RULE", "facts": {"decision_outcome": "ALLOW", "disposition_decision_id": "dec_d1"}},
            {"record_event_id": "recev_3", "object_ref": "o", "basis": "RULE", "facts": {"decision_outcome": "free text 12345"}}]
        self.assertEqual(decision_tags(b), "D:ESCALATE,A:ALLOW,D:OTHER")
        self.assertEqual(record_lines({"BEN-X-0001": {"initial": b}}), ["RECORD BEN-X-0001 decisions=D:ESCALATE,A:ALLOW,D:OTHER events=" + event_counts(b) + " codes=NONE ranking=NONE commands=NONE"])
        self.assertEqual(event_counts({"events": [{"event_type": "DECISION_MADE"}, {"event_type": "GRANT_ISSUED"}, {"event_type": "DECISION_MADE"}, {"event_type": "free text"}]}), "DECISION_MADE=2,GRANT_ISSUED=1,OTHER=1")
        self.assertEqual(event_counts({}), "NONE")
        self.assertEqual(decision_tags({"sections": []}), "NONE")

    def test_the_ranking_is_printed_in_whole_percent_and_against_the_case_files_targets(self) -> None:
        from benchmark.runner.reconstruction import ranking_tags

        item: dict[str, Any] = {"record_event_id": "recev_9", "object_ref": "o", "basis": "RULE",
                "facts": {"state": "AUTO_RESOLVED", "resolved_target": "x.kind:ref_1", "candidate_count": 2, "top_bp": 9050, "second_bp": 3000, "margin_bp": 6050}}
        b = {"sections": [{"kind": "RESOLUTION", "items": [item]}],
             "payloads": [{"record_event_id": "recev_9", "payload": {"candidates": [{"candidate_id": "cand_1", "score_bp": 9050, "features": {"amount_bp": 10000, "recipient_bp": 0}}]}}]}
        self.assertEqual(ranking_tags(b, ["x.kind:ref_1"]), "AUTO_RESOLVED/n=2/top=90/second=30/margin=60/target=MATCH/f=amount:100,recipient:0")
        self.assertIn("target=OTHER", ranking_tags(b, ["x.kind:ref_2"]))
        self.assertIn("target=NOEXP", ranking_tags(b, []))
        item["facts"] = facts = {"state": "AMBIGUOUS", "candidate_count": 2, "top_bp": 6999, "second_bp": 6900, "margin_bp": 99}
        self.assertEqual(ranking_tags({"sections": b["sections"]}, ["x.kind:ref_1"]), "AMBIGUOUS/n=2/top=69/second=69/margin=0/target=NONE")
        facts["top_bp"] = 123456789  # out of range: never printed
        self.assertIn("top=X", ranking_tags({"sections": b["sections"]}, []))
        self.assertEqual(ranking_tags({}, []), "NONE")


class EnumCodes(unittest.TestCase):
    def test_only_enum_valued_members_of_the_write_path_events_are_named(self) -> None:  # A1294
        from benchmark.runner.reconstruction import enum_codes

        b = {"events": [{"event_id": "e1", "event_type": "RECEIPT"}, {"event_id": "e2", "event_type": "DECISION_MADE"}, {"event_id": "e3", "event_type": "VERDICT"}],
             "payloads": [{"record_event_id": "e1", "payload": {"receipt_class": "OUTCOME_UNKNOWN", "target_ref": "tx_synth_1", "attempt": 1, "note": "free text 12"}},
                          {"record_event_id": "e2", "payload": {"decision_outcome": "ALLOW"}},
                          {"record_event_id": "e3", "payload": {"verdict": {"state": "UNKNOWN", "receipt_id": "rcp_1"}}}]}
        self.assertEqual(enum_codes(b), "RECEIPT.receipt_class=OUTCOME_UNKNOWN,VERDICT.verdict.state=UNKNOWN")
        self.assertEqual(enum_codes({}), "NONE")


class VersionFive(unittest.TestCase):
    """A1681, REQ-AUD-003: the core serves reconstruction.v5 for either mode (its schema_version is major 5). The runner must read what the core serves; it
    validated only v4 and v3, so a v5 body was refused as a contract break and a Mode 2 case could not be read. SYNTHETIC golden of the core's own view."""

    GOLDEN = ROOT / "services" / "core" / "record" / "reconstruct" / "testdata" / "mode2_body.v5.json"

    def test_a_v5_body_of_a_mode_2_span_is_read(self) -> None:
        parsed = parse(json.loads(self.GOLDEN.read_text(encoding="utf-8")))
        self.assertIn("PROPOSAL_RECEIVED", [e["event_type"] for e in parsed.record_events])

    def test_a_v5_body_that_breaks_its_contract_is_still_refused(self) -> None:
        b = json.loads(self.GOLDEN.read_text(encoding="utf-8"))
        del b["chain"]
        with self.assertRaises(ReconstructionError):
            parse(b)
        b = json.loads(self.GOLDEN.read_text(encoding="utf-8"))
        b["schema_version"] = "5"  # not major 5 in the contract's form
        with self.assertRaises(ReconstructionError):
            parse(b)

    def test_a_body_that_announces_no_major_is_judged_by_its_old_rule(self) -> None:
        # a v4 body has `payloads`, a v3 body has none: the rule of A1260 is kept for them
        b = json.loads(self.GOLDEN.read_text(encoding="utf-8"))
        b["schema_version"] = "4.0"
        with self.assertRaises(ReconstructionError):
            parse(b)
