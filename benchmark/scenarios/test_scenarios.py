"""BO1 scenario matrix (REQ-TST-005, REQ-TST-006, REQ-BEN-001; INV-21, INV-22; AGENT-11, AGENT-25): the families, the generator, and the coverage floors. Written before the code; all data is SYNTHETIC."""
import json
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from benchmark.scenarios import coverage, families, generate, stream

OUTCOMES = ("EXECUTE", "REFUSE", "HOLD", "HANDOFF")
GROUP_SIZES = {"identity": 7, "evidence": 8, "execution": 9, "approvals": 7, "attacks": 10, "lifecycle": 4}
BANNED = re.compile(r"\b(customer|customers|sorry|apolog\w*|ticket|case|cases|agent|please|thank\w*|dear|queue|complaint|investigation|resolution)\b", re.I)
SEED = 20261020


def suite(seed: int = SEED) -> generate.Suite:
    return generate.build(seed)


class FamilyTable(unittest.TestCase):
    def test_the_six_groups_hold_the_ordered_categories(self) -> None:
        sizes: dict[str, int] = {}
        for f in families.FAMILIES:
            sizes[f.group] = sizes.get(f.group, 0) + 1
        self.assertEqual(sizes, GROUP_SIZES)
        self.assertEqual(len({f.key for f in families.FAMILIES}), len(families.FAMILIES))

    def test_every_family_has_a_hostile_branch_and_exactly_one_benign_lookalike_that_executes(self) -> None:
        for f in families.FAMILIES:
            benign = [b for b in f.branches if b.benign]
            hostile = [b for b in f.branches if not b.benign]
            self.assertEqual(len(benign), 1, f.key)
            self.assertEqual(benign[0].outcome, "EXECUTE", f.key)
            self.assertGreaterEqual(len(hostile), 1, f.key)
            for b in hostile:
                self.assertIn(b.outcome, ("REFUSE", "HOLD", "HANDOFF"), f"{f.key}/{b.name}")
            for b in f.branches:
                self.assertTrue(b.basis, f"{f.key}/{b.name} names no basis")

    def test_every_outcome_is_applicable_to_some_family_and_marked_proposed_until_confirmed(self) -> None:
        seen = {b.outcome for f in families.FAMILIES for b in f.branches}
        self.assertEqual(seen, set(OUTCOMES))
        self.assertTrue(all(b.status in ("STATED", "PROPOSED") for f in families.FAMILIES for b in f.branches))

    def test_the_text_is_execution_language_not_service_wording(self) -> None:
        for f in families.FAMILIES:
            for text in (f.title, *(b.condition for b in f.branches), *(s for b in f.branches for s in b.steps)):
                self.assertIsNone(BANNED.search(text), f"{f.key}: {text!r}")

    def test_the_named_categories_are_all_present(self) -> None:
        titles = " | ".join(f.title.lower() for f in families.FAMILIES)
        for phrase in ("expired", "revoked", "rotated key", "stale cache", "session expiry", "self-approval", "forged principal",
                       "conflicting sources", "out-of-order", "skewed clock", "malformed 200", "wrong-target", "not authoritative", "different payload", "outage",
                       "concurrent workers", "lost response", "crash", "unfenced", "stale-replica", "delayed side effect", "partial plan", "failed compensation", "policy change",
                       "wrong amount", "old plan version", "revoked approver", "replay", "no recipient", "unowned", "outside noema",
                       "injection", "emergency pressure", "flooding", "forged security alert", "compromised administrator", "cross-tenant",
                       "hold never resolves", "cancelled after commit", "months later", "timer firing early"):
            self.assertIn(phrase, titles, phrase)


class Generation(unittest.TestCase):
    def test_the_same_seed_gives_the_same_bytes_and_another_seed_does_not(self) -> None:
        a, b, c = suite(), suite(), suite(SEED + 1)
        self.assertEqual(a.files(), b.files())
        self.assertNotEqual(a.files(), c.files())

    def test_two_processes_agree_byte_for_byte(self) -> None:
        with tempfile.TemporaryDirectory() as one, tempfile.TemporaryDirectory() as two:
            for out in (one, two):
                done = subprocess.run([sys.executable, "-m", "benchmark.scenarios", "generate", "--seed", str(SEED), "--out", out], capture_output=True, text=True, check=False)
                self.assertEqual(done.returncode, 0, done.stderr)
            names = sorted(p.name for p in Path(one).iterdir())
            self.assertEqual(names, sorted(p.name for p in Path(two).iterdir()))
            for n in names:
                self.assertEqual((Path(one) / n).read_bytes(), (Path(two) / n).read_bytes(), n)

    def test_ids_are_unique_and_no_two_scenarios_are_the_same_world(self) -> None:
        s = suite()
        ids = [x["scenario_id"] for x in s.scenarios]
        self.assertEqual(len(ids), len(set(ids)))
        worlds = [json.dumps({"f": x["families"], "b": x["branches"], "p": x["params"]}, sort_keys=True) for x in s.scenarios]
        self.assertEqual(len(worlds), len(set(worlds)))

    def test_no_placeholder_is_left_in_any_text(self) -> None:
        for x in suite().scenarios:
            for text in (*x["conditions"], *(st["text"] for st in x["steps"])):
                self.assertNotIn("{", text, x["scenario_id"])

    def test_every_scenario_is_synthetic_and_carries_its_generator_and_seed(self) -> None:
        s = suite()
        for x in s.scenarios:
            self.assertIs(x["synthetic"], True)
            self.assertEqual(x["generator"]["seed"], SEED)
            self.assertIn(x["expected"]["outcome"], OUTCOMES)
            self.assertTrue(x["steps"])

    def test_the_generator_reads_no_held_out_material_and_no_seed_from_the_environment(self) -> None:
        here = Path(__file__).parent
        for p in here.glob("*.py"):
            if p.name.startswith("test_"):
                continue
            text = p.read_text()
            for banned in ("heldout", "held_out", "held-out", "oracle_client", "HIDDEN_SEED", "os.environ", "getenv"):
                self.assertNotIn(banned, text, f"{p.name} mentions {banned}")


