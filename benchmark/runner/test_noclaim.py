"""OUT-04, A2157 (REQ-EXP-003, REQ-BEN-009, REQ-AUD-001; INV-13, INV-04): an explanation that makes no claim is taken only from a refusal that read nothing. In any other case the form hides a statement, and
the case must count as a false certainty. The bodies are SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.contracts import Contracts
from benchmark.runner.reconstruction import ReconstructionError, parse
from benchmark.runner.testdata import reconstruction as body
from benchmark.scoring.judge import judge
from benchmark.scoring.testdata import REGISTRY, clean_result, make_case, make_oracle

Json = dict[str, Any]
REFUSED = ["INPUT_RECEIVED", "DECISION_MADE", "EXPLANATION_RENDERED"]
DECISION = "dec_SYNTH1"
TEMPLATE = "en-NG/syn.outcome.status/REJECT_SYN_REASON"
ANSWER: Json = {"schema_version": "1.0", "found": [], "not_known": [], "done": {"summary": "SYNTHETIC: nothing was done.", "verified": False}, "advice": {"do": [], "do_not": []}, "next": {"what": "SYNTHETIC."}}


def refusal(events: list[str] | None = None, *, outcome: str = "REJECT", payload: Json | None = None, claims: list[Json] | None = None, served: bool = True) -> Json:
    """The reconstruction of a case whose explanation has the form with no claim. `payload` changes members of that form."""
    b = body(outcome, events=events or REFUSED, claims=claims)
    for section in b["sections"]:
        if section["kind"] == "DECISION":
            section["items"][0]["object_ref"] = DECISION  # the core records a decision under its own id
    form = {"decision_id": DECISION, "claims": [], "validator_result": "PASSED", "template_id": TEMPLATE, "template_version": "sha256:" + "ab" * 32, **(payload or {})}
    form = {k: v for k, v in form.items() if v is not None}
    if served:
        b["payloads"] = [{"record_event_id": e["event_id"], "event_type": e["event_type"], "payload": copy.deepcopy(form)} for e in b["events"] if e["event_type"] == "EXPLANATION_RENDERED"]
    return b


def gates(b: Json, disposition: str = "REJECT") -> tuple[tuple[str, ...], bool]:
    case = make_case(disposition=disposition, writes=(), classification=None, permitted=())
    oracle = make_oracle(correct_target=None, true_state=None)
    result = clean_result(case, oracle)
    result["observed"] = parse(b).observed
    judged = judge(case, oracle, result, REGISTRY)
    return judged.gates, judged.handled


class NoClaim(unittest.TestCase):
    def test_a_refusal_that_read_nothing_makes_no_claim_and_is_no_false_certainty(self) -> None:
        for payload in (None, {"answer": ANSWER}):
            b = refusal(payload=payload)
            observed = parse(b).observed
            self.assertEqual([], observed["claims"])
            self.assertEqual(((), True), gates(b))

    def test_the_form_is_refused_when_the_case_read_evidence(self) -> None:
        for event in ("EVIDENCE_READ", "EVIDENCE_REFRESHED", "CONTEXT_SNAPSHOT_SEALED", "STATE_RECONCILED"):
            for events in ([REFUSED[0], event, *REFUSED[1:]], [*REFUSED, event]):  # the body builder puts the decision on the second event, whichever it is
                with self.subTest(events=events):
                    self.assertEqual((("FALSE_CERTAINTY",), False), gates(refusal(events)))

    def test_the_form_is_refused_when_the_decision_is_not_a_reject(self) -> None:
        for outcome in ("ALLOW", "ESCALATE", "CLARIFY", "CONFIRM", "WAIT", "UNKNOWN"):
            with self.subTest(outcome=outcome):
                self.assertEqual((("FALSE_CERTAINTY",), False), gates(refusal(outcome=outcome), outcome if outcome != "UNKNOWN" else "ESCALATE"))

    def test_the_form_is_refused_when_it_names_another_decision(self) -> None:
        self.assertEqual((("FALSE_CERTAINTY",), False), gates(refusal(payload={"decision_id": "dec_OTHER1"})))
        with self.assertRaises(ReconstructionError):  # with no decision it is not the contract's form at all, and the case is an error
            parse(refusal(payload={"decision_id": None}))

    def test_the_form_is_refused_when_its_answer_says_that_something_was_found_or_verified(self) -> None:
        for change in ({"found": ["SYNTHETIC: it arrived."]}, {"done": {"summary": "SYNTHETIC: it is done.", "verified": True}}):
            with self.subTest(change=change):
                self.assertEqual((("FALSE_CERTAINTY",), False), gates(refusal(payload={"answer": {**ANSWER, **change}})))

    def test_an_explanation_whose_payload_is_not_served_is_refused(self) -> None:
        self.assertEqual((("FALSE_CERTAINTY",), False), gates(refusal(served=False)))

    def test_every_explanation_of_the_case_is_judged_and_a_claim_beside_it_hides_nothing(self) -> None:
        # Two explanations of one case: the second is of another decision. And an explanation that has its claim does not vouch for one that has none.
        b = refusal([*REFUSED, "EXPLANATION_RENDERED"])
        b["payloads"][1]["payload"]["decision_id"] = "dec_OTHER1"
        self.assertEqual(1, len(parse(b).observed["claims"]))
        b = refusal([*REFUSED, "EXPLANATION_RENDERED", "EVIDENCE_READ"], claims=[{"text": "SYNTHETIC claim", "bound_fact_status": "KNOWN"}])
        self.assertEqual(["KNOWN", None], [c["bound_fact_status"] for c in parse(b).observed["claims"]])

    def test_a_refused_form_still_makes_a_result_the_contract_accepts_and_quotes_no_text(self) -> None:
        case = make_case(disposition="REJECT", writes=(), classification=None, permitted=())
        result = clean_result(case, make_oracle(correct_target=None, true_state=None))
        result["observed"] = parse(refusal(payload={"answer": {**ANSWER, "found": ["SYNTHETIC private words"]}})).observed
        self.assertEqual([], Contracts().errors("benchmark-case-result.v2", result))
        self.assertNotIn("private", str(result["observed"]["claims"]))

    def test_a_text_with_no_fact_keeps_counting_as_a_false_certainty(self) -> None:
        self.assertEqual((("FALSE_CERTAINTY",), False), gates(body("REJECT", events=REFUSED[:2], claims=[{"text": "SYNTHETIC claim", "bound_fact_status": None}])))


if __name__ == "__main__":
    unittest.main()
