"""BEN-35 (A964): `gwsyn`, the synthetic, benchmark-only governed-write pack. Run: python -m unittest discover -s packs/tests

Proves A964, BD-08, INV-05, INV-14, INV-32, REQ-CAP-006: the pack is labelled SYNTHETIC, is in no tenant's pack set, declares only the three BD-08 archetypes, moves no money,
carries no industry, country or enterprise word, and passes packcheck. SYNTHETIC.
"""
import json
import re
import subprocess
import sys
import unittest
from pathlib import Path
from typing import Any, Iterator

ROOT = Path(__file__).resolve().parent.parent.parent
HOME = ROOT / "packs" / "benchmark"
PACK = HOME / "gwsyn_v1.json"
ARCHETYPES = {"COMPENSATING", "CONTAINMENT", "GUARDED_UPDATE"}
# Words of an industry, a country or the synthetic enterprise. Matched as whole words of every identifier and sentence (`_`, `.` and `-` split words). `financial` is a member
# name of capability-descriptor.v3 and is allowed only as that member; RISK_CLASS is the core's own closed risk-class name and is allowed only as that exact value.
RISK_CLASS = "R2_non_monetary_write"
# The core's own closed set of classifications (enums.v1), which a rule set must name whole (A1096). Allowed as those exact values only.
CLASSIFICATIONS = frozenset(json.loads((Path(__file__).resolve().parent.parent.parent / "contracts/schemas/enums.v1.json").read_text(encoding="utf-8"))["$defs"]["TransactionClassification"]["enum"])
FORBIDDEN = {
    "vellum", "fineract", "bank", "banking", "fintech", "fin", "payment", "payments", "money", "monetary", "debit", "credit", "recredit", "refund", "charge", "ledger", "loan",
    "wallet", "transfer", "transaction", "beneficiary", "switch", "settlement", "currency", "telecom", "tel", "bundle", "airtime", "subscriber", "sim", "insurance", "insurer",
    "policyholder", "premium", "health", "healthcare", "patient", "clinic", "hospital", "retail", "merchant", "nigeria", "nigerian", "naira", "kobo", "ngn", "lagos", "africa",
    "kenya", "ghana", "usa", "uk", "usd", "eur", "gbp", "email", "phone",
}


def pack() -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(PACK.read_text(encoding="utf-8"))
    return doc


def writes() -> list[dict[str, Any]]:
    return [c for c in pack()["capabilities"] if not c["prohibited"]]


def words(value: object) -> Iterator[str]:
    """Every word of every key and string of a JSON document."""
    if isinstance(value, dict):
        for k, v in value.items():
            if k in CLASSIFICATIONS:
                yield from words(v)
                continue
            yield from words(v) if k == "financial" else words(k)
            yield from words(v) if k != "financial" else ()
    elif isinstance(value, list):
        for v in value:
            yield from words(v)
    elif isinstance(value, str) and value != RISK_CLASS and value not in CLASSIFICATIONS:
        yield from (w for w in re.split(r"[^a-z0-9]+", value.lower()) if w)


class Label(unittest.TestCase):
    def test_the_pack_is_labelled_synthetic_and_benchmark_only(self) -> None:  # A964
        p = pack()
        self.assertEqual(p["pack_id"], "gwsyn")
        self.assertTrue(p["name"].endswith("(SYNTHETIC, benchmark-only)"), p["name"])
        for c in p["capabilities"]:
            self.assertIn("SYNTHETIC", c["business_meaning"], c["capability_id"])


class Archetypes(unittest.TestCase):
    def test_every_write_is_a_governed_write_and_the_three_bd08_archetypes_are_all_present(self) -> None:  # A964, BD-08, REQ-CAP-006
        got = [c["governed_write"]["archetype"] for c in writes()]
        self.assertEqual(sorted(got), sorted(ARCHETYPES))

    def test_only_the_compensating_write_has_a_magnitude_and_the_original_bounds_it(self) -> None:  # INV-31, BD-08
        for c in writes():
            bound = c["governed_write"].get("magnitude_bound")
            if c["governed_write"]["archetype"] == "COMPENSATING":
                self.assertEqual(bound, {"parameter": "quantity", "at_most": "ORIGINAL"})
                self.assertEqual(c["preconditions"], ["exists(entry where entry.id == subject_resource and entry.status == 'FAILED')"])
            else:
                self.assertIsNone(bound, c["capability_id"])

    def test_nothing_in_the_pack_can_move_money(self) -> None:  # INV-05, BD-08: no new money moves
        for c in writes():
            self.assertNotEqual(c["risk_class"], "R4_monetary_write", c["capability_id"])
            self.assertEqual(c["consequence_profile"]["financial"], "NONE", c["capability_id"])
        self.assertNotIn("units", pack())

    def test_only_a_write_declares_a_path_and_only_to_the_native_connector(self) -> None:  # BD-08, INV-05; DEC-2026-12-28-gwsyn-adapter-binding replaces "no connector exists for this pack"
        for c in pack()["capabilities"]:
            if c["prohibited"]:
                self.assertNotIn("adapter_binding", c, c["capability_id"])
            else:
                self.assertEqual(c["adapter_binding"]["connector_ref"], "gwsyn", c["capability_id"])

    def test_originating_an_entry_and_releasing_a_hold_are_prohibited(self) -> None:  # SoT 34.2
        p = pack()
        prohibited = {c["capability_id"] for c in p["capabilities"] if c["prohibited"]}
        self.assertEqual(prohibited, {"gwsyn.cap.originate_entry", "gwsyn.cap.release_hold"})
        for t in p["trust_profiles"]:
            self.assertEqual(set(t["prohibited_capabilities"]), prohibited, t["profile_id"])

    def test_every_input_schema_exists_and_holds_the_slot_subject(self) -> None:  # REQ-CAP-006: the subject parameter names the original
        for c in writes():
            schema = json.loads((HOME / c["input_schema"]).read_text(encoding="utf-8"))
            self.assertIs(schema["additionalProperties"], False)
            self.assertIn(c["governed_write"]["slot_key"]["subject"], schema["required"], c["capability_id"])
            bound = c["governed_write"].get("magnitude_bound")
            if bound:
                self.assertIn(bound["parameter"], schema["required"])


