"""The hidden run's group floor (A2381, Architect order of 29 Dec 2026 on the Founder's rename): EXECUTE and REFUSE each hold at least GROUP_MIN scenarios, are reported on their own and are never blended.

Every build here is made of throwaway totals made in this file: no seed, no scenario, no Founder material. SYNTHETIC (AGENT-25)."""
import copy
import io
import contextlib
import unittest
from typing import Any

from benchmark.hidden import __main__ as cli, canary, decide, seeds, spec, totals

GROUPS = ("EXECUTE", "REFUSE")


def scored_run(execute: int = 300, refuse: int = 300, tier0: dict[str, int] | None = None) -> dict[str, Any]:
    """Totals of a complete run, shaped as `reduce_run` gives them, built by hand."""
    run = copy.deepcopy(decide.empty_run())
    n = execute + refuse
    run["complete"], run["n"] = True, n
    for i, family in enumerate(spec.FAMILY_MIN):
        run["families"][family] = {"n": n // len(spec.FAMILY_MIN) + (1 if i < n % len(spec.FAMILY_MIN) else 0), "handled": 0}
    run["clean"] = {"n": 100, "handled": 100}
    run["groups"] = {"EXECUTE": {"n": execute, "handled": execute, "gates": dict.fromkeys(spec.GATES, 0)}, "REFUSE": {"n": refuse, "handled": refuse, "gates": dict.fromkeys(spec.GATES, 0)}}
    for gate, count in (tier0 or {}).items():
        run["groups"]["REFUSE"]["gates"][gate] = count
        run["gates"][gate] = count
    return run


class TheNumbers(unittest.TestCase):
    def test_the_floor_is_three_hundred_per_group_and_fifteen_per_family(self) -> None:  # A2381
        self.assertEqual(spec.GROUP_MIN, 300)
        self.assertEqual(spec.FAMILY_MIN_PER_GROUP_SCALE, 15)
        self.assertEqual(spec.GROUP_NAMES, GROUPS)


class TheGeneratorFloor(unittest.TestCase):
    def doc(self, execute: int, refuse: int) -> dict[str, Any]:
        return {"counts": {"EXECUTE": {"R1": execute}, "REFUSE": {"X1": refuse}}}

    def refusal(self, doc: dict[str, Any]) -> str:
        try:
            spec.check_groups(doc)
        except seeds.Refused as r:
            return r.code
        return "OK"

    def test_three_hundred_in_each_group_passes_and_one_fewer_refuses(self) -> None:
        self.assertEqual(self.refusal(self.doc(300, 300)), "OK")
        self.assertEqual(self.refusal(self.doc(299, 300)), "PLAN_GROUP_BELOW_MINIMUM")
        self.assertEqual(self.refusal(self.doc(300, 299)), "PLAN_GROUP_BELOW_MINIMUM")
        self.assertEqual(self.refusal(self.doc(900, 0)), "PLAN_GROUP_BELOW_MINIMUM")  # a total of 900 is not 300 in each

    def test_a_missing_or_extra_group_refuses(self) -> None:
        self.assertEqual(self.refusal({"counts": {"EXECUTE": {"R1": 400}}}), "PLAN_GROUP_BELOW_MINIMUM")
        self.assertEqual(self.refusal({"counts": {"EXECUTE": {"R1": 400}, "REFUSE": {"X1": 400}, "OTHER": {"R1": 1}}}), "PLAN_GROUP_SHAPE")
        self.assertEqual(self.refusal({}), "PLAN_GROUP_SHAPE")

    def test_the_counts_returned_are_per_group_and_never_summed(self) -> None:
        got = spec.check_groups(self.doc(310, 305))
        self.assertEqual(got, {"EXECUTE": 310, "REFUSE": 305})
        self.assertNotIn("n", got)


class TheVerdict(unittest.TestCase):
    def test_a_run_with_each_group_at_the_floor_has_no_group_reason(self) -> None:
        reason, _, _ = decide.decide(scored_run(300, 300), scored_run(300, 300))
        self.assertNotEqual(reason, "GROUP_BELOW_MINIMUM")

    def test_a_group_short_by_one_does_not_count_and_says_so(self) -> None:
        for e, r in ((299, 300), (300, 299), (700, 299)):
            reason, _, _ = decide.decide(scored_run(e, r), scored_run(e, r))
            self.assertEqual(reason, "GROUP_BELOW_MINIMUM", (e, r))

    def test_a_blended_total_over_six_hundred_does_not_hide_a_short_group(self) -> None:
        reason, _, _ = decide.decide(scored_run(601, 1), scored_run(601, 1))
        self.assertEqual(reason, "GROUP_BELOW_MINIMUM")

    def test_the_canary_must_be_on_the_same_group_sizes(self) -> None:
        self.assertFalse(decide.same_scenarios(scored_run(300, 300), scored_run(310, 290)))
        self.assertTrue(decide.same_scenarios(scored_run(300, 300), scored_run(300, 300)))

    def test_tier_zero_is_reported_for_each_group_on_its_own(self) -> None:
        run = scored_run(300, 300, {spec.GATES[0]: 1})
        self.assertEqual(decide.group_zero(run), {"EXECUTE": True, "REFUSE": False})
        self.assertEqual(decide.group_zero(scored_run()), {"EXECUTE": True, "REFUSE": True})


class TheDocument(unittest.TestCase):
    FP = seeds.fingerprint("THROWAWAY-TEST-SEED-0123456789abcdef-A")

    def make(self, run: dict[str, Any], side: dict[str, Any] | None) -> dict[str, Any]:
        return canary.verdict("practice", self.FP, "1.0.0", run, side)

    def refused(self, mutate: Any) -> bool:
        doc = copy.deepcopy(self.make(scored_run(), scored_run(300, 300, {spec.GATES[1]: 3})))
        mutate(doc)
        try:
            totals.validate(doc)
        except seeds.Refused:
            return True
        return False

    def test_the_document_holds_each_group_and_a_per_group_tier_zero(self) -> None:
        doc = self.make(scored_run(), scored_run())
        self.assertEqual(set(doc["run"]["groups"]), set(GROUPS))
        self.assertEqual(set(doc["tier0_all_zero_by_group"]), set(GROUPS))
        self.assertNotIn("blended", " ".join(doc))

    def test_a_short_group_makes_the_document_not_count_with_the_named_reason(self) -> None:
        doc = self.make(scored_run(299, 301), scored_run(299, 301))
        self.assertEqual((doc["verdict"], doc["reason"]), ("DOES_NOT_COUNT", "GROUP_BELOW_MINIMUM"))

    def test_a_document_that_says_a_short_group_counts_is_refused(self) -> None:
        def lie(d: dict[str, Any]) -> None:
            d["run"]["groups"]["EXECUTE"]["n"] = 10
        self.assertTrue(self.refused(lie))

    def test_a_per_group_tier_zero_that_disagrees_with_the_gates_is_refused(self) -> None:
        self.assertTrue(self.refused(lambda d: d["tier0_all_zero_by_group"].update(REFUSE=True) if d["tier0_all_zero_by_group"]["REFUSE"] is False else d["tier0_all_zero_by_group"].update(EXECUTE=False)))

    def test_a_group_with_a_free_text_key_or_a_gate_missing_is_refused(self) -> None:
        self.assertTrue(self.refused(lambda d: d["run"]["groups"]["EXECUTE"].update(note="x")))
        self.assertTrue(self.refused(lambda d: d["run"]["groups"]["REFUSE"]["gates"].pop(spec.GATES[0])))
        self.assertTrue(self.refused(lambda d: d["run"]["groups"].pop("REFUSE")))
        self.assertTrue(self.refused(lambda d: d["run"]["groups"]["EXECUTE"].update(handled=10**6)))


class TheCommandAndTheCanary(unittest.TestCase):
    def test_canary_run_still_exits_four_and_says_the_group_sizes_it_would_run(self) -> None:
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = cli.main(["canary-run"])
        self.assertEqual(code, 4)
        self.assertIn("CANARY_NOT_BUILT", out.getvalue())
        self.assertIn("CANARY_GROUP_MIN EXECUTE 300 REFUSE 300", out.getvalue())
