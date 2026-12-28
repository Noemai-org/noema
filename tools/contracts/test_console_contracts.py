"""Checks for the first wave of the operator console's contracts (UI-08 phase 1; REQ-UI-003, REQ-TRU-017, REQ-AUD-003; SoT v1.18 §39, INV-12, AGENT-13, AGENT-15; A1875, A1900 to A1906).

Nine contracts, all responses (a request is the existing mode-change-request.v1 or confirmation-answer.v1): console-common (definitions only), console-session, console-handoff-list,
console-capabilities, console-mode-preview, console-mode-change-result, console-approvals-list, console-actions-list and console-action-detail. The rules these tests hold, each of which a hand mutant of a
schema breaks:

  * every object is closed, so a member nobody defined (a token, a tenant, an assignee, a queue, a priority, a close flag, a raw event, a hash) is refused;
  * no member a page could WRITE exists: no assignment, queue, priority, category, close, resolve, retry or resend member anywhere;
  * every free text is the one PlainText, Label or MaskedReference of console-common, which refuse a run of five digits (AGENT-13);
  * no channel product is named in a contract (A1900) and no industry term (INV-14);
  * the handoff row's delivery status and `opened` are two separate members (A1875), and the rules that tie them to the mode and the destination hold (A1855, A1879, A1891);
  * the action is nine stages in one fixed order; the approvals and the handoff list say money only as integer minor units with a currency.

All values are SYNTHETIC.
"""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from digit_run import DIGIT_RUN  # noqa: E402
from validate import FIXTURES, keywords, load_schemas, load_strict, make_registry, validator_for, walk  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
ID_BASE = "https://contracts.noema.invalid/"
NAMES = ["console-common", "console-session", "console-handoff-list", "console-capabilities", "console-mode-preview", "console-mode-change-result", "console-action-start", "console-action-result", "console-approvals-list", "console-actions-list",
         "console-action-detail"]
RESPONSES = [n for n in NAMES if n != "console-common"]
FILES = {n: f"{n}.v1.json" for n in NAMES}
# Members a page could write, or that would make the console a case manager (A1875: no assignment, queue, priority or case workflow).
WRITABLE = {"assigned_to", "assignee", "owner", "owner_queue", "queue", "priority", "category", "severity", "closed", "close", "resolved", "resolve", "status_to_set", "retry", "resend", "note", "comment",
            "tenant_id", "principal_id", "token", "csrf", "cookie", "session_id", "authn_ref", "hash", "payload", "events", "raw"}
# A contract never names a channel product (A1900) or an industry (INV-14). Lower case; matched against every property name, enum value and description.
PRODUCTS = ["slack", "teams", "webhook", "email", "sms", "whatsapp", "pagerduty", "jira", "servicenow", "zendesk", "vellum", "fineract"]
INDUSTRY = ["customer", "refund", "reversal", "settlement", "payment", "ledger", "debit", "credit", "beneficiary", "dispute", "loan"]


def validator(name):
    return validator_for(name, SCHEMAS, REGISTRY)


def fixture(kind, name, stem):
    return load_strict(FIXTURES / kind / name / f"{stem}.json")


def errors(name, document):
    return list(validator(name).iter_errors(document))


def names_and_values(schema):
    """Every property name and enum value of a schema, lower-cased."""
    out = []
    for _, node in walk(schema):
        if isinstance(node, dict):
            out += [k.lower() for k in node.get("properties", {})]
            out += [str(v).lower() for v in node.get("enum", [])]
    return out


def texts(schema):
    """Every property name, enum value and description of a schema, lower-cased."""
    out = names_and_values(schema)
    for _, node in walk(schema):
        if isinstance(node, dict) and isinstance(node.get("description"), str):
            out.append(node["description"].lower())
    return out


class TheSetExists(unittest.TestCase):
    """REQ-UI-003: contracts first. Each of the nine has a file, its own id and a row of the inventory."""

    def test_every_contract_is_a_2020_12_schema_with_its_own_id(self):
        for name, file in FILES.items():
            with self.subTest(name):
                self.assertIn(file, SCHEMAS)
                self.assertEqual(SCHEMAS[file]["$schema"], "https://json-schema.org/draft/2020-12/schema")
                self.assertEqual(SCHEMAS[file]["$id"], ID_BASE + file)

    def test_every_contract_has_a_valid_and_an_invalid_fixture_folder(self):
        for name in NAMES:
            with self.subTest(name):
                self.assertTrue(list((FIXTURES / "valid" / name).glob("*.json")))
                self.assertTrue(list((FIXTURES / "invalid" / name).glob("*.json")))

    def test_every_contract_has_one_inventory_row(self):
        inventory = (Path(__file__).resolve().parent.parent.parent / "contracts" / "INVENTORY.md").read_text(encoding="utf-8")
        for file in FILES.values():
            with self.subTest(file):
                self.assertEqual(inventory.count(f"| `{file}` |"), 1)


