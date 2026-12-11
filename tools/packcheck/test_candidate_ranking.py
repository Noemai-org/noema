"""PCK-07 (A1049, A1051; findings A6, A10, A11; INV-14, AGENT-04): the cross-rules of pack.v3's `understanding.ranking.features[]` and of the party matcher manifest kind. The schema
(`tools/contracts/test_pck07_pack_v3.py`) holds the shapes; here: the weights total exactly 1, each field is a `candidate_features` key whose type and filter fit the feature's kind,
a unit field exists, an id is used once, each of tolerance, temporal, alias and categorical at most once, a node's expected values are keys of the table with values of its value set,
and the manifest of version 2 lists `party_matcher` where version 1 lists `recipient_matcher`. SYNTHETIC fixtures only (AGENT-25).
Usage: python3 -I tools/packcheck/test_candidate_ranking.py"""
import copy
import hashlib
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
FIXTURE = ROOT / "contracts" / "fixtures" / "valid" / "pack.v3" / "synthetic_fintech.json"
MATCHER = "synth/lexicons/party_matcher.json"


def pack() -> dict:
    return json.loads(FIXTURE.read_text(encoding="utf-8"))


class Ranking(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)
        (self.dir / MATCHER).parent.mkdir(parents=True)
        (self.dir / MATCHER).write_text("{}", encoding="utf-8")

    def problems(self, doc: dict) -> str:
        return " | ".join(m for c, m in checks.check_understanding(doc, self.dir) if c == "understanding")

    def test_the_fixture_has_no_problem(self):
        self.assertEqual(self.problems(pack()), "")

    def test_the_weights_total_exactly_one(self):
        doc = pack()
        doc["understanding"]["ranking"]["features"][0]["weight"] = "0.36"
        self.assertIn("sum to", self.problems(doc))

    def test_each_field_is_a_candidate_features_key_that_fits_its_kind(self):
        for index, field, why in ((0, "currency", "tolerance"), (1, "amount_minor", "alias"), (2, "counterparty", "temporal"), (3, "direction", "exact"), (4, "known_party", "categorical")):
            doc = pack()
            doc["understanding"]["ranking"]["features"][index]["field"] = field
            self.assertIn(why, self.problems(doc), why)
        doc = pack()
        doc["understanding"]["ranking"]["features"][0]["field"] = "not_declared"
        self.assertIn("not_declared", self.problems(doc))

    def test_a_unit_field_is_a_declared_string_field(self):
        doc = pack()
        doc["understanding"]["ranking"]["features"][0]["unit_field"] = "not_declared"
        self.assertIn("unit_field", self.problems(doc))
        doc = pack()
        doc["understanding"]["ranking"]["features"][0]["unit_field"] = "amount_minor"
        self.assertIn("unit_field", self.problems(doc))

    def test_an_id_is_used_once_and_four_kinds_at_most_once(self):
        doc = pack()
        doc["understanding"]["ranking"]["features"][1]["id"] = doc["understanding"]["ranking"]["features"][0]["id"]
        self.assertIn("twice", self.problems(doc))
        doc = pack()
        extra = copy.deepcopy(doc["understanding"]["ranking"]["features"][0])
        extra["id"] = "second_tolerance"
        doc["understanding"]["ranking"]["features"].append(extra)
        self.assertIn("tolerance", self.problems(doc))

    def test_features_need_the_table_and_a_node_needs_its_matcher(self):
        doc = pack()
        del doc["candidate_features"]
        self.assertIn("candidate_features", self.problems(doc))
        doc = pack()
        doc["intent_nodes"][0]["disambiguation"]["party_matcher"]["matcher_ref"] = "synth/lexicons/missing.json"
        self.assertIn("missing.json", self.problems(doc))

    def test_expected_values_are_table_keys_with_values_of_their_set(self):
        doc = pack()
        doc["intent_nodes"][0]["disambiguation"]["party_matcher"]["expected_values"] = {"not_declared": "OUTGOING"}
        self.assertIn("not_declared", self.problems(doc))
        doc = pack()
        doc["intent_nodes"][0]["disambiguation"]["party_matcher"]["expected_values"] = {"direction": "SIDEWAYS"}
        self.assertIn("SIDEWAYS", self.problems(doc))

    def test_a_pack_at_v2_keeps_its_five_weights_check(self):
        doc = json.loads((ROOT / "contracts" / "fixtures" / "valid" / "pack.v2" / "with_slot_gates.json").read_text(encoding="utf-8"))
        doc["understanding"]["ranking"]["weights"]["amount"] = "0.9"
        self.assertIn("sum to", " | ".join(m for c, m in checks.check_understanding(doc, ROOT / "packs") if c == "understanding"))

    def test_the_schema_is_chosen_by_the_pack_major_version(self):
        self.assertEqual(checks.check_schema(pack()), [])
        doc = pack()
        doc["schema_version"] = "2.0"
        self.assertNotEqual(checks.check_schema(doc), [])


