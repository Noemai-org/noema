"""US-18 (BEN-12, REQ-BEN-001): a loader that cannot land a reversal makes the scenario an ERROR with its own code, never a bare AssertionError (and never an AttributeError when assertions are off). SYNTHETIC."""
import unittest
from types import SimpleNamespace

from benchmark.runner.run import CaseError, _land_reversal


class LandingGuard(unittest.TestCase):
    def test_a_loader_that_cannot_land_a_reversal_is_a_coded_error(self) -> None:
        env = SimpleNamespace(fixtures=SimpleNamespace())  # no `land_reversal`
        with self.assertRaises(CaseError) as raised:
            _land_reversal(env, "ref_1")  # type: ignore[arg-type]
        self.assertEqual(raised.exception.code, "REVERSAL_NOT_LANDED")


if __name__ == "__main__":
    unittest.main()
