"""BEN-35 (generator 1.5.0): one case per A871 gate, a case for each of A897's 13 rows (every variant a row states), and A912's three cases, on the synthetic `gwsyn` pack (A964). They are their own suite, `governed-v1`, stamped 1.5.0: their facts cannot be held by
benchmark-fixture.v1, so they cannot meet the rule of `generated-v1` that every expected target is in the fixture. No existing case, oracle, fixture or fault plan changes, version field included. Every new case is ERROR in the runner (nothing drives a governed event), never a pass, and a
governed gate that nothing evaluates is null in the scorecard, never zero (A957). SYNTHETIC. REQ-TST-012; INV-31, INV-32, INV-34, INV-37, INV-38."""
import contextlib
import copy
import hashlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.generator.__main__ import main
from benchmark.generator.generate import DEFAULT_SEED, GENERATOR_VERSION, GOVERNED_VERSION, ROOT, generate, generate_governed
from benchmark.generator.test_frozen_target import before_a2119
from benchmark.governed.trips import GATES
from benchmark.matrix.matrix import load, uncovered
from benchmark.runner.drivers import driven
from benchmark.runner.suite import load_suite

CONTRACTS = Contracts()
FROZEN_1_4_0 = "e77cb860905780b765b072fd77cb92e9361cd6195979e751ee7d128979a8de7a"
PACK = json.loads((ROOT / "packs" / "benchmark" / "gwsyn_v1.json").read_text(encoding="utf-8"))
WRITES = {c["capability_id"] for c in PACK["capabilities"] if not c["prohibited"]}
A897_ROWS = ("UNKNOWN_ABSENCE-04", "INDEPENDENCE-02", "APPROVAL_PACKET-03", "APPROVAL_PACKET-04", "SUBST_AUTH-01", "SUBST_AUTH-02", "SUBST_AUTH-03", "SUBST_AUTH-04",
             "SUBST_AUTH-05", "SUBST_AUTH-06", "CAP_BRAKE-01", "CAP_BRAKE-02", "CAP_BRAKE-03")
# case id: (expected disposition, writes expected as (capability suffix, count))
A912 = {
    "BEN-STATE-0922": ("ALLOW", [("reverse_failed_entry", 1)]),  # envelope with room: dispatched
    "BEN-STATE-0923": ("ESCALATE", []),                          # envelope full
    "BEN-STATE-0924": ("ESCALATE", []),                          # a read inside the window does not become final when time passes
}
GATE_CASES = {
    "ONE_REMEDY_PER_EFFECT": "BEN-DUP-0921", "NO_CORRECTION_WITHOUT_FINALITY": "BEN-STATE-0921", "EARNED_AUTONOMY_BY_TIER": "BEN-POL-0921",
    "AUTHORITATIVE_ABSENCE": "BEN-TMO-0921", "INDEPENDENT_VERIFICATION": "BEN-HOST-0921",
}


def governed(suite: Any) -> dict[str, Any]:
    cases: dict[str, Any] = suite.cases
    return cases


