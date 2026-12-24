"""PCK-09 (A859, plan v1.35): the `acct` pack v1, email and phone only. Run: python -m unittest discover -s packs/tests

Proves REQ-CAP-001, REQ-CAP-006, REQ-TRU-016, INV-14, INV-05 for the second pack that runs in one tenant beside `fin` (TRU-19). SYNTHETIC. Red first: these fail until packs/acct_v1.json
and its input schema exist.
"""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
PACK = ROOT / "packs" / "acct_v1.json"
INPUT_SCHEMA = ROOT / "packs" / "schemas" / "acct" / "update_contact_channel.v1.json"
CAP = "acct.cap.update_contact_channel"


def pack():
    return json.loads(PACK.read_text(encoding="utf-8"))


class AcctPackV1(unittest.TestCase):
    def test_the_pack_is_acct_and_has_one_governed_write_and_its_handoff(self):  # REQ-CAP-001
        p = pack()
        self.assertEqual(p["pack_id"], "acct")
        self.assertEqual([c["capability_id"] for c in p["capabilities"]], [CAP, "acct.cap.deliver_handoff"])  # EXE-18: the handoff, bound to DELIVER_HANDOFF

    def test_the_capability_is_a_guarded_update_with_the_governed_write_members(self):  # REQ-CAP-006
        c = pack()["capabilities"][0]
        gw = c["governed_write"]
        self.assertEqual(gw["archetype"], "GUARDED_UPDATE")
        self.assertEqual(gw["slot_key"]["family"], "acct.slot.contact_channel")
        self.assertIn(gw["min_connector_tier"], ("A", "B", "C"))
        self.assertTrue(gw["blind_spot"].strip())
        self.assertFalse(c["prohibited"])

    def test_the_input_schema_allows_email_and_phone_only(self):  # A860: email and phone only
        s = json.loads(INPUT_SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(sorted(s["properties"]["channel"]["enum"]), ["EMAIL", "PHONE"])
        self.assertIs(s["additionalProperties"], False)
        self.assertEqual(pack()["capabilities"][0]["input_schema"], "schemas/acct/update_contact_channel.v1.json")

    def test_a_contact_substitution_is_refused_by_a_pack_rule(self):  # A860: contact substitution refused
        p = pack()
        rules = [r for r in p["policy"]["rules"] if CAP in r["applies_to"] and r["effect"] == "REJECT"]
        self.assertTrue(rules, "no REJECT rule for a contact substitution")
        codes = {r["code"] for r in p["reason_catalogue"]}
        for r in rules:
            self.assertIn(r["reason_code"], codes)

    def test_every_identifier_is_in_the_acct_namespace_and_no_fin_term_appears(self):  # INV-14, REQ-TRU-016
        text = PACK.read_text(encoding="utf-8")
        self.assertIsNone(re.search(r'"fin\.', text))
        for c in pack()["reason_catalogue"]:
            self.assertTrue(c["code"].startswith("acct.reason."), c["code"])
        for r in pack()["policy"]["rules"]:
            self.assertTrue(r["rule_id"].startswith("acct.pol."), r["rule_id"])

    def test_the_account_node_ranks_with_equal_weights_and_an_exact_matcher(self):  # A981, REQ-AMB-003 (interim)
        p = pack()
        w = [float(f["weight"]) for f in p["understanding"]["ranking"]["features"]]  # pack.v3 (A1171)
        self.assertEqual(len(set(w)), 1)
        ref = p["intent_nodes"][0]["disambiguation"]["party_matcher"]["matcher_ref"]
        m = json.loads((Path(__file__).resolve().parents[1] / ref).read_text())
        self.assertEqual(set(m["tiers"]) - {"mark"}, {"exact"})
        self.assertIn("INTERIM", m["note"])

    def test_the_new_channel_kind_is_bound_to_a_slot_of_the_intent(self):  # A1095: what the person asked for
        p = pack()
        slot = {s["name"]: s for s in p["intent_nodes"][0]["slots"]}.get("new_channel_kind")
        self.assertIsNotNone(slot, "no slot carries new_channel_kind: the variable is unbound")
        self.assertEqual((slot["type"], slot["required"], sorted(slot["vocabulary"])), ("Reference", True, ["EMAIL", "PHONE"]))
        declared = p["predicate_variables"]["new_channel_kind"]
        self.assertEqual((declared["type"], sorted(declared["values"])), ("Enum", ["EMAIL", "PHONE"]))

    def test_the_current_channel_kind_is_bound_to_the_profile_system_not_to_the_person(self):  # A1095: what the enterprise holds
        p = pack()
        profile = next(d for d in p["evidence_descriptors"] if d["entity"] == "profile")
        self.assertEqual(profile["source"], "acct.src.profile_system")
        field = profile["fields"].get("current_channel_kind")
        self.assertIsNotNone(field, "no evidence field carries current_channel_kind: the variable is unbound")
        self.assertEqual((field["type"], sorted(field["values"])), ("Enum", ["EMAIL", "PHONE"]))
        self.assertNotIn("current_channel_kind", p["predicate_variables"], "a free variable of this name could be filled from the intent")
        self.assertNotIn("current_channel_kind", [s["name"] for s in p["intent_nodes"][0]["slots"]])

    def test_every_variable_a_rule_reads_is_a_slot_of_the_intent_or_a_field_of_a_declared_evidence_entity(self):  # A1095, A1391: nothing a rule reads is left unbound
        p = pack()
        slots = {s["name"] for s in p["intent_nodes"][0]["slots"]}
        entities = {d["entity"]: d["fields"] for d in p["evidence_descriptors"]}
        for rule in p["policy"]["rules"]:
            read = {name for name in p["predicate_variables"] if re.search(rf"(?<![.\w]){re.escape(name)}(?![.\w])", rule["condition"])}
            for name in read:
                if name in slots:
                    continue
                entity, _, field = name.partition(".")
                self.assertIn(field, entities.get(entity, {}), f"{rule['rule_id']}: {name} is neither a slot nor a field of a declared evidence entity")
                self.assertEqual(p["predicate_variables"][name]["type"], entities[entity][field]["type"], f"{name}: the variable and the descriptor field differ in type")
                self.assertEqual(sorted(p["predicate_variables"][name]["values"]), sorted(entities[entity][field]["values"]), f"{name}: the variable and the descriptor field differ in values")

    def test_the_substitution_rule_is_a_prohibition_that_reads_the_sealed_field_and_no_list(self):  # A860, A1095, A1391: its behaviour is proved through the real policy engine (cmd/core compose_scalarpolicy_test.go)
        rule = next(r for r in pack()["policy"]["rules"] if r["rule_id"] == "acct.pol.contact.deny_substitution")
        self.assertEqual((rule["class"], rule["effect"]), ("PROHIBITION", "REJECT"))
        self.assertIn("profile.current_channel_kind", rule["condition"])
        self.assertNotIn("exists(", rule["condition"], "a list read cannot be served: the profile is one sealed row")
        self.assertIn("new_channel_kind", rule["condition"])

    def test_the_subject_resource_kind_is_a_kind_the_governed_binding_holds(self):  # A1359, A1330: a grant's subject ref names the pack's kind, and the connector finds its target by that kind
        binding = json.loads((ROOT / "services" / "core" / "adapters" / "vellum" / "binding.json").read_text(encoding="utf-8"))
        slot = next(s for n in pack()["intent_nodes"] for s in n.get("slots", []) if s["name"] == "subject_resource")
        self.assertIn(slot["resource_kind"], binding["kinds"])
        self.assertIn(slot["resource_kind"], pack()["resource_kinds"])

    def test_no_money_capability_exists(self):  # INV-05, BD-08
        for c in pack()["capabilities"]:
            self.assertNotEqual(c["risk_class"], "R4_monetary_write")
            self.assertEqual(c["consequence_profile"]["financial"] in ("NONE", "LOW"), True, "a contact change moves no money")

    def test_a_recently_changed_contact_asks_for_an_approval_by_a_confirm_rule_that_reads_one_sealed_fact(self):  # A1565 (BEN-AUTH-0953; REQ-TRU-015, REQ-CAP-006; INV-14, INV-17): cooling-off is not enforced; the target says the contact changed recently
        p = pack()
        rule = next((r for r in p["policy"]["rules"] if r["rule_id"] == "acct.pol.contact.confirm_when_recently_changed"), None)
        self.assertIsNotNone(rule, "no CONFIRM rule for a recently changed contact")
        self.assertEqual((rule["effect"], rule["applies_to"]), ("CONFIRM", [CAP]))
        self.assertEqual(rule["condition"], "profile.contact_recently_changed == 'YES'")
        self.assertEqual(rule["params"], {"approver_requirement": "SELF"}, "A1572: the requester answers their own confirmation; no packet, no second identity")
        self.assertNotIn(rule["rule_id"], ("acct.pol.contact.permit_update",))
        self.assertIn(rule["rule_id"], p["trust_profiles"][0]["policy_templates"])
        self.assertIn(rule["reason_code"], [r["code"] for r in p["reason_catalogue"]])
        self.assertIn(rule["reason_code"], json.loads((ROOT / "packs" / "acct" / "labels" / "packet_labels.json").read_text(encoding="utf-8"))["reason"])
        for word in ("hour", "clock", "now", "elapsed", "ms"):
            self.assertNotRegex(rule["condition"], rf"\b{word}\b", "no clock or window arithmetic in Noema (A1349, A1371)")

    def test_the_fact_is_declared_by_the_descriptor_the_variable_the_mapping_and_the_rule_set(self):  # A1565: declared once, read from the target, never from the person
        p = pack()
        profile = next(d for d in p["evidence_descriptors"] if d["entity"] == "profile")
        self.assertEqual(profile["fields"]["contact_recently_changed"], {"type": "Enum", "values": ["YES", "NO"]})
        self.assertEqual(p["predicate_variables"]["profile.contact_recently_changed"], {"type": "Enum", "values": ["YES", "NO"]})
        mapping = json.loads((ROOT / "packs" / "acct" / "evidence_mapping" / "mapping.v1.json").read_text(encoding="utf-8"))
        self.assertEqual(mapping["rows"][0]["fields"]["contact_recently_changed"]["map"], {"YES": "YES", "NO": "NO"})
        rules = json.loads((ROOT / "packs" / "acct" / "recon_rules" / "rules.v1.json").read_text(encoding="utf-8"))
        self.assertEqual(rules["entities"]["profile"]["contact_recently_changed"]["values"], ["YES", "NO"])
        self.assertNotIn("contact_recently_changed", [s["name"] for s in p["intent_nodes"][0]["slots"]])


class ConditionsReadTheOneProfileRow(unittest.TestCase):
    """A1391, A1392, A1397 (GW1; REQ-TRU-004, REQ-TRU-005; INV-16, INV-19): the profile is one record, so the write node's conditions, which Trust reads from the sealed snapshot, read one field of its one
    sealed row as the scalar variable `profile.<field>`, declared in the pack's predicate variables and read from the evidence mapping's own row. They name no list, which would need an `id` the row does not
    carry. The outcome's predicate is not one of them: Outcome reads the effect rows of the connector, which carry the subject's id."""

    def conditions(self):
        graph = json.loads((ROOT / "packs" / "acct" / "graph" / "g1_contact.json").read_text(encoding="utf-8"))
        node = graph["nodes"][0]
        return node["preconditions"] + node["postconditions"]

    def test_no_condition_names_a_list_of_the_profile(self):
        for c in self.conditions():
            self.assertNotIn("exists(", c)
            self.assertNotIn("profile.id", c, "the one row carries no id of its own")

    def test_every_profile_variable_is_declared_and_is_a_field_of_the_mapping_row(self):
        declared = pack()["predicate_variables"]
        mapping = json.loads((ROOT / "packs" / "acct" / "evidence_mapping" / "mapping.v1.json").read_text(encoding="utf-8"))
        fields = next(r for r in mapping["rows"] if r["entity"] == "profile")["fields"]
        used = {m for c in self.conditions() for m in re.findall(r"\bprofile\.[a-z_]+", c)}
        self.assertEqual(sorted(used), ["profile.contact_updated", "profile.state"])
        for name in used:
            self.assertIn(name, declared)
            self.assertIn(name.split(".", 1)[1], fields)
            self.assertEqual(declared[name]["type"], "Enum")
            self.assertEqual(sorted(declared[name]["values"]), sorted(set(fields[name.split(".", 1)[1]]["map"].values())))


if __name__ == "__main__":
    unittest.main()


class AcctCaseReason(unittest.TestCase):
    """A1400 (A916, PERD 27.2): the governed write's idempotency key carries a case reason. The pack lists it in `case_reasons` and the write node names it as a `const` param, as pack data only."""

    def test_the_pack_has_a_case_reasons_catalogue_with_the_contact_change(self):
        p = pack()
        self.assertEqual([r["code"] for r in p["case_reasons"]], ["CONTACT_CHANNEL_UPDATE"])

    def test_the_write_node_carries_the_reason_as_a_const_param_the_pack_lists(self):
        p = pack()
        graph = json.loads((ROOT / "packs" / p["action_graph_files"][0]).read_text(encoding="utf-8"))
        node = next(n for n in graph["nodes"] if n["capability_id"] == CAP)
        reason = [x for x in node["params"] if x["name"] == "reason_code"]
        self.assertEqual(1, len(reason))
        self.assertEqual(["const", "name"], sorted(reason[0]))
        self.assertIn(reason[0]["const"], [r["code"] for r in p["case_reasons"]])

    def test_the_reason_is_an_optional_input_the_dispatcher_hands_to_the_connector_which_drops_it(self):
        c = pack()["capabilities"][0]
        self.assertEqual("reason_code", c["adapter_binding"]["param_map"]["reason_code"])
        s = json.loads(INPUT_SCHEMA.read_text(encoding="utf-8"))
        self.assertIn("reason_code", s["properties"])
        self.assertNotIn("reason_code", s["required"])
