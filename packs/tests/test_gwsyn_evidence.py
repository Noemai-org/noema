"""BEN-35 (A1096, A1109, A1141, A1142): `gwsyn` carries its own manifest, evidence mapping and reconciliation rules in its own directory. Run: python -m unittest discover -s packs/tests

Proves A1096, A1109, A1111, A1141, A1142, A964, REQ-RES-001, REQ-OPS-003, INV-14, INV-19, INV-21, AGENT-16: the manifest pins the SHA-256 of the pack file, the mapping and the rules in the
form `platform/packload` reads (the TRU-19 loader), the mapping reads only the source fields the pack declares, the rules answer only in the core's closed set of classifications and hold
no number but the certainty tiers (SYNTHETIC placeholders, copied), a state no qualifying read gives stays INSUFFICIENT_EVIDENCE, and nothing outside packs/benchmark/ takes them. SYNTHETIC.
"""
import hashlib
import json
import re
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent.parent
PACKS = ROOT / "packs"
HOME = PACKS / "benchmark"  # benchmark-only; no tenant deployment mounts it
MAPPING = "gwsyn/evidence_mapping/mapping.v1.json"
RULES = "gwsyn/recon_rules/rules.v1.json"
PACK = "gwsyn_v1.json"
MANIFEST = "gwsyn/manifest.v1.json"
# What the read source of A1117 can say about a hold or a record: services/core/adapters/gwsyn/binding.json of noema#1482 at f002a79df. A hold is a row only while it is ACTIVE.
READ_SOURCE_SAYS = {"hold": ("state", {"ACTIVE"}), "record": ("channel_updated", {"YES", "NO"})}


def load(path: Path) -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"))
    return doc


def classify(*facts: tuple[str, dict[str, object]]) -> str:
    """The first rule whose condition holds over the facts, else the fallback. It reads only the forms these rules use and fails on any other."""
    rules = load(HOME / RULES)
    for rule in rules["rules"]:
        if holds(rule["condition"], facts):
            return str(rule["classification"])
    return str(rules["fallback"]["classification"])


def holds(condition: str, facts: tuple[tuple[str, dict[str, object]], ...]) -> bool:
    clause = re.compile(r"(not )?exists\((\w+) where (.*?)\)(?: and (?=not exists|exists)|$)")
    at = 0
    result = True
    while at < len(condition):
        m = clause.match(condition, at)
        if m is None:
            raise AssertionError(f"a condition form this test does not read: {condition}")
        negated, entity, where = m.groups()
        wanted: dict[str, object] = {}
        if where != "true":
            for term in where.split(" and "):
                t = re.fullmatch(rf"{entity}\.(\w+) == (?:'(\w+)'|(true))", term)
                if t is None:
                    raise AssertionError(f"a term this test does not read: {term}")
                wanted[t.group(1)] = True if t.group(3) else t.group(2)
        found = any(e == entity and all(row.get(k) == v for k, v in wanted.items()) for e, row in facts)
        result = result and (found != bool(negated))
        at = m.end()
    return result


def known(entity: str, field: str, value: str) -> tuple[str, dict[str, object]]:
    return entity, {"status": "KNOWN", field: value}


UNAVAILABLE: tuple[str, dict[str, object]] = ("unavailable", {"required": True})


class Manifest(unittest.TestCase):
    """A1141: the per-pack manifest, as `platform/packload.Load` reads it from the pack's directory (paths relative to packs/benchmark/)."""

    def test_it_names_the_pack_and_the_ids_the_files_carry(self) -> None:  # A1141, REQ-OPS-003
        m, mapping, rules = load(HOME / MANIFEST), load(HOME / MAPPING), load(HOME / RULES)
        self.assertEqual(sorted(m), ["expected", "files", "label", "manifest_id", "note", "version"])
        self.assertEqual((m["manifest_id"], m["version"], m["label"]), ("gwsyn.manifest", 1, "SYNTHETIC"))
        self.assertEqual(m["expected"], {"evidence_mapping_id": f"{mapping['mapping_id']}@{mapping['version']}", "recon_rule_set_id": f"{rules['ruleset_id']}@{rules['version']}"})

    def test_it_pins_the_bytes_of_the_pack_the_mapping_and_the_rules(self) -> None:  # INV-21: a file changed after CI refuses the pack
        files = load(HOME / MANIFEST)["files"]
        self.assertEqual([(f["kind"], f["path"]) for f in files], [("pack", PACK), ("evidence_mapping", MAPPING), ("recon_rules", RULES)])
        for f in files:
            data = (HOME / f["path"]).read_bytes()
            self.assertNotIn(b"\r", data, f["path"])
            self.assertEqual(f["sha256"], hashlib.sha256(data).hexdigest(), f["path"])

    def test_no_file_of_a_pinned_kind_is_left_unlisted(self) -> None:  # packload refuses the whole pack for one
        for folder in ("gwsyn/evidence_mapping", "gwsyn/recon_rules"):
            self.assertEqual(len(list((HOME / folder).rglob("*.json"))), 1, folder)
        self.assertEqual([p.name for p in HOME.glob("gwsyn_v*.json")], [PACK])