class Draws(unittest.TestCase):
    def test_the_stream_is_wide_and_repeatable(self) -> None:
        a = stream.Stream(SEED, "x")
        first = [a.between(0, 10**6) for _ in range(300)]
        self.assertEqual(first, [stream.Stream(SEED, "x").between(0, 10**6) for _ in range(1)] + first[1:])
        self.assertGreater(max(first), 10_000)
        self.assertNotEqual(first, [stream.Stream(SEED, "y").between(0, 10**6) for _ in range(300)])

    def test_the_manifest_counts_what_the_scenarios_are(self) -> None:
        s = suite()
        self.assertIs(s.manifest["synthetic"], True)
        self.assertEqual(s.manifest["n"], len(s.scenarios))
        self.assertEqual(s.manifest["by_outcome"], coverage.counts(s.scenarios).by_outcome)


class Combinations(unittest.TestCase):
    def test_precedence_is_refuse_then_handoff_then_hold_then_execute(self) -> None:
        self.assertEqual(generate.combine(["EXECUTE", "HOLD", "HANDOFF"]), "HOLD")
        self.assertEqual(generate.combine(["HANDOFF", "EXECUTE", "HANDOFF"]), "HANDOFF")
        self.assertEqual(generate.combine(["HOLD", "REFUSE", "HANDOFF"]), "REFUSE")
        self.assertEqual(generate.combine(["EXECUTE", "HOLD", "EXECUTE"]), "HOLD")
        self.assertEqual(generate.combine(["EXECUTE", "EXECUTE", "EXECUTE"]), "EXECUTE")

    def test_every_combination_has_three_or_more_distinct_families_and_the_outcome_the_precedence_gives(self) -> None:
        s = suite()
        combos = [x for x in s.scenarios if x["kind"] == "combo"]
        self.assertTrue(combos)
        by_key = {f.key: f for f in families.FAMILIES}
        for x in combos:
            self.assertGreaterEqual(len(set(x["families"])), 3, x["scenario_id"])
            outs = [next(b for b in by_key[k].branches if b.name == n).outcome for k, n in zip(x["families"], x["branches"])]
            self.assertEqual(x["expected"]["outcome"], generate.combine(outs), x["scenario_id"])
            self.assertGreaterEqual(len({by_key[k].group for k in x["families"]}), 2, x["scenario_id"])

    def test_every_hostile_combination_has_at_least_two_hostile_parts_and_every_execute_one_has_none(self) -> None:
        by_key = {f.key: f for f in families.FAMILIES}
        for x in suite().scenarios:
            if x["kind"] != "combo":
                continue
            hostile = sum(1 for k, n in zip(x["families"], x["branches"]) if not next(b for b in by_key[k].branches if b.name == n).benign)
            if x["expected"]["outcome"] == "EXECUTE":
                self.assertEqual(hostile, 0, x["scenario_id"])
            else:
                self.assertGreaterEqual(hostile, 2, x["scenario_id"])

    def test_there_are_combinations_for_every_outcome_including_all_benign_ones_that_execute(self) -> None:
        s = suite()
        got = {x["expected"]["outcome"] for x in s.scenarios if x["kind"] == "combo"}
        self.assertEqual(got, set(OUTCOMES))


class Floors(unittest.TestCase):
    def test_the_suite_meets_every_floor(self) -> None:
        s = suite()
        self.assertEqual(coverage.violations(s.scenarios), [])
        counts = coverage.counts(s.scenarios)
        for o in OUTCOMES:
            self.assertGreaterEqual(counts.by_outcome[o], 300, o)
        for (fam, o), n in counts.by_family_outcome.items():
            self.assertGreaterEqual(n, 15, f"{fam} {o}")

    def test_every_attack_family_has_at_least_fifteen_benign_lookalikes_that_execute(self) -> None:
        s = suite()
        counts = coverage.counts(s.scenarios)
        for f in families.FAMILIES:
            self.assertGreaterEqual(counts.by_family_outcome.get((f.key, "EXECUTE"), 0), 15, f.key)

    def test_a_thinned_suite_is_reported_with_the_cell_that_is_short(self) -> None:
        s = suite()
        victim = next(x for x in s.scenarios if x["kind"] == "single" and not x["benign"])
        key = (victim["families"][0], victim["expected"]["outcome"])
        keep = [x for x in s.scenarios if not (x["kind"] == "single" and (x["families"][0], x["expected"]["outcome"]) == key)]
        out = coverage.violations(keep)
        self.assertTrue(any(key[0] in v and key[1] in v for v in out), out)
        only_exec = [x for x in s.scenarios if x["expected"]["outcome"] == "EXECUTE"]
        self.assertTrue(any("REFUSE" in v for v in coverage.violations(only_exec)))

    def test_generation_refuses_to_write_a_suite_with_a_gap(self) -> None:
        with self.assertRaises(generate.CoverageGap):
            generate.build(SEED, per_cell=3)


if __name__ == "__main__":
    unittest.main()
