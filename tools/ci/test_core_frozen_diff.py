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


class Scope(unittest.TestCase):
    """A1053: a change that adds or changes a pack or a connector fails when it also touches the core, the model service or the contract schemas. The connector's own directory is
    the rooted `services/core/adapters/<target>/`; a file directly in `services/core/adapters/` is the core's port layer."""

    def test_a_pack_change_that_touches_the_core_the_model_or_the_schemas_is_named(self) -> None:
        for other in ("services/core/trust/x.go", "services/model/noema_model/m.py", "contracts/schemas/s.v1.json", "services/core/adapters/fin.go"):
            self.assertEqual(cfd.scope_violations(["packs/zed/p.json", other]), [other], other)

    def test_a_connector_change_that_touches_the_core_is_named_and_one_that_does_not_passes(self) -> None:
        self.assertEqual(cfd.scope_violations(["services/core/adapters/acme/a.go", "services/core/adapters/acme/b_test.go"]), [])
        self.assertEqual(cfd.scope_violations(["services/core/adapters/acme/a.go", "services/core/trust/x.go"]), ["services/core/trust/x.go"])

    def test_a_change_with_no_pack_and_no_connector_is_not_this_checks_business(self) -> None:
        self.assertEqual(cfd.scope_violations(["services/core/trust/x.go", "contracts/schemas/s.v1.json"]), [])
        self.assertEqual(cfd.scope_violations([]), [])

    def test_a_pack_with_notes_and_other_contract_files_passes(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/zed/p.json", "status/PCK-08.md", "docs/x.md", "contracts/currencies.json"]), [])

    def test_a_path_that_climbs_out_of_packs_is_the_path_it_resolves_to(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/zed/p.json", "packs/../services/core/a.go"]), ["services/core/a.go"])
        self.assertEqual(cfd.scope_violations(["packs/../services/core/a.go"]), [])
        self.assertEqual(cfd.scope_violations(["services/core/adapters/acme/../../trust/x.go", "packs/zed/p.json"]), ["services/core/trust/x.go"])

    def test_the_cli_fails_on_a_real_diff_that_breaks_the_scope_and_passes_one_that_does_not(self) -> None:
        import subprocess
        root = tree({"services/core/a.go": "package a\n", "packs/zed/p.json": "{}\n"})

        def git(*a: str) -> str:
            return subprocess.run(["git", "-C", str(root), "-c", "user.name=t", "-c", "user.email=t@example.invalid", *a], check=True, capture_output=True, text=True).stdout.strip()

        git("init", "-q")
        git("add", "-A")
        git("commit", "-qm", "base")
        base = git("rev-parse", "HEAD")
        (root / "packs/zed/p.json").write_text('{"x": 1}\n', encoding="utf-8")
        git("commit", "-qam", "pack only")
        self.assertEqual(cfd.main(["scope", "--root", str(root), "--base", base]), 0)
        (root / "services/core/a.go").write_text("package b\n", encoding="utf-8")
        git("commit", "-qam", "pack and core")
        self.assertEqual(cfd.main(["scope", "--root", str(root), "--base", base]), 1)
        self.assertEqual(cfd.main(["scope", "--root", str(root), "--base", "no-such-ref"]), 2)


class Workflow(unittest.TestCase):
    """The job enforces the scope on a pull request and compares the built core binary before and after the packs run (TST-07: the same binaries, byte for byte)."""
    TEXT = (Path(__file__).resolve().parents[2] / ".github/workflows/core-frozen-diff.yml").read_text(encoding="utf-8")

    def test_the_scope_check_runs_on_a_pull_request_and_is_not_report_only(self) -> None:
        self.assertIn("core_frozen_diff.py scope --base", self.TEXT)
        self.assertNotIn("continue-on-error", self.TEXT)

    def test_the_core_binary_is_built_reproducibly_before_and_after_the_packs_run_and_compared(self) -> None:
        self.assertEqual(self.TEXT.count("go build -trimpath"), 2)
        self.assertIn("cmp ", self.TEXT)

    def test_the_conformance_packs_run_with_the_fin_pack_and_every_conformance_file(self) -> None:
        self.assertIn("packs/conformance/*.json", self.TEXT)
        self.assertIn("packs/fintech_v1.json", self.TEXT)


class FinAndAcctInOneTenant(unittest.TestCase):
    """A1053, A1095: the job runs the fin and acct packs together in one tenant, through the core's own resolver, between the two builds of the same core."""
    HERE = Path(__file__).resolve().parent

    def test_the_job_validates_the_acct_pack(self) -> None:
        self.assertIn("tools/packcheck validate packs/acct_v1.json", Workflow.TEXT)

    def test_both_packs_are_bound_to_one_tenant_between_the_two_builds(self) -> None:
        before, step, after = (Workflow.TEXT.find(s) for s in ("core-before.bin", "tools/ci/tst07/run.sh", "core-after.bin"))
        self.assertTrue(0 <= before < step < after, (before, step, after))
        self.assertIn('tools/ci/tst07/run.sh "$BASE" packs/fintech_v1.json packs/acct_v1.json', Workflow.TEXT)

    def test_the_proof_uses_the_cores_resolver_and_compares_the_base_binary(self) -> None:
        program, script = self.HERE / "tst07/main.go", self.HERE / "tst07/run.sh"
        self.assertTrue(program.is_file() and script.is_file(), "the proof does not exist")
        self.assertIn("packset.Resolve(", program.read_text(encoding="utf-8"))
        self.assertIn('cmp "$work/base.bin" "$work/head.bin"', script.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
