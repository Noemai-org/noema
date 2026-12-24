"""CON-13 (REQ-OPS-006; INV-34; A884): the tier rule of the Python kit and the tier rule of the Go conformance suite (services/core/platform/connectorsdk/conformance, TierOf) read one vector file, so the two
implementations of the rule cannot drift apart. SYNTHETIC."""
import json
import unittest
from pathlib import Path

from benchmark.connector_kit.kit import tier_of

VECTORS = Path(__file__).resolve().parents[2] / "services" / "core" / "platform" / "connectorsdk" / "conformance" / "testdata" / "tier_vectors.json"


class TestTierVectors(unittest.TestCase):
    def test_the_python_rule_gives_every_vector_its_tier(self) -> None:
        vectors = json.loads(VECTORS.read_text())["vectors"]
        self.assertGreaterEqual(len(vectors), 10)
        for vector in vectors:
            with self.subTest(missing=vector["missing"]):
                self.assertEqual(vector["tier"], tier_of(vector["missing"]))


if __name__ == "__main__":
    unittest.main()
