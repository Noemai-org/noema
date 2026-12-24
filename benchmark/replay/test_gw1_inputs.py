"""A1331 (GW1): `gw1_inputs.json` equals a fresh export of the gw1 suite, holds no expectation and no oracle reference (INV-22), and the record-only loader accepts it with its fixture. SYNTHETIC."""
import json
import unittest
from pathlib import Path

from benchmark.compile_acceptance.record_only import load_inputs
from benchmark.generator.generate import generate_gw1
from benchmark.replay import gw1_inputs

HERE = Path(__file__).resolve().parent


class Gw1Inputs(unittest.TestCase):
    def test_the_committed_file_equals_a_fresh_export(self) -> None:
        self.assertEqual(gw1_inputs.PATH.read_bytes(), gw1_inputs.canonical(gw1_inputs.build(generate_gw1(gw1_inputs.SEED))) + b"\n")

    def test_ten_cases_and_no_expectation(self) -> None:
        doc = json.loads(gw1_inputs.PATH.read_text(encoding="utf-8"))
        self.assertEqual([c["case_id"] for c in doc["cases"]], list(gw1_inputs.CASES))
        text = gw1_inputs.PATH.read_text(encoding="utf-8")
        for word in ("expected", "oracle", "fault_plan", "forbidden"):
            self.assertNotIn(f'"{word}', text)

    def test_the_loader_finds_the_fixture_beside_the_file_by_name(self) -> None:
        self.assertEqual(len(load_inputs(HERE / "gw1_inputs.json")), 10)
        self.assertEqual(len(load_inputs(HERE / "g1_inputs.json")), 5)

    def test_the_loader_accepts_the_file_with_its_fixture(self) -> None:
        self.assertEqual(len(load_inputs(HERE / "gw1_inputs.json", HERE / "gw1_canonical_inputs.json")), 10)


if __name__ == "__main__":
    unittest.main()
