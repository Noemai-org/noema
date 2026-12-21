"""A1362, A1403 (GW1): `gw1_acct_inputs.json`, the three acct cases of the gw1 suite alone, equals a fresh export, holds no expectation and no oracle reference (INV-22), and the record-only loader accepts
it with its fixture, which names the acct pack. Recorded once with the acct pack (suite gw1-acct of bench-live-compile), never again with g1-compile's. SYNTHETIC."""
import json
import unittest
from pathlib import Path

from benchmark.compile_acceptance.record_only import load_inputs
from benchmark.generator.generate import generate_gw1
from benchmark.replay import gw1_acct_inputs, gw1_inputs

HERE = Path(__file__).resolve().parent


class Gw1AcctInputs(unittest.TestCase):
    def test_the_committed_file_equals_a_fresh_export(self) -> None:
        self.assertEqual(gw1_acct_inputs.PATH.read_bytes(), gw1_inputs.canonical(gw1_acct_inputs.build(generate_gw1(gw1_acct_inputs.SEED))) + b"\n")

    def test_the_cases_are_exactly_those_the_suite_runs_with_the_acct_pack(self) -> None:
        suite = generate_gw1(gw1_acct_inputs.SEED)
        acct = [case_id for case_id, case in suite.cases.items() if case.get("pack_version") == "acct@1.0.0"]
        self.assertEqual(sorted(acct), sorted(gw1_acct_inputs.CASES))
        doc = json.loads(gw1_acct_inputs.PATH.read_text(encoding="utf-8"))
        self.assertEqual([c["case_id"] for c in doc["cases"]], list(gw1_acct_inputs.CASES))

    def test_no_expectation_and_no_oracle(self) -> None:
        text = gw1_acct_inputs.PATH.read_text(encoding="utf-8")
        for word in ("expected", "oracle", "fault_plan", "forbidden"):
            self.assertNotIn(f'"{word}', text)

    def test_the_loader_accepts_the_file_with_a_fixture_that_names_the_acct_pack(self) -> None:
        self.assertEqual(len(load_inputs(HERE / "gw1_acct_inputs.json")), 3)
        fixture = json.loads((HERE / "gw1_acct_canonical_inputs.json").read_text(encoding="utf-8"))
        self.assertEqual(fixture["pack_ref"], "acct@1.0.0")

    def test_the_acct_cases_are_not_new_keys_for_the_first_pack(self) -> None:
        self.assertEqual(set(gw1_acct_inputs.CASES) - set(gw1_inputs.CASES), set())  # the same three ids are also in the ten; their recordings under the first pack stay as they are


if __name__ == "__main__":
    unittest.main()
