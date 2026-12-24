"""PCK-07 (A1049, A1051; findings A6, A10, A11; INV-14, REQ-AMB-003): the fintech pack is moved to pack.v3. Its ranking is declared as features (kinds, fields, weights), its candidate fields are
`candidate_features` rows, its node reads `disambiguation.party_matcher`, and its manifest (version 2 of the manifest schema) lists `party_matcher`. The VALUES are those of today: weights
0.35, 0.25, 0.20, 0.10, 0.10, tolerance ratio 0.01, 7200 seconds, floor 0.70, at most 20 raw candidates (AGENT-16: nothing here is chosen, it is moved).
Usage: python3 -I tools/packcheck/test_fin_pack_v3.py"""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = ROOT / "packs" / "fintech_v1.json"
MANIFEST = ROOT / "packs" / "fintech" / "manifest.v3.json"


def pack() -> dict:
    return json.loads(PACK.read_text(encoding="utf-8"))


class FinPackV3(unittest.TestCase):
    def test_the_pack_is_pack_v3_and_packcheck_finds_nothing(self) -> None:
        self.assertTrue(pack()["schema_version"].startswith("3."))
        self.assertEqual(checks.run(PACK), [])

    def test_the_ranking_is_declared_features_with_todays_values(self) -> None:
        ranking = pack()["understanding"]["ranking"]
        self.assertEqual(ranking["absolute_floor"], "0.70")
        self.assertEqual(ranking["max_raw_candidates"], 20)
        self.assertEqual(
            [(f["id"], f["kind"], f["weight"]) for f in ranking["features"]],
            [("amount", "tolerance", "0.35"), ("recipient", "alias", "0.25"), ("temporal", "temporal", "0.20"), ("relationship", "exact", "0.10"), ("type_direction", "categorical", "0.10")],
        )
        by_id = {f["id"]: f for f in ranking["features"]}
        self.assertEqual((by_id["amount"]["tolerance_ratio"], by_id["amount"]["unit_field"]), ("0.01", "currency"))
        self.assertEqual(by_id["temporal"]["tolerance_seconds"], 7200)
        self.assertNotIn("weights", ranking)
        self.assertNotIn("amount_tolerance_ratio", ranking)
        self.assertNotIn("time_tolerance_seconds", ranking)

    def test_the_candidate_fields_are_pack_data(self) -> None:
        rows = {r["key"]: r for r in pack()["candidate_features"]}
        self.assertEqual(rows["amount_minor"], {"key": "amount_minor", "source_role": "QUANTITY_MINOR", "value_type": "INTEGER", "filter": "RANGE"})  # source_role: A1108
        self.assertEqual(rows["currency"]["values"], ["NGN"])  # the fin pack allows one currency, as today (D2: each pack declares its set)
        self.assertEqual(rows["direction"]["values"], ["OUTGOING", "INCOMING"])
        self.assertEqual(rows["occurred_at"]["filter"], "WINDOW")
        self.assertEqual(rows["counterparty"]["filter"], "TEXT")
        self.assertEqual(rows["known_party"]["value_type"], "BOOLEAN")
        for field in ("account_last4", "counterparty_ordinal"):
            self.assertIn(field, rows)

    def test_the_node_reads_party_matcher_not_matcher_ref(self) -> None:
        node = next(n for n in pack()["intent_nodes"] if n.get("disambiguation"))
        d = node["disambiguation"]
        self.assertNotIn("matcher_ref", d)
        self.assertNotIn("expected_direction", d)
        self.assertEqual(d["party_matcher"]["matcher_ref"], "fintech/lexicons/party_matcher.json")
        self.assertTrue((ROOT / "packs" / "fintech" / "lexicons" / "party_matcher.json").is_file())
        self.assertFalse((ROOT / "packs" / "fintech" / "lexicons" / "recipient_matcher.json").exists())

    def test_the_manifest_is_version_2_of_its_schema_and_lists_party_matcher(self) -> None:
        self.assertTrue(MANIFEST.is_file())
        self.assertFalse((ROOT / "packs" / "fintech" / "manifest.v1.json").exists())
        kinds = [f["kind"] for f in json.loads(MANIFEST.read_text(encoding="utf-8"))["files"]]
        self.assertIn("party_matcher", kinds)
        self.assertNotIn("recipient_matcher", kinds)
        self.assertEqual(checks.check_manifest(MANIFEST, ROOT / "packs"), [])


if __name__ == "__main__":
    unittest.main()
