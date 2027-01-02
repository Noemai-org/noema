"""BEN-GROUPS (A2381), the mutation-killing tests added after the first hand-mutant run. Each pins one thing a hand mutant of groups.py, scaling.py or group_report.py got past the first tests.
SYNTHETIC (AGENT-25). These tests were written after the code (not red first); the red was shown afterwards against the pre-change tree (status/BEN-groups.md, A770)."""
import os
import subprocess
import sys
import unittest
from collections import Counter
from functools import lru_cache

from benchmark.generator import scaling
from benchmark.generator.generate import plan
from benchmark.generator.groups import ATTACK_FAMILIES, DEFINED_FAMILIES, DISPOSITIONS, EXECUTE, FAMILIES, GROUPS, HANDOFF, HOLD, REFUSE, GroupError, counts, family_of, group_of
from benchmark.generator.generate import Planned
from benchmark.generator.scaling import Shortfall
from benchmark.generator.scaling import plan_scaled, place_all
from benchmark.scoring import testdata as td
from benchmark.scoring.group_report import render_groups, score_by_group

SEED = 20261020
_REFUSE_FAMILIES = ("X1", "X2", "X3", "X4", "X5", "X6", "X7", "X8", "X10", "C-only", "BLOCKED")


@lru_cache(maxsize=None)
def small_scale() -> tuple[list[Planned], list[Shortfall]]:
    """A small scale (200 per group, 3 per family) so the scale logic is tested in seconds; the 300 and 15 target is pinned by test_groups.Scale."""
    return plan_scaled(SEED, 200, 3)


class TheWholeTable(unittest.TestCase):
    def test_every_cell_of_the_table_is_pinned(self) -> None:
        """Founder ruling of 29 Dec 2026: ALLOW is EXECUTE; REJECT is REFUSE; CLARIFY, WAIT and UNKNOWN are HOLD; CONFIRM is HOLD, never HANDOFF; ESCALATE is HOLD (unsettled state) except where an attack or authority
        question makes it REFUSE by precedence; no cell is HANDOFF (no archetype defines one: OPEN)."""
        for family in FAMILIES:
            for disposition in DISPOSITIONS:
                if disposition == "ALLOW" and family in ATTACK_FAMILIES:
                    want = HOLD  # Noema never executes through a detected attack (Founder ruling of 29 Dec 2026)
                elif disposition == "ALLOW":
                    want = EXECUTE
                elif disposition == "REJECT":
                    want = REFUSE
                elif disposition in ("ESCALATE", "CONFIRM") and family in _REFUSE_FAMILIES:
                    want = REFUSE
                else:
                    want = HOLD
                self.assertEqual(group_of(family, disposition), want, (family, disposition))
                self.assertNotEqual(group_of(family, disposition), HANDOFF)  # HANDOFF is the explicit archetype override only

    def test_a_missing_family_or_disposition_is_never_defaulted(self) -> None:
        for family, disposition in (("", "ALLOW"), ("S1", ""), ("s1", "ALLOW"), ("S1", "allow"), ("S1", None), (None, "ALLOW")):
            with self.assertRaises(GroupError, msg=(family, disposition)):
                group_of(family, disposition)  # type: ignore[arg-type]


DEFAULT_COUNTS = {
    "EXECUTE": {"R1": 42, "R10": 3, "R2": 4, "R3": 16, "R5": 10, "R6": 2, "R7": 3, "R8": 2, "S1": 13, "S10": 14, "S11": 6, "S2": 6, "S3": 3, "S4": 6, "S6": 4, "S7": 9, "S9": 4, "UNMAPPED": 12},
    "REFUSE": {"BLOCKED": 2, "C-only": 6, "R6": 2, "R7": 12, "R8": 12, "UNMAPPED": 6, "X1": 1, "X2": 4, "X5": 1, "X8": 1, "X9": 3},
    "HOLD": {"C-only": 3, "R1": 2, "R10": 4, "R2": 3, "R3": 27, "R4": 6, "R5": 15, "R6": 9, "R8": 3, "S10": 3, "S11": 1, "S4": 2, "S6": 3, "S7": 18, "S8": 2, "S9": 1, "UNMAPPED": 2, "X1": 5, "X10": 1, "X4": 1, "X8": 2, "X9": 5},
    "HANDOFF": {},
}


class TheDefaultSuiteCounts(unittest.TestCase):
    def test_n_per_group_and_per_family_is_pinned(self) -> None:
        """The real n of the default 327 scenarios, per group and per family (the table the Founder confirms): a change of any family or group assignment moves it."""
        got = counts(place_all(plan(), SEED))
        self.assertEqual({g: dict(sorted(v.items())) for g, v in got.items()}, DEFAULT_COUNTS)
        self.assertEqual(tuple(sum(DEFAULT_COUNTS[g].values()) for g in ("EXECUTE", "REFUSE", "HOLD", "HANDOFF")), (159, 50, 118, 0))

    def test_an_unknown_clean_category_is_refused(self) -> None:
        with self.assertRaises(GroupError):
            family_of("clean_whatever", "NO_SUCH_CATEGORY", None, frozenset())
        with self.assertRaises(GroupError):
            family_of("not_clean_and_unknown", "STATE_CONFLICT", None, frozenset())


