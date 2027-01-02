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


def repo(files: dict):
    """A git repository with one commit of `files`; returns (root, git, write_and_commit)."""
    import subprocess
    root = tree(files)

    def git(*a: str) -> str:
        return subprocess.run(["git", "-C", str(root), "-c", "user.name=t", "-c", "user.email=t@example.invalid", *a], check=True, capture_output=True, text=True).stdout.strip()

    def commit(changes: dict) -> str:
        for rel, text in changes.items():
            p = root / rel
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(text, encoding="utf-8")
        git("add", "-A")
        git("commit", "-qm", "c", "--allow-empty")
        return git("rev-parse", "HEAD")

    git("init", "-q")
    commit({})
    return root, git, commit


def scope(root: Path, base: str, *more: str):
    """Runs `scope` and returns (exit status, what it printed)."""
    import contextlib
    import io
    out = io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
        try:
            code = cfd.main(["scope", "--root", str(root), "--base", base, *more])
        except SystemExit as e:
            code = e.code
    return code, out.getvalue()


class PackSchemasAreContracts(unittest.TestCase):
    """A1148 (a): `packs/schemas/**` is a contract, not pack data."""

    def test_a_pack_schema_with_the_core_does_not_trip_the_check(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/schemas/manifest.v2.json", "services/core/trust/x.go", "contracts/schemas/pack.v3.json"]), [])

    def test_a_pack_schema_changed_with_pack_data_is_named_as_a_contract(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/zed/p.json", "packs/schemas/manifest.v2.json"]), ["packs/schemas/manifest.v2.json"])

    def test_pack_data_with_the_core_is_still_named(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/zed/p.json", "packs/schemas/s.json", "services/core/trust/x.go"]), ["packs/schemas/s.json", "services/core/trust/x.go"])


MOD = "github.com/Noemai-org/noema/services/core"
HARNESS = "services/core/adapters/zed_e2e/a_test.go"
CORE = "services/core/trust/x.go"


class E2eDirectoriesAreHarnesses(unittest.TestCase):
    """A1148 (b), A1169: an `_e2e` directory under adapters is a test harness, not a connector, only if every file in it is a _test.go file and nothing outside tests imports it."""

    def run_change(self, base_files: dict, change: dict):
        root, _, commit = repo({HARNESS: "package zed_e2e\n", CORE: "package trust\n", **base_files})
        base = commit({})
        commit(change)
        return scope(root, base)

    def change(self):
        return {HARNESS: "package zed_e2e\n// changed\n", CORE: "package trust\n// changed\n"}

    def test_a_harness_changed_with_the_core_passes(self) -> None:
        code, out = self.run_change({}, self.change())
        self.assertEqual(code, 0, out)

    def test_a_directory_with_a_file_that_is_not_a_test_is_still_a_connector(self) -> None:
        for extra in ("services/core/adapters/zed_e2e/doc.go", "services/core/adapters/zed_e2e/README.md", "services/core/adapters/zed_e2e/sub/x.go"):
            code, out = self.run_change({extra: "package zed_e2e\n"}, self.change())
            self.assertEqual(code, 1, extra + out)
            self.assertIn(CORE, out)

    def test_a_directory_that_code_outside_tests_imports_is_still_a_connector(self) -> None:
        code, out = self.run_change({"services/core/cmd/core/main.go": f'package main\n\nimport _ "{MOD}/adapters/zed_e2e"\n'}, self.change())
        self.assertEqual(code, 1, out)

    def test_an_import_from_a_test_file_does_not_count(self) -> None:
        code, out = self.run_change({"services/core/cmd/core/main_test.go": f'package main\n\nimport _ "{MOD}/adapters/zed_e2e"\n'}, self.change())
        self.assertEqual(code, 0, out)

    def test_pack_data_changed_with_a_harness_names_the_harness_as_core(self) -> None:
        root, _, commit = repo({HARNESS: "package zed_e2e\n", "packs/zed/p.json": "{}\n"})
        base = commit({})
        commit({HARNESS: "package zed_e2e\n//\n", "packs/zed/p.json": '{"x": 1}\n'})
        code, out = scope(root, base)
        self.assertEqual(code, 1, out)
        self.assertIn(HARNESS, out)


EXEMPTIONS = "tools/ci/core_frozen_exemptions.json"
ENTRY = {"7": {"ruling": "A1148", "reason": "the schema and the core move together"}}


class Exemptions(unittest.TestCase):
    """A1148 (c), A1169: exemptions by pull request number, read from the base branch only, printed when applied, and they skip only the scope rule."""

    def world(self, base_files: dict, head_files: dict = {}):
        root, _, commit = repo({"packs/zed/p.json": "{}\n", CORE: "package trust\n", **base_files})
        base = commit({})
        commit({"packs/zed/p.json": '{"x": 1}\n', CORE: "package trust\n//\n", **head_files})
        return root, base

    def test_a_listed_pull_request_passes_and_the_exemption_is_printed(self) -> None:
        root, base = self.world({EXEMPTIONS: json.dumps(ENTRY)})
        code, out = scope(root, base, "--pr", "7")
        self.assertEqual(code, 0, out)
        for part in ("exemption applied", "#7", "A1148", "the schema and the core move together", CORE):
            self.assertIn(part, out)

    def test_another_pull_request_or_none_is_not_exempt(self) -> None:
        root, base = self.world({EXEMPTIONS: json.dumps(ENTRY)})
        for more in (("--pr", "8"), ()):
            self.assertEqual(scope(root, base, *more)[0], 1, more)

    def test_an_exemption_added_by_the_pull_request_itself_is_not_read(self) -> None:
        root, base = self.world({}, {EXEMPTIONS: json.dumps(ENTRY)})
        code, out = scope(root, base, "--pr", "7")
        self.assertEqual(code, 1, out)
        self.assertNotIn("exemption applied", out)

    def test_a_base_file_that_cannot_be_read_or_an_entry_without_its_ruling_or_reason_fails(self) -> None:
        for bad in ("{", "[]", json.dumps({"7": {"ruling": "A1148"}}), json.dumps({"7": {"reason": "r"}}), json.dumps({"x": ENTRY["7"]}), json.dumps({"7": {"ruling": " ", "reason": "r"}})):
            root, base = self.world({EXEMPTIONS: bad})
            self.assertEqual(scope(root, base, "--pr", "7")[0], 2, bad)

    def test_the_committed_list_is_the_four_of_a1148_the_one_of_a1177_and_the_ones_that_follow(self) -> None:
        listed = json.loads((Path(__file__).resolve().parent / "core_frozen_exemptions.json").read_text(encoding="utf-8"))
        self.assertEqual({n: e["ruling"] for n, e in listed.items()}, {"1185": "A1177", "1292": "A1148", "1464": "A1148", "1466": "A1148", "1467": "A1148", "1511": "A1271", "1516": "A1322", "1625": "A1785", "1777": "A2127", "1942": "A2309", "1943": "A2307, A2308, A2309", "1945": "A2309", "2004": "the Architect's order of 30 Dec 2026 (number assigned by the Steward)", "1908": "Founder standing orders of 30 Dec 2026, item 14"})
        for number, entry in listed.items():
            self.assertTrue(entry["reason"].strip(), number)

    def test_the_workflow_gives_the_number_to_the_scope_step_only_and_still_verifies_the_snapshot(self) -> None:
        text = Workflow.TEXT
        self.assertIn('--pr "$PR"', text)
        self.assertIn("PR: ${{ github.event.pull_request.number }}", text)
        self.assertIn('core_frozen_diff.py verify --before "$RUNNER_TEMP/core-before.json"', text)
        self.assertEqual(text.count("--pr "), 1)


class PackTestsAreContractTests(unittest.TestCase):
    """A1177: `packs/tests/` is a contract test, not pack data."""

    def test_a_pack_test_changed_with_the_core_does_not_trip_the_check(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/tests/test_zed.py", CORE]), [])

    def test_pack_data_may_still_come_with_its_test(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/zed/p.json", "packs/tests/test_zed.py"]), [])

    def test_pack_data_with_the_core_is_still_named(self) -> None:
        self.assertEqual(cfd.scope_violations(["packs/zed/p.json", "packs/tests/test_zed.py", CORE]), [CORE])


class TheLiveBase(unittest.TestCase):
    """A1177: the scope diff is computed against the merge-base with the live base branch, so work merged into the base after the pull request opened is not counted as the pull request's."""

    def world(self, change: dict):
        root, git, commit = repo({"packs/zed/p.json": "{}\n", CORE: "package trust\n", "README.md": "r\n"})
        old = commit({})
        git("branch", "-M", "main")
        git("checkout", "-qb", "pr")
        commit(change)
        git("checkout", "-q", "main")
        commit({CORE: "package trust\n// merged by another pull request\n"})
        git("checkout", "-q", "--detach", "main")
        git("merge", "-q", "--no-ff", "-m", "merge ref", "pr")  # what CI checks out
        return root, old

    def run_live(self, root: Path):
        import contextlib
        import io
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
            try:
                code = cfd.main(["scope", "--root", str(root), "--base-branch", "main"])
            except SystemExit as e:
                code = e.code
        return code, out.getvalue()

    def test_what_others_merged_into_the_base_is_not_counted(self) -> None:
        root, old = self.world({"packs/zed/p.json": '{"x": 1}\n'})
        self.assertEqual(scope(root, old)[0], 1, "the old base counts the other pull request's file")
        code, out = self.run_live(root)
        self.assertEqual(code, 0, out)

    def test_the_pull_requests_own_violation_is_still_found(self) -> None:
        root, _ = self.world({"packs/zed/p.json": '{"x": 1}\n', "services/core/trust/y.go": "package trust\n"})
        code, out = self.run_live(root)
        self.assertEqual(code, 1, out)
        self.assertIn("services/core/trust/y.go", out)

    def test_the_workflow_gives_the_live_base_branch(self) -> None:
        self.assertIn("BASE_REF: ${{ github.base_ref }}", Workflow.TEXT)
        self.assertIn('core_frozen_diff.py scope --base-branch "origin/$BASE_REF" --pr "$PR"', Workflow.TEXT)


class Workflow(unittest.TestCase):
    """The job enforces the scope on a pull request and compares the built core binary before and after the packs run (TST-07: the same binaries, byte for byte)."""
    TEXT = (Path(__file__).resolve().parents[2] / ".github/workflows/core-frozen-diff.yml").read_text(encoding="utf-8")

    def test_the_scope_check_runs_on_a_pull_request_and_is_not_report_only(self) -> None:
        self.assertIn("core_frozen_diff.py scope --base", self.TEXT)
        self.assertNotIn("continue-on-error", self.TEXT)

    def test_the_core_binary_is_built_reproducibly_before_and_after_the_packs_run_and_compared(self) -> None:
        self.assertEqual(self.TEXT.count("go build -trimpath"), 2)
        self.assertIn("cmp ", self.TEXT)

    def test_a_pull_request_runs_again_when_its_body_title_or_base_is_edited_and_what_it_checks_is_unchanged(self) -> None:
        # A2404: `edited` is added to the three default types; push to main and the steps are as they were.
        import yaml

        doc = yaml.safe_load(self.TEXT)
        self.assertEqual(["opened", "synchronize", "reopened", "edited"], doc[True]["pull_request"]["types"])
        self.assertEqual({"branches": ["main"]}, doc[True]["push"])
        self.assertEqual({"contents": "read"}, doc["permissions"])
        self.assertNotIn("if", doc["jobs"]["core-frozen-diff"])
        names = [s.get("name") or s.get("uses", "") for s in doc["jobs"]["core-frozen-diff"]["steps"]]
        for kept in ("The core is byte-identical", "Scope (A1053)", "Is this change pack-only?", "Build the core binary after the packs run, and compare"):
            self.assertTrue(any(n.startswith(kept) for n in names), kept)
        # the steps that judge a pull request still run for every type of event, none is limited to one action
        # an edit has its own concurrency group: it cannot cancel the run of the current commit (tools/ci/test_workflow_concurrency.py), and the cancel-in-progress rule stays pull-request only
        self.assertIn("-${{ github.event.action == 'edited' && 'metadata' || 'code' }}", doc["concurrency"]["group"])
        self.assertEqual("${{ github.event_name == 'pull_request' }}", doc["concurrency"]["cancel-in-progress"])
        self.assertEqual(1, self.TEXT.count("github.event.action"))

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
        self.assertIn('tools/ci/tst07/run.sh "$BASE" fintech/manifest.v3.json acct/manifest.v3.json', Workflow.TEXT)

    def test_each_pack_is_loaded_through_its_own_manifest_by_the_cores_loader(self) -> None:
        program = (self.HERE / "tst07/main.go").read_text(encoding="utf-8")
        self.assertIn("packload.Load(", program)
        self.assertNotIn("stand in for a manifest", program)

    def test_the_proof_uses_the_cores_resolver_and_compares_the_base_binary(self) -> None:
        program, script = self.HERE / "tst07/main.go", self.HERE / "tst07/run.sh"
        self.assertTrue(program.is_file() and script.is_file(), "the proof does not exist")
        self.assertIn("packset.Resolve(", program.read_text(encoding="utf-8"))
        self.assertIn('cmp "$work/base.bin" "$work/head.bin"', script.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
