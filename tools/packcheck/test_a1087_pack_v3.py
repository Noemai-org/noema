"""PCK-07 (A1087, A1088, A1097; A1071; INV-14, AGENT-15): three additions to pack.v3 and the pack checker's rules for them.
  - `archetype_bindings`: which neutral archetype each bound capability is;
  - `subject_variable` on an outcome binding: the predicate variable that names the subject;
  - `units[]` in the fintech pack, where a currency unit is allowed only if the one exponent table lists it, with that exponent (A1088).
And A1097: a malformed pack-declared candidate field is refused.
Usage: python3 -I tools/packcheck/test_a1087_pack_v3.py"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = ROOT / "packs" / "fintech_v1.json"
WORK = ROOT / "packs" / "fixtures" / "workitems" / "fintech_v1.json"  # a pack that binds work items (A2309: the shipped pack binds none)


def pack(path: Path = PACK) -> dict:
    return json.loads(path.read_text(encoding="utf-8"))


def problems(edit, path: Path = PACK) -> list[str]:
    doc = copy.deepcopy(pack(path))
    edit(doc)
    return [f"{area}: {message}" for area, message in checks.run(path, pack=doc)]


class ArchetypeBindings(unittest.TestCase):
    def test_a_pack_with_work_items_binds_each_archetype_once(self) -> None:
        self.assertEqual(
            {b["archetype"]: b["capability_id"] for b in pack(WORK).get("archetype_bindings", [])},
            {
                "CREATE_WORK_ITEM": "fin.cap.create_escalation_case",
                "ROUTE_WORK_ITEM": "fin.cap.route_to_internal_owner",
                "APPEND_EVIDENCE": "fin.cap.record_investigation_evidence",
                "LOG_REFERENCE": "fin.cap.log_complaint_reference",
            },
        )
        self.assertEqual(checks.run(WORK), [])

    def test_a_binding_of_an_undeclared_capability_is_refused(self) -> None:
        found = problems(lambda p: p["archetype_bindings"][0].update({"capability_id": "fin.cap.not_declared"}), WORK)
        self.assertTrue(any("archetype_bindings" in m and "not declared" in m for m in found), found)

    def test_a_prohibited_capability_has_no_binding(self) -> None:
        found = problems(lambda p: p["archetype_bindings"][0].update({"capability_id": "fin.cap.transfer_funds"}), WORK)
        self.assertTrue(any("archetype_bindings" in m and "non-prohibited write" in m for m in found), found)

    def test_one_capability_and_one_archetype_are_bound_once(self) -> None:
        found = problems(lambda p: p["archetype_bindings"][1].update({"capability_id": p["archetype_bindings"][0]["capability_id"]}), WORK)
        self.assertTrue(any("archetype_bindings" in m and "bound twice" in m for m in found), found)
        found = problems(lambda p: p["archetype_bindings"][1].update({"archetype": p["archetype_bindings"][0]["archetype"]}), WORK)
        self.assertTrue(any("archetype_bindings" in m and "two capabilities" in m for m in found), found)


class SubjectVariable(unittest.TestCase):
    def test_a_binding_that_binds_the_subject_names_its_variable(self) -> None:
        for b in pack()["outcome_bindings"] + pack(WORK)["outcome_bindings"]:
            subjects = [n for n, source in b["variables"].items() if source == "SUBJECT"]
            if subjects:
                self.assertEqual(b.get("subject_variable"), subjects[0], b["capability_id"])

    def test_a_subject_variable_the_binding_does_not_bind_is_refused(self) -> None:
        found = problems(lambda p: p["outcome_bindings"][0].update({"subject_variable": "not_a_variable"}))
        self.assertTrue(any("subject_variable" in m for m in found), found)

    def test_the_epoch_is_never_the_subject(self) -> None:
        def edit(p: dict) -> None:
            b = next(b for b in p["outcome_bindings"] if "EPOCH" in b["variables"].values())
            b["subject_variable"] = next(n for n, source in b["variables"].items() if source == "EPOCH")

        found = problems(edit, WORK)
        self.assertTrue(any("subject_variable" in m for m in found), found)


class Units(unittest.TestCase):
    def test_the_fintech_pack_declares_its_one_unit(self) -> None:
        self.assertEqual([(u["code"], u["minor_exponent"]) for u in pack().get("units", [])], [("NGN", 2)])

    def test_an_exponent_that_conflicts_with_the_table_is_refused(self) -> None:
        found = problems(lambda p: p["units"][0].update({"minor_exponent": 3}))
        self.assertTrue(any("units" in m and "exponent" in m for m in found), found)

    def test_a_currency_the_table_does_not_list_is_refused(self) -> None:
        found = problems(lambda p: p["units"].append({"code": "ZZZ", "minor_exponent": 2, "display_patterns": ["{major}.{minor} ZZZ"]}))
        self.assertTrue(any("units" in m and "currencies.json" in m for m in found), found)

    def test_a_unit_value_of_a_candidate_field_must_be_a_declared_unit(self) -> None:
        def edit(p: dict) -> None:
            next(r for r in p["candidate_features"] if r["key"] == "currency")["values"] = ["NGN", "ZZZ"]

        found = problems(edit)
        self.assertTrue(any("units" in m and "currency" in m for m in found), found)


class MalformedCandidateField(unittest.TestCase):
    """A1097: the replacement for the assertion that a five-digit field value raises, at the pack's level: a candidate field the pack declares wrongly is refused."""

    def refused(self, edit) -> None:
        self.assertNotEqual(problems(edit), [])

    def row(self, p: dict, key: str) -> dict:
        return next(r for r in p["candidate_features"] if r["key"] == key)

    def test_a_value_type_the_contract_does_not_have(self) -> None:
        self.refused(lambda p: self.row(p, "account_last4").update({"value_type": "ACCOUNT_NUMBER"}))

    def test_a_key_that_is_not_a_key(self) -> None:
        self.refused(lambda p: self.row(p, "account_last4").update({"key": "Account-Last4"}))

    def test_a_filter_that_does_not_fit_the_value_type(self) -> None:
        self.refused(lambda p: self.row(p, "account_last4").update({"filter": "RANGE"}))

    def test_a_value_set_on_a_field_that_filters_no_value(self) -> None:
        self.refused(lambda p: self.row(p, "account_last4").update({"values": ["X"]}))

    def test_an_unknown_member(self) -> None:
        self.refused(lambda p: self.row(p, "account_last4").update({"mask": False}))

    def test_a_value_the_masked_string_rule_would_refuse_in_every_row(self) -> None:
        # candidates-response.v3 MaskedString: no run of five digits. A pack that offers such a value declares a field no row can carry.
        found = problems(lambda p: self.row(p, "direction")["values"].append("ACCT_12345"))
        self.assertTrue(any("direction" in m and "five digits" in m for m in found), found)

    def test_the_same_field_declared_twice(self) -> None:
        found = problems(lambda p: p["candidate_features"].append(copy.deepcopy(self.row(p, "account_last4"))))
        self.assertTrue(any("account_last4" in m and "twice" in m for m in found), found)


if __name__ == "__main__":
    unittest.main()
