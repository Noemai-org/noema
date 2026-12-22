"""PCK-07 (A1049, A1051; findings A6, A10, A11; INV-14, AGENT-04, AGENT-15): pack.v3 declares how candidates are resolved. `understanding.ranking.features[]` names each feature, its kind
(tolerance, exact, alias, temporal or categorical), the candidate field it reads, its weight and the members its kind needs, so no code names a feature or a field. The nodes are read at
intent-node.v2, whose `disambiguation.party_matcher` names the party matcher's data file. pack.v2 stays as it is. SYNTHETIC fixtures only (AGENT-25).
Usage: python3 -I tools/contracts/test_pck07_pack_v3.py"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)


def errs(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def base():
    return json.loads((FIXTURES / "valid" / "pack.v3" / "synthetic_fintech.json").read_text(encoding="utf-8"))


def with_feature(index, **change):
    doc = base()
    feature = doc["understanding"]["ranking"]["features"][index]
    for k, v in change.items():
        if v is None:
            feature.pop(k, None)
        else:
            feature[k] = v
    return doc


class Version(unittest.TestCase):
    def test_pack_v3_is_a_new_file_at_major_three_and_pack_v2_is_not_edited(self):
        s = SCHEMAS["pack.v3.json"]
        self.assertEqual(s["$id"], "https://contracts.noema.invalid/pack.v3.json")
        self.assertEqual(s["properties"]["schema_version"]["pattern"], "^3\\.[0-9]+$")
        self.assertEqual(SCHEMAS["pack.v2.json"]["properties"]["schema_version"]["pattern"], "^2\\.[0-9]+$")
        self.assertIn("amount_tolerance_ratio", SCHEMAS["pack.v2.json"]["$defs"]["Understanding"]["properties"]["ranking"]["properties"])

    def test_the_nodes_are_read_at_intent_node_v2(self):
        self.assertEqual(SCHEMAS["pack.v3.json"]["properties"]["intent_nodes"]["items"], {"$ref": "https://contracts.noema.invalid/intent-node.v2.json"})

    def test_the_fixture_is_accepted_and_names_the_five_kinds(self):
        doc = base()
        self.assertEqual(errs("pack.v3", doc), [])
        self.assertEqual(sorted(f["kind"] for f in doc["understanding"]["ranking"]["features"]), ["alias", "categorical", "exact", "temporal", "tolerance"])

    def test_a_pack_v2_document_and_a_v1_node_are_refused(self):
        v2 = base()
        v2["schema_version"] = "2.0"
        self.assertNotEqual(errs("pack.v3", v2), [])
        v1node = base()
        v1node["intent_nodes"][0]["disambiguation"]["matcher_ref"] = "x/y.json"
        self.assertNotEqual(errs("pack.v3", v1node), [])


class Ranking(unittest.TestCase):
    def test_the_five_named_weights_and_the_two_tolerances_of_v2_are_gone(self):
        props = SCHEMAS["pack.v3.json"]["$defs"]["Understanding"]["properties"]["ranking"]["properties"]
        self.assertEqual(sorted(props), ["absolute_floor", "features", "max_raw_candidates"])
        old = base()
        old["understanding"]["ranking"] = {"weights": {"amount": "1"}, "absolute_floor": "0.7", "max_raw_candidates": 20, "amount_tolerance_ratio": "0.01", "time_tolerance_seconds": 1}
        self.assertNotEqual(errs("pack.v3", old), [])

    def test_the_contract_names_no_feature_and_no_field(self):
        text = json.dumps(SCHEMAS["pack.v3.json"]["$defs"]["Understanding"]["properties"]["ranking"])
        for word in ("amount", "recipient", "currency", "direction", "relationship"):
            self.assertNotIn(word, text.replace("amount_tolerance", ""), word)

    def test_features_are_one_to_sixteen(self):
        doc = base()
        doc["understanding"]["ranking"]["features"] = []
        self.assertNotEqual(errs("pack.v3", doc), [])
        doc = base()
        doc["understanding"]["ranking"]["features"] = [dict(f, id=f"f{i}") for i, f in zip(range(17), [base()["understanding"]["ranking"]["features"][1]] * 17)]
        self.assertNotEqual(errs("pack.v3", doc), [])

    def test_each_kind_needs_its_own_members_and_no_other_kinds(self):
        self.assertNotEqual(errs("pack.v3", with_feature(0, tolerance_ratio=None)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, tolerance_seconds=5)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(2, tolerance_seconds=None)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(2, unit_field="currency")), [])
        self.assertNotEqual(errs("pack.v3", with_feature(2, tolerance_ratio="0.1")), [])
        for i in (1, 3, 4):
            self.assertNotEqual(errs("pack.v3", with_feature(i, tolerance_ratio="0.1")), [], i)
            self.assertNotEqual(errs("pack.v3", with_feature(i, tolerance_seconds=3)), [], i)
            self.assertNotEqual(errs("pack.v3", with_feature(i, unit_field="currency")), [], i)

    def test_member_shapes(self):
        self.assertNotEqual(errs("pack.v3", with_feature(0, kind="scaled")), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, id="Upper")), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, id="x" * 33)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, field="Upper")), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, weight=0.35)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, weight="-1")), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, tolerance_ratio=0.01)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(2, tolerance_seconds=-1)), [])
        self.assertNotEqual(errs("pack.v3", with_feature(0, extra="x")), [])
        doc = base()
        del doc["understanding"]["ranking"]["features"][0]["weight"]
        self.assertNotEqual(errs("pack.v3", doc), [])

    def test_the_floor_and_the_bound_stay(self):
        doc = base()
        doc["understanding"]["ranking"]["max_raw_candidates"] = 21
        self.assertNotEqual(errs("pack.v3", doc), [])
        doc = base()
        del doc["understanding"]["ranking"]["absolute_floor"]
        self.assertNotEqual(errs("pack.v3", doc), [])


class Matcher(unittest.TestCase):
    def test_a_node_names_its_party_matcher_and_the_value_it_expects(self):
        doc = copy.deepcopy(base())
        pm = doc["intent_nodes"][0]["disambiguation"]["party_matcher"]
        self.assertTrue(pm["matcher_ref"].endswith(".json"))
        self.assertEqual(errs("pack.v3", doc), [])
        self.assertIn("expected_values", pm)


if __name__ == "__main__":
    unittest.main()