class EveryObjectIsClosed(unittest.TestCase):
    """INV-12, AGENT-15: a member nobody defined is refused, so a response cannot carry a token, a tenant, a person or a raw event."""

    def test_every_object_type_states_additional_properties_false(self):
        for name, file in FILES.items():
            for path, node in walk(SCHEMAS[file]):
                if isinstance(node, dict) and node.get("type") == "object":
                    with self.subTest(f"{name}{path}"):
                        self.assertIs(node.get("additionalProperties"), False)

    def test_every_response_requires_every_member_it_defines(self):
        # A member that is optional is a member a backend may forget; "No data" is a value, not an absence (A1903).
        for name in RESPONSES:
            for path, node in walk(SCHEMAS[FILES[name]]):
                if isinstance(node, dict) and node.get("type") == "object" and "properties" in node and "if" not in node:
                    with self.subTest(f"{name}{path}"):
                        self.assertEqual(set(node["required"]), set(node["properties"]))


class NothingToWrite(unittest.TestCase):
    """A1875, A1906 Q4: responses only. No member a page could write, no case management, no identity, no secret."""

    def test_no_property_name_anywhere_is_writable_or_an_identity_or_a_secret(self):
        for name, file in FILES.items():
            names = {k for _, node in walk(SCHEMAS[file]) if isinstance(node, dict) for k in node.get("properties", {})}
            with self.subTest(name):
                self.assertEqual(names & WRITABLE, set())

    def test_no_channel_product_and_no_industry_term_is_named(self):
        for name, file in FILES.items():
            blob = " ".join(texts(SCHEMAS[file]))
            for word in PRODUCTS + INDUSTRY:
                with self.subTest(f"{name} {word}"):
                    self.assertNotRegex(blob, rf"\b{word}\b")


# The members of console-action-detail.v1 (A110 and the Architect's ruling of 28 Dec 2026 on A1901 item 6 / A1905): a masked view built from stored tables. It carries no Record event, no hash, no payload;
# the reconstruction stays audit-only. The set is pinned exactly, so a new member fails here and is read by a person before it can merge.
ACTION_DETAIL_MEMBERS = {"schema_version", "as_of", "action_ref", "status", "status_text", "kill_switch", "stages", "check_again", "full_record_available", "kind", "state", "at", "text", "facts"}
RECORD_TOKENS = ["event", "hash", "payload", "signature", "digest", "prev", "sequence", "chain", "body", "raw", "key_id", "merkle", "anchor"]


def action_detail_members():
    """Every property name of console-action-detail.v1 and of every shared definition it references (the Fact), lower-cased."""
    names = {k.lower() for _, node in walk(SCHEMAS[FILES["console-action-detail"]]) if isinstance(node, dict) for k in node.get("properties", {})}
    for _, node in walk(SCHEMAS[FILES["console-common"]]):
        if isinstance(node, dict) and "Fact" in node.get("$defs", {}):
            names |= {k.lower() for _, n in walk(node["$defs"]["Fact"]) if isinstance(n, dict) for k in n.get("properties", {})}
    return names


class TheActionDetailCarriesNoRecordEvent(unittest.TestCase):
    """A110 keeps the reconstruction audit-only; the action detail is a different, masked view and must never gain a member that carries a Record event, a hash or a payload."""

    def test_no_member_of_the_action_detail_or_of_its_fact_is_a_record_event_a_hash_or_a_payload(self):
        for member in action_detail_members():
            with self.subTest(member):
                for token in RECORD_TOKENS:
                    self.assertNotIn(token, member)

    def test_the_members_of_the_action_detail_are_exactly_the_ruled_set_and_a_new_one_fails(self):
        own = {k.lower() for _, node in walk(SCHEMAS[FILES["console-action-detail"]]) if isinstance(node, dict) for k in node.get("properties", {})}
        self.assertEqual(own, ACTION_DETAIL_MEMBERS)


class OneVocabularyOfText(unittest.TestCase):
    """AGENT-13, PERD §40.1: every free text of every response is console-common's PlainText, Label, MaskedReference or OperatorLabel, which refuse a run of five digits."""

    TEXT_DEFS = {"PlainText", "Label", "MaskedReference", "OperatorLabel"}

    def test_the_four_text_types_refuse_five_digits_and_nothing_else_does_the_work(self):
        defs = SCHEMAS[FILES["console-common"]]["$defs"]
        for d in self.TEXT_DEFS:
            with self.subTest(d):
                self.assertEqual(defs[d]["pattern"], DIGIT_RUN, "the shared digit-run rule (a grouped card number is a run), not a private pattern")
                self.assertEqual(defs[d]["type"], "string")
                self.assertIn("maxLength", defs[d])

    def test_no_response_has_a_bare_string_member_except_ids_enums_and_constants(self):
        # A bare `{"type": "string"}` is text no pattern guards. Allowed: a string with a pattern (an id or a timestamp), an enum, a const, or a $ref.
        for name in RESPONSES:
            for path, node in walk(SCHEMAS[FILES[name]]):
                if isinstance(node, dict) and node.get("type") == "string" and "properties" not in node:
                    with self.subTest(f"{name}{path}"):
                        self.assertTrue({"pattern", "enum", "const"} & set(node), node)


