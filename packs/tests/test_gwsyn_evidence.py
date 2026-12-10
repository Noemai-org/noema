"""BEN-35 (A1096, A1109): `gwsyn` declares an evidence mapping and a reconciliation rule set, bound as #1170 binds `acct`: a pack file, no manifest. Run: python -m unittest discover -s packs/tests

Proves A1096, A1109, A964, REQ-RES-001, INV-14, INV-19, AGENT-16: the mapping reads only the source fields the pack declares and names the rule set beside it, the rules answer only in
the core's closed set of classifications and hold no number but the certainty tiers (SYNTHETIC placeholders, copied), and nothing outside packs/benchmark/ takes them. SYNTHETIC.
"""
import json
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent.parent
PACKS = ROOT / "packs"
HOME = PACKS / "benchmark"  # benchmark-only; no tenant deployment mounts it
MAPPING = "gwsyn/evidence_mapping/mapping.v1.json"
RULES = "gwsyn/recon_rules/rules.v1.json"
PACK = "gwsyn_v1.json"


def load(path: Path) -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"))
    return doc


class BoundAsAcctIs(unittest.TestCase):
    def test_there_is_no_manifest(self) -> None:  # A1109: #1170 binds `acct` by its pack file alone, and manifest.v1 is not widened for a second id
        self.assertEqual([p.relative_to(HOME).as_posix() for p in HOME.rglob("*manifest*")], [])

    def test_the_mapping_and_the_rules_name_each_other(self) -> None:  # A1096: with no manifest to name them, the files must agree themselves
        mapping, rules = load(HOME / MAPPING), load(HOME / RULES)
        self.assertEqual(f"{mapping['mapping_id']}@{mapping['version']}", "gwsyn.map@1")
        self.assertEqual(mapping["ruleset"], f"{rules['ruleset_id']}@{rules['version']}")


class Mapping(unittest.TestCase):
    def test_every_state_of_every_declared_source_is_mapped_to_the_same_word_and_no_other(self) -> None:  # A1096, INV-19
        pack, mapping, rules = load(HOME / PACK), load(HOME / MAPPING), load(HOME / RULES)
        self.assertEqual((mapping["label"], mapping["ruleset"]), ("SYNTHETIC", "gwsyn.recon.rules@1"))
        rows = {r["entity"]: r for r in mapping["rows"]}
        self.assertEqual(sorted(rows), sorted(d["entity"] for d in pack["evidence_descriptors"]))
        for d in pack["evidence_descriptors"]:
            row = rows[d["entity"]]
            self.assertEqual(row["source"], d["source"])
            states = {name: spec["values"] for name, spec in d["fields"].items() if spec["type"] == "Enum"}
            self.assertEqual({spec["path"]: spec["map"] for spec in row["fields"].values()}, {name: {v: v for v in values} for name, values in states.items()})
            for field, spec in row["fields"].items():
                self.assertEqual(rules["entities"][d["entity"]][field], {"type": "Enum", "values": states[spec["path"]]})

    def test_no_source_is_given_a_target_version_token_it_does_not_declare(self) -> None:  # no connector, so no payload member to name
        self.assertNotIn("target_versions", load(HOME / MAPPING))


class Rules(unittest.TestCase):
    def test_the_entry_states_answer_in_the_closed_set(self) -> None:  # A1096, REQ-RES-001
        rules = load(HOME / RULES)
        closed = load(ROOT / "contracts/schemas/enums.v1.json")["$defs"]["TransactionClassification"]["enum"]
        self.assertEqual(sorted(rules["certainty"]), sorted(closed))
        got = [(r["id"], r["classification"]) for r in rules["rules"]]
        self.assertEqual(got, [("G1", "CONTRADICTORY_STATE"), ("G2", "EXECUTION_OUTCOME_UNKNOWN"), ("G3", "INSUFFICIENT_EVIDENCE"), ("G4", "REJECTED_CONFIRMED"), ("G5", "SUCCESS_CONFIRMED")])
        by_id = {r["id"]: r["condition"] for r in rules["rules"]}
        for rule_id, state in (("G2", "PENDING"), ("G4", "FAILED"), ("G5", "APPLIED")):
            self.assertIn(f"entry.status == 'KNOWN' and entry.state == '{state}'", by_id[rule_id])
        self.assertEqual(rules["fallback"]["classification"], "INSUFFICIENT_EVIDENCE")

    def test_two_answers_that_disagree_are_never_waited_out(self) -> None:  # AGENT-16: version 1 declares no lag, the fail-closed value
        rules = load(HOME / RULES)
        self.assertEqual((rules["version"], rules["label"], rules["derived"], rules["incompatible"]), (1, "SYNTHETIC", [], []))
        self.assertEqual(rules["single_valued"], [{"entity": "entry", "field": "state"}, {"entity": "hold", "field": "state"}, {"entity": "record", "field": "channel_updated"}])

    def test_the_only_numbers_are_the_version_and_the_certainty_tiers_copied_from_the_shipped_rule_set(self) -> None:  # AGENT-16: no new threshold
        rules = load(HOME / RULES)
        self.assertEqual(rules.pop("certainty"), load(PACKS / "fintech/recon_rules/rules.v1.json")["certainty"])
        self.assertEqual(rules.pop("version"), 1)

        def numbers(v: object) -> list[object]:
            if isinstance(v, dict):
                return [n for x in v.values() for n in numbers(x)]
            if isinstance(v, list):
                return [n for x in v for n in numbers(x)]
            return [v] if isinstance(v, (int, float)) and not isinstance(v, bool) else []

        self.assertEqual(numbers(rules), [])


class BenchTenantOnly(unittest.TestCase):
    def test_the_shipped_tenant_manifest_pins_nothing_of_it(self) -> None:  # A964
        text = (PACKS / "fintech/manifest.v1.json").read_text(encoding="utf-8")
        self.assertNotIn("gwsyn", text)
        self.assertNotIn("benchmark/", text)

    def test_every_file_of_it_is_inside_the_benchmark_folder_only(self) -> None:  # A964
        self.assertEqual(sorted(p.relative_to(PACKS).as_posix() for p in PACKS.rglob("*gwsyn*") if "tests" not in p.parts),
                         ["benchmark/gwsyn", "benchmark/gwsyn_v1.json", "benchmark/schemas/gwsyn"])


if __name__ == "__main__":
    unittest.main()