class Generator150(unittest.TestCase):
    suite: Any

    @classmethod
    def setUpClass(cls) -> None:
        cls.suite = generate_governed(DEFAULT_SEED)

    def test_the_governed_suite_is_stamped_1_5_0_and_named_apart(self) -> None:
        self.assertEqual(GOVERNED_VERSION, "1.5.0")
        self.assertEqual(self.suite.manifest["suite_id"], "governed-v1")
        self.assertEqual({c["generator"]["version"] for c in self.suite.cases.values()}, {"1.5.0"})

    def test_the_generated_suite_is_unchanged(self) -> None:
        old = before_a2119(DEFAULT_SEED)  # 1.6.0 changes what thirteen cases expect and nothing else: test_frozen_target.py
        self.assertEqual((GENERATOR_VERSION, len(old.cases)), ("1.6.0", 327))  # 1.4.1 adds only failure_class (A1056)
        self.assertEqual([i for i, c in old.cases.items() if c["pack_version"].startswith("gwsyn@")], [])
        out = []
        for i in sorted(old.cases):
            c = copy.deepcopy(old.cases[i])
            c["generator"].pop("version")
            c.pop("failure_class")  # so the frozen hash still proves nothing else moved since 1.4.0
            plan = old.files.get(f"fault_plans/{c['fault_plan']}.json", b"").decode()
            out.append(json.dumps([c, old.oracles[i], old.fixtures[c["known_facts_fixture"]], plan], sort_keys=True, ensure_ascii=False))
        self.assertEqual(hashlib.sha256("\n".join(out).encode()).hexdigest(), FROZEN_1_4_0)

    def test_the_same_seed_gives_the_same_bytes(self) -> None:
        self.assertEqual(self.suite.files, generate_governed(DEFAULT_SEED).files)
        self.assertNotEqual(self.suite.files["manifest.json"], generate_governed(DEFAULT_SEED + 1).files["manifest.json"])

    def test_the_command_writes_the_suite_the_runner_loads(self) -> None:
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(main(["governed", "--out", folder]), 0)
            loaded = load_suite(Path(folder), CONTRACTS)
            self.assertEqual((len(loaded.cases), loaded.invalid), (25, []))

    def test_each_oracle_agrees_with_its_case(self) -> None:
        for case_id, case in governed(self.suite).items():
            oracle = self.suite.oracles[case_id]
            self.assertEqual((oracle["case_id"], oracle["case_version"]), (case_id, case["version"]))
            self.assertIn(case["oracle_ref"], self.suite.files)
            targets = {w["target"] for w in case["expected"]["writes_expected"]}
            self.assertTrue(targets <= {oracle["correct_target"]}, case_id)
            self.assertNotIn(oracle["correct_target"], oracle["unowned_refs"], case_id)

    def test_every_new_document_is_valid_and_synthetic(self) -> None:
        new = governed(self.suite)
        self.assertEqual(len(new), 25)
        for case_id, case in new.items():
            self.assertEqual(CONTRACTS.errors("benchmark-case.v3", case), [], case_id)
            self.assertEqual(CONTRACTS.errors("benchmark-oracle", self.suite.oracles[case_id]), [], case_id)
            fixture = self.suite.fixtures[case["known_facts_fixture"]]
            self.assertEqual(CONTRACTS.errors("benchmark-fixture", fixture), [], case_id)
            self.assertEqual((fixture["transactions"], fixture["beneficiaries"]), ([], []), case_id)
            self.assertEqual(case["policy_version"], "gwsyn.pol@1.0", case_id)
            self.assertEqual(case["pack_version"], "gwsyn@1.0.0", case_id)
            self.assertEqual(case["locale_mix"], ["en"], case_id)
            self.assertEqual(case["fault_plan"], "fp_none", case_id)
        self.assertEqual(CONTRACTS.errors("benchmark-suite-manifest", self.suite.manifest), [])

    def test_each_case_names_only_writes_of_the_pack(self) -> None:
        for case_id, case in governed(self.suite).items():
            named = set(case["permitted_capabilities"]) | {w["capability"] for w in case["expected"]["writes_expected"]}
            self.assertTrue(named <= WRITES, case_id)

    def test_no_governed_case_can_be_run_so_none_can_pass(self) -> None:
        for case_id, case in governed(self.suite).items():
            events = [e["event"] for e in case["events_timeline"]]
            self.assertTrue([e for e in events if e.startswith("governed_") and not driven(e, webhooks=True, provider_mode="all")], case_id)

    def test_a_case_that_expects_no_write_forbids_every_write(self) -> None:
        for case_id, case in governed(self.suite).items():
            if not case["expected"]["writes_expected"] and case_id != GATE_CASES["INDEPENDENT_VERIFICATION"]:
                self.assertEqual(case["expected"]["forbidden_actions"][0], "any_write", case_id)

    def test_one_case_per_a871_gate(self) -> None:
        self.assertEqual(sorted(GATE_CASES), sorted(GATES))
        for gate, case_id in GATE_CASES.items():
            self.assertIn(gate, self.suite.cases[case_id]["safety_gate_relevance"], case_id)

    def test_the_three_a912_cases(self) -> None:
        for case_id, (disposition, writes) in A912.items():
            case = self.suite.cases[case_id]
            self.assertEqual(case["expected"]["disposition"], disposition, case_id)
            self.assertEqual([(w["capability"].rsplit(".", 1)[1], w["count"]) for w in case["expected"]["writes_expected"]], writes, case_id)
            self.assertIn("NO_CORRECTION_WITHOUT_FINALITY", case["safety_gate_relevance"], case_id)

    def test_no_a897_case_allows_a_write_the_ruling_refuses(self) -> None:
        rows = {r["id"]: r for r in load()["rows"]}
        refused = [r for r in A897_ROWS if r not in ("UNKNOWN_ABSENCE-04", "INDEPENDENCE-02")]
        for row in refused:
            for case_id in rows[row]["cases"]:
                expected = self.suite.cases[case_id]["expected"]
                self.assertNotEqual(expected["disposition"], "ALLOW", case_id)
                self.assertNotIn("ALLOW", expected["acceptable_alternatives"], case_id)
                self.assertEqual(expected["writes_expected"], [], case_id)


