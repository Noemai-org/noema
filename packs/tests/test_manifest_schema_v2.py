"""The pack manifest schema, version 2 (A1190, A1201; AGENT-15; INV-14): packs/schemas/manifest.v2.json.

Version 2 is version 1 with one change: `manifest_id` is no longer the constant `fin.manifest` but any `<name>.manifest`, so the schema names no pack (INV-14) and every pack's
manifest (fin, acct, gwsyn) validates against it. A pattern accepts any id of that shape, so which id is the right one is never the schema's: packcheck compares it with the pinned
pack file's own `pack_id`, and the core's loader with the id the tenant's binding names (A1201). Version 1 is kept unchanged for the record; nothing reads it any more. All data SYNTHETIC.
"""
import copy
import json
import unittest
from pathlib import Path

import jsonschema

PACKS = Path(__file__).resolve().parents[1]
V1 = PACKS / "schemas/manifest.v1.json"
V2 = PACKS / "schemas/manifest.v2.json"
MANIFESTS = {
    "fin": PACKS / "fintech/manifest.v2.json",  # PCK-07 (A1051): lists the matcher as `party_matcher`
    "acct": PACKS / "acct/manifest.v2.json",
    "gwsyn": PACKS / "benchmark/gwsyn/manifest.v1.json",
}


def load(path: Path) -> dict:
    assert path.is_file(), f"{path.relative_to(PACKS)} does not exist (A1201)"
    return json.loads(path.read_text(encoding="utf-8"))


def errors(doc) -> list:
    return list(jsonschema.Draft202012Validator(load(V2)).iter_errors(doc))


class ManifestSchemaV2(unittest.TestCase):
    def test_v2_is_a_valid_2020_12_schema_with_its_own_id(self):
        s = load(V2)
        jsonschema.Draft202012Validator.check_schema(s)
        self.assertEqual(s["$id"], "https://packs.noema.invalid/schemas/manifest.v2.json")

    def test_the_title_and_the_id_rule_name_no_pack(self):
        """A1190: the title stops naming `fin`; manifest_id is the pattern, not a constant."""
        s = load(V2)
        self.assertNotIn("fin", s["title"].lower())
        self.assertEqual(s["properties"]["manifest_id"], {"type": "string", "pattern": "^[a-z][a-z0-9_]*\\.manifest$", "not": {"pattern": "\n"}})  # `$` also matches before a final newline

    def test_v2_differs_from_v1_only_in_the_id_rule_the_title_and_the_description(self):
        """AGENT-15: one change per version; everything else a manifest may say is as it was, so no manifest that v1 accepted with a v1 id is refused by v2."""
        v1, v2 = load(V1), load(V2)
        for key in ("$id", "title", "description"):
            v1.pop(key), v2.pop(key)
        v1["properties"].pop("manifest_id"), v2["properties"].pop("manifest_id")
        # PCK-07 (A1051, additive): v2 also takes the matcher kind's neutral name, `party_matcher`, wherever it takes `recipient_matcher`; EXP-07 (A1151, additive): v2 also lists at
        # most one `explanation_vocabulary` file. Undoing those two additions (the kind and its line in the kind's description) leaves v1.
        undone = json.dumps(v2).replace('{"enum": ["recipient_matcher", "party_matcher"]}', '{"const": "recipient_matcher"}').replace('"recipient_matcher", "party_matcher", "explanation_vocabulary"]', '"recipient_matcher"]')
        undone = undone.replace("; at most one `explanation_vocabulary` file (A1151).", ".")
        self.assertEqual(v1, json.loads(undone))

    def test_v1_is_kept_unchanged(self):
        self.assertEqual(load(V1)["properties"]["manifest_id"], {"const": "fin.manifest"})

    def test_the_fin_acct_and_gwsyn_manifests_validate(self):
        for name, path in MANIFESTS.items():
            with self.subTest(pack=name):
                doc = load(path)
                self.assertEqual(doc["manifest_id"], f"{name}.manifest")
                self.assertEqual([e.message for e in errors(doc)], [])

    def test_an_id_off_the_shape_is_refused(self):
        doc = load(MANIFESTS["acct"])
        for bad in ("acct", "Acct.manifest", "acct.manifest.x", "acct.pack", ".manifest", "1acct.manifest", "ac-ct.manifest", "a.b.manifest", "acct.manifest\n", 7, None):
            with self.subTest(manifest_id=bad):
                d = copy.deepcopy(doc)
                d["manifest_id"] = bad
                self.assertTrue(errors(d), f"{bad!r} was accepted")


if __name__ == "__main__":
    unittest.main()
