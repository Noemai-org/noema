"""A2313 (OD-P-327; REQ-RES-004, REQ-RES-001; INV-19): a reversal reads as confirmed only when its amount and currency are those of the original debit; any other posted reversal goes to a person."""

import json
import unittest
from pathlib import Path

PACKS = Path(__file__).resolve().parents[1]
MAPPING = PACKS / "fintech/evidence_mapping/mapping.v1.json"
RULES = PACKS / "fintech/recon_rules/rules.v1.json"
POSTED = {"entry_type": "REVERSAL", "posting_status": "POSTED"}


class PartialReversal(unittest.TestCase):
    def setUp(self) -> None:
        self.rows = [r for r in json.loads(MAPPING.read_text(encoding="utf-8"))["rows"] if r["entity"] == "reversal"]
        self.rules = {r["id"]: r for r in json.loads(RULES.read_text(encoding="utf-8"))["rules"]}
        self.order = list(self.rules)

    def test_the_link_compares_the_minor_units_and_the_currency_with_the_debit(self) -> None:
        links = [r["fields"]["original_debit_linked"] for r in self.rows if "original_debit_linked" in r["fields"]]
        self.assertEqual([{"any_of": "entries", "where": POSTED, "bool_value": True,
                           "same_as": {"where": {"entry_type": "DEBIT"}, "fields": {"amount_minor": "integer", "currency": "string"}}}], links)

    def test_a_posted_reversal_is_seen_whatever_its_amount(self) -> None:
        self.assertIn({"any_of": "entries", "where": POSTED, "value": "POSTED"}, [r["fields"]["state"] for r in self.rows])

    def test_confirmed_needs_the_link(self) -> None:
        confirming = [r for r in self.rules.values() if r["classification"] == "REVERSED_CONFIRMED"]
        self.assertEqual(["R3"], [r["id"] for r in confirming])
        self.assertIn("reversal.original_debit_linked == true", confirming[0]["condition"])

    def test_a_posted_reversal_that_is_not_confirmed_is_unsettled_before_any_rule_that_calls_the_matter_settled(self) -> None:
        self.assertIn("R9", self.rules)
        rule = self.rules["R9"]
        self.assertEqual(("INSUFFICIENT_EVIDENCE", ["reversal"], "exists(reversal where reversal.status == 'KNOWN' and reversal.state == 'POSTED')"),
                         (rule["classification"], rule["uses"], rule["condition"]))
        self.assertLess(self.order.index("R3"), self.order.index("R9"))
        for name, other in self.rules.items():
            if other["classification"] in ("SUCCESS_CONFIRMED", "REJECTED_CONFIRMED", "SETTLEMENT_PENDING"):
                self.assertLess(self.order.index("R9"), self.order.index(name), name)


if __name__ == "__main__":
    unittest.main()
