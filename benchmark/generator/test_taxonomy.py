"""A1056: the taxonomy text is neutral. A negative scan with the A1051 ratchet terms (industry nouns, country terms, currency codes, pack ids) over benchmark/taxonomy.md, and a proof that the scan can fail.

SYNTHETIC. Seen failing first: benchmark/taxonomy.md did not exist."""
import re
import unittest
from pathlib import Path

from benchmark.generator.failure_class import CATEGORY_CLASS, CLASSES

DOC = Path(__file__).resolve().parents[1] / "taxonomy.md"
# A1051: ledger, debit, credit, fin., NGN, beneficiary, customer, payment, refund, reversal, settlement, dispute, loan; nouns from other industries; A1050: country terms, currency codes, pack ids.
WORDS = ("ledger", "debit", "credit", "beneficiary", "customer", "payment", "refund", "reversal", "settlement", "dispute", "loan", "bank", "account", "transfer", "wallet", "airtime", "subscriber", "telecom",
         "patient", "hospital", "prescription", "insurance", "premium", "invoice", "merchant", "shipment", "nigeria", "nigerian", "naira", "lagos", "ghana", "kenya", "uganda", "africa", "fintech", "fin", "acct", "tel", "gwsyn", "vellum", "tushe")
CODES = ("NGN", "USD", "GBP", "EUR", "GHS", "KES")
PATTERN = re.compile(r"\b(?:" + "|".join(WORDS) + r")s?\b|\bfin\.|\b(?:" + "|".join(CODES) + r")\b|\b[a-z]+_v[0-9]+\b|\b[a-z]+\.(?:cap|pol|src)\.", re.IGNORECASE)


def hits(text: str) -> list[str]:
    return [m.group(0) for m in PATTERN.finditer(text)]


class Neutral(unittest.TestCase):
    def test_the_taxonomy_has_no_ratchet_term(self) -> None:
        self.assertEqual([], hits(DOC.read_text(encoding="utf-8")))

    def test_the_scan_can_fail(self) -> None:
        for planted in ("a ledger entry", "the Customer", "paid in NGN", "the fintech_v1 pack", "fin.cap.x", "a hospital", "in Nigeria", "settlements", "an account", "pack acct"):
            self.assertTrue(hits(planted), planted)
        self.assertEqual([], hits("one source disagrees with another"))

    def test_the_taxonomy_defines_each_class_and_each_category_mapping(self) -> None:
        text = DOC.read_text(encoding="utf-8")
        for cls in CLASSES:
            self.assertIn(f"`{cls}`", text)
        for category in CATEGORY_CLASS:
            self.assertIn(f"`{category}`", text)

    def test_the_taxonomy_states_what_is_published_and_what_is_not(self) -> None:
        text = DOC.read_text(encoding="utf-8")
        for needle in ("held-out set", "oracle", "never published", "38.8", "per pack", "unassigned"):
            self.assertIn(needle, text)


if __name__ == "__main__":
    unittest.main()
