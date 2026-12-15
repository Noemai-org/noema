"""GW1 (A1332): the qualification driver reads the writes, their identity and their minimum tier from the packs, and never decides a tier. SYNTHETIC."""
import unittest

from benchmark.connector_kit.qualify_gw1 import PACKS, below, writes


class Driver(unittest.TestCase):
    def test_the_writes_are_the_packs_four_with_their_own_identity_and_minimum(self) -> None:
        got = {(w["connector_ref"], w["command"], w["min_tier"]) for w in writes(PACKS)}
        self.assertEqual({("fin.core_ledger", "reverse_failed_debit", "A"), ("fin.core_ledger", "refund_unmatched_charge", "A"), ("fin.core_ledger", "place_dispute_hold", "B"),
                          ("acct.profile_system", "update_contact_channel", "B")}, got)

    def test_a_tier_below_the_minimum_is_named_and_one_at_or_above_is_not(self) -> None:
        self.assertEqual([True, True, False, False, False, False], [below("C", "B"), below("B", "A"), below("A", "A"), below("B", "B"), below("A", "B"), below("C", "C")])


if __name__ == "__main__":
    unittest.main()
