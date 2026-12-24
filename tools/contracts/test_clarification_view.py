"""CON-07, UI-02 (REQ-UI-002, REQ-AMB-004, REQ-SEC-003; PERD 40.1 "Never shown"; INV-14; AGENT-13; AGENT-15): `clarification-view.v1` is the customer-safe projection of a
clarification step that asks for one slot's value (the SLOT mode of clarification.v1). It carries ONLY the question text the pack's template gave, the slot type, the accepted
input kind and the ID of the clarification request; never confidence, an internal key or `question_key`. A new contract, no earlier version. SYNTHETIC fixtures only (AGENT-25)."""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
NAME = "clarification-view.v1"
FOLDER = "clarification-view"  # a v1 contract's fixtures sit in a folder without the version
MEMBERS = ["accepted_input", "clarification_id", "question", "schema_version", "slot_type"]
# Everything the customer must never see of a clarification (PERD 40.1): the internal keys of clarification.v1 and of the slot it is about.
FORBIDDEN = ["confidence", "question_key", "slot", "candidate_set_id", "candidate_set_version", "options", "allow_none", "none_option_id", "mode", "attribute", "round",
             "expires_at", "tenant_id", "correlation_id", "decision_id", "intent_id", "resolved_ref", "status", "evidence", "source"]


def errs(doc):
    return list(validator_for(NAME, SCHEMAS, REGISTRY).iter_errors(doc))


def good(**over):
    doc = json.loads((FIXTURES / "valid" / FOLDER / "slot_text.json").read_text(encoding="utf-8"))
    doc.update(over)
    return doc


class TheShape(unittest.TestCase):
    def test_the_schema_exists_with_exactly_five_members_all_required_and_nothing_else(self):
        self.assertIn(NAME + ".json", SCHEMAS)
        s = SCHEMAS[NAME + ".json"]
        self.assertEqual(sorted(s["properties"]), MEMBERS)
        self.assertEqual(sorted(s["required"]), MEMBERS)
        self.assertIs(s["additionalProperties"], False)

    def test_the_description_names_the_projection_and_what_it_leaves_out(self):
        text = SCHEMAS[NAME + ".json"]["description"]
        for word in ("customer", "question_key", "confidence", "A905"):
            self.assertIn(word, text)

    def test_the_valid_fixture_passes(self):
        self.assertEqual(errs(good()), [])

    def test_the_slot_type_is_one_of_the_five_abstract_slot_types(self):
        for ok in ("Resource", "Quantity", "Party", "TimeRef", "Reference"):
            self.assertEqual(errs(good(slot_type=ok)), [], ok)
        for bad in ("Account", "quantity", "", None, 7):
            self.assertTrue(errs(good(slot_type=bad)), repr(bad))

    def test_the_accepted_input_is_a_closed_list_that_holds_text(self):
        self.assertEqual(errs(good(accepted_input="TEXT")), [])
        for bad in ("text", "VOICE", "OPTION", "", None):
            self.assertTrue(errs(good(accepted_input=bad)), repr(bad))

    def test_a947_the_projection_carries_no_request_id_and_takes_text_only(self):
        """A947: the step's one ID is `clarification_id`; no `request_id` member exists or is accepted, and `accepted_input` is the single value TEXT."""
        s = SCHEMAS[NAME + ".json"]
        self.assertNotIn("request_id", s["properties"])
        self.assertEqual(s["properties"]["accepted_input"]["enum"], ["TEXT"])
        self.assertTrue(errs(good(request_id="clr_01HZZZ2A")))
        doc = good()
        doc["request_id"] = doc.pop("clarification_id")
        self.assertTrue(errs(doc))

    def test_the_id_is_a_clarification_id(self):
        for bad in ("clr_", "clr_a", "CLR_abc", "req_abc", "", None, 7):
            self.assertTrue(errs(good(clarification_id=bad)), repr(bad))

    def test_the_question_is_one_to_three_hundred_characters_with_no_run_of_five_digits_of_any_script(self):
        for ok in ("When did it happen?", "x" * 300, "Which account, ending 1234?"):
            self.assertEqual(errs(good(question=ok)), [], ok)
        for bad in ("", "x" * 301, "Call 12345 now", "٠١٢٣٤ now", "１２３４５", None, 5, "4111,1111,1111,1111", "1,234,567,890"):
            self.assertTrue(errs(good(question=bad)), repr(bad))

    def test_a_missing_member_is_refused(self):
        for name in MEMBERS:
            doc = good()
            del doc[name]
            self.assertTrue(errs(doc), name)


class TheCustomerNeverSees(unittest.TestCase):
    def test_each_forbidden_member_is_refused(self):
        for name in FORBIDDEN:
            with self.subTest(name):
                self.assertTrue(errs(good(**{name: "x"})), name)

    def test_confidence_is_refused_whatever_its_shape(self):
        for value in (9000, 0.9, {"basis_points": 9000}, "high", None):
            self.assertTrue(errs(good(confidence=value)), repr(value))

    def test_the_question_key_is_refused_even_as_the_only_extra(self):
        self.assertTrue(errs(good(question_key="fin.clarify.when")))

    def test_the_projection_has_no_member_that_could_carry_one_of_them(self):
        s = SCHEMAS[NAME + ".json"]
        self.assertNotIn("patternProperties", s)
        self.assertNotIn("additionalItems", s)


class TheQuestionUsesTheCanonicalDigitRun(unittest.TestCase):
    def test_the_question_pattern_holds_both_canonical_rules_five_joined_and_ten_comma_joined(self):
        """Codex P2 on noema#1294: the question is held to the canonical guard of `tools/contracts/digit_run.py`, comma-grouped numbers included (A317 to A328, interim)."""
        from digit_run import NO_FIVE_JOINED, NO_TEN_COMMA_JOINED
        pattern = SCHEMAS[NAME + ".json"]["properties"]["question"]["pattern"]
        self.assertTrue(pattern.startswith("^" + NO_FIVE_JOINED + NO_TEN_COMMA_JOINED))


class TheFixtures(unittest.TestCase):
    def test_every_invalid_fixture_fails_and_each_is_listed(self):
        folder = FIXTURES / "invalid" / FOLDER
        expectations = json.loads((folder / "expectations.json").read_text(encoding="utf-8"))
        self.assertEqual({p.name for p in folder.glob("*.json")} - {"expectations.json"}, set(expectations))
        for name in expectations:
            self.assertTrue(errs(json.loads((folder / name).read_text(encoding="utf-8"))), name)

    def test_the_forbidden_members_each_have_an_invalid_fixture(self):
        names = {p.stem for p in (FIXTURES / "invalid" / FOLDER).glob("*.json")}
        for name in ("confidence_shown", "question_key_shown", "internal_slot_name_shown", "candidate_set_shown", "tenant_id_shown", "request_id_shown", "question_comma_grouped"):
            self.assertIn(name, names)


if __name__ == "__main__":
    unittest.main()
