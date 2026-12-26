"""US-15 (BEN-12, A1961, REQ-CTX-003, REQ-BEN-004): the source holds an older value first and the credited one later. SYNTHETIC. Seen failing first: no module."""
import copy
import unittest
from typing import Any

from benchmark.fixtures.credit import can_credit, credited
from benchmark.fixtures.standin import derive
from benchmark.fixtures.test_reversal import world
from benchmark.fixtures.loader import StandInFixtureLoader
from benchmark.runner.env import EnvironmentUnavailable, SourceMover

Json = dict[str, Any]
LATER = "2026-10-01T09:45:01+01:00"


class TheWorldAfter(unittest.TestCase):
    def setUp(self) -> None:
        self.fixture, self.start = copy.deepcopy(world()[0]), "2026-10-01T09:40:00+01:00"
        self.tx = self.fixture["transactions"][0]
        self.tx.update(ledger="POSTED", switch="TIMED_OUT", destination="PENDING", settlement="PENDING")

    def test_only_a_posted_outgoing_payment_that_is_not_credited_yet_can_be_credited(self) -> None:
        self.assertTrue(can_credit(self.fixture, self.tx["ref"]))
        for change in ({"destination": "CREDITED"}, {"destination": "UNAVAILABLE"}, {"ledger": "REVERSED"}, {"ledger": "NOT_POSTED"}, {"settlement": "REVERSED"}, {"settlement": "UNAVAILABLE"}, {"direction": "INCOMING"}):
            other = copy.deepcopy(self.fixture)
            other["transactions"][0].update(change)
            self.assertFalse(can_credit(other, self.tx["ref"]), change)
        self.assertFalse(can_credit(self.fixture, "fin.transaction:TX0"))
        self.assertFalse(can_credit(None, self.tx["ref"]))

    def test_the_credit_is_dated_when_it_lands_and_the_ledger_does_not_move(self) -> None:
        tail = self.tx["ref"].split(":")[-1]
        before, after = derive(self.fixture, self.start), credited(self.fixture, self.tx["ref"], self.start, LATER)
        self.assertEqual((before["destination_statuses"][tail]["credit_state"], after["destination_statuses"][tail]["credit_state"]), ("PENDING", "CREDITED"))
        self.assertEqual(after["destination_statuses"][tail]["settlement_state"], "SETTLED")
        self.assertEqual({after["destination_statuses"][tail][k] for k in ("effective_at", "observed_at")}, {"2026-10-01T08:45:01Z"})
        self.assertEqual(after["ledger_entries"], before["ledger_entries"])
        self.assertEqual(after["candidates"], before["candidates"])

    def test_a_payment_that_failed_can_go_through_after_all(self) -> None:
        """US-15 on a write that can be read back (A2253): the reversal of a failed debit waits, and the payment is posted and credited meanwhile."""
        self.tx.update(ledger="NOT_POSTED", switch="DECLINED", destination="NOT_CREDITED", settlement="FAILED")
        self.assertTrue(can_credit(self.fixture, self.tx["ref"]))
        after = credited(self.fixture, self.tx["ref"], self.start, LATER)
        status = after["destination_statuses"][self.tx["ref"].split(":")[-1]]
        self.assertEqual((status["credit_state"], status["settlement_state"], status["effective_at"]), ("CREDITED", "SETTLED", "2026-10-01T08:45:01Z"))
        for change in ({"switch": "APPROVED"}, {"destination": "UNAVAILABLE"}, {"direction": "INCOMING"}, {"ledger": "UNAVAILABLE"}):
            other = copy.deepcopy(self.fixture)
            other["transactions"][0].update(change)
            self.assertFalse(can_credit(other, self.tx["ref"]), change)

    def test_it_never_lands_before_the_world_begins_nor_twice(self) -> None:
        with self.assertRaises(ValueError):
            credited(self.fixture, self.tx["ref"], self.start, "2026-10-01T09:39:59+01:00")
        self.tx["destination"] = "CREDITED"
        with self.assertRaises(ValueError):
            credited(self.fixture, self.tx["ref"], self.start, LATER)

    def test_the_loader_can_do_it_and_only_in_a_world_it_loaded(self) -> None:
        self.assertTrue(issubclass(StandInFixtureLoader, SourceMover))
        loader = object.__new__(StandInFixtureLoader)
        loader._world = None
        with self.assertRaises(EnvironmentUnavailable):
            loader.land_credit(self.tx["ref"])


if __name__ == "__main__":
    unittest.main()
