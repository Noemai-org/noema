"""The neutral example pack stays neutral (A1074, D8; INV-14). SYNTHETIC."""
import unittest

from . import neutralpack


class NeutralPackTest(unittest.TestCase):
    def test_loads_and_is_clean(self) -> None:
        pack = neutralpack.load()
        self.assertEqual(len(pack["archetypes"]), 4)
        self.assertEqual(neutralpack.scan(neutralpack.raw()), [])

    def test_planted_term_fails_the_scan(self) -> None:
        for planted in ("payment", "NGN", "ledger", "Nigeria", "fin.cap.x", "fintech"):
            doc = neutralpack.raw().replace("party_1", "party_1 " + planted, 1)
            self.assertTrue(neutralpack.scan(doc), planted)


if __name__ == "__main__":
    unittest.main()