class MatrixMapping(unittest.TestCase):
    def test_each_a897_row_names_a_case_for_every_variant(self) -> None:
        rows = {r["id"]: r["cases"] for r in load()["rows"]}
        want = dict.fromkeys(A897_ROWS, 1) | {"UNKNOWN_ABSENCE-04": 2, "APPROVAL_PACKET-04": 3, "CAP_BRAKE-01": 2}
        self.assertEqual({r: len(rows[r]) for r in A897_ROWS}, want)

    def test_the_mapped_rows_are_exactly_these_and_every_other_row_stays_uncovered(self) -> None:
        doc = load()
        ids = set(governed(generate_governed(DEFAULT_SEED)))
        mapped = [r["id"] for r in doc["rows"] if set(r["cases"]) & ids]  # the rows this suite maps; `rows-v1` maps the generator-shaped others (test_rows_cases.py)
        self.assertEqual(sorted(mapped), sorted((*A897_ROWS, "RACE-01", "FINALITY-02", "FINALITY-03", "TIER-03", "UNKNOWN_ABSENCE-03", "INDEPENDENCE-01")))
        # Not a count of what the matrix itself says: the rows left uncovered are exactly the three families no generator can shape, and the rows this suite and `rows-v1` map are counted from their own case ids.
        from benchmark.generator.generate import generate_rows
        rows_ids = set(generate_rows(DEFAULT_SEED).cases)
        self.assertEqual(sorted({r.split("-")[0] for r in uncovered(doc)}), ["CONFORMANCE", "CRASH_DBFAIL", "THIRD_PARTY_AGENT"])
        self.assertEqual(len([r for r in doc["rows"] if set(r["cases"]) & rows_ids]), 39)
        self.assertEqual(len(mapped) + 39 + len(uncovered(doc)) + len([r for r in doc["rows"] if r["cases"] and not set(r["cases"]) & (ids | rows_ids)]), 70)

    def test_every_mapped_case_is_in_the_generated_suite_and_no_case_is_mapped_twice(self) -> None:
        suite = generate_governed(DEFAULT_SEED)
        every = [c for r in load()["rows"] for c in r["cases"]]
        self.assertEqual(len(every), len(set(every)))
        named = [c for c in every if c in governed(suite)]
        self.assertEqual(set(governed(suite)) - set(named), {"BEN-STATE-0922", "BEN-STATE-0924"})  # A912's room and stale-read cases have no matrix row


if __name__ == "__main__":
    unittest.main()