class Neutral(unittest.TestCase):
    def test_no_industry_country_or_enterprise_word(self) -> None:  # INV-14, A964
        files = sorted(HOME.rglob("*.json"))
        self.assertEqual(len(files), 7, files)  # the pack, its three input schemas, and its manifest, evidence mapping and reconciliation rules (A1096, A1141)
        for path in files:
            found = FORBIDDEN & set(words(json.loads(path.read_text(encoding="utf-8"))))
            self.assertEqual(found, set(), path.name)

    def test_the_word_check_sees_the_words_it_forbids(self) -> None:
        self.assertEqual(FORBIDDEN & set(words({"a": ["fin.cap.x", "Vellum bank"], "refund_ref": 1})), {"fin", "vellum", "bank", "refund"})


# A1164: V's connector for the bench pack (noema#1482), and C1's loader test, which binds the ref `gwsyn@1` to this pack (to a copy of the fintech pack before A1201). Nothing else outside the pack names it.
CONNECTOR_DIR = "services/core/adapters/gwsyn/"
LOADER_TEST = "services/core/cmd/core/compose_packset_wire_test.go"
# Architect ruling 3 (1 Jan 2027): the throwaway real-ops stack and its test for posting the bench pack's qualification records live under tools/ops_bench (they were under benchmark/, which the core's lint bars from being named). Exactly these two files; they are never in a tenant's pack set.
OPS_BENCH_FILES = ("tools/ops_bench/ops_bench_stack.py", "tools/ops_bench/test_post_record_ops.py")
# Founder approval of 2 Jan 2027 (the gwsyn qualification post, noema#2144; CONFLICT with A964 recorded in that PR): the service and the workflow step that post the bench pack's qualification records through the ops route name the
# connector and its tenant by necessity. Exactly these five files, and only for the post: the compose service, the stack workflow's step, the workflow list that runs the post's test, that test and the pin of the stack's tenants.
POST_SERVICE_FILES = (".github/workflows/bench-gw1-stack.yml", ".github/workflows/safeguards.yml", "deploy/compose/bench-gw1-ops.yml", "tools/ci/test_gwsyn_post_service.py", "tools/ci/test_stack_check_services.py")


def may_name(path: str) -> bool:
    return path.startswith(CONNECTOR_DIR) or path == LOADER_TEST or path in OPS_BENCH_FILES or path in POST_SERVICE_FILES


class InNoTenantsPackSet(unittest.TestCase):
    """A964: never in any tenant's pack set. A tenant gets a pack from what a deployment mounts or publishes and what a manifest pins, so no tracked file of those places may name it."""

    def test_no_deployment_service_manifest_or_tenant_pack_names_it(self) -> None:
        out = subprocess.run(["git", "ls-files", "-z", "--", "deploy", "services", "contracts", "packs", "synthetic", "ui", "tools", "Makefile", ".github", "benchmark/policies"],
                             cwd=ROOT, capture_output=True, check=True).stdout.decode()
        paths = [p for p in out.split("\0") if p and not p.startswith(("packs/benchmark/", "packs/tests/")) and not p.endswith(".md")]
        self.assertGreater(len(paths), 500)
        named = [p for p in paths if b"gwsyn" in (ROOT / p).read_bytes() or b"packs/benchmark" in (ROOT / p).read_bytes()]
        self.assertEqual([p for p in named if not may_name(p)], [])

    def test_only_the_connector_and_the_loader_wiring_test_may_name_it(self) -> None:  # A1164
        for path in ("services/core/adapters/gwsyn/gwsyn.go", "services/core/adapters/gwsyn/binding.json", "services/core/cmd/core/compose_packset_wire_test.go"):
            self.assertTrue(may_name(path), path)
        for path in ("services/core/adapters/gwsyn_x/a.go", "services/core/adapters/gwsyn.go", "services/core/adapters/fin/a.go", "services/core/cmd/core/main.go",
                     "services/core/cmd/core/compose_packset_wire.go", "deploy/compose/services/core.yml", "deploy/compose/bench-stack.yml", ".github/workflows/core.yml", "packs/fintech/manifest.v3.json"):
            self.assertFalse(may_name(path), path)

    def test_the_pack_file_is_outside_the_folder_of_tenant_packs(self) -> None:  # A964
        self.assertEqual([p.name for p in (ROOT / "packs").glob("gwsyn*")], [])


class PackCheck(unittest.TestCase):
    def test_it_passes_packcheck(self) -> None:  # A964
        out = subprocess.run([sys.executable, str(ROOT / "tools/packcheck"), "validate", str(PACK)], cwd=ROOT, capture_output=True, text=True)
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)


if __name__ == "__main__":
    unittest.main()
