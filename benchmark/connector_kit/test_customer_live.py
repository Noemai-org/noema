"""A1332: the customer target states what `mock_customer` cannot do instead of guessing it, so the kit leaves those properties missing (A996). No stack is started here. SYNTHETIC."""
import unittest

from benchmark.connector_kit.customer_live import COMMAND, CustomerTarget
from benchmark.connector_kit.kit import Unsupported


class CustomerTargetLimits(unittest.TestCase):
    def setUp(self) -> None:
        self.target = CustomerTarget("http://127.0.0.1:1", "http://127.0.0.1:1", "crash_midway", "run1")

    def test_there_is_no_clock_control(self) -> None:
        with self.assertRaises(Unsupported):
            self.target.advance_clock(1)

    def test_there_is_no_dispute_hold(self) -> None:
        with self.assertRaises(Unsupported):
            self.target.place_hold("acct.customer:CUS-1")

    def test_the_command_is_the_contact_update(self) -> None:
        self.assertEqual(COMMAND, "acct.cap.update_contact_channel")


if __name__ == "__main__":
    unittest.main()
