"""RES-03 (A790; REQ-RES-003, POC-FR-14, US-04; INV-14): the advice the explanation facts carry is pack data. REQ-RES-003 names the eight classifications for which the facts include the advice
`DO_NOT_RESEND`; the fintech pack lists exactly those eight, each with exactly that code, and no other. The core holds no list of its own. All data is SYNTHETIC. Run: python -m unittest discover -s packs/tests"""
import json
import unittest
from pathlib import Path

PACK = Path(__file__).resolve().parent.parent / "fintech_v1.json"
# REQ-RES-003, as the PERD writes it: DEBIT_POSTED_CREDIT_UNCONFIRMED, SETTLEMENT_PENDING, REVERSAL_PENDING, EXECUTION_OUTCOME_UNKNOWN, CONTRADICTORY_STATE, POSSIBLE_DUPLICATE,
# EVENT_ORDER_UNCERTAIN, INSUFFICIENT_EVIDENCE.
REQ_RES_003 = {"DEBIT_POSTED_CREDIT_UNCONFIRMED", "SETTLEMENT_PENDING", "REVERSAL_PENDING", "EXECUTION_OUTCOME_UNKNOWN", "CONTRADICTORY_STATE", "POSSIBLE_DUPLICATE", "EVENT_ORDER_UNCERTAIN",
               "INSUFFICIENT_EVIDENCE"}


class ExplanationAdvice(unittest.TestCase):
    def test_the_pack_lists_the_eight_classifications_of_req_res_003_each_with_do_not_resend_and_no_other(self) -> None:
        advice = json.loads(PACK.read_text(encoding="utf-8")).get("explanation_advice")
        self.assertIsNotNone(advice, "the pack has no explanation_advice")
        self.assertEqual(set(advice), REQ_RES_003)
        for classification, codes in advice.items():
            self.assertEqual(codes, ["DO_NOT_RESEND"], classification)

    def test_no_settled_classification_carries_advice(self) -> None:
        advice = json.loads(PACK.read_text(encoding="utf-8")).get("explanation_advice") or {}
        for settled in ("SUCCESS_CONFIRMED", "REJECTED_CONFIRMED", "REVERSED_CONFIRMED", "PARTIAL"):
            self.assertNotIn(settled, advice)


if __name__ == "__main__":
    unittest.main()
