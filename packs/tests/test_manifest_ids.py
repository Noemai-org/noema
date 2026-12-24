"""packcheck against every pack's manifest (A1190, A1201; PCK-02; INV-14, INV-16; AGENT-16).

packcheck reads `packs/schemas/manifest.v2.json`, in which a manifest's id is any `<name>.manifest`. A pattern accepts any id of that shape, so packcheck also checks that the id is
the pinned pack file's own `pack_id` with `.manifest`: never a fixed id. The folder each kind of file lives in is the manifest's own pack folder (fintech, acct, gwsyn), so the same
check covers every pack. Each test copies the real files into a temporary tree and breaks one thing. It lives in packs/tests because it names the benchmark-only pack,
which nothing outside the pack's own tests, its connector and the TRU-19 wiring test may name (A964, A1164). All data SYNTHETIC.
"""
import json
import shutil
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PACKS = ROOT / "packs"
sys.path.insert(0, str(ROOT / "tools/packcheck"))
import checks  # noqa: E402
# (pack directory, manifest relative to it) of each committed pack.
REAL = {
    "fin": (PACKS, "fintech/manifest.v3.json"),
    "acct": (PACKS, "acct/manifest.v3.json"),
    "gwsyn": (PACKS / "benchmark", "gwsyn/manifest.v1.json"),
}


def copy_tree(name: str, dst: Path) -> Path:
    """The pack's manifest and every file it lists, under a fresh pack directory. Returns the manifest path."""
    base, rel = REAL[name]
    doc = json.loads((base / rel).read_text(encoding="utf-8"))
    for f in [rel, *(e["path"] for e in doc["files"])]:
        (dst / f).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(base / f, dst / f)
    return dst / rel


class EveryPacksManifest(unittest.TestCase):
    def test_packcheck_reads_manifest_v2(self):
        self.assertEqual(checks.MANIFEST_SCHEMA.name, "manifest.v2.json")

    def test_the_committed_manifests_of_fin_acct_and_gwsyn_pass(self):
        for name, (base, rel) in REAL.items():
            with self.subTest(pack=name):
                self.assertEqual(checks.check_manifest(base / rel, base), [])

    def test_each_passes_from_a_copy_too(self):
        for name in REAL:
            with self.subTest(pack=name), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp) / "packs"
                self.assertEqual(checks.check_manifest(copy_tree(name, root), root), [])


class TheIdIsThePacks(unittest.TestCase):
    def tree(self, name: str) -> tuple[Path, Path]:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name) / "packs"
        return root, copy_tree(name, root)

    def with_id(self, manifest: Path, manifest_id) -> None:
        doc = json.loads(manifest.read_text(encoding="utf-8"))
        doc["manifest_id"] = manifest_id
        manifest.write_text(json.dumps(doc, indent=2), encoding="utf-8")

    def test_a_manifest_that_names_another_pack_is_refused(self):
        """A1201: acct's manifest with the id `fin.manifest` is of the shape but is not acct's, and is refused naming both."""
        root, manifest = self.tree("acct")
        self.with_id(manifest, "fin.manifest")
        problems = checks.check_manifest(manifest, root)
        self.assertEqual(problems, [("manifest", "the manifest's id is 'fin.manifest'; the pack file it pins is 'acct', so the id must be 'acct.manifest' (A1201)")])

    def test_an_id_off_the_shape_is_refused_by_the_schema(self):
        root, manifest = self.tree("gwsyn")
        self.with_id(manifest, "gwsyn")
        problems = checks.check_manifest(manifest, root)
        self.assertTrue(problems)
        self.assertTrue(all(c == "manifest" for c, _ in problems), problems)
        self.assertIn("manifest_id", " | ".join(m for _, m in problems))

    def test_a_kind_outside_its_own_packs_folder_is_refused(self):
        """The folders follow the manifest's own pack folder: acct's mapping listed from the fintech folder is out of place."""
        root, manifest = self.tree("acct")
        shutil.copytree(root / "acct", root / "fintech")
        doc = json.loads(manifest.read_text(encoding="utf-8"))
        for f in doc["files"]:
            if f["kind"] == "evidence_mapping":
                f["path"] = f["path"].replace("acct/", "fintech/", 1)
        manifest.write_text(json.dumps(doc, indent=2), encoding="utf-8")
        text = " | ".join(m for _, m in checks.check_manifest(manifest, root))
        self.assertIn("fintech/evidence_mapping/mapping.v1.json is listed as evidence_mapping but a evidence_mapping file lives at acct/evidence_mapping/*.json", text)


if __name__ == "__main__":
    unittest.main()
