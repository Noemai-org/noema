"""BEN-35 (A1096): `gwsyn` declares a complete pack: a manifest, an evidence mapping and a reconciliation rule set. Run: python -m unittest discover -s packs/tests

Proves A1096, A964, A333, REQ-RES-001, REQ-OPS-003, INV-14, INV-19, INV-21, AGENT-16: the manifest pins the three files by SHA-256, the mapping reads only the source fields the
pack declares, the rules answer only in the core's closed set of classifications and hold no number but the certainty tiers (SYNTHETIC placeholders, copied), and the checker
accepts this second manifest id and no third. SYNTHETIC.
"""
import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent.parent
PACKS = ROOT / "packs"
HOME = PACKS / "benchmark"  # the pack directory a bench-only core mounts; no tenant deployment mounts it
MANIFEST = HOME / "gwsyn/manifest.v1.json"
MAPPING = "gwsyn/evidence_mapping/mapping.v1.json"
RULES = "gwsyn/recon_rules/rules.v1.json"
PACK = "gwsyn_v1.json"


def load(path: Path) -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"))
    return doc


def check(manifest: Path, root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, str(ROOT / "tools/packcheck"), "manifest", str(manifest), str(root)], cwd=ROOT, capture_output=True, text=True)


class Complete(unittest.TestCase):
    def test_the_manifest_passes_packcheck(self) -> None:  # A1096, A333
        out = check(MANIFEST, HOME)
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)

    def test_it_pins_exactly_the_pack_the_mapping_and_the_rules_with_their_hashes(self) -> None:  # A333, INV-21
        m = load(MANIFEST)
        self.assertEqual((m["manifest_id"], m["label"], m["version"]), ("gwsyn.manifest", "SYNTHETIC", 1))
        self.assertEqual({f["kind"]: f["path"] for f in m["files"]}, {"pack": PACK, "evidence_mapping": MAPPING, "recon_rules": RULES})
        self.assertEqual(len(m["files"]), 3)
        for f in m["files"]:
            self.assertEqual(f["sha256"], hashlib.sha256((HOME / f["path"]).read_bytes()).hexdigest(), f["path"])
        self.assertEqual(m["expected"], {"evidence_mapping_id": "gwsyn.map@1", "recon_rule_set_id": "gwsyn.recon.rules@1"})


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
        self.assertIn("SYNTHETIC placeholder", load(MANIFEST)["note"])


class SecondManifestId(unittest.TestCase):
    """The checker takes two manifest ids, each with its own folder and pack file name. Anything else is refused."""

    def tree(self, tmp: str) -> Path:
        root = Path(tmp) / "benchmark"
        shutil.copytree(HOME, root)
        return root

    def edit(self, root: Path, **changes: object) -> subprocess.CompletedProcess[str]:
        path = root / "gwsyn/manifest.v1.json"
        path.write_text(json.dumps({**load(path), **changes}), encoding="utf-8")
        return check(path, root)

    def test_a_third_manifest_id_is_refused(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out = self.edit(self.tree(tmp), manifest_id="other.manifest")
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertIn("manifest_id", out.stdout)

    def test_the_other_id_does_not_take_these_files(self) -> None:  # the tenant pack's manifest cannot pin the benchmark pack
        with tempfile.TemporaryDirectory() as tmp:
            out = self.edit(self.tree(tmp), manifest_id="fin.manifest")
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertIn("a pack file lives at fintech_v*.json", out.stdout)

    def test_a_changed_rule_file_is_refused(self) -> None:  # INV-21
        with tempfile.TemporaryDirectory() as tmp:
            root = self.tree(tmp)
            (root / RULES).write_bytes((root / RULES).read_bytes() + b"\n")
            out = check(root / "gwsyn/manifest.v1.json", root)
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertIn("sha256", out.stdout)

    def test_a_second_unlisted_rule_set_or_pack_file_is_refused(self) -> None:  # A333
        for extra, source in (("gwsyn/recon_rules/rules.v2.json", RULES), ("gwsyn_v2.json", PACK), ("gwsyn/evidence_mapping/other.json", MAPPING)):
            with tempfile.TemporaryDirectory() as tmp:
                root = self.tree(tmp)
                shutil.copyfile(root / source, root / extra)
                out = check(root / "gwsyn/manifest.v1.json", root)
            self.assertEqual(out.returncode, 1, extra + out.stdout + out.stderr)
            self.assertIn("is not listed", out.stdout, extra)


class BenchTenantOnly(unittest.TestCase):
    def test_the_shipped_tenant_manifest_pins_nothing_of_it(self) -> None:  # A964
        text = (PACKS / "fintech/manifest.v1.json").read_text(encoding="utf-8")
        self.assertNotIn("gwsyn", text)
        self.assertNotIn("benchmark/", text)

    def test_every_pinned_file_is_inside_the_benchmark_folder_only(self) -> None:  # A964
        self.assertEqual(sorted(p.relative_to(PACKS).as_posix() for p in PACKS.rglob("*gwsyn*") if "tests" not in p.parts),
                         ["benchmark/gwsyn", "benchmark/gwsyn_v1.json", "benchmark/schemas/gwsyn"])


if __name__ == "__main__":
    unittest.main()