class ManifestV2(unittest.TestCase):
    def build(self, kind: str, name: str):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name) / "packs"
        sys.path.insert(0, str(Path(__file__).resolve().parent))
        import test_manifest as tm  # noqa: E402
        manifest = tm.build_root(root)
        doc = json.loads(manifest.read_text(encoding="utf-8"))
        src = tm.PACKS / "fintech/lexicons/party_matcher.json"
        rel = "fintech/lexicons/" + ("party_matcher.json" if kind == "party_matcher" else "recipient_matcher.json")
        (root / rel).parent.mkdir(parents=True, exist_ok=True)
        (root / rel).write_bytes(src.read_bytes())
        doc["version"] = 6
        doc["files"].append({"kind": kind, "path": rel, "sha256": hashlib.sha256(src.read_bytes()).hexdigest()})
        target = root / "fintech" / name
        target.write_text(json.dumps(doc, indent=2), encoding="utf-8")
        return root, target

    def test_a_v2_manifest_lists_party_matcher_and_passes(self):
        root, path = self.build("party_matcher", "manifest.v2.json")
        self.assertEqual(checks.check_manifest(path, root), [])

    def test_a_v2_manifest_refuses_the_old_kind_and_a_v1_manifest_refuses_the_new_one(self):
        root, path = self.build("recipient_matcher", "manifest.v2.json")
        self.assertTrue(checks.check_manifest(path, root))
        root, path = self.build("party_matcher", "manifest.v1.json")
        self.assertTrue(checks.check_manifest(path, root))

    def test_the_v2_schema_names_no_pack_and_the_manifest_id_is_the_packs_own(self):
        # A1189: a new file under packs/schemas may not add a pack identifier to the neutrality baseline; the id is checked against the pack file instead of a const.
        v2 = (ROOT / "packs/schemas/manifest.v2.json").read_text(encoding="utf-8")
        self.assertNotIn("fin.manifest", v2)
        root, path = self.build("party_matcher", "manifest.v2.json")
        self.assertEqual(checks.check_manifest(path, root), [])
        doc = json.loads(path.read_text(encoding="utf-8"))
        doc["manifest_id"] = "other.manifest"
        path.write_text(json.dumps(doc, indent=2), encoding="utf-8")
        self.assertTrue([m for _, m in checks.check_manifest(path, root) if "manifest_id" in m])
        doc["manifest_id"] = "NOT AN ID"
        path.write_text(json.dumps(doc, indent=2), encoding="utf-8")
        self.assertTrue(checks.check_manifest(path, root))

    def test_the_v2_schema_is_a_new_file_and_v1_is_frozen(self):
        v1 = json.loads((ROOT / "packs/schemas/manifest.v1.json").read_text(encoding="utf-8"))
        v2 = json.loads((ROOT / "packs/schemas/manifest.v2.json").read_text(encoding="utf-8"))
        self.assertIn("recipient_matcher", json.dumps(v1))
        self.assertNotIn("recipient_matcher", json.dumps(v2))
        self.assertIn("party_matcher", json.dumps(v2))


if __name__ == "__main__":
    unittest.main()
