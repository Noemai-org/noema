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

CHECKS = ("reverse", "hold", "refund_with_original_reference", "account_update", "find_by_external_reference", "idempotency_replay", "idempotency_conflict", "idempotency_expiry", "client_edit_version_check")


def client(fake: FakeFineract) -> FineractClient:
    return FineractClient(fake.url, tenant="vellum_bank", user="probe", password="synthetic-probe-pw", verify_tls=False)


class Probe(unittest.TestCase):
    def test_it_records_every_endpoint_the_order_names(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(tuple(rec["endpoints"]), CHECKS)
        for name in ("reverse", "hold", "refund_with_original_reference", "account_update", "find_by_external_reference"):
            self.assertEqual(rec["endpoints"][name]["status"], "proven", name)

    def test_the_replay_and_the_expiry_are_observed_not_assumed(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(rec["endpoints"]["idempotency_replay"]["status"], "proven")
        self.assertEqual(rec["endpoints"]["idempotency_replay"]["same_transaction"], True)
        self.assertEqual(rec["endpoints"]["idempotency_expiry"]["status"], "unobserved")

    # Codex P2 on noema#1197: a server that ignores the key is not told apart from an expired key, and a failed request proves nothing.
    def test_a_second_transaction_or_a_refused_request_is_a_gap_and_expiry_stays_unobserved(self) -> None:
        for fake in (FakeFineract(expire_idempotency=True), FakeFineract(reject_deposits_with_key=True)):
            with fake as f:
                rec = probe.run(client(f), savings_id=1, client_id=1)
            self.assertEqual(rec["endpoints"]["idempotency_replay"]["status"], "gap")
            self.assertEqual(rec["endpoints"]["idempotency_expiry"]["status"], "unobserved")

    def test_a_missing_version_field_is_recorded_as_a_gap(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(rec["endpoints"]["client_edit_version_check"]["status"], "gap")
        self.assertIn("stale edit was accepted", rec["endpoints"]["client_edit_version_check"]["finding"])

    # Codex P2 on noema#1197: a version check is proven only when a stale version is refused and the current one accepted.
    def test_a_version_check_is_proven_only_by_a_refused_stale_write(self) -> None:
        for versioning, status in (("enforced", "proven"), ("ignored", "gap")):
            with FakeFineract(versioning=versioning) as f:
                rec = probe.run(client(f), savings_id=1, client_id=1)
            self.assertEqual(rec["endpoints"]["client_edit_version_check"]["status"], status, versioning)

    def test_a_client_that_cannot_be_read_or_written_is_a_gap(self) -> None:
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=999)
        self.assertEqual(rec["endpoints"]["client_edit_version_check"]["status"], "gap")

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


class Release(unittest.TestCase):
    def test_a_release_is_no_adapter_endpoint_and_is_only_observed_by_the_bench_administrator(self) -> None:
        """A878: releasing a hold is prohibited. What Fineract does is recorded apart, as a bench observation, for releaseAmount and for an undo of a hold."""
        with FakeFineract() as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertNotIn("release", rec["endpoints"])
        self.assertEqual(sorted(rec["bench_only"]), ["note", "releaseAmount", "undo_of_a_hold"])
        self.assertIn("A878", rec["bench_only"]["note"])
        self.assertEqual(rec["bench_only"]["releaseAmount"]["http"], 200)
        self.assertEqual(rec["bench_only"]["undo_of_a_hold"]["http"], 200)

    def test_the_undo_of_a_hold_is_observed_even_when_a_release_blocks_the_next_hold(self) -> None:
        """Run 47580626208: the hold after releaseAmount answered 400, so whether an undo releases a hold (A878) went unobserved."""
        with FakeFineract(refuse_hold_after_release=True) as f:
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertEqual(rec["bench_only"]["undo_of_a_hold"]["http"], 200)
        self.assertEqual(rec["bench_only"]["releaseAmount"]["http"], 200)

    def test_why_a_bench_hold_was_refused_is_recorded(self) -> None:
        with FakeFineract(refuse_hold_after_release=True) as f:
            f.released = True
            rec = probe.run(client(f), savings_id=1, client_id=1)
        self.assertIn("test double", rec["bench_only"]["undo_of_a_hold"]["finding"])


class Replay(unittest.TestCase):
    """Codex P2: a replay is two byte-identical requests; a different payload under the same key is its own, labelled probe."""

    def run_probe(self, fake: FakeFineract) -> tuple[dict, list]:
        rec = probe.run(client(fake), savings_id=1, client_id=1)
        by_key: dict[str, list] = {}
        for key, raw in fake.keyed:
            by_key.setdefault(key, []).append(raw)
        return rec, list(by_key.values())

    def test_the_replay_sends_the_same_bytes_and_the_conflict_probe_different_ones(self) -> None:
        with FakeFineract() as f:
            rec, pairs = self.run_probe(f)
        self.assertEqual([len(p) for p in pairs], [2, 2])
        self.assertEqual(pairs[0][0], pairs[0][1])
        self.assertNotEqual(pairs[1][0], pairs[1][1])
        self.assertEqual(rec["endpoints"]["idempotency_replay"]["status"], "proven")
        self.assertEqual(rec["endpoints"]["idempotency_conflict"]["status"], "gap")  # the double answers the cached success
        self.assertEqual(rec["endpoints"]["idempotency_conflict"]["second_payload_written"], False)


if __name__ == "__main__":
    unittest.main()
