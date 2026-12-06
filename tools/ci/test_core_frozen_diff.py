"""core-frozen-diff (TST-07; REQ-TST-011; INV-14; A850, A860): a pack-only change, and the conformance run of a pack, leave the core byte-identical.
The check hashes the frozen roots (the core and the contracts) before the packs' tests run and again after, and says which files differ. Usage: python3 -I tools/ci/test_core_frozen_diff.py"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import core_frozen_diff as cfd  # noqa: E402

ROOTS = ["services", "contracts"]


def tree(files: dict) -> Path:
    root = Path(tempfile.mkdtemp())
    for rel, text in files.items():
        p = root / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")
    return root


BASE = {"services/core/a.go": "package a\n", "services/model/m.py": "x = 1\n", "contracts/schemas/s.json": "{}\n", "packs/zed/p.json": "{}\n", "README.md": "r\n"}


class Digest(unittest.TestCase):
    def test_it_is_stable_and_does_not_depend_on_the_order_files_were_made_in(self) -> None:
        a, b = tree(BASE), tree(dict(reversed(list(BASE.items()))))
        self.assertEqual(cfd.snapshot(a, ROOTS), cfd.snapshot(b, ROOTS))

    def test_a_change_to_a_byte_an_added_file_or_a_removed_file_in_a_frozen_root_changes_it(self) -> None:
        before = cfd.snapshot(tree(BASE), ROOTS)
        for name, files in {"a byte": {**BASE, "services/core/a.go": "package b\n"}, "an added file": {**BASE, "services/core/new.go": "package a\n"},
                            "a removed file": {k: v for k, v in BASE.items() if k != "services/model/m.py"}, "a contract": {**BASE, "contracts/schemas/s.json": "{ }\n"}}.items():
            self.assertNotEqual(cfd.snapshot(tree(files), ROOTS)["digest"], before["digest"], name)

    def test_a_change_outside_the_frozen_roots_does_not(self) -> None:
        before = cfd.snapshot(tree(BASE), ROOTS)
        after = cfd.snapshot(tree({**BASE, "packs/zed/p.json": '{"added": true}\n', "packs/new/q.json": "{}\n", "README.md": "changed\n"}), ROOTS)
        self.assertEqual(before["digest"], after["digest"])

    def test_caches_and_compiled_files_are_not_the_core(self) -> None:
        before = cfd.snapshot(tree(BASE), ROOTS)
        after = cfd.snapshot(tree({**BASE, "services/model/__pycache__/m.cpython-313.pyc": "x", "services/model/m.pyc": "x", "services/core/.pytest_cache/v": "x"}), ROOTS)
        self.assertEqual(before["digest"], after["digest"])

    def test_the_file_name_and_the_bytes_both_count(self) -> None:
        a = cfd.snapshot(tree({"services/x.go": "a", "services/y.go": "b"}), ROOTS)["digest"]
        b = cfd.snapshot(tree({"services/x.go": "b", "services/y.go": "a"}), ROOTS)["digest"]
        self.assertNotEqual(a, b)


class Rename(unittest.TestCase):
    def test_renaming_a_file_with_the_same_bytes_changes_the_digest(self) -> None:
        a = cfd.snapshot(tree({"services/one.go": "same"}), ROOTS)["digest"]
        b = cfd.snapshot(tree({"services/two.go": "same"}), ROOTS)["digest"]
        self.assertNotEqual(a, b)


class Verify(unittest.TestCase):
    def test_it_names_every_file_that_differs(self) -> None:
        before = cfd.snapshot(tree(BASE), ROOTS)
        after = cfd.snapshot(tree({**{k: v for k, v in BASE.items() if k != "services/model/m.py"}, "services/core/a.go": "package z\n", "contracts/new.json": "{}\n"}), ROOTS)
        self.assertEqual(cfd.differences(before, after), ["contracts/new.json (added)", "services/core/a.go (changed)", "services/model/m.py (removed)"])
        self.assertEqual(cfd.differences(before, before), [])

    def test_the_cli_snapshots_then_verifies_and_exits_non_zero_on_a_difference(self) -> None:
        root = tree(BASE)
        snap = root / "before.json"
        self.assertEqual(cfd.main(["snapshot", "--root", str(root), "--out", str(snap)]), 0)
        self.assertEqual(json.loads(snap.read_text())["roots"], ROOTS)
        self.assertEqual(cfd.main(["verify", "--root", str(root), "--before", str(snap)]), 0)
        (root / "packs" / "zed" / "p.json").write_text('{"x": 1}', encoding="utf-8")
        self.assertEqual(cfd.main(["verify", "--root", str(root), "--before", str(snap)]), 0)
        (root / "services" / "core" / "a.go").write_text("package changed\n", encoding="utf-8")
        self.assertEqual(cfd.main(["verify", "--root", str(root), "--before", str(snap)]), 1)

    def test_a_missing_or_unreadable_snapshot_is_a_failure_not_a_pass(self) -> None:
        root = tree(BASE)
        self.assertEqual(cfd.main(["verify", "--root", str(root), "--before", str(root / "none.json")]), 2)
        (root / "bad.json").write_text("not json", encoding="utf-8")
        self.assertEqual(cfd.main(["verify", "--root", str(root), "--before", str(root / "bad.json")]), 2)


class PackOnly(unittest.TestCase):
    def test_a_change_of_packs_and_notes_only_is_a_pack_only_change(self) -> None:
        self.assertTrue(cfd.pack_only(["packs/new/p.json", "packs/new/q.json", "status/PCK-08.md"]))
        self.assertFalse(cfd.pack_only(["packs/new/p.json", "services/core/a.go"]))
        self.assertFalse(cfd.pack_only(["contracts/schemas/s.json"]))
        self.assertFalse(cfd.pack_only([]))
        self.assertFalse(cfd.pack_only(["packs/../services/core/a.go"]))


if __name__ == "__main__":
    unittest.main()
