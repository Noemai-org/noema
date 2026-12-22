"""CON-07, UI-02 (A998; REQ-UI-001, REQ-UI-002, REQ-SEC-003; PERD §39.2, §40.1 "Never shown"; AGENT-15): `sse-event.v2` carries `clarification-view.v1`.

sse-event.v1 is not edited (its bytes are pinned here). v2 carries every event shape of v1 by reference, so every valid v1 event is a valid v2 event, and adds one shape of the
`clarification` event: a `view` member that holds the customer-safe projection of a clarification that asks for one slot's value. The five event kinds of PERD §39.2 stay five.
No emitter is built here (EL, after G1). SYNTHETIC fixtures only (AGENT-25)."""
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
V1_SHA256 = "018e5f3c7b840bbc8e03b318f9d25230a314dbbad4fdad1260d0ab521c01c903"
# PERD §39.2: the five event kinds of the stream. A998 adds a shape, not a kind.
EVENT_KINDS = {"progress", "clarification", "confirmation", "answer", "error"}
# Everything the customer must never see of a clarification (PERD §40.1): the same list the view's own test refuses member by member.
FORBIDDEN = ["confidence", "question_key", "slot", "candidate_set_id", "candidate_set_version", "options", "allow_none", "none_option_id", "mode", "attribute", "round",
             "expires_at", "tenant_id", "correlation_id", "decision_id", "intent_id", "resolved_ref", "status", "evidence", "source"]
V1_EVENTS = sorted((FIXTURES / "valid" / "sse-event").glob("*.json"))


def errs(doc, name="sse-event.v2"):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def view_event(**over):
    doc = json.loads((FIXTURES / "valid" / "sse-event.v2" / "clarification_view.json").read_text(encoding="utf-8"))
    doc.update(over)
    return doc


class V1IsUntouched(unittest.TestCase):
    def test_v1_bytes_are_pinned(self):
        self.assertEqual(hashlib.sha256((ROOT / "contracts" / "schemas" / "sse-event.v1.json").read_bytes()).hexdigest(), V1_SHA256)

    def test_v1_refuses_the_view_event(self):
        self.assertTrue(errs(view_event(), "sse-event.v1"))


class EveryV1EventIsAV2Event(unittest.TestCase):
    def test_the_v1_fixtures_exist(self):
        self.assertEqual({p.stem for p in V1_EVENTS}, {"progress", "clarification", "confirmation", "answer", "error", "error_not_found"})

    def test_each_valid_v1_event_is_a_valid_v2_event(self):
        for path in V1_EVENTS:
            with self.subTest(path.name):
                self.assertEqual(errs(json.loads(path.read_text(encoding="utf-8"))), [])

    def test_each_invalid_v1_event_stays_invalid_as_v2(self):
        for path in sorted((FIXTURES / "invalid" / "sse-event").glob("*.json")):
            if path.name == "expectations.json":
                continue
            with self.subTest(path.name):
                self.assertTrue(errs(json.loads(path.read_text(encoding="utf-8"))))


class TheViewEvent(unittest.TestCase):
    def test_the_schema_exists_and_carries_the_view_by_reference_not_by_copy(self):
        schema = SCHEMAS["sse-event.v2.json"]
        self.assertEqual(schema["$id"], "https://contracts.noema.invalid/sse-event.v2.json")
        shape = schema["$defs"]["ClarificationView"]
        self.assertEqual(shape["properties"]["view"], {"$ref": "https://contracts.noema.invalid/clarification-view.v1.json"})
        self.assertEqual(sorted(shape["properties"]), ["at", "event", "schema_version", "view"])
        self.assertIs(shape["additionalProperties"], False)
        self.assertEqual(sorted(shape["required"]), ["at", "event", "schema_version", "view"])

    def test_the_stream_still_has_the_five_event_kinds_of_perd_39_2(self):
        schema = SCHEMAS["sse-event.v2.json"]
        kinds = {SCHEMAS["sse-event.v1.json"]["$defs"][ref.rsplit("/", 1)[1]]["properties"]["event"]["const"] for ref in
                 (o["$ref"] for o in schema["oneOf"] if "sse-event.v1" in o["$ref"])}
        kinds.add(schema["$defs"]["ClarificationView"]["properties"]["event"]["const"])
        self.assertEqual(kinds, EVENT_KINDS)
        self.assertEqual(len(schema["oneOf"]), 6)

    def test_the_view_event_is_valid_and_a_card_event_is_still_valid(self):
        self.assertEqual(errs(view_event()), [])
        card = json.loads((FIXTURES / "valid" / "sse-event" / "clarification.json").read_text(encoding="utf-8"))
        self.assertEqual(errs(card), [])

    def test_a_clarification_carries_exactly_one_of_a_card_and_a_view(self):
        card = json.loads((FIXTURES / "valid" / "sse-event" / "clarification.json").read_text(encoding="utf-8"))
        both = view_event(card=card["card"])
        self.assertTrue(errs(both))
        neither = view_event()
        del neither["view"]
        self.assertTrue(errs(neither))

    def test_no_event_name_is_added(self):
        self.assertTrue(errs(view_event(event="clarification_view")))
        self.assertTrue(errs(view_event(event="question")))

    def test_the_view_inside_the_event_refuses_every_member_the_customer_must_not_see(self):
        for member in FORBIDDEN:
            with self.subTest(member):
                doc = view_event()
                doc["view"][member] = "x"
                self.assertTrue(errs(doc), f"the view event accepted {member}")

    def test_the_event_itself_refuses_those_members_too(self):
        for member in FORBIDDEN:
            with self.subTest(member):
                doc = view_event()
                doc[member] = "x"
                self.assertTrue(errs(doc), f"the view event accepted {member} beside the view")

    def test_the_view_keeps_its_own_rules(self):
        for question in ("Was it 4111 1111 1111 1111 that you meant?", "", "x" * 301):
            with self.subTest(question[:12]):
                doc = view_event()
                doc["view"] = copy.deepcopy(doc["view"])
                doc["view"]["question"] = question
                self.assertTrue(errs(doc))
        doc = view_event()
        doc["view"]["accepted_input"] = "CHOICE"
        self.assertTrue(errs(doc))

    def test_the_description_says_what_this_version_is(self):
        text = SCHEMAS["sse-event.v2.json"]["description"]
        for phrase in ("A998", "sse-event.v1", "clarification-view.v1", "five event kinds", "not edited"):
            self.assertIn(phrase, text)


class TheInventoryAndTheNote(unittest.TestCase):
    def test_the_inventory_has_a_row_and_the_readme_has_a_migration_note(self):
        inventory = (ROOT / "contracts" / "INVENTORY.md").read_text(encoding="utf-8")
        self.assertIn("| `sse-event.v2.json` |", inventory)
        self.assertIn("**Migration note (AGENT-15), sse-event.v2", inventory)
        readme = (ROOT / "contracts" / "README.md").read_text(encoding="utf-8")
        self.assertIn("## sse-event.v2", readme)
        self.assertIn("Migration note", readme.split("## sse-event.v2", 1)[1].split("\n## ", 1)[0])


if __name__ == "__main__":
    unittest.main()