class TheHandoffRow(unittest.TestCase):
    """A1855, A1875, A1879, A1891, A1906 Q3 to Q10: delivery and opened are separate; SHADOW sends and opens nothing; console-only has its own two states; a held send is a status."""

    def item(self):
        return SCHEMAS[FILES["console-handoff-list"]]["properties"]["items"]["items"]

    def test_delivery_status_and_opened_are_two_separate_required_members(self):
        item = self.item()
        self.assertIn("delivery", item["properties"])
        self.assertIn("opened", item["properties"])
        self.assertIn("delivery", item["required"])
        self.assertIn("opened", item["required"])
        self.assertNotIn("opened", item["properties"]["delivery"]["properties"])

    def test_the_status_values_are_exactly_the_nine_ruled_ones(self):
        values = self.item()["properties"]["delivery"]["properties"]["status"]["enum"]
        self.assertEqual(values, ["NOT_CONFIGURED", "SENDING", "DELIVERED_VERIFIED", "FAILED", "UNKNOWN", "HELD_SENDING_STOPPED", "WAITING_TO_BE_OPENED", "DELIVERED_OPENED", "NOT_SENT_SHADOW"])

    def test_there_is_no_seen_acknowledged_or_closed_value_and_no_member_for_one(self):
        names = set(names_and_values(SCHEMAS[FILES["console-handoff-list"]]))
        for word in ("seen", "acknowledged", "assigned", "assigned_to", "resolved", "closed", "snoozed", "queue", "priority"):
            self.assertNotIn(word, names)

    def test_every_valid_fixture_of_each_delivery_status_is_accepted(self):
        seen = set()
        for path in (FIXTURES / "valid" / "console-handoff-list").glob("*.json"):
            doc = load_strict(path)
            self.assertEqual(errors("console-handoff-list", doc), [], path.name)
            seen |= {i["delivery"]["status"] for i in doc["items"]}
        self.assertEqual(seen, set(self.item()["properties"]["delivery"]["properties"]["status"]["enum"]))


class TheCaseIsNineStagesInOrder(unittest.TestCase):
    """The Actions screen (A1901 item 6): request, understanding, evidence, decision, approval, grant, action, outcome, proof."""

    def test_the_stage_order_is_fixed_by_the_schema(self):
        stages = SCHEMAS[FILES["console-action-detail"]]["properties"]["stages"]
        self.assertEqual((stages["minItems"], stages["maxItems"]), (9, 9))
        kinds = [p["allOf"][1]["properties"]["kind"]["const"] for p in stages["prefixItems"]]
        self.assertEqual(kinds, ["REQUEST", "UNDERSTANDING", "EVIDENCE", "DECISION", "APPROVAL", "GRANT", "ACTION", "OUTCOME", "PROOF"])

    def test_an_unknown_stage_state_is_a_value_and_success_is_not(self):
        states = SCHEMAS[FILES["console-action-detail"]]["$defs"]["Stage"]["properties"]["state"]["enum"]
        self.assertIn("UNKNOWN", states)
        self.assertNotIn("SUCCESS", states)


class MoneyIsIntegerMinorUnits(unittest.TestCase):
    """A1903, M1 to M4: money is integer minor units with a currency; the contracts never sum currencies and never hold a float."""

    def test_the_approval_amount_is_the_shared_money_type(self):
        amount = SCHEMAS[FILES["console-approvals-list"]]["properties"]["items"]["items"]["properties"]["money"]
        self.assertIn({"$ref": ID_BASE + "money.v2.json#/$defs/Money"}, amount["oneOf"])

    def test_no_number_type_holds_money(self):
        for name, file in FILES.items():
            for path, node in walk(SCHEMAS[file]):
                if isinstance(node, dict) and node.get("type") == "number":
                    with self.subTest(f"{name}{path}"):
                        self.fail("a `number` member: money and counts are integers")


class FixturesAreHeldToTheirSchemas(unittest.TestCase):
    """Each valid fixture is accepted and each invalid one is refused, here as well as by validate.py, so a schema that loses a rule fails this file by name."""

    def test_valid_fixtures(self):
        for name in NAMES:
            for path in sorted((FIXTURES / "valid" / name).glob("*.json")):
                with self.subTest(f"{name}/{path.name}"):
                    definition = path.stem.split("__", 1)[0] if "__" in path.stem else None
                    v = validator_for(name, SCHEMAS, REGISTRY, definition)
                    self.assertEqual(list(v.iter_errors(load_strict(path))), [])

    def test_invalid_fixtures(self):
        for name in NAMES:
            expectations = load_strict(FIXTURES / "invalid" / name / "expectations.json")
            for path in sorted((FIXTURES / "invalid" / name).glob("*.json")):
                if path.name == "expectations.json":
                    continue
                with self.subTest(f"{name}/{path.name}"):
                    definition = path.stem.split("__", 1)[0] if "__" in path.stem else None
                    v = validator_for(name, SCHEMAS, REGISTRY, definition)
                    found = list(v.iter_errors(load_strict(path)))
                    self.assertTrue(found, "accepted, but must be refused")
                    self.assertIn(expectations[path.name], {k for e in found for k in keywords(e)})


if __name__ == "__main__":
    unittest.main()
