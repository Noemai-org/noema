"""PCK-07 (A1108; INV-14, AGENT-04, AGENT-15): a `candidate_features` row may say which role of the core's SourceReader port fills it, so the core maps what a source returns to the pack's field
without knowing any field's name. The roles are a closed, neutral list that the port defines; the schema's list is the same one.
Usage: python3 -I tools/packcheck/test_a1108_source_role.py"""
import copy
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = ROOT / "packs" / "fintech_v1.json"
PORT = ROOT / "services" / "core" / "platform" / "sourceread" / "roles.go"


def pack() -> dict:
    return json.loads(PACK.read_text(encoding="utf-8"))


def rows(doc: dict) -> dict:
    return {r["key"]: r for r in doc["candidate_features"]}


def problems(edit) -> list[str]:
    doc = copy.deepcopy(pack())
    edit(doc)
    return [f"{area}: {message}" for area, message in checks.run(PACK, pack=doc)]


def schema_roles() -> list:
    schema = json.loads((ROOT / "contracts" / "schemas" / "pack.v3.json").read_text(encoding="utf-8"))
    return schema["properties"]["candidate_features"]["items"]["properties"].get("source_role", {}).get("enum", [])


class SourceRole(unittest.TestCase):
    def test_the_schema_lists_the_roles_the_port_defines_in_order(self) -> None:
        declared = re.findall(r'^\tRole\w+\s+SourceRole = "([A-Z_]+)"', PORT.read_text(encoding="utf-8"), re.MULTILINE)
        self.assertTrue(declared)
        self.assertEqual(schema_roles(), declared)

    def test_the_fintech_pack_says_which_role_fills_each_field(self) -> None:
        self.assertEqual(
            {key: row.get("source_role") for key, row in rows(pack()).items()},
            {
                "amount_minor": "QUANTITY_MINOR",
                "currency": "UNIT",
                "occurred_at": "OCCURRED_AT",
                "counterparty": "PARTY_NAME",
                "known_party": "PARTY_KNOWN",
                "direction": "DIRECTION",
                "account_last4": "CONTAINER_SUFFIX",
                "recipient_last4": "PARTY_CONTAINER_SUFFIX",
                "counterparty_ordinal": "PARTY_ORDINAL",
            },
        )
        self.assertEqual(checks.run(PACK), [])

    def test_the_role_is_optional(self) -> None:
        # AMB-03: a value that a source may leave out is known by its role alone, so a label may not show it without one; every other field needs none.
        self.assertEqual(problems(lambda p: [r.pop("source_role", None) for r in p["candidate_features"] if r["key"] != "recipient_last4"]), [])
        self.assertTrue(any("recipient_last4" in m for m in problems(lambda p: rows(p)["recipient_last4"].pop("source_role"))))

    def test_a_role_the_port_does_not_define_is_refused(self) -> None:
        found = problems(lambda p: rows(p)["amount_minor"].update({"source_role": "BALANCE"}))
        self.assertTrue(any("source_role" in m for m in found), found)

    def test_two_fields_cannot_take_the_same_role(self) -> None:
        found = problems(lambda p: rows(p)["counterparty"].update({"source_role": "UNIT"}))
        self.assertTrue(any("candidate_features" in m and "UNIT" in m and "two fields" in m for m in found), found)

    def test_the_roles_name_no_industry(self) -> None:
        terms = json.loads((ROOT / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))["terms"]
        self.assertTrue(schema_roles())
        for role in schema_roles():
            for term in (*terms, "account", "amount", "currency"):
                self.assertNotIn(term.lower(), role.lower(), role)


if __name__ == "__main__":
    unittest.main()
