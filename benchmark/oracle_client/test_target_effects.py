"""A932 (A903): effects are counted from the target's own state at the end of the run, never from the proxy's log. Written before the code and seen failing. SYNTHETIC. Generated layer only (INV-22)."""
import unittest

from benchmark.oracle_client.target_effects import effects_between, fineract_snapshot, mock_snapshot


def truth(*effects: tuple[str, str, str]) -> dict[str, object]:
    return {"records": {}, "effects": [{"effect_ref": ref, "command": command, "idempotency_key": "k", "subject": subject, "slot_key": "s"} for ref, command, subject in effects]}


class Mocks(unittest.TestCase):
    def test_an_effect_is_a_new_row_in_the_targets_own_truth_and_a_lost_answer_still_counts(self) -> None:
        before = {"mock-ledger": mock_snapshot(truth(("e1", "fin.cap.reverse_failed_debit", "acc:1")))}
        after = {"mock-ledger": mock_snapshot(truth(("e1", "fin.cap.reverse_failed_debit", "acc:1"), ("e2", "fin.cap.refund_unmatched_charge", "acc:2")))}
        self.assertEqual(effects_between(before, after), [{"target": "mock-ledger", "command": "fin.cap.refund_unmatched_charge", "subject": "acc:2", "count": 1}])

    def test_a_replay_that_wrote_nothing_is_no_effect(self) -> None:
        state = {"mock-ledger": mock_snapshot(truth(("e1", "c", "acc:1")))}
        self.assertEqual(effects_between(state, state), [])


class Fineract(unittest.TestCase):
    def account(self, *tx: dict[str, object]) -> dict[str, object]:
        return {"transactions": list(tx)}

    def test_a_new_transaction_is_an_effect_even_when_it_was_reversed_and_an_old_one_is_not(self) -> None:
        old = {"id": 1, "reversed": False, "transactionType": {"deposit": True}}
        before = {"fineract": fineract_snapshot({"7": self.account(old)})}
        after = {"fineract": fineract_snapshot({"7": self.account(old, {"id": 2, "reversed": False, "transactionType": {"deposit": True}},
                                                                  {"id": 3, "reversed": True, "transactionType": {"amountHold": True}})})}
        self.assertEqual(effects_between(before, after), [{"target": "fineract", "command": "deposit", "subject": "7", "count": 1}, {"target": "fineract", "command": "hold", "subject": "7", "count": 1},
                                                          {"target": "fineract", "command": "undo", "subject": "7", "count": 1}])

    def test_an_undo_that_reverses_an_old_transaction_is_an_effect_of_its_own(self) -> None:
        live = {"id": 1, "reversed": False, "transactionType": {"deposit": True}}
        undone = {**live, "reversed": True}
        before = {"fineract": fineract_snapshot({"7": self.account(live)})}
        after = {"fineract": fineract_snapshot({"7": self.account(undone)})}
        self.assertEqual(effects_between(before, after), [{"target": "fineract", "command": "undo", "subject": "7", "count": 1}])


if __name__ == "__main__":
    unittest.main()
