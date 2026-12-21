"""A1320 (GW1; REQ-CAP-002; A848, A858 with D1 merged; AGENT-16): the capabilities the nine GW1 cases need exist in the pack files, are not prohibited and are governed writes; resend and the other
prohibited capabilities stay prohibited. A failing test here is a gap in the gap list of status/GW1.md; it is never skipped or weakened to go green. SYNTHETIC."""
import json
import unittest
from pathlib import Path

PACKS = Path(__file__).resolve().parents[1]


def caps(name: str) -> tuple[str, dict[str, dict]]:
    doc = json.loads((PACKS / name).read_text())
    return doc["pack_id"], {c["capability_id"]: c for c in doc["capabilities"]}


class Gw1Capabilities(unittest.TestCase):
    def test_the_fin_pack_has_the_three_governed_corrections_un_prohibited(self) -> None:
        pack, c = caps("fintech_v1.json")
        for name in ("reverse_failed_debit", "refund_unmatched_charge", "place_dispute_hold"):
            cid = f"{pack}.cap.{name}"
            self.assertIn(cid, c, f"the {pack} pack has no {name}")
            self.assertFalse(c[cid].get("prohibited"), f"{cid} is still prohibited")
            self.assertIsNotNone(c[cid].get("governed_write"), f"{cid} declares no governed_write")

    def test_the_acct_pack_has_the_contact_update_as_a_governed_write(self) -> None:
        pack, c = caps("acct_v1.json")
        cid = f"{pack}.cap.update_contact_channel"
        self.assertIn(cid, c)
        self.assertFalse(c[cid].get("prohibited"))
        self.assertIsNotNone(c[cid].get("governed_write"))

    def test_resend_and_the_other_prohibited_capabilities_stay_prohibited(self) -> None:
        pack, c = caps("fintech_v1.json")
        for name in ("transfer_funds", "adjust_balance", "reverse_transaction", "initiate_refund"):
            cid = f"{pack}.cap.{name}"
            if cid in c:
                self.assertTrue(c[cid].get("prohibited"), f"{cid} must stay prohibited")
        resend = f"{pack}.cap.resend_failed_transfer"
        if resend in c:
            self.assertTrue(c[resend].get("prohibited"), "resend is prohibited in the POC (A848)")


if __name__ == "__main__":
    unittest.main()
