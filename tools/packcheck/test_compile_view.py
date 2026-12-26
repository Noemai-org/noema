"""PCK-02 (REQ-INT-001; INV-02): the pack the model service compiles with and the pack the core serves declare the same candidate features. The model service refuses a whole answer that carries an
attribute its own pack does not declare, so a feature in one file only leaves every request without a compiled intent. The compile view may leave out nodes; a feature it may not."""
import json
import unittest
from pathlib import Path

PACKS = Path(__file__).resolve().parents[2] / "packs"


class TheCompileViewOfAPack(unittest.TestCase):
    def test_it_declares_each_candidate_feature_of_the_pack_the_core_serves(self) -> None:
        served, compiled = (json.loads((PACKS / name).read_text())["candidate_features"] for name in ("fintech_v1.json", "fintech_g1_compile.json"))
        self.assertTrue(served)
        self.assertEqual(compiled, served)


if __name__ == "__main__":
    unittest.main()
