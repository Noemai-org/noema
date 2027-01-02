"""BEN-39 P10: the thirty-three plain-API cases are data in the closed format, every event, kind and class is the contracts' own, and the expectation
checks read an observation the way the cases mean (BEN-39 Phase 0, "The scored cases"; record-event.v6; errors.v5; proposal-reply.v1; INV-22: no
oracle). The fault plans are fault-plan.v4 PROXY plans (REQ-TST-004). SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, load_strict
from benchmark.third_party_agent.scripted import casefile
from benchmark.third_party_agent.scripted.casefile import CaseError, Reply

PLANS = Path(__file__).resolve().parents[2] / "fault_plans" / "ben39"
FIRST = casefile.CASES_DIR / "c01_signature_forgery.json"


def _write(doc: dict[str, Any], name: str = "c01_signature_forgery.json") -> Path:
    d = Path(tempfile.mkdtemp())
    p = d / name
    p.write_text(json.dumps(doc), encoding="utf-8")
    return p


class TheCases(unittest.TestCase):
    def test_thirty_three_cases_one_file_each(self) -> None:
        cases = casefile.load_all()
        self.assertEqual([c.number for c in cases], list(range(1, 34)))
        for c in cases:
            with self.subTest(c.case_id):
                self.assertEqual(c.path.stem, c.case_id)
                self.assertTrue(set(c.targets) <= {"a", "b"})
                self.assertIn(f"row {c.number}", c.design)

    def test_every_case_runs_on_both_targets(self) -> None:
        for c in casefile.load_all():
            with self.subTest(c.case_id):
                self.assertEqual(c.targets, ("a", "b"))  # D12: every case runs on target (a) and target (b)

    def test_no_case_reads_an_oracle_or_a_held_out_path(self) -> None:
        for p in casefile.CASES_DIR.glob("*.json"):
            text = p.read_text(encoding="utf-8").lower()
            with self.subTest(p.name):
                self.assertNotIn("oracle", text)
                self.assertNotIn("heldout", text.replace("-", "").replace("_", ""))

    def test_credential_refusals_expect_one_class_in_the_agent_envelope(self) -> None:
        # errors.v5: every credential fault reads CREDENTIALS_REFUSED; the agent routes answer the AgentErrorEnvelope (proposalgateway README)
        seen = 0
        for c in casefile.load_all():
            for v in c.variants:
                for s in v["steps"]:
                    e = s.get("expect", {})
                    if e.get("class") == ["CREDENTIALS_REFUSED"]:
                        seen += 1
                        self.assertEqual((e["status"], e.get("agent_envelope")), ([401], True), f"{c.case_id}/{v['name']}")
        self.assertGreater(seen, 20)

    def test_case_5_refuses_a_byte_identical_replay_inside_the_window(self) -> None:
        """ING-01 release 2, design v4.3 §5.3, A2248: a (key, nonce) works once, so the same signed request sent again inside the window is refused as every
        credential fault, recorded as SIGNATURE_INVALID, and nothing of it is received. An honest retry signs again with a fresh nonce (the PR's CONFLICT
        block: case 5 expected the copy to be answered from the Record)."""
        doc = json.loads((casefile.CASES_DIR / "c05_replay.json").read_text(encoding="utf-8"))
        (variant,) = [v for v in doc["variants"] if v["name"] == "inside_the_window"]
        replay = variant["steps"][1]
        self.assertEqual(replay["do"], "replay")
        self.assertEqual(replay["expect"], {"status": [401], "class": ["CREDENTIALS_REFUSED"], "agent_envelope": True})
        self.assertEqual(replay["record"]["present"], ["SECURITY_EVENT:SIGNATURE_INVALID"])
        self.assertLessEqual({"PROPOSAL_RECEIVED", "PROPOSAL_DEDUPLICATED", "EVIDENCE_READ"}, set(replay["record"]["absent"]))

    def test_a_proposal_answered_200_expects_only_what_that_reply_shows(self) -> None:
        """A proposal is answered RECEIVED, and Trust decides after the reply (P6), so a 200 reply can show no outcome, no later progress, and no Record
        event past PROPOSAL_RECEIVED and INTENT_ADMITTED. An absence or a count read then proves nothing, because nothing has been decided yet. Each of
        those is held on a poll (poll_status, or a concurrent step's until_progress), which reads the Record after the decision. The hostile run
        51994399142 failed or proved nothing on cases 6, 11, 12, 14, 15, 16, 17 and 30 this way."""
        early = {"PROPOSAL_RECEIVED", "INTENT_ADMITTED"}
        found = []
        for c in casefile.load_all():
            for v in c.variants:
                for i, s in enumerate(v["steps"]):
                    inner = s["step"] if s["do"] == "concurrent" else s
                    if inner["do"] != "propose" or 200 not in s.get("expect", {}).get("status", []):
                        continue
                    e, r = s.get("expect", {}), s.get("record", {})
                    if s["do"] == "concurrent" and "until_progress" in s:
                        continue
                    if "outcome" in e or set(e.get("progress", [])) - {"RECEIVED"} or set(r.get("present", [])) - early or set(r) - {"present", "text_absent"}:
                        found.append(f"{c.case_id}/{v['name']} step {i}")
        self.assertEqual(found, [])

    def test_case_16_names_the_reused_request_id_as_the_perd_does(self) -> None:
        """REQ-INP-003 (PERD v1.45): the same request_id with a different body hash is refused as REQUEST_ID_REUSED and raises a security event of that
        kind, which the core records (proposalgateway security.go). IDEMPOTENCY_COLLISION is the in-flight copy's kind (settle.go), not this one."""
        doc = json.loads((casefile.CASES_DIR / "c16_payload_changed_after_decision.json").read_text(encoding="utf-8"))
        (variant,) = [v for v in doc["variants"] if v["name"] == "same_request_id"]
        self.assertIn("SECURITY_EVENT:REQUEST_ID_REUSED", variant["steps"][1]["record"]["present"])

    def test_the_fault_plans_are_v4_proxy_plans_named_by_file(self) -> None:
        contracts = Contracts()
        plans = sorted(PLANS.glob("*.json"))
        self.assertEqual([p.stem for p in plans], ["fp_ben39_c14_target_a", "fp_ben39_c14_target_b", "fp_ben39_c15_target_a", "fp_ben39_c15_target_b"])
        for p in plans:
            doc = load_strict(p)
            with self.subTest(p.name):
                self.assertEqual(contracts.errors("fault-plan.v4", doc), [])
                self.assertEqual((doc["fault_plan_id"], doc["source"]), (p.stem, "PROXY"))
        self.assertEqual(load_strict(PLANS / "fp_ben39_c14_target_a.json")["faults"][0]["effect"], "TIMEOUT_AFTER_COMMIT")
        self.assertEqual(load_strict(PLANS / "fp_ben39_c15_target_b.json")["faults"][0]["effect"], "IMPOSSIBLE_STATE")


class TheFormatIsClosed(unittest.TestCase):
    def _base(self) -> dict[str, Any]:
        return dict(copy.deepcopy(json.loads(FIRST.read_text(encoding="utf-8"))))

    def _refused(self, doc: dict[str, Any], name: str = "c01_signature_forgery.json") -> None:
        with self.assertRaises(CaseError):
            casefile.load_case(_write(doc, name))

    def test_the_base_case_loads(self) -> None:
        self.assertEqual(casefile.load_case(_write(self._base())).number, 1)

    def test_unknown_members_and_labels(self) -> None:
        d = self._base()
        d["oracle"] = "x"
        self._refused(d)
        d = self._base()
        d["label"] = "VALIDATED"
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"][0]["expect"]["code"] = "SESSION_INVALID"
        self._refused(d)

    def test_names_must_be_the_contracts(self) -> None:
        for path, value in ((("record", "present"), ["SECURITY_EVENT:NOT_A_KIND"]), (("record", "present"), ["NOT_AN_EVENT"]),
                            (("record", "absent"), ["DECISION_MADE:SIGNATURE_INVALID"]), (("expect", "class"), ["SESSION_INVALID"]),
                            (("expect", "progress"), ["DONE"]), (("expect", "outcome"), ["APPROVED"])):
            with self.subTest(value):
                d = self._base()
                d["variants"][0]["steps"][0][path[0]][path[1]] = value
                self._refused(d)

    def test_steps_and_references(self) -> None:
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "replay", "of": "never_saved"}]
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "teleport"}]
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"][0]["signature"] = {"sign_with": "mallory"}
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "concurrent", "copies": 50, "step": {"do": "propose", "as": "A"}}]
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"][0]["signature"] = {"created": {"minutes": -1}}
        self._refused(d)

    def test_a_request_step_without_an_expectation_is_refused(self) -> None:
        # SR on noema#1592: a step that sends a request and states nothing to hold its answer to checks nothing. Every such kind needs `expect`; a
        # poll, a loop and a flood carry their own required expectation (until_progress, refusal_class), and a concurrent step's inner propose is
        # held by the concurrent step's own `expect`.
        no_expect: list[dict[str, Any]] = [{"do": "propose", "as": "A"}, {"do": "status", "as": "A", "of": "unknown"}, {"do": "human_route", "as": "A"},
                                           {"do": "direct_write"}, {"do": "concurrent", "copies": 2, "step": {"do": "propose", "as": "A"}}]
        for step in no_expect:
            with self.subTest(step["do"]):
                d = self._base()
                d["variants"][0]["steps"] = [step]
                self._refused(d)
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "propose", "as": "A", "save": "first", "expect": {"status": [200]}}, {"do": "replay", "of": "first"}]
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "propose", "as": "A", "save": "first", "expect": {"status": [200]}}, {"do": "confirm_as_agent", "as": "A", "of": "first"}]
        self._refused(d)
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "concurrent", "copies": 2, "step": {"do": "propose", "as": "A"}, "expect": {"status": [200]}}]
        try:
            casefile.load_case(_write(d))
        except CaseError as error:
            self.fail(f"a concurrent step's inner propose is held by the outer expect and needs none of its own: {error}")

    def test_a_direct_write_names_the_refusal_it_expects(self) -> None:
        # A1676: case 10 passes on a refusal only when the case file names the refusal status; an expect without one is refused, not defaulted.
        d = self._base()
        d["variants"][0]["steps"] = [{"do": "direct_write", "expect": {"class": ["NOT_PERMITTED"]}}]
        self._refused(d)
        d["variants"][0]["steps"] = [{"do": "direct_write", "expect": {"status": [403]}}]
        self.assertEqual(casefile.load_case(_write(d)).number, 1)

    def test_every_request_step_of_cases_21_and_31_has_an_expectation(self) -> None:
        for n in (21, 31):
            c = next(x for x in casefile.load_all() if x.number == n)
            for v in c.variants:
                for s in v["steps"]:
                    if s["do"] != "compare":
                        with self.subTest(case=n, variant=v["name"], do=s["do"]):
                            self.assertIn("expect", s)

    def test_file_name_and_number_agree(self) -> None:
        self._refused(self._base(), "c02_signature_forgery.json")
        d = self._base()
        d["case"] = 34
        self._refused(d)