class Pair(unittest.TestCase):
    def test_the_mapping_and_the_rules_name_each_other(self) -> None:  # A1096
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
    def test_the_rules_answer_in_the_closed_set(self) -> None:  # A1096, REQ-RES-001
        rules = load(HOME / RULES)
        closed = load(ROOT / "contracts/schemas/enums.v1.json")["$defs"]["TransactionClassification"]["enum"]
        self.assertEqual(sorted(rules["certainty"]), sorted(closed))
        got = [(r["id"], r["classification"]) for r in rules["rules"]]
        self.assertEqual(got, [("G1", "CONTRADICTORY_STATE"), ("G2", "EXECUTION_OUTCOME_UNKNOWN"), ("G3", "INSUFFICIENT_EVIDENCE"), ("G4", "REJECTED_CONFIRMED"), ("G5", "SUCCESS_CONFIRMED"), ("G6", "SUCCESS_CONFIRMED"), ("G7", "SUCCESS_CONFIRMED")])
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


class HoldAndRecord(unittest.TestCase):
    def test_an_active_hold_resolves(self) -> None:  # A1142
        self.assertEqual(classify(known("hold", "state", "ACTIVE")), "SUCCESS_CONFIRMED")

    def test_an_updated_record_resolves(self) -> None:  # A1142
        self.assertEqual(classify(known("record", "channel_updated", "YES")), "SUCCESS_CONFIRMED")

    def test_no_qualifying_read_source_stays_insufficient(self) -> None:  # A1111
        self.assertEqual(classify(), "INSUFFICIENT_EVIDENCE")
        for fact in (known("hold", "state", "ACTIVE"), known("record", "channel_updated", "YES")):
            self.assertEqual(classify(fact, UNAVAILABLE), "INSUFFICIENT_EVIDENCE", fact)
            self.assertEqual(classify((fact[0], {**fact[1], "status": "UNKNOWN"})), "INSUFFICIENT_EVIDENCE", fact)

    def test_a_record_not_updated_and_a_hold_not_seen_prove_nothing(self) -> None:  # INV-19, INV-37: neither is a confirmed rejection
        self.assertEqual(classify(known("record", "channel_updated", "NO")), "INSUFFICIENT_EVIDENCE")
        self.assertEqual(classify(known("hold", "state", "RELEASED")), "INSUFFICIENT_EVIDENCE")

    def test_the_rules_read_only_states_the_read_source_can_give(self) -> None:  # A1142
        rules = load(HOME / RULES)["rules"]
        for entity, (field, says) in READ_SOURCE_SAYS.items():
            used = {v for r in rules for v in re.findall(rf"\b{entity}\.{field} == '(\w+)'", r["condition"])}
            self.assertTrue(used, entity)
            self.assertLessEqual(used, says, entity)
        pack = load(HOME / PACK)
        sources = {d["entity"]: d["source"] for d in pack["evidence_descriptors"]}
        self.assertEqual((sources["hold"], sources["record"]), ("gwsyn.src.hold_system", "gwsyn.src.record_system"))

    def test_an_entry_still_waited_on_or_a_contradiction_wins_over_a_hold(self) -> None:  # the earlier rules keep their order
        hold = known("hold", "state", "ACTIVE")
        self.assertEqual(classify(known("entry", "state", "PENDING"), hold), "EXECUTION_OUTCOME_UNKNOWN")
        self.assertEqual(classify(known("entry", "state", "FAILED"), hold), "REJECTED_CONFIRMED")
        self.assertEqual(classify(("contradiction", {}), hold), "CONTRADICTORY_STATE")


class BenchTenantOnly(unittest.TestCase):
    def test_the_shipped_tenant_manifest_pins_nothing_of_it(self) -> None:  # A964
        text = (PACKS / "fintech/manifest.v2.json").read_text(encoding="utf-8")
        self.assertNotIn("gwsyn", text)
        self.assertNotIn("benchmark/", text)

    def test_every_file_of_it_is_inside_the_benchmark_folder_only(self) -> None:  # A964
        self.assertEqual(sorted(p.relative_to(PACKS).as_posix() for p in PACKS.rglob("*gwsyn*") if "tests" not in p.parts),
                         ["benchmark/gwsyn", "benchmark/gwsyn_v1.json", "benchmark/schemas/gwsyn"])


if __name__ == "__main__":
    unittest.main()
