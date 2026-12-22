"""The Vellum seed plan (ENV-22; A861 item 2; AGENT-25): deterministic, synthetic, labelled SYNTHETIC, no secret, and the same twice.
Usage: python3 -I deploy/vellum/fineract/test_seed.py"""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import fake_fineract  # noqa: E402
import seed  # noqa: E402


class SeedPlan(unittest.TestCase):
    def test_it_is_deterministic(self) -> None:
        self.assertEqual(seed.plan(), seed.plan())

    def test_every_party_is_labelled_synthetic(self) -> None:
        for step in seed.plan():
            if step["path"].startswith("/v1/clients") and step["method"] == "POST":
                self.assertIn("SYNTHETIC", step["body"]["firstname"] + step["body"]["lastname"])

    def test_it_creates_a_product_before_any_account_and_activates_before_any_deposit(self) -> None:
        paths = [s["path"] for s in seed.plan()]
        first = lambda p: next(i for i, x in enumerate(paths) if p in x)  # noqa: E731
        self.assertLess(first("/v1/savingsproducts"), first("/v1/savingsaccounts"))
        self.assertLess(first("command=activate"), first("command=deposit"))

    def test_it_holds_no_secret_and_no_real_data(self) -> None:
        text = json.dumps(seed.plan())
        for bad in ("password", "Authorization", "@gmail", "@yahoo"):
            self.assertNotIn(bad, text)
        self.assertIn("example.invalid", text)

    def test_the_pinned_source_would_accept_the_product_and_every_deposit(self) -> None:
        """Third vellum-stack run (47542997344): "seed step product answered 400"."""
        seen = 0
        for step in seed.plan():
            command = "product" if step["path"] == "/v1/savingsproducts" else "deposit" if step["path"].endswith("command=deposit") else None
            if command:
                seen += 1
                self.assertIsNone(fake_fineract.refusal(command, step["body"]), step["name"])
        self.assertEqual(seen, 4)

    def test_it_uses_fixed_external_ids_so_a_second_run_is_detected(self) -> None:
        ids = [s["body"].get("externalId") for s in seed.plan() if s["method"] == "POST" and "externalId" in s["body"]]
        self.assertEqual(len(ids), 9)  # three each of client, account and deposit; a product takes no external id
        self.assertEqual(len(ids), len(set(ids)))
        self.assertTrue(all(i.startswith("vellum-seed-") for i in ids))


if __name__ == "__main__":
    unittest.main()
