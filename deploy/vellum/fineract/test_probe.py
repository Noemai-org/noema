"""The Vellum endpoint probe (ENV-22; A861 item 3, A850, A853; INV-14): before any adapter is written, each Fineract endpoint is proven and recorded: undo (reverse), hold and release, a credit carrying the original reference,
a client's email and phone edit, lookup by external reference, Idempotency-Key replay and expiry, version checks on client edits. A fact the probe cannot observe is recorded as `unobserved`, never assumed.
Usage: python3 -I deploy/vellum/fineract/test_probe.py"""
import json
import sys
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import probe  # noqa: E402
from fake_fineract import FakeFineract  # noqa: E402
from fineract_client import FineractClient  # noqa: E402

CHECKS = ("reverse", "hold", "release", "refund_with_original_reference", "account_update", "find_by_external_reference", "idempotency_replay", "idempotency_expiry", "client_edit_version_check")


def client(fake: FakeFineract) -> FineractClient:
    return FineractClient(fake.url, tenant="vellum_bank", user="probe", password="synthetic-probe-pw", verify_tls=False)


class Probe(unittest.TestCase):
    def test_it_records_every_endpoint_the_order_names(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(tuple(rec["endpoints"]), CHECKS)
        for name in ("reverse", "hold", "release", "refund_with_original_reference", "account_update", "find_by_external_reference"):
            self.assertEqual(rec["endpoints"][name]["status"], "proven", name)

    def test_the_replay_and_the_expiry_are_observed_not_assumed(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(rec["endpoints"]["idempotency_replay"]["status"], "proven")
        self.assertEqual(rec["endpoints"]["idempotency_replay"]["same_transaction"], True)
        with FakeFineract(expire_idempotency=True) as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(rec["endpoints"]["idempotency_replay"]["status"], "proven")
        self.assertEqual(rec["endpoints"]["idempotency_expiry"]["status"], "proven")
        self.assertEqual(rec["endpoints"]["idempotency_expiry"]["second_transaction_created"], True)

    def test_a_missing_version_field_is_recorded_as_a_gap(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(rec["endpoints"]["client_edit_version_check"]["status"], "gap")
        self.assertIn("stale edit was accepted", rec["endpoints"]["client_edit_version_check"]["finding"])

    def test_the_record_is_labelled_synthetic_and_holds_no_secret(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        text = json.dumps(rec)
        self.assertEqual(rec["label"], "SYNTHETIC")
        self.assertNotIn("synthetic-probe-pw", text)
        self.assertNotIn("Authorization", text)

    def test_the_refund_credit_carries_the_original_reference(self) -> None:
        with FakeFineract() as f:
            probe.run(client(f), savings_id=1, client_id=1)
            credits = [t for t in f.tx.values() if t["type"] == "deposit" and t.get("reference", "").startswith("refund-of:")]
        self.assertTrue(credits)

    def test_an_endpoint_that_errors_is_a_gap_not_a_crash(self) -> None:
        with FakeFineract() as f:
            c = client(f)
            rec = probe.run(c, savings_id=999, client_id=999)
        self.assertEqual(rec["endpoints"]["account_update"]["status"], "gap")


if __name__ == "__main__":
    unittest.main()
