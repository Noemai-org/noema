"""PCK-09 (A859, plan v1.35): the `acct` pack v1, email and phone only. Run: python -m unittest discover -s packs/tests

Proves REQ-CAP-001, REQ-CAP-006, REQ-TRU-016, INV-14, INV-05 for the second pack that runs in one tenant beside `fin` (TRU-19). SYNTHETIC. Red first: these fail until packs/acct_v1.json
and its input schema exist.
"""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = ROOT / "packs" / "acct_v1.json"
INPUT_SCHEMA = ROOT / "packs" / "schemas" / "acct" / "update_contact_channel.v1.json"
CAP = "acct.cap.update_contact_channel"


def pack():
    return json.loads(PACK.read_text(encoding="utf-8"))


class AcctPackV1(unittest.TestCase):
    def test_the_pack_is_acct_and_has_exactly_one_capability(self):  # REQ-CAP-001
        p = pack()
        self.assertEqual(p["pack_id"], "acct")
        self.assertEqual([c["capability_id"] for c in p["capabilities"]], [CAP])

    def test_the_capability_is_a_guarded_update_with_the_governed_write_members(self):  # REQ-CAP-006
        c = pack()["capabilities"][0]
        gw = c["governed_write"]
        self.assertEqual(gw["archetype"], "GUARDED_UPDATE")
        self.assertEqual(gw["slot_key"]["family"], "acct.slot.contact_channel")
        self.assertIn(gw["min_connector_tier"], ("A", "B", "C"))
        self.assertTrue(gw["blind_spot"].strip())
        self.assertFalse(c["prohibited"])

    def test_the_input_schema_allows_email_and_phone_only(self):  # A860: email and phone only
        s = json.loads(INPUT_SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(sorted(s["properties"]["channel"]["enum"]), ["email", "phone"])
        self.assertIs(s["additionalProperties"], False)
        self.assertEqual(pack()["capabilities"][0]["input_schema"], "schemas/acct/update_contact_channel.v1.json")

    def test_a_contact_substitution_is_refused_by_a_pack_rule(self):  # A860: contact substitution refused
        p = pack()
        rules = [r for r in p["policy"]["rules"] if CAP in r["applies_to"] and r["effect"] == "REJECT"]
        self.assertTrue(rules, "no REJECT rule for a contact substitution")
        codes = {r["code"] for r in p["reason_catalogue"]}
        for r in rules:
            self.assertIn(r["reason_code"], codes)

    def test_every_identifier_is_in_the_acct_namespace_and_no_fin_term_appears(self):  # INV-14, REQ-TRU-016
        text = PACK.read_text(encoding="utf-8")
        self.assertIsNone(re.search(r'"fin\.', text))
        for c in pack()["reason_catalogue"]:
            self.assertTrue(c["code"].startswith("acct.reason."), c["code"])
        for r in pack()["policy"]["rules"]:
            self.assertTrue(r["rule_id"].startswith("acct.pol."), r["rule_id"])

    def test_the_account_node_ranks_with_equal_weights_and_an_exact_matcher(self):  # A981, REQ-AMB-003 (interim)
        p = pack()
        w = [float(v) for v in p["understanding"]["ranking"]["weights"].values()]
        self.assertEqual(len(set(w)), 1)
        ref = p["intent_nodes"][0]["disambiguation"]["matcher_ref"]
        m = json.loads((Path(__file__).resolve().parents[1] / ref).read_text())
        self.assertEqual(set(m["tiers"]) - {"mark"}, {"exact"})
        self.assertIn("INTERIM", m["note"])

    def test_no_money_capability_exists(self):  # INV-05, BD-08
        for c in pack()["capabilities"]:
            self.assertNotEqual(c["risk_class"], "R4_monetary_write")
            self.assertEqual(c["consequence_profile"]["financial"] in ("NONE", "LOW"), True, "a contact change moves no money")


if __name__ == "__main__":
    unittest.main()
