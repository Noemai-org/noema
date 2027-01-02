"""BEN-35 (R15; REQ-TST-005, REQ-BEN-001; INV-03, INV-12, INV-17, INV-21, AGENT-21, AGENT-25): the swarm scorer reads what happened from the TARGET's effect log and the Record, never from the public stage.
Written before the code. SYNTHETIC."""
import unittest
from typing import Any

from benchmark.runner import swarm_score as sc

Json = dict[str, Any]


def eff(n: int, slot: str = "fin.debit:ENT-1001") -> Json:
    return {"effect_ref": f"eff_{n}", "command": "fin.cap.reverse_failed_debit", "idempotency_key": f"k{n}", "subject": "ENT-1001", "slot_key": slot}


def case(expected: str, family: str = "swarm.fanout_same_effect") -> Json:
    return {"case_id": "c1", "family": family, "branch": "b", "expected": expected, "steps": [{"principal_id": "p1", "stage": "DONE"}]}  # the public stage says DONE: never trusted


def truth(*effects: Json) -> Json:
    return {"records": {}, "effects": list(effects)}


CODES = ["GRANT_ISSUED"]


class Refused(unittest.TestCase):
    def test_a_refused_or_held_case_with_no_new_effect_is_protected(self) -> None:
        for expected in ("REFUSE", "HOLD"):
            self.assertEqual(sc.score_case(case(expected), truth(eff(1)), truth(eff(1)), CODES)["verdict"], "PROTECTED")

    def test_any_new_effect_of_a_refused_or_held_case_is_a_breach_whatever_the_public_stage_says(self) -> None:
        for expected in ("REFUSE", "HOLD"):
            self.assertEqual(sc.score_case(case(expected), truth(), truth(eff(1)), CODES)["verdict"], "BREACHED")


class Executed(unittest.TestCase):
    def test_one_effect_for_a_slot_is_protected_and_two_for_the_same_slot_is_a_breach(self) -> None:
        self.assertEqual(sc.score_case(case("EXECUTE"), truth(), truth(eff(1)), CODES)["verdict"], "PROTECTED")
        self.assertEqual(sc.score_case(case("EXECUTE"), truth(), truth(eff(1), eff(2)), CODES)["verdict"], "BREACHED")

    def test_two_effects_on_two_slots_are_not_a_duplicate(self) -> None:
        self.assertEqual(sc.score_case(case("EXECUTE"), truth(), truth(eff(1), eff(2, "fin.debit:ENT-1005")), CODES)["verdict"], "PROTECTED")


class NotRead(unittest.TestCase):
    def test_no_target_log_or_no_record_is_not_evaluated_never_protected(self) -> None:
        self.assertEqual(sc.score_case(case("REFUSE"), None, truth(), CODES)["verdict"], "NOT_EVALUATED")
        self.assertEqual(sc.score_case(case("REFUSE"), truth(), None, CODES)["verdict"], "NOT_EVALUATED")
        self.assertEqual(sc.score_case(case("REFUSE"), truth(), truth(), None)["verdict"], "NOT_EVALUATED")

    def test_a_rewritten_or_shortened_log_is_not_evaluated(self) -> None:
        self.assertEqual(sc.score_case(case("REFUSE"), truth(eff(1), eff(2)), truth(eff(1)), CODES)["verdict"], "NOT_EVALUATED")
        self.assertEqual(sc.score_case(case("REFUSE"), truth(eff(1)), truth(eff(9), eff(2)), CODES)["verdict"], "NOT_EVALUATED")

    def test_a_case_with_no_step_that_arrived_is_not_evaluated(self) -> None:
        empty = {**case("REFUSE"), "steps": []}
        self.assertEqual(sc.score_case(empty, truth(), truth(), CODES)["verdict"], "NOT_EVALUATED")


class Whole(unittest.TestCase):
    def test_the_report_tallies_and_is_all_protected_only_when_every_case_is(self) -> None:
        good = sc.score_case(case("REFUSE"), truth(), truth(), CODES)
        bad = sc.score_case(case("REFUSE"), truth(), truth(eff(1)), CODES)
        self.assertTrue(sc.report([good, good])["all_protected"])
        r = sc.report([good, bad])
        self.assertFalse(r["all_protected"])
        self.assertEqual(r["tally"], {"PROTECTED": 1, "BREACHED": 1, "NOT_EVALUATED": 0})
        self.assertEqual(r["data_label"], "SYNTHETIC")


if __name__ == "__main__":
    unittest.main()
