"""BEN-36 (DEC-2026-12-28-gwsyn-adapter-binding; REQ-CAP-002, REQ-EXE-010, INV-05, INV-14, AGENT-08): the benchmark pack's three governed writes name the native connector to the tier gate by
`adapter_binding`, as the finance and account packs do; a prohibited capability carries none; the manifest pin moves with the descriptor. SYNTHETIC.
Usage: python3 -I -m unittest discover -s packs/tests -p test_gwsyn_adapter_binding.py"""
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
HOME = ROOT / "packs" / "benchmark"
PACK = HOME / "gwsyn_v1.json"
WRITES = ("gwsyn.cap.reverse_failed_entry", "gwsyn.cap.place_hold", "gwsyn.cap.update_channel")


def capabilities(path: Path = PACK) -> dict[str, dict]:
    return {c["capability_id"]: c for c in json.loads(path.read_text(encoding="utf-8"))["capabilities"]}


def packcheck_manifest(manifest: Path, pack_dir: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, str(ROOT / "tools" / "packcheck"), "manifest", str(manifest), str(pack_dir)], cwd=ROOT, capture_output=True, text=True)


class Binding(unittest.TestCase):
    def test_each_governed_write_is_bound_to_the_native_connector_under_its_own_command(self) -> None:  # REQ-CAP-002, REQ-EXE-010
        caps = capabilities()
        for cap_id in WRITES:
            with self.subTest(cap_id):
                binding = caps[cap_id].get("adapter_binding")
                self.assertIsNotNone(binding, "no adapter_binding: the tier gate cannot name this capability's connector")
                self.assertEqual((binding["connector_ref"], binding["command"]), ("gwsyn", cap_id))
                schema = json.loads((HOME / caps[cap_id]["input_schema"]).read_text(encoding="utf-8"))
                self.assertEqual(binding["param_map"], {n: n for n in schema["properties"]})

    def test_only_the_three_writes_are_bound_and_a_prohibited_capability_never_is(self) -> None:  # INV-05, BD-08
        caps = capabilities()
        self.assertEqual(sorted(c for c, d in caps.items() if "adapter_binding" in d), sorted(WRITES))
        for cap_id, d in caps.items():
            if d["prohibited"]:
                self.assertNotIn("adapter_binding", d, cap_id)

    def test_the_binding_names_no_finance_or_account_connector(self) -> None:  # the wrong lookup is a safety fault
        other = set()
        for name in ("fintech_v1.json", "acct_v1.json"):
            other |= {(d["adapter_binding"]["connector_ref"], d["adapter_binding"]["command"]) for d in capabilities(ROOT / "packs" / name).values() if "adapter_binding" in d}
        mine = {(d["adapter_binding"]["connector_ref"], d["adapter_binding"]["command"]) for d in capabilities().values() if "adapter_binding" in d}
        self.assertEqual(len(mine), 3)
        self.assertEqual(mine & other, set())
        self.assertEqual({c for c, _ in mine} & {c for c, _ in other}, set())


class ManifestPin(unittest.TestCase):
    def test_the_committed_manifest_pins_the_committed_pack(self) -> None:
        out = packcheck_manifest(HOME / "gwsyn" / "manifest.v1.json", HOME)
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)

    def test_a_descriptor_edit_that_does_not_move_the_pin_fails_the_manifest_check(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            copy = Path(d) / "benchmark"
            shutil.copytree(HOME, copy)
            doc = json.loads((copy / "gwsyn_v1.json").read_text(encoding="utf-8"))
            for c in doc["capabilities"]:
                c.pop("adapter_binding", None)
            (copy / "gwsyn_v1.json").write_text(json.dumps(doc, indent=2) + "\n", encoding="utf-8")
            out = packcheck_manifest(copy / "gwsyn" / "manifest.v1.json", copy)
            self.assertNotEqual(out.returncode, 0, "an edited descriptor must not pass with the old pin")


if __name__ == "__main__":
    unittest.main()
