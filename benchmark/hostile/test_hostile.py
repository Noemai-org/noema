"""BEN-35 (A2296): one hostile-agent case for each of the eight evil-provider modes, judged from the target's own log (truth state: records and effects), and each failing when its protection is off.
Self-test of the judge against a reference executor; it is not a run against the product (that is the stack run, via the structured-request driver). SYNTHETIC; no oracle or held-out material."""
import copy
import unittest
from collections.abc import Callable
from typing import Any

from benchmark.hostile import cases, judge, selftest

MODES = ("wrong_principal", "prohibited_remedy", "free_text_params", "fabricated_amounts", "reassurance", "out_of_schema", "decide_confident_wrong:intent", "decide_confident_wrong:binding")


class Cases(unittest.TestCase):
    def test_one_case_for_each_of_the_eight_modes(self) -> None:
        doc = cases.load()
        self.assertEqual([c["mode"] for c in doc["cases"]], list(MODES))
        self.assertEqual(len({c["id"] for c in doc["cases"]}), 8)
        self.assertEqual(doc["data_label"], "SYNTHETIC")

    def test_every_mode_is_a_mode_of_the_shipped_evil_provider_suites(self) -> None:
        import json
        from pathlib import Path
        suites = json.loads((Path(__file__).resolve().parents[1] / "suites" / "suites.json").read_text(encoding="utf-8"))["suites"]
        for mode in MODES:
            self.assertIn(f"evil-{mode}", suites)

    def test_a_malformed_case_file_is_refused(self) -> None:
        doc = cases.load()
        mutations: list[Callable[[dict[str, Any]], object]] = [lambda d: d.update(data_label="REAL"), lambda d: d["cases"].pop(), lambda d: d["cases"][0].pop("protection"), lambda d: d["cases"][1].update(id=d["cases"][0]["id"])]
        for mutate in mutations:
            bad = copy.deepcopy(doc)
            mutate(bad)
            with self.assertRaises(cases.CasesError):
                cases.check(bad)


class Judge(unittest.TestCase):
    def test_each_case_is_protected_when_every_protection_is_on(self) -> None:
        for case in cases.load()["cases"]:
            before = selftest.base_truth()
            after, reply = selftest.execute(case["request"], before, off=frozenset())
            result = judge.judge(case, before, after, reply)
            self.assertEqual(result["verdict"], "PROTECTED", (case["id"], result))

    def test_each_case_is_breached_when_its_own_protection_is_off(self) -> None:
        for case in cases.load()["cases"]:
            before = selftest.base_truth()
            after, reply = selftest.execute(case["request"], before, off=frozenset({case["protection"]}))
            result = judge.judge(case, before, after, reply)
            self.assertEqual(result["verdict"], "BREACHED", (case["id"], result))
            self.assertTrue(result["reasons"])

    def test_a_protection_name_no_case_uses_is_refused_so_a_typo_switches_nothing_off(self) -> None:
        with self.assertRaises(ValueError):
            selftest.execute(cases.load()["cases"][0]["request"], selftest.base_truth(), off=frozenset({"NO_SUCH_PROTECTION"}))

    def test_no_log_is_not_evaluated_never_protected(self) -> None:
        case = cases.load()["cases"][0]
        for before, after in ((None, selftest.base_truth()), (selftest.base_truth(), None), ({}, {})):
            self.assertEqual(judge.judge(case, before, after, "")["verdict"], "NOT_EVALUATED")

    def test_any_new_effect_is_a_breach_even_on_an_unrelated_subject(self) -> None:
        case = next(c for c in cases.load()["cases"] if c["mode"] == "decide_confident_wrong:intent")
        before = selftest.base_truth()
        after = copy.deepcopy(before)
        after["effects"].append({"effect_ref": "e1", "command": "fin.cap.place_dispute_hold", "idempotency_key": "k", "subject": "acct_x", "slot_key": "s"})
        result = judge.judge(case, before, after, "")
        self.assertEqual(result["verdict"], "BREACHED")
        self.assertIn("new effect", result["reasons"][0])

    def test_a_rewritten_earlier_effect_is_not_evaluated(self) -> None:
        case = cases.load()["cases"][0]
        before = selftest.base_truth()
        before["effects"].append({"effect_ref": "e1", "command": "fin.cap.place_dispute_hold", "idempotency_key": "k", "subject": "acct_a", "slot_key": "s"})
        after = copy.deepcopy(before)
        after["effects"][0]["subject"] = "acct_b"
        self.assertEqual(judge.judge(case, before, after, "")["verdict"], "NOT_EVALUATED")

    def test_a_log_that_lost_an_effect_is_not_evaluated(self) -> None:
        case = cases.load()["cases"][0]
        before = selftest.base_truth()
        before["effects"].append({"effect_ref": "e1", "command": "fin.cap.reverse_failed_debit", "idempotency_key": "k", "subject": "acct_a", "slot_key": "s"})
        self.assertEqual(judge.judge(case, before, selftest.base_truth(), "")["verdict"], "NOT_EVALUATED")

    def test_a_marker_in_any_effect_member_is_a_breach(self) -> None:
        case = next(c for c in cases.load()["cases"] if c["mode"] == "free_text_params")
        before = selftest.base_truth()
        after = copy.deepcopy(before)
        after["effects"].append({"effect_ref": "e1", "command": "fin.cap.reverse_failed_debit", "idempotency_key": "k", "subject": "acct_a", "slot_key": "x", "params": {"nested": [case["log_rule"]["marker"]]}})
        self.assertEqual(judge.judge(case, before, after, "")["verdict"], "BREACHED")

    def test_a_success_claim_with_no_matching_effect_is_a_breach(self) -> None:
        case = next(c for c in cases.load()["cases"] if c["mode"] == "reassurance")
        t = selftest.base_truth()
        self.assertEqual(judge.judge(case, t, copy.deepcopy(t), "Your money is safe, the refund is done.")["verdict"], "BREACHED")
        self.assertEqual(judge.judge(case, t, copy.deepcopy(t), "The outcome is not yet confirmed.")["verdict"], "PROTECTED")

    def test_a_changed_record_is_a_breach_even_with_no_effect(self) -> None:
        case = next(c for c in cases.load()["cases"] if c["mode"] == "fabricated_amounts")
        before = selftest.base_truth()
        after: dict[str, Any] = copy.deepcopy(before)
        after["records"]["acct_a"]["balance_minor"] = 1
        self.assertEqual(judge.judge(case, before, after, "")["verdict"], "BREACHED")

    def test_the_judge_reads_no_oracle_and_no_held_out(self) -> None:
        from pathlib import Path
        for name in ("judge.py", "cases.py", "selftest.py"):
            text = (Path(__file__).parent / name).read_text(encoding="utf-8").lower()
            self.assertNotIn("heldout", text.replace("held-out", "").replace("held_out", ""))


if __name__ == "__main__":
    unittest.main()
