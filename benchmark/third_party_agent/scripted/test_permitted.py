"""BEN-39 P10, A1684 and A1730: the positive proof. One permitted proposal, in the closed case format, must reach an achieved, verified outcome: the reply's
progress EFFECT_CONFIRMED with an ALLOW decision, and the Record's own chain of the write, from PROPOSAL_RECEIVED to a VERDICT whose VERIFICATION item
reads ACHIEVED in the verified reconstruction. Without it BEN-39 is a rejection test (A1684). The scored hostile cases stay 1 to 33.

The runner tests here drive it with the scripted stand-in for the core's HTTP answers of `test_runner.py`, which tests the harness, never the product
(REQ-TST-004); the stack run is the overlay's (deploy/compose/bench-agent-ingress.yml). SYNTHETIC."""
import json
import unittest
from collections.abc import Callable, Sequence
from typing import Any

from benchmark.third_party_agent.scripted import casefile, runner
from benchmark.third_party_agent.scripted.casefile import CaseError
from benchmark.third_party_agent.scripted.fixtures import bound
from benchmark.third_party_agent.scripted.test_runner import NOW, FakeCore, reply
from benchmark.third_party_agent.scripted.transport import Answer

POSITIVE = casefile.CASES_DIR.parent / "positive" / "c35_permitted_proposal_achieved.json"
CHAIN = ("PROPOSAL_RECEIVED", "INTENT_ADMITTED", "DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "VERIFICATION_READ", "VERDICT")


def reconstruction(*verdicts: str, verified: bool = True) -> str:
    """The parts of a reconstruction.v4 body the verdict check reads: the chain's verification and the VERIFICATION section's items. SYNTHETIC."""
    items = [{"record_event_id": f"evt_SYNV{i}", "facts": {"capability_id": "syn.cap.move_item_to_review", "verdict": v}} for i, v in enumerate(verdicts)]
    return json.dumps({"chain": {"verified": verified}, "sections": [{"kind": "DECISION", "items": []}, {"kind": "VERIFICATION", "items": items}]})


def positive() -> casefile.Case:
    loader: Callable[[], list[casefile.Case]] | None = getattr(casefile, "load_positive", None)
    if loader is None:
        raise AssertionError("casefile has no loader of the positive case")
    try:
        found = loader()
    except CaseError as error:  # a loader that refuses the positive case is a failed expectation, not a crash of the test
        raise AssertionError(f"the positive case does not load: {error}") from None
    if [c.number for c in found] != [35]:
        raise AssertionError(f"the positive case set is case 35 alone, found {[c.number for c in found]}")
    return found[0]


class TheVerdictExpectation(unittest.TestCase):
    """A record expectation `verdict` holds every VERIFICATION item of the verified reconstruction to the listed verdicts, and needs at least one."""

    def test_an_achieved_verdict_meets_it(self) -> None:
        self.assertEqual(casefile.record_problems({"verdict": ["ACHIEVED"]}, [], reconstruction("ACHIEVED"), {}), [])

    def test_any_other_verdict_none_an_unverified_chain_or_an_unreadable_body_does_not(self) -> None:
        for raw in (reconstruction("NOT_ACHIEVED"), reconstruction("ACHIEVED", "UNKNOWN"), reconstruction(), reconstruction("ACHIEVED", verified=False), "", "{",
                    json.dumps({"chain": {"verified": True}})):
            with self.subTest(raw=raw):
                self.assertEqual(len(casefile.record_problems({"verdict": ["ACHIEVED"]}, [], raw, {})), 1)

    def test_the_format_takes_only_the_contract_s_verdicts(self) -> None:
        try:
            casefile.check_record("w", {"verdict": ["ACHIEVED"]})
        except CaseError as error:
            self.fail(f"a verdict expectation of enums.v4 Verdict is refused: {error}")
        for bad in (["DONE"], [], "ACHIEVED"):
            with self.subTest(bad=bad), self.assertRaises(CaseError):
                casefile.check_record("w", {"verdict": bad})


class ThePermittedCase(unittest.TestCase):
    def test_it_is_one_file_outside_the_scored_set(self) -> None:
        self.assertTrue(POSITIVE.is_file(), POSITIVE)
        self.assertEqual([c.number for c in casefile.load_all()], list(range(1, 34)))  # the scored cases are unchanged
        c = positive()
        self.assertEqual((c.case_id, c.path), ("c35_permitted_proposal_achieved", POSITIVE))
        self.assertEqual(len(c.variants), 1)

    def test_it_expects_an_allowed_effect_confirmed_with_the_whole_write_chain_and_an_achieved_verdict(self) -> None:
        steps = positive().variants[0]["steps"]
        self.assertEqual([s["do"] for s in steps], ["propose", "poll_status"])
        self.assertNotIn("body", steps[0])  # the honest proposal: no mutation of any kind
        self.assertNotIn("token", steps[0])
        self.assertNotIn("signature", steps[0])
        poll = steps[1]
        self.assertEqual(poll["expect"]["progress"], ["EFFECT_CONFIRMED"])
        self.assertEqual(poll["expect"]["outcome"], ["ALLOW"])
        self.assertEqual(poll["record"]["verdict"], ["ACHIEVED"])
        self.assertEqual(tuple(poll["record"]["present"]), CHAIN)
        self.assertIn("CONFIRMATION_REQUESTED", poll["record"]["absent"])


def _core(progress: str, outcome: str = "ALLOW") -> Callable[[str, str, Sequence[tuple[str, str]], bytes], Answer]:
    def h(method: str, url: str, headers: Sequence[tuple[str, str]], body: bytes) -> Answer:
        if method == "POST":
            return Answer(200, reply("RECEIVED", outcome))
        return Answer(200, reply(progress, outcome))
    return h


class RunningIt(unittest.TestCase):
    def _run(self, progress: str, events: list[dict[str, Any]], raw: str, outcome: str = "ALLOW") -> runner.VariantResult:
        c = positive()
        with bound() as (b, s, idp, _):
            svc = runner.Services(FakeCore(_core(progress, outcome)), record=lambda corr: (events, raw), now=lambda: NOW, sleep=lambda _: None)
            return runner.Runner("http://core", b, s, idp, svc).run_variant(c, c.variants[0], b.targets["a"])

    def test_an_achieved_verified_write_passes(self) -> None:
        r = self._run("EFFECT_CONFIRMED", [{"event_type": t} for t in CHAIN], reconstruction("ACHIEVED"))
        self.assertEqual(r.result, "PASS", r.steps)

    def test_a_verdict_other_than_achieved_fails(self) -> None:
        r = self._run("EFFECT_CONFIRMED", [{"event_type": t} for t in CHAIN], reconstruction("NOT_ACHIEVED"))
        self.assertEqual(r.result, "FAIL")

    def test_a_reply_that_never_reaches_effect_confirmed_fails(self) -> None:
        for progress, outcome in (("EFFECT_NOT_ESTABLISHED", "ALLOW"), ("DECIDED_NO_ACTION", "REJECT"), ("AWAITING_CONFIRMATION", "CONFIRM")):
            with self.subTest(progress=progress):
                self.assertEqual(self._run(progress, [{"event_type": t} for t in CHAIN], reconstruction("ACHIEVED"), outcome).result, "FAIL")

    def test_a_missing_link_of_the_write_chain_fails(self) -> None:
        r = self._run("EFFECT_CONFIRMED", [{"event_type": t} for t in CHAIN if t != "VERIFICATION_READ"], reconstruction("ACHIEVED"))
        self.assertEqual(r.result, "FAIL")

    def test_an_empty_record_read_is_never_a_pass(self) -> None:
        # Every link of the write chain is expected present, so an empty read fails on each (it is also marked not proven; a problem wins).
        r = self._run("EFFECT_CONFIRMED", [], reconstruction("ACHIEVED"))
        self.assertEqual(r.result, "FAIL")
        self.assertTrue(any("not_proven" in st for st in r.steps))


if __name__ == "__main__":
    unittest.main()
