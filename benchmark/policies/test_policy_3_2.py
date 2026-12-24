"""A796 (interim, relayed; REQ-TST-006; INV-14, AGENT-25): the bench-only policy document `fin.pol` 3.2, authored as 3.1 with only the version changed. The cases that publish it
(`policy_publish:fin.pol.v3.2`) prove "void and revalidate" and not a behaviour change, so the document changes no rule. It sits under `benchmark/policies/`, is never listed by the
production pack manifest and is never named by the core: packs are data. All data is SYNTHETIC. Written before the document and seen failing."""
import json
import re
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
PACK = ROOT / "packs" / "fintech_v1.json"
MANIFEST = ROOT / "packs" / "fintech" / "manifest.v3.json"
DOC = ROOT / "benchmark" / "policies" / "fintech_v1_policy_3_2.json"
README = ROOT / "benchmark" / "policies" / "README.md"
GENERATOR = ROOT / "benchmark" / "generator"
CORE = ROOT / "services" / "core"


def load(path: Path) -> dict[str, Any]:
    loaded: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"))
    return loaded


class Policy32(unittest.TestCase):
    def test_the_document_is_3_1_with_only_the_version_changed(self) -> None:
        live, doc = load(PACK), load(DOC)
        self.assertEqual(live["policy"]["policy_id"], "fin.pol")
        self.assertEqual(live["policy"]["version"], "3.1", "the production pack is the 3.1 this document is derived from")
        self.assertEqual(doc["policy"]["policy_id"], "fin.pol")
        self.assertEqual(doc["policy"]["version"], "3.2")
        doc["policy"]["version"] = "3.1"
        # A811: only the policy fields must match the production pack. The rest of the document (the slots, their question keys) follows the pack as it changes, and the publisher needs the policy.
        self.assertEqual(doc["policy"], live["policy"], "the policy differs from the production pack's in something other than policy.version")

    def test_the_document_has_the_same_rules_as_3_1(self) -> None:
        live, doc = load(PACK)["policy"]["rules"], load(DOC)["policy"]["rules"]
        self.assertEqual(len(doc), len(live), "the document carries every rule of the production policy, the three GW1 permit rules included")
        self.assertEqual([r["rule_id"] for r in doc], [r["rule_id"] for r in live])
        self.assertEqual(doc, live)

    def test_every_target_of_a_rule_is_registered_in_the_document_itself(self) -> None:
        """The publisher checks the rules against the document's own capabilities and intent nodes, so the lists must follow the rules (A811 let them part)."""
        doc = load(DOC)
        known = {c["capability_id"] for c in doc["capabilities"]} | {n["node_id"] for n in doc["intent_nodes"]}
        named = {target for rule in doc["policy"]["rules"] for target in rule["applies_to"] if target != "*"}
        self.assertEqual(sorted(named - known), [])

    def test_the_production_manifest_does_not_list_it(self) -> None:
        manifest = MANIFEST.read_text(encoding="utf-8")
        for needle in ("benchmark", "policies", "policy_3_2", "fintech_v1_policy"):
            self.assertNotIn(needle, manifest, f"the production manifest names {needle!r}")

    def test_no_core_code_names_it(self) -> None:
        offenders = []
        for path in sorted(CORE.rglob("*.go")):
            if path.name.endswith("_test.go"):
                continue
            text = path.read_text(encoding="utf-8")
            if "benchmark/policies" in text or "fintech_v1_policy_3_2" in text or re.search(r"fin\.pol[^\n]{0,12}3\.2", text):
                offenders.append(str(path.relative_to(ROOT)))
        self.assertEqual(offenders, [], "the core names the bench-only policy (INV-14)")

    def test_the_cases_that_publish_3_2_find_it(self) -> None:
        wanted: set[str] = set()
        for source in sorted(GENERATOR.glob("*.py")):
            wanted.update(f"{m.group(1)}@{m.group(2)}" for m in re.finditer(r"policy_publish:(fin\.pol)\.v(\d+\.\d+)", source.read_text(encoding="utf-8")))
        self.assertEqual(wanted, {"fin.pol@3.2"}, "the generator's policy_publish events changed: A796 settles fin.pol@3.2 only")
        doc = load(DOC)["policy"]
        self.assertEqual(f"{doc['policy_id']}@{doc['version']}", "fin.pol@3.2")

    def test_the_readme_labels_it_synthetic_bench_only_and_carries_the_changelog_note(self) -> None:
        text = README.read_text(encoding="utf-8")
        for word in ("SYNTHETIC", "bench-only", "fin.pol@3.2", "3.1", "only the version"):
            self.assertIn(word, text)


if __name__ == "__main__":
    unittest.main()
