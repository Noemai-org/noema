"""The field probe of ENV-26 (A989): which member of a posting does Fineract give back, byte for byte, to the read role. The Fineract here is a stand-in; the finding is made only on the live stack.
Usage: python3 -I deploy/vellum/fineract/test_probe_fields.py"""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import probe_fields  # noqa: E402


class Fake:
    """Keeps a posting and gives back only the members named in `keeps`, where `shape` says."""

    def __init__(self, keeps: set[str], refuses: set[str] = frozenset(), hold_refuses_note: bool = True) -> None:
        self.keeps, self.refuses, self.hold_refuses_note = keeps, refuses, hold_refuses_note
        self.held = 0
        self.transactions: list[dict] = []
        self.posted: list[dict] = []

    def call(self, method: str, path: str, body: dict | None = None) -> tuple[int, dict]:
        if method == "POST" and path.endswith("?command=holdAmount"):
            if self.hold_refuses_note and "note" in (body or {}):
                return 400, {"errors": [{"parameterName": "note"}]}
            row = {"id": 100 + len(self.transactions), "externalId": body["externalId"], "reversed": False, "reasonForBlock": body["reasonForBlock"], "transactionType": {"amountHold": True}}
            if "note" in body:
                row["note"] = body["note"]
            self.transactions.append(row)
            self.held += 1
            return 200, {"resourceId": row["id"]}
        if method == "POST" and path.endswith("?command=undo"):
            wanted = int(path.split("/transactions/")[1].split("?")[0])
            next(t for t in self.transactions if t["id"] == wanted)["reversed"] = True
            self.transactions.append({"id": 100 + len(self.transactions), "date": [2026, 12, 1], "reversed": False, "isReversal": True, "originalTransactionId": wanted})
            return 200, {"resourceId": wanted}
        if method == "POST":
            self.posted.append(dict(body or {}))
            if self.refuses & set(body or {}):
                return 400, {"errors": [{"parameterName": sorted(self.refuses)[0]}]}
            tx: dict = {"id": 100 + len(self.transactions), "externalId": body["externalId"], "date": [2026, 12, 1], "reversed": False}
            if "note" in self.keeps and "note" in body:
                tx["note"] = body["note"]
            detail = {k: body[k] for k in self.keeps - {"note"} if k in body}
            if detail:
                tx["paymentDetailData"] = detail
            self.transactions.append(tx)
            return 200, {"resourceId": tx["id"]}
        if "/transactions/" in path:
            wanted = int(path.split("/transactions/")[1].split("?")[0])
            return 200, next(t for t in self.transactions if t["id"] == wanted)
        return 200, {"transactions": self.transactions, "savingsAmountOnHold": self.held}


class Fields(unittest.TestCase):
    def test_a_member_is_found_where_it_comes_back_and_only_when_it_comes_back_unchanged(self) -> None:
        fake = Fake({"receiptNumber", "note"})
        got = probe_fields.run(fake, fake, 7)
        self.assertEqual("SYNTHETIC", got["label"])
        for command in ("deposit", "withdrawal"):
            carriers = got["postings"][command]["carriers"]
            self.assertEqual(("note", "note"), (carriers["note"]["in_list"], carriers["note"]["alone"]), command)
            self.assertEqual("paymentDetailData.receiptNumber", carriers["receiptNumber"]["in_list"], command)
            self.assertEqual((None, None), (carriers["bankNumber"]["in_list"], carriers["bankNumber"]["alone"]), command)
        self.assertEqual({"deposit", "withdrawal"}, set(got["postings"]))
        self.assertIn("date", got["postings"]["deposit"]["members"])

    def test_every_marked_value_is_its_own_and_fits_a_fifty_character_member(self) -> None:
        fake = Fake(set(probe_fields.CARRIERS))
        probe_fields.run(fake, fake, 7)
        values = [body[name] for body in fake.posted for name in probe_fields.CARRIERS if name in body]
        self.assertEqual(len(values), len(set(values)))
        self.assertTrue(all(len(body[name]) <= 50 for body in fake.posted for name in probe_fields.CARRIERS if name != "note"))
        self.assertTrue(all(len(body["note"]) > 100 for body in fake.posted), "a long note is what the seed would need")

    def test_what_an_undo_leaves_in_the_list_is_recorded(self) -> None:
        fake = Fake({"note"})
        undone = probe_fields.run(fake, fake, 7)["after_undo"]
        self.assertEqual((200, True, True), (undone["status"], undone["original_reversed"], undone["original_note_kept"]))
        self.assertEqual([{"reversed": False, "isReversal": True, "points_at_original": True, "has_note": False, "has_external_id": False}], undone["new_rows"])

    def test_whether_a_hold_keeps_a_note_is_observed_both_ways(self) -> None:
        # A1018: a never-posted transaction may be a hold only if the hold keeps the note; what else the hold shows is recorded too.
        fake = Fake({"note"})
        refused = probe_fields.run(fake, fake, 7, 9)["hold"]
        self.assertEqual((400, ["note"], False), (refused["with_note"], refused["refused_members"], refused["note_kept"]))
        self.assertEqual((200, True, "reasonForBlock", True, True), (refused["status"], refused["external_id_kept"], refused["reason_member"], refused["amount_hold_flag"], refused["on_hold_changed"]))
        fake = Fake({"note"}, hold_refuses_note=False)
        taken = probe_fields.run(fake, fake, 7, 9)["hold"]
        self.assertEqual((200, 200, True), (taken["with_note"], taken["status"], taken["note_kept"]))

    def test_a_refused_posting_is_recorded_not_assumed(self) -> None:
        fake = Fake(set(), refuses={"note"})
        got = probe_fields.run(fake, fake, 7)
        self.assertEqual((400, {}), (got["postings"]["deposit"]["status"], got["postings"]["deposit"]["carriers"]))


if __name__ == "__main__":
    unittest.main()
