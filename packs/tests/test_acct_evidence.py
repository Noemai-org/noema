"""PCK-09 (A1165, A1141, A1109): `acct` carries its own manifest, evidence mapping and reconciliation rules in its own directory. Run: python -m unittest discover -s packs/tests

Proves REQ-RES-001, REQ-OPS-003, INV-14, INV-19, INV-21, AGENT-16: the manifest pins the SHA-256 of the pack file, the mapping and the rules in the form `platform/packload` reads; the mapping
reads only the fields the pack declares; success is answered only on a positive read, and everything else stays INSUFFICIENT_EVIDENCE. The certainty tiers are copied, not chosen here. SYNTHETIC.
"""
import hashlib
import json
import unittest
from pathlib import Path

PACKS = Path(__file__).resolve().parent.parent
PACK = "acct_v1.json"
MANIFEST = "acct/manifest.v3.json"
MAPPING = "acct/evidence_mapping/mapping.v1.json"
RULES = "acct/recon_rules/rules.v1.json"
LIMITS = "acct/limits/trust_limits.json"


def load(path: str) -> dict:
    return json.loads((PACKS / path).read_text(encoding="utf-8"))


class Manifest(unittest.TestCase):
    def test_it_names_the_pack_and_the_ids_the_files_carry(self) -> None:
        m, mapping, rules = load(MANIFEST), load(MAPPING), load(RULES)
        self.assertEqual(sorted(m), ["expected", "files", "label", "manifest_id", "note", "version"])
        self.assertEqual((m["manifest_id"], m["version"], m["label"]), ("acct.manifest", 2, "SYNTHETIC"))  # A1320: version 2 lists the action graph
        self.assertEqual(m["expected"], {"evidence_mapping_id": f"{mapping['mapping_id']}@{mapping['version']}", "recon_rule_set_id": f"{rules['ruleset_id']}@{rules['version']}"})

    def test_it_pins_the_bytes_of_the_pack_the_mapping_and_the_rules(self) -> None:
        files = load(MANIFEST)["files"]
        self.assertEqual([(f["kind"], f["path"]) for f in files], [("pack", PACK), ("evidence_mapping", MAPPING), ("recon_rules", RULES), ("limits", LIMITS), ("explanation_vocabulary", "acct/explanation/vocabulary.json"), ("action_graph", "acct/graph/g1_contact.json"), ("limits", "acct/limits/governed_write_limits.json"), ("packet_labels", "acct/labels/packet_labels.json"), ("limits", "acct/limits/sealed_facts.json"), ("explanation_templates", "acct/templates/en-NG.forbidden.json"), ("explanation_templates", "acct/templates/en-NG.json")])  # A1151, A1320, A1372, A1377 (the pack's sealed-fact declaration is pinned too), A1539 (the en-NG templates and their forbidden-claim list)
        for f in files:
            self.assertEqual(f["sha256"], hashlib.sha256((PACKS / f["path"]).read_bytes()).hexdigest(), f["path"])


class Mapping(unittest.TestCase):
    def test_it_reads_only_what_the_pack_declares_and_every_enum_value(self) -> None:
        declared = {(d["entity"], d["source"]): d["fields"] for d in load(PACK)["evidence_descriptors"] if d["entity"] != "handoff"}  # EXE-18: Outcome alone reads the handoff, by its key; it is no evidence of a matter
        rows = load(MAPPING)["rows"]
        self.assertEqual([(r["entity"], r["source"]) for r in rows], list(declared))
        for row in rows:
            fields = declared[(row["entity"], row["source"])]
            for name, spec in row["fields"].items():
                self.assertIn(spec["path"], fields, name)
                self.assertEqual(sorted(spec["map"]), sorted(fields[spec["path"]]["values"]), name)

    def test_it_is_written_for_the_rule_set_and_gives_only_its_vocabulary(self) -> None:
        mapping, rules = load(MAPPING), load(RULES)
        self.assertEqual(mapping["ruleset"], f"{rules['ruleset_id']}@{rules['version']}")
        for row in mapping["rows"]:
            for name, spec in row["fields"].items():
                self.assertEqual(sorted(set(spec["map"].values())), sorted(rules["entities"][row["entity"]][name]["values"]), name)


class TargetVersion(unittest.TestCase):
    def test_the_profile_source_names_the_members_that_carry_its_version_token_and_its_complete_marker(self) -> None:  # A1425, INV-19, INV-21: version 2 adds target_versions
        mapping = load(MAPPING)
        self.assertEqual(mapping["version"], 2)
        self.assertEqual(mapping["target_versions"], [{"source": "acct.src.profile_system", "token": "version_token", "complete": "complete"}])
        self.assertEqual(load(MANIFEST)["expected"]["evidence_mapping_id"], "acct.map@2")

    def test_the_declared_source_is_the_one_source_of_the_pack_and_no_row_field_reads_the_token_members(self) -> None:  # A1425: the token is read by the mapping's own declaration, never as a row field
        mapping = load(MAPPING)
        self.assertEqual({row["source"] for row in mapping["rows"]}, {d["source"] for d in mapping["target_versions"]})
        for row in mapping["rows"]:
            for spec in row["fields"].values():
                self.assertNotIn(spec["path"], ("version_token", "complete"))


class Rules(unittest.TestCase):
    def test_success_needs_a_positive_read_and_nothing_else_confirms_anything(self) -> None:
        rules = load(RULES)
        self.assertEqual([(r["id"], r["classification"]) for r in rules["rules"]], [("A1", "CONTRADICTORY_STATE"), ("A2", "INSUFFICIENT_EVIDENCE"), ("A3", "SUCCESS_CONFIRMED"), ("A4", "REJECTED_CONFIRMED")])  # A1364
        self.assertEqual(rules["rules"][2]["condition"], "exists(profile where profile.status == 'KNOWN' and profile.contact_updated == 'YES') and not exists(unavailable where unavailable.required == true)")
        self.assertEqual(rules["rules"][3]["condition"], "exists(profile where profile.status == 'KNOWN' and profile.contact_updated == 'NO' and profile.new_contact_verified == 'YES') and not exists(unavailable where unavailable.required == true)")
        self.assertEqual(rules["fallback"]["classification"], "INSUFFICIENT_EVIDENCE")

    def test_the_limits_are_the_first_packs_values_copied_and_the_only_escalation_is_ownership(self) -> None:  # A1365, A1364
        acct, first = load(LIMITS), load("fintech/limits/trust_limits.json")
        self.assertEqual(acct["label"], "SYNTHETIC")
        for k, v in acct.items():
            if k not in ("pack_id", "escalation_reasons", "label"):
                self.assertEqual(v, first[k], k)
        self.assertEqual(acct["escalation_reasons"], [{"classification": "INSUFFICIENT_EVIDENCE", "reason_code": "acct.reason.ownership_not_verified"}])

    def test_the_certainty_tiers_are_the_fintech_rule_sets_own(self) -> None:  # AGENT-16: no number is chosen here
        self.assertEqual(load(RULES)["certainty"], load("fintech/recon_rules/rules.v1.json")["certainty"])


if __name__ == "__main__":
    unittest.main()