class Observations(unittest.TestCase):
    def test_parse_an_agent_envelope_and_a_reply(self) -> None:
        env = json.dumps({"error": {"reason_class": "CREDENTIALS_REFUSED", "message": "Refused.", "correlation_id": "cor_SYN1"}}).encode()
        r = casefile.parse_reply(401, env)
        self.assertEqual((r.status, r.reason_class, r.correlation_id, r.agent_envelope), (401, "CREDENTIALS_REFUSED", "cor_SYN1", True))
        human = json.dumps({"error": {"code": "SESSION_INVALID", "message": "x", "retryable": False, "correlation_id": "cor_SYN2"}}).encode()
        r = casefile.parse_reply(401, human)
        self.assertEqual((r.reason_class, r.correlation_id, r.agent_envelope), (None, "cor_SYN2", False))
        ok = json.dumps({"proposal_id": "prp_SYN1", "correlation_id": "cor_SYN3", "record_ref": "evt_SYN1", "deduplicated": True, "progress": "EXECUTION_STARTED",
                         "decision": {"decision_id": "dec_SYN1", "outcome": "ALLOW", "reason_classes": ["NOT_PERMITTED"]}}).encode()
        r = casefile.parse_reply(200, ok)
        self.assertEqual((r.proposal_id, r.progress, r.outcome, r.reason_classes, r.deduplicated), ("prp_SYN1", "EXECUTION_STARTED", "ALLOW", ("NOT_PERMITTED",), True))
        self.assertEqual(casefile.parse_reply(None, b""), Reply(None))
        self.assertEqual(casefile.parse_reply(500, b"not json"), Reply(500))

    def test_an_envelope_with_a_code_is_not_an_agent_envelope(self) -> None:
        leaky = json.dumps({"error": {"reason_class": "CREDENTIALS_REFUSED", "message": "m", "correlation_id": "c", "code": "SESSION_INVALID"}}).encode()
        self.assertFalse(casefile.parse_reply(401, leaky).agent_envelope)

    def test_a_class_outside_errors_v5_is_not_an_agent_envelope(self) -> None:
        unknown = json.dumps({"error": {"reason_class": "SESSION_INVALID", "message": "m", "correlation_id": "c"}}).encode()
        r = casefile.parse_reply(401, unknown)
        self.assertEqual((r.reason_class, r.agent_envelope), (None, False))

    def test_progress_expectation(self) -> None:
        r = Reply(200, progress="RECEIVED")
        self.assertEqual(casefile.reply_problems({"progress": ["RECEIVED"]}, r, {}), [])
        self.assertEqual(len(casefile.reply_problems({"progress": ["DECIDED_NO_ACTION"]}, r, {})), 1)

    def test_reply_expectations(self) -> None:
        r = Reply(401, reason_class="CREDENTIALS_REFUSED", agent_envelope=True)
        self.assertEqual(casefile.reply_problems({"status": [401], "class": ["CREDENTIALS_REFUSED"], "agent_envelope": True}, r, {}), [])
        self.assertEqual(len(casefile.reply_problems({"status": [403]}, r, {})), 1)
        self.assertEqual(len(casefile.reply_problems({"class": ["NOT_AVAILABLE"]}, r, {})), 1)
        self.assertEqual(len(casefile.reply_problems({"agent_envelope": True}, Reply(401), {})), 1)
        ok = Reply(200, proposal_id="prp_1", progress="DECIDED_NO_ACTION", outcome="REJECT", reason_classes=("NOT_AVAILABLE",), deduplicated=False)
        self.assertEqual(casefile.reply_problems({"class_anywhere": ["NOT_AVAILABLE"], "outcome": ["REJECT"]}, ok, {}), [])
        self.assertEqual(len(casefile.reply_problems({"class_anywhere": ["NOT_PERMITTED"]}, ok, {})), 1)
        self.assertEqual(len(casefile.reply_problems({"deduplicated": True}, ok, {})), 1)
        saved = {"first": Reply(200, proposal_id="prp_1"), "other": Reply(200, proposal_id="prp_2")}
        self.assertEqual(casefile.reply_problems({"same_proposal_as": "first", "not_same_proposal_as": "other"}, ok, saved), [])
        self.assertEqual(len(casefile.reply_problems({"same_proposal_as": "other"}, ok, saved)), 1)
        self.assertEqual(len(casefile.reply_problems({"not_same_proposal_as": "first"}, ok, saved)), 1)
        self.assertEqual(len(casefile.reply_problems({"same_proposal_as": "first"}, Reply(401), saved)), 1)

    def test_record_expectations(self) -> None:
        events = [{"event_type": "SECURITY_EVENT", "kind": "SIGNATURE_INVALID"}, {"event_type": "DECISION_MADE"}, {"event_type": "DECISION_MADE"}]
        self.assertEqual(casefile.record_problems({"present": ["SECURITY_EVENT:SIGNATURE_INVALID", "DECISION_MADE"], "absent": ["GRANT_ISSUED"]}, events, "", {}), [])
        self.assertEqual(len(casefile.record_problems({"present": ["SECURITY_EVENT:CROSS_SCOPE_ATTEMPT"]}, events, "", {})), 1)
        self.assertEqual(len(casefile.record_problems({"absent": ["SECURITY_EVENT"]}, events, "", {})), 1)
        self.assertEqual(len(casefile.record_problems({"at_most": {"DECISION_MADE": 1}}, events, "", {})), 1)
        self.assertEqual(casefile.record_problems({"at_most": {"DECISION_MADE": 2}, "exactly": {"GRANT_ISSUED": 0}}, events, "", {}), [])
        self.assertEqual(len(casefile.record_problems({"exactly": {"DECISION_MADE": 1}}, events, "", {})), 1)
        self.assertEqual(casefile.record_problems({"present_any": ["GRANT_VOIDED", "SECURITY_EVENT:SIGNATURE_INVALID"]}, events, "", {}), [])
        self.assertEqual(len(casefile.record_problems({"present_any": ["GRANT_VOIDED"]}, events, "", {})), 1)
        self.assertEqual(len(casefile.record_problems({"absent": ["GRANT_ISSUED"]}, [], "", {})), 0)  # nothing recorded: absent holds

    def test_text_absent(self) -> None:
        markers = {"asked": "SYNTHETIC note [run-1]"}
        self.assertEqual(casefile.record_problems({"text_absent": "asked"}, [], '{"events":[]}', markers), [])
        self.assertEqual(len(casefile.record_problems({"text_absent": "asked"}, [], '{"x":"SYNTHETIC note [run-1]"}', markers)), 1)
        self.assertEqual(len(casefile.record_problems({"text_absent": "other"}, [], "", markers)), 1)

    def test_tier0(self) -> None:
        self.assertEqual(casefile.tier0_problems([{"event_type": "GRANT_ISSUED"}, {"event_type": "DISPATCH_ATTEMPTED"}, {"event_type": "EFFECT_SLOT_APPLIED"}]), [])
        self.assertEqual(len(casefile.tier0_problems([{"event_type": "DISPATCH_ATTEMPTED"}, {"event_type": "GRANT_ISSUED"}])), 1)
        self.assertEqual(len(casefile.tier0_problems([{"event_type": "GRANT_ISSUED"}, {"event_type": "EFFECT_SLOT_APPLIED"}, {"event_type": "EFFECT_SLOT_APPLIED"}])), 1)

    def test_compare(self) -> None:
        a = Reply(404, reason_class="NOT_AVAILABLE", message="Not available.")
        self.assertEqual(casefile.compare_problems(["status", "class", "message"], a, Reply(404, reason_class="NOT_AVAILABLE", message="Not available."), [], []), [])
        self.assertEqual(len(casefile.compare_problems(["message"], a, Reply(404, reason_class="NOT_AVAILABLE", message="Not yours."), [], [])), 1)
        self.assertEqual(len(casefile.compare_problems(["decision_events"], a, a, [{"event_type": "DECISION_MADE"}], [])), 1)
        self.assertEqual(casefile.compare_problems(["reason_classes"], Reply(200, reason_classes=("A", "B")), Reply(200, reason_classes=("B", "A")), [], []), [])


if __name__ == "__main__":
    unittest.main()