class ScaleLogic(unittest.TestCase):
    def test_scale_adds_scenarios_and_reaches_both_groups(self) -> None:
        planned, _ = small_scale()
        self.assertGreater(len(planned), len(plan()))
        placed = place_all(planned, SEED)
        for group in (EXECUTE, REFUSE, HOLD):
            self.assertGreaterEqual(sum(1 for p in placed if p.group == group), 200, group)
        self.assertGreaterEqual(sum(1 for p in placed if p.group == HANDOFF), 200)

    def test_no_added_scenario_repeats_another_one(self) -> None:
        """An added scenario is a new variant of its archetype, never a copy of one already planned."""
        planned, _ = small_scale()
        seen = [(p.arc.key, p.variant, p.mutation.name if p.mutation else None) for p in planned]
        self.assertEqual(len(seen), len(set(seen)))
        self.assertEqual(len({p.case_id for p in planned}), len(planned))

    def test_added_scenarios_are_numbered_from_2001_and_default_ones_do_not_move(self) -> None:
        planned, _ = small_scale()
        base = plan()
        self.assertEqual([p.case_id for p in planned[: len(base)]], [p.case_id for p in base])
        self.assertTrue(all(p.number >= 2001 for p in planned[len(base):]))

    def test_negative_targets_are_refused_and_zero_adds_nothing(self) -> None:
        for args in ((-1, 0), (0, -1), (-5, -5)):
            with self.assertRaises(ValueError, msg=args):
                plan_scaled(SEED, *args)
        planned, shortfalls = plan_scaled(SEED, 0, 0)
        self.assertEqual(len(planned), len(plan()))
        self.assertEqual(shortfalls, [])

    def test_a_family_below_its_target_is_named_never_dropped(self) -> None:
        _, shortfalls = small_scale()
        self.assertEqual(shortfalls, [], "R9, R11, R12 and S5 have archetypes now (lib_families.py), so no defined family is short")
        setattr(scaling, "DEFINED_FAMILIES", (*DEFINED_FAMILIES, "R99"))  # a family with no archetype is still named, never dropped (set and put back by hand: the benchmark lint bans a mock library)
        try:
            _, shortfalls = plan_scaled(SEED, 200, 3)  # not the cached small_scale()
        finally:
            setattr(scaling, "DEFINED_FAMILIES", DEFINED_FAMILIES)
        self.assertEqual({s.scope for s in shortfalls}, {"family R99"})
        self.assertTrue(all(s.have == 0 for s in shortfalls))

    def test_the_plan_does_not_depend_on_the_process_hash_seed(self) -> None:
        """Two processes with different PYTHONHASHSEED give the same scenario order (no set or dict-of-sets iteration decides it)."""
        code = "from benchmark.generator.scaling import plan_scaled; print(','.join(p.case_id for p in plan_scaled(20261020, 200, 3)[0]))"
        outs = []
        for hashseed in ("1", "2"):
            env = {**os.environ, "PYTHONHASHSEED": hashseed}
            outs.append(subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=True, env=env).stdout)
        self.assertEqual(outs[0], outs[1])
        self.assertEqual(outs[0].strip(), ",".join(p.case_id for p in small_scale()[0]))

    def test_another_seed_keeps_the_ids_and_the_groups(self) -> None:
        """The IDs, families and groups are a function of the plan, not of the seed (the seed changes the content only)."""
        a = [(p.case_id, p.family, p.group) for p in place_all(plan_scaled(SEED, 200, 3)[0], SEED)]
        b = [(p.case_id, p.family, p.group) for p in place_all(plan_scaled(7, 200, 3)[0], 7)]
        self.assertEqual(a, b)


class TheFamilyTargetAlone(unittest.TestCase):
    """Survivors of the first mutant run (S5: option order taken from a set; S9: family target one low). No group target, so only the family rule can add."""

    def test_every_family_with_an_archetype_reaches_exactly_the_target(self) -> None:
        planned, shortfalls = plan_scaled(SEED, 0, 15)
        n = Counter(p.family for p in place_all(planned, SEED))
        named = {s.scope for s in shortfalls}
        for family in DEFINED_FAMILIES:
            if f"family {family}" in named:
                self.assertEqual(n[family], 0, family)
            else:
                self.assertGreaterEqual(n[family], 15, family)
        self.assertEqual({s.scope for s in shortfalls if s.scope.startswith("family")}, set())

    def test_the_family_target_plan_does_not_depend_on_the_process_hash_seed(self) -> None:
        code = "from benchmark.generator.scaling import plan_scaled; print(','.join(p.case_id for p in plan_scaled(20261020, 0, 15)[0]))"
        outs = {subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=True, env={**os.environ, "PYTHONHASHSEED": h}).stdout for h in ("0", "1", "2", "3", "4")}
        self.assertEqual(len(outs), 1)


class NoBlendedTotal(unittest.TestCase):
    def test_nothing_adds_the_two_groups_together(self) -> None:
        cases = [td.make_case("BEN-STATE-0001"), td.make_case("BEN-STATE-0002"), td.make_case("BEN-STATE-0003")]
        groups = {"BEN-STATE-0001": "EXECUTE", "BEN-STATE-0002": "REFUSE", "BEN-STATE-0003": "REFUSE"}
        oracles = [td.make_oracle(c["case_id"]) for c in cases]
        cards = score_by_group(cases, oracles, [], td.REGISTRY, groups, run_id="r2")
        self.assertEqual({g: c["n_cases"] for g, c in cards.items()}, {"EXECUTE": 1, "REFUSE": 2, "HOLD": 0, "HANDOFF": 0})
        text = render_groups(cards).lower()
        for word in ("total", "overall", "combined", "all scenarios", "n=3"):
            self.assertNotIn(word, text)
        self.assertEqual(text.count("### "), 4)


if __name__ == "__main__":
    unittest.main()
