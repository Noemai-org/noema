"""Checks for the three contracts of the control on a held action (UI-08; REQ-UI-003, REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12, INV-17, AGENT-13, AGENT-15; A2381; O9 of docs#485).

The rules these tests hold, each of which a hand mutant of a schema breaks:

  * a hold whose result is unknown lists a re-check and a recorded outcome and never an override or a refusal, and no other hold lists a re-check or a recorded outcome;
  * a control that is disabled carries the backend's reason and one that is enabled carries none;
  * every object is closed: a request that names a tenant, a person, a token or an `allowed` flag is refused, so the page cannot claim a permission;
  * an override, a refusal and a recorded outcome carry a reason (a run of digits is admitted: the ops store masks it, O9); a re-check carries none; only a recorded outcome carries what was observed;
  * the answer says recorded or refused, and a refusal carries a code.

All values are SYNTHETIC.
"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)


def errors(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def valid(name, stem):
    return json.loads((FIXTURES / "valid" / name / f"{stem}.json").read_text())


class HeldAction(unittest.TestCase):
    N = "console-held-action"

    def test_every_valid_fixture_passes_and_every_invalid_one_fails_for_its_own_keyword(self):
        for f in sorted((FIXTURES / "valid" / self.N).glob("*.json")):
            self.assertEqual(errors(self.N, json.loads(f.read_text())), [], f.name)
        exp = json.loads((FIXTURES / "invalid" / self.N / "expectations.json").read_text())
        self.assertTrue(exp)
        for stem, kw in exp.items():
            errs = errors(self.N, json.loads((FIXTURES / "invalid" / self.N / stem).read_text()))
            self.assertTrue(errs, stem)
            self.assertEqual(errs[0].validator, kw, stem)

    def test_an_unknown_result_never_lists_an_override_or_a_refusal(self):
        doc = valid(self.N, "sent_result_unknown")
        for kind in ("OVERRIDE", "REFUSE"):
            bad = copy.deepcopy(doc)
            bad["controls"].append({"kind": kind, "enabled": True, "disabled_reason": None})
            self.assertTrue(errors(self.N, bad), kind)
        self.assertEqual({c["kind"] for c in doc["controls"]}, {"RECHECK", "RECORD_OUTCOME"})

    def test_no_other_hold_lists_a_recheck_or_a_recorded_outcome(self):
        for stem in ("overridable", "override_not_allowed", "not_committed"):
            doc = valid(self.N, stem)
            for kind in ("RECHECK", "RECORD_OUTCOME"):
                bad = copy.deepcopy(doc)
                bad["controls"].append({"kind": kind, "enabled": True, "disabled_reason": None})
                self.assertTrue(errors(self.N, bad), f"{stem} {kind}")

    def test_a_disabled_control_carries_a_reason_and_an_enabled_one_none(self):
        doc = valid(self.N, "override_not_allowed")
        self.assertFalse(doc["controls"][0]["enabled"])
        doc["controls"][0]["disabled_reason"] = None
        self.assertTrue(errors(self.N, doc))
        ok = valid(self.N, "overridable")
        ok["controls"][0]["disabled_reason"] = "Not now."
        self.assertTrue(errors(self.N, ok))

    def test_the_five_states_are_the_whole_set(self):
        s = SCHEMAS["console-held-action.v1.json"]["properties"]["execution_state"]["enum"]
        self.assertEqual(s, ["NOT_COMMITTED", "NOT_SENT", "SENT_RESULT_UNKNOWN", "VERIFIED_HAPPENED", "VERIFIED_DID_NOT_HAPPEN"])

    def test_the_page_cannot_be_given_an_allowed_member_or_a_person(self):
        for k in ("allowed", "override_allowed", "operator", "tenant_id", "token"):
            bad = valid(self.N, "overridable")
            bad[k] = True
            self.assertTrue(errors(self.N, bad), k)


class HeldDecision(unittest.TestCase):
    N = "console-held-decision"

    def test_every_fixture(self):
        for f in sorted((FIXTURES / "valid" / self.N).glob("*.json")):
            self.assertEqual(errors(self.N, json.loads(f.read_text())), [], f.name)
        exp = json.loads((FIXTURES / "invalid" / self.N / "expectations.json").read_text())
        for stem, kw in exp.items():
            errs = errors(self.N, json.loads((FIXTURES / "invalid" / self.N / stem).read_text()))
            self.assertTrue(errs, stem)
            self.assertEqual(errs[0].validator, kw, stem)

    def test_no_member_claims_identity_or_permission(self):
        props = set(SCHEMAS["console-held-decision.v1.json"]["properties"])
        self.assertEqual(props, {"schema_version", "hold_version", "decision", "reason", "observed"})
        self.assertIs(SCHEMAS["console-held-decision.v1.json"]["additionalProperties"], False)

    def test_a_reason_with_a_digit_run_is_admitted_because_the_ops_store_masks_it(self):  # O9 (31 Dec 2026): masked by the standard redactor before it reaches the Record or the row; the token binds the words as typed
        for text in ("1234567890", "1234 5678 9", "12-34-56-78-9", "١٢٣٤٥"):
            ok = valid(self.N, "refuse")
            ok["reason"] = text
            self.assertEqual(errors(self.N, ok), [], text)
        node = SCHEMAS["console-held-decision.v1.json"]["properties"]["reason"]["oneOf"][0]
        self.assertNotIn("pattern", node)

    def test_the_reason_has_no_bound_in_the_contract_because_the_bound_is_the_enterprises(self):
        node = SCHEMAS["console-held-decision.v1.json"]["properties"]["reason"]["oneOf"][0]
        self.assertNotIn("maxLength", node)


class HeldResult(unittest.TestCase):
    N = "console-held-result"

    def test_every_fixture(self):
        for f in sorted((FIXTURES / "valid" / self.N).glob("*.json")):
            self.assertEqual(errors(self.N, json.loads(f.read_text())), [], f.name)
        exp = json.loads((FIXTURES / "invalid" / self.N / "expectations.json").read_text())
        for stem, kw in exp.items():
            errs = errors(self.N, json.loads((FIXTURES / "invalid" / self.N / stem).read_text()))
            self.assertTrue(errs, stem)
            self.assertEqual(errs[0].validator, kw, stem)


if __name__ == "__main__":
    unittest.main()
