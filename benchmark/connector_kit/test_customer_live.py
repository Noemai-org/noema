"""A1332: the customer target is the contact update of the customer mock. No stack is started here. SYNTHETIC."""
import unittest

from benchmark.connector_kit.customer_live import COMMAND, CustomerTarget


class CustomerTargetLimits(unittest.TestCase):
    def setUp(self) -> None:
        self.target = CustomerTarget("http://127.0.0.1:1", "http://127.0.0.1:1", "crash_midway", "run1")

    def test_the_command_is_the_contact_update(self) -> None:
        self.assertEqual(COMMAND, "acct.cap.update_contact_channel")


if __name__ == "__main__":
    unittest.main()
