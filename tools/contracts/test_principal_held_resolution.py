"""Checks for the `principal_held` slot resolution of intent-node.v2 (A1396, GW1; REQ-INT-001, REQ-TRU-003, INV-12, INV-14, INV-19; AGENT-15).

A slot with `resolution: principal_held` is one the model leaves unresolved and Trust resolves from the list of subjects of that kind the session's principal holds. It is an additional
value of an optional member: no document valid before is invalid now, so the file stays `v2` (AGENT-15 migration note in contracts/INVENTORY.md). All values are SYNTHETIC.
"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import load_schemas, make_registry, validator_for  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
NODE = json.loads((ROOT / "contracts" / "fixtures" / "valid" / "intent-node.v2" / "investigate_without_party_matcher.json").read_text())


def errors(doc):
    return list(validator_for("intent-node.v2", SCHEMAS, REGISTRY).iter_errors(doc))


def with_resolution(value):
    doc = copy.deepcopy(NODE)
    doc["slots"][0]["resolution"] = value
    return doc


class PrincipalHeld(unittest.TestCase):
    def test_a_resource_slot_may_be_resolved_from_what_the_principal_holds(self):
        self.assertEqual(errors(with_resolution("principal_held")), [])

    def test_the_known_value_still_holds_and_no_other_word_is_accepted(self):
        self.assertEqual(errors(with_resolution("candidate_search")), [])
        for bad in ("held", "principal-held", "PRINCIPAL_HELD", "", None, True, 1, ["principal_held"]):
            self.assertTrue(errors(with_resolution(bad)), f"resolution {bad!r} is accepted")


if __name__ == "__main__":
    unittest.main()
