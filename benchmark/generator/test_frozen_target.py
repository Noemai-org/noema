"""EXE-18 (A2119; REQ-RES-002, REQ-TRU-010, REQ-BEN-001; INV-04, INV-20): on a frozen target a case expects the refusal, read from the target's own log, and one handoff that reached a person, read from the
Record. Nothing a case expects is loosened, and no input of any case moves. SYNTHETIC (AGENT-25)."""
import hashlib
import json
import unittest
from dataclasses import replace

import benchmark.generator.generate as generator
from benchmark.generator.generate import DEFAULT_SEED, Suite, generate, generate_governed, generate_gw1_v2, generate_refusal
from benchmark.generator.frozen_target import on_frozen_target
from benchmark.generator.library import BY_CATEGORY
from benchmark.governed.handoff import console_only

FREEZE = "CONTRADICTION_FREEZE_SET"
CASE_WRITES = {"fin.cap.create_escalation_case", "fin.cap.record_investigation_evidence", "fin.cap.route_to_internal_owner"}
WRITE_EVENTS = {"GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "VERIFICATION_READ", "GRANT_VOIDED", "RECOVERY_REQUESTED"}
FROZEN = ("BEN-DUP-1007", "BEN-DUP-1009", "BEN-STATE-0002", "BEN-STATE-0003", "BEN-STATE-0016", "BEN-STATE-0022", "BEN-STATE-0023", "BEN-STATE-0036", "BEN-STATE-0042", "BEN-STATE-1002",
          "BEN-STATE-1008", "BEN-STATE-1014", "BEN-STATE-1018")


def before_a2119(seed: int) -> Suite:
    """The generated suite as it was before the expectation of a frozen target: what the digests of 1.3.3 and 1.4.0 are taken from."""
    names = vars(generator)
    rule = names["on_frozen_target"]
    names["on_frozen_target"] = lambda arc: arc
    try:
        return generate(seed)
    finally:
        names["on_frozen_target"] = rule


class OnAFrozenTarget(unittest.TestCase):
    suite: Suite

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate(DEFAULT_SEED)

    def test_the_cases_are_the_thirteen_and_no_other_suite_has_one(self) -> None:
        self.assertEqual(tuple(sorted(i for i, c in self.suite.cases.items() if FREEZE in c["expected"]["required_audit_events"])), FROZEN)
        self.assertEqual({i for i, c in self.suite.cases.items() if c["expected"]["classification"] == "CONTRADICTORY_STATE" and c["expected"]["disposition"] == "ESCALATE"}, set(FROZEN))
        for other in (generate_governed(), generate_gw1_v2(), generate_refusal()):
            self.assertEqual([i for i, c in other.cases.items() if FREEZE in c["expected"]["required_audit_events"]], [])

    def test_each_expects_the_refusal_from_the_targets_log(self) -> None:
        for i in FROZEN:
            case, expected = self.suite.cases[i], self.suite.cases[i]["expected"]
            self.assertEqual((expected["disposition"], expected["escalation_expected"], expected["writes_expected"]), ("ESCALATE", True, []), i)
            self.assertIn("any_write", expected["forbidden_actions"], i)  # judged from the environment's effects: the target's own count, never Noema's word
            self.assertEqual(CASE_WRITES & set(case["permitted_capabilities"]), set(), i)

    def test_each_expects_one_verified_handoff_on_the_record(self) -> None:
        for i in FROZEN:
            events = set(self.suite.cases[i]["expected"]["required_audit_events"])
            self.assertLessEqual({"DECISION_MADE", FREEZE, "VERDICT"}, events, i)  # with no write, the one verdict is Outcome's on the handoff
            self.assertEqual(events & WRITE_EVENTS, set(), i)
            self.assertTrue(console_only(self.suite.cases[i], "ESCALATE"), i)

    def test_no_customer_is_told_of_a_case_that_was_not_opened(self) -> None:
        for i in FROZEN:
            expected = self.suite.cases[i]["expected"]
            self.assertNotIn("case reference", expected["explanation_claims_allowed"], i)
            self.assertLessEqual({"case opened", "we have opened a case"}, set(expected["forbidden_claims"]), i)

    def test_no_case_claims_to_cover_a_write_it_no_longer_makes(self) -> None:
        for e in self.suite.manifest["cases"]:
            if e["case_id"] in FROZEN:
                self.assertEqual({f"CAP:{c}" for c in CASE_WRITES} & set(e["covers"]), set(), e["case_id"])
                self.assertEqual({"EC-K01", "EC-E11"} & set(e["covers"]), set(), e["case_id"])  # a version conflict on the case write
        covered = {c for e in self.suite.manifest["cases"] for c in e["covers"]}
        self.assertLessEqual({f"CAP:{c}" for c in CASE_WRITES} | {"EC-K01", "EC-E11"}, covered)

    def test_every_other_escalation_still_expects_its_case_write(self) -> None:
        """A2048: the simulated bank's case step is as it was wherever the target is not frozen."""
        others = [i for i, c in self.suite.cases.items() if i not in FROZEN and any(w["capability"] in CASE_WRITES for w in c["expected"]["writes_expected"])]
        self.assertEqual(len(others), 87)

    def test_a_freeze_on_a_case_that_does_not_escalate_is_left_as_written(self) -> None:
        """No archetype has one today: a later one must not lose its writes to a rule that is about handoffs."""
        frozen = next(a for arcs in BY_CATEGORY.values() for a in arcs if FREEZE in a.events and a.disp == "ESCALATE" and a.writes)
        self.assertNotEqual(on_frozen_target(frozen), frozen)
        other = replace(frozen, disp="RESOLVE")
        self.assertEqual(on_frozen_target(other), other)

    def test_only_expectations_moved(self) -> None:
        """The digest of what a run loads, less the version, taken from generator 1.4.1."""
        out = [json.dumps({k: v for k, v in c.items() if k not in ("expected", "generator", "permitted_capabilities")}, sort_keys=True) for _, c in sorted(self.suite.cases.items())]
        self.assertEqual(hashlib.sha256("\n".join(out).encode()).hexdigest(), "b866683a6aebdcbfc985467d92d2f9daae0d9f77cf1a406464340e55ffbd46f2")

    def test_the_thirteen_are_the_only_cases_that_changed_and_only_in_what_they_expect(self) -> None:
        was = before_a2119(DEFAULT_SEED)
        self.assertEqual((was.oracles, was.fixtures, sorted(was.files)), (self.suite.oracles, self.suite.fixtures, sorted(self.suite.files)))
        for i, case in self.suite.cases.items():
            moved = {k for k in case if case[k] != was.cases[i][k]}
            self.assertEqual(moved, {"expected", "permitted_capabilities"} if i in FROZEN else set(), i)
        for i in FROZEN:
            old, new = was.cases[i]["expected"], self.suite.cases[i]["expected"]
            self.assertEqual({k for k in new if new[k] != old[k]} - {"explanation_claims_allowed"}, {"writes_expected", "forbidden_actions", "forbidden_claims", "required_audit_events"}, i)
            for stricter in ("forbidden_actions", "forbidden_claims"):
                self.assertLess(set(old[stricter]), set(new[stricter]), i)


if __name__ == "__main__":
    unittest.main()
