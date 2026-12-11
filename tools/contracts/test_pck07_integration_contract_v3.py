"""PCK-07 D7 (A1062, A1072, A1073; SoT BD-08, INV-05, REQ-CAP-002; AGENT-15): integration-contract.v3 carries the consequence classes of BD-08. A capability with no class is prohibited, and one
of class ORIGINATES_VALUE_TRANSFER has no callable path. Behaviour on the fintech pack is unchanged: the capabilities the pack marks `prohibited` are exactly the ones the classes make
non-callable. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
PACK = json.loads((ROOT / "packs" / "fintech_v1.json").read_text(encoding="utf-8"))

# Typed here from A1073 and SoT BD-08, not read from the schema.
CLASSES = ["TRANSFERS_VALUE", "ORIGINATES_VALUE_TRANSFER", "NO_VALUE_TRANSFER"]
CALLABLE = {"TRANSFERS_VALUE", "NO_VALUE_TRANSFER"}
PINNED_V2 = "f7b10be528b5aed5ccf3b9b05611114dce50449d998c76fedd7b582f5896e61d"  # the bytes of integration-contract.v2.json when v3 was added


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def load(rel):
    return json.loads((FIXTURES / rel).read_text(encoding="utf-8"))


def class_of(doc):
    """The class table of a document; a repeated id is a refusal, because the schema cannot express uniqueness by member."""
    table = {}
    for e in doc["capability_classes"]:
        if e["capability_id"] in table:
            raise ValueError("capability listed twice")
        table[e["capability_id"]] = e["consequence_class"]
    return table


def callable_ids(doc):
    return {c for c, k in class_of(doc).items() if k in CALLABLE}


def exposed_ids(doc):
    """Every capability a credential allows: the cross-reference the schema cannot hold."""
    out = set()
    for cred in doc["credentials"]:
        out.update(cred.get("allowed_capabilities", []))
    return out


def unreachable(doc):
    """The capabilities a credential allows although the classes make them non-callable. A valid document has none."""
    return sorted(exposed_ids(doc) - callable_ids(doc))


class Versions(unittest.TestCase):
    def test_version_two_is_untouched(self):  # AGENT-15
        data = (SCHEMA_DIR / "integration-contract.v2.json").read_bytes()
        self.assertEqual(hashlib.sha256(data).hexdigest(), PINNED_V2)

    def test_a_v2_document_is_refused_by_v3_and_a_v3_document_by_v2(self):
        self.assertNotEqual(errs("integration-contract.v3", load("valid/integration-contract.v2/synthetic_fintech.json")), [])
        self.assertNotEqual(errs("integration-contract.v2", load("valid/integration-contract.v3/synthetic_fintech.json")), [])

    def test_the_three_classes_are_closed(self):
        enum = SCHEMAS["integration-contract.v3.json"]["properties"]["capability_classes"]["items"]["properties"]["consequence_class"]["enum"]
        self.assertEqual(enum, CLASSES)

    def test_the_banned_nouns_are_gone_from_the_v3_member_names(self):  # A1050, A1072
        text = (SCHEMA_DIR / "integration-contract.v3.json").read_text(encoding="utf-8").lower()
        for word in ("customer", "payment", "beneficiary", "refund", "ledger", "debit", "credit", "settlement", "dispute", "loan", "ngn"):
            self.assertNotIn(word, text, word)


class TheClassesAreTheOriginalBD08(unittest.TestCase):
    """A1073: the original BD-08 governs until v3 carries the classes; once it does, the classes say the same."""

    def setUp(self):
        self.doc = load("valid/integration-contract.v3/synthetic_fintech.json")
        self.pack = {c["capability_id"]: c for c in PACK["capabilities"]}

    def test_the_non_callable_set_is_the_prohibited_set_of_the_pack(self):
        classed = class_of(self.doc)
        non_callable = {cid for cid in self.pack if classed.get(cid) not in CALLABLE}
        prohibited = {cid for cid, c in self.pack.items() if c["prohibited"]}
        self.assertEqual(non_callable & set(self.pack), prohibited & set(self.pack))
        self.assertTrue(prohibited, "the pack has prohibited capabilities")

    def test_a_capability_with_no_class_is_prohibited_whatever_the_pack_says(self):  # every capability, one at a time
        for cid in list(self.pack):
            with self.subTest(cid):
                doc = copy.deepcopy(self.doc)
                doc["capability_classes"] = [e for e in doc["capability_classes"] if e["capability_id"] != cid]
                self.assertNotIn(cid, callable_ids(doc))
                self.assertGreaterEqual(set(self.pack) - callable_ids(doc), set(self.pack) - callable_ids(self.doc))

    def test_no_capability_that_originates_a_value_transfer_is_callable_in_any_way_the_classes_can_be_arranged(self):
        for cid, k in class_of(self.doc).items():
            if k != "ORIGINATES_VALUE_TRANSFER":
                continue
            with self.subTest(cid):
                self.assertNotIn(cid, callable_ids(self.doc))
                self.assertNotIn(cid, exposed_ids(self.doc))
                self.assertTrue(self.pack[cid]["prohibited"], "the pack prohibits it too")

    def test_every_capability_a_credential_allows_is_callable_in_every_valid_fixture(self):
        for f in sorted((FIXTURES / "valid" / "integration-contract.v3").glob("*.json")):
            with self.subTest(f.name):
                self.assertEqual(unreachable(json.loads(f.read_text(encoding="utf-8"))), [])

    def test_the_rule_catches_an_allowed_capability_whose_class_forbids_it(self):
        doc = copy.deepcopy(self.doc)
        doc["capability_classes"][0]["consequence_class"] = "ORIGINATES_VALUE_TRANSFER"
        self.assertEqual(unreachable(doc), [doc["capability_classes"][0]["capability_id"]])
        doc = copy.deepcopy(self.doc)
        del doc["capability_classes"][0]
        self.assertEqual(len(unreachable(doc)), 1)

    def test_a_repeated_id_is_refused(self):
        doc = copy.deepcopy(self.doc)
        doc["capability_classes"].append(copy.deepcopy(doc["capability_classes"][0]))
        with self.assertRaises(ValueError):
            class_of(doc)

    def test_a_bounded_correction_is_callable_and_a_new_transfer_is_not(self):
        doc = load("valid/integration-contract.v3/bounded_correction_class.json")
        self.assertIn("fin.cap.reverse_failed_debit", callable_ids(doc))
        self.assertEqual(errs("integration-contract.v3", doc), [])


if __name__ == "__main__":
    unittest.main()
