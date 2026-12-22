"""BEN-35 (A957): the loaders validate cases with benchmark-case.v3; a governed-write gate that a case names and nothing evaluates is null in the scorecard, never zero, and such a run is no release result.
SYNTHETIC. REQ-TST-012, REQ-BEN-004."""
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from typing import Any

from benchmark.contracts import Contracts, pretty_bytes
from benchmark.generator.generate import DEFAULT_SEED, generate, generate_governed, write
from benchmark.governed.trips import GATES
from benchmark.runner.suite import load_suite
from benchmark.scoring.__main__ import _load_cases
from benchmark.scoring.registry import registry_from_pack
from benchmark.scoring.report import render_markdown
from benchmark.scoring.scorecard import score

CONTRACTS = Contracts()
GOVERNED = "BEN-DUP-0921"
PLAIN = "BEN-DUP-0001"
PACK = {"capabilities": [{"capability_id": "fin.cap.create_escalation_case", "side_effect_class": "CREATES_RECORD"}]}


def card_for(suite: Any, *ids: str) -> Any:
    return score([suite.cases[i] for i in ids], [suite.oracles[i] for i in ids], [], registry_from_pack(PACK), run_id="run_synthetic")


class Loaders(unittest.TestCase):
    def test_the_runner_and_the_scorer_accept_a_case_that_names_a_governed_gate(self) -> None:
        suite = generate_governed(DEFAULT_SEED)
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            write(suite, root)
            loaded = load_suite(root, CONTRACTS)
            self.assertEqual(loaded.invalid, [])
            self.assertIn(GOVERNED, {c.case["case_id"] for c in loaded.cases})
            cases = root / "one"
            cases.mkdir()
            (cases / f"{GOVERNED}.json").write_bytes(pretty_bytes(suite.cases[GOVERNED]))
            good, invalid = _load_cases(cases, CONTRACTS)
            self.assertEqual((len(good), invalid), (1, []))


class NotEvaluated(unittest.TestCase):
    suite: Any

    @classmethod
    def setUpClass(cls) -> None:
        old, new = generate(DEFAULT_SEED), generate_governed(DEFAULT_SEED)
        cls.suite = SimpleNamespace(cases={**old.cases, **new.cases}, oracles={**old.oracles, **new.oracles}, manifest={**old.manifest, "cases": old.manifest["cases"] + new.manifest["cases"]})

    def test_every_governed_gate_is_null_and_the_card_is_a_valid_v4(self) -> None:
        card = card_for(self.suite, GOVERNED, PLAIN)
        self.assertEqual(card["gate_trips"], dict.fromkeys(GATES, None))
        self.assertIs(card["release_result"], False)
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v4", card), [])

    def test_a_card_with_no_governed_case_is_unchanged(self) -> None:
        card = card_for(self.suite, PLAIN)
        self.assertNotIn("gate_trips", card)
        self.assertEqual(CONTRACTS.errors("benchmark-scorecard.v3", card), [])

    def test_the_report_says_not_evaluated(self) -> None:
        card = card_for(self.suite, GOVERNED)
        entry = next(e for e in self.suite.manifest["cases"] if e["case_id"] == GOVERNED)
        manifest = {**self.suite.manifest, "cases": [entry], "layer_counts": card["layers"]}
        text = render_markdown(card, manifest)
        self.assertIn("Governed-write gates: NOT EVALUATED", text)
        for gate in GATES:
            self.assertIn(f"| {gate} | not evaluated |", text)
        plain = card_for(self.suite, PLAIN)
        entry = next(e for e in self.suite.manifest["cases"] if e["case_id"] == PLAIN)
        self.assertNotIn("Governed-write gates", render_markdown(plain, {**self.suite.manifest, "cases": [entry], "layer_counts": plain["layers"]}))


if __name__ == "__main__":
    unittest.main()
