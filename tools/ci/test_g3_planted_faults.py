"""Every G3 scanner step can fail (A2323; SR2 on noema#1921): for each check, plant the fault it targets in a throwaway repository and see the real step red, then see it green with the fault removed.

Runs the real scripts and the real, pinned gitleaks (GITLEAKS=<path>; without it every secret test errors, none skips). Nothing secret-shaped is committed: the token is built at run time. SYNTHETIC.
Usage: GITLEAKS=<path> python3 -I tools/ci/test_g3_planted_faults.py"""
import os
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import g3_scanners as gs  # noqa: E402

GITLEAKS = os.environ.get("GITLEAKS", "")
TOKEN = "ghp_" + "aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5"  # synthetic, assembled at run time
SHA = "11d5960a326750d5838078e36cf38b85af677262"
ENV = {**os.environ, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}


def sh(cwd: Path, *argv: str, env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
    return subprocess.run(list(argv), cwd=cwd, capture_output=True, text=True, env={**ENV, **(env or {})}, check=False)


def script(path: Path, body: str) -> str:
    path.write_text("#!/bin/sh\n" + body + "\n")
    path.chmod(path.stat().st_mode | stat.S_IEXEC)
    return str(path)


def commit(repo: Path, name: str, text: str) -> None:
    (repo / name).parent.mkdir(parents=True, exist_ok=True)
    (repo / name).write_text(text)
    sh(repo, "git", "add", "-A")
    assert sh(repo, "git", "commit", "-q", "-m", name).returncode == 0


class Tmp(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.root = Path(self._tmp.name)

    def repo(self, name: str = "r") -> Path:
        r = self.root / name
        r.mkdir()
        sh(r, "git", "init", "-q")
        commit(r, "a.txt", "a\n")
        commit(r, "b.txt", "b\n")
        return r

    def guard(self, repo: Path, gitleaks: str | None = None, env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
        return sh(repo, sys.executable, "-I", str(HERE / "g3_secret_guard.py"), gitleaks or GITLEAKS, env=env)


class SecretScan(Tmp):  # step secret-scan-full-history
    def setUp(self) -> None:
        super().setUp()
        self.assertTrue(GITLEAKS, "GITLEAKS is not set: the secret tests never skip")

    def test_clean_history_is_clean_green(self) -> None:
        r = self.guard(self.repo())
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("CLEAN: 2 of 2 commits", r.stdout)

    def test_a_history_with_a_merge_commit_is_clean_not_not_run(self) -> None:
        # SR2 on noema#1921, new finding 1: gitleaks does not count merge commits, so the guard must compare against `git rev-list --count --no-merges`; main is full of "Merge pull request" commits.
        repo = self.repo()
        sh(repo, "git", "checkout", "-q", "-b", "side")
        commit(repo, "side.txt", "s\n")
        sh(repo, "git", "checkout", "-q", "-")
        commit(repo, "main.txt", "m\n")
        self.assertEqual(sh(repo, "git", "merge", "-q", "--no-ff", "-m", "Merge side", "side").returncode, 0)
        self.assertEqual(sh(repo, "git", "rev-list", "--count", "HEAD").stdout.strip(), "5")
        r = self.guard(repo)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("CLEAN: 4 of 4 commits", r.stdout)

    def test_a_secret_in_a_history_with_a_merge_commit_is_still_found(self) -> None:
        repo = self.repo()
        sh(repo, "git", "checkout", "-q", "-b", "side")
        commit(repo, "leak.env", f"GITHUB_TOKEN={TOKEN}\n")
        sh(repo, "git", "checkout", "-q", "-")
        commit(repo, "main.txt", "m\n")
        self.assertEqual(sh(repo, "git", "merge", "-q", "--no-ff", "-m", "Merge side", "side").returncode, 0)
        r = self.guard(repo)
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        self.assertNotIn(TOKEN, r.stdout + r.stderr)

    def test_a_secret_committed_then_deleted_is_found_red_and_never_printed(self) -> None:
        repo = self.repo()
        commit(repo, "leak.env", f"GITHUB_TOKEN={TOKEN}\n")
        (repo / "leak.env").unlink()
        commit(repo, "c.txt", "c\n")
        r = self.guard(repo)
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        self.assertNotIn(TOKEN, r.stdout + r.stderr)
        self.assertIn("FINDINGS", r.stdout)

    def test_a_shallow_clone_is_not_run_even_with_a_secret_one_commit_back(self) -> None:
        repo = self.repo()
        commit(repo, "leak.env", f"GITHUB_TOKEN={TOKEN}\n")
        commit(repo, "c.txt", "c\n")
        shallow = self.root / "shallow"
        self.assertEqual(sh(self.root, "git", "clone", "-q", "--depth", "1", f"file://{repo}", str(shallow)).returncode, 0)
        r = self.guard(shallow)
        self.assertEqual(r.returncode, 3, r.stdout + r.stderr)
        self.assertIn("shallow", r.stdout)

    def test_a_repository_that_cannot_be_read_is_not_run_never_clean(self) -> None:
        r = self.guard(self.repo(), env={"GIT_DIR": "/nonexistent"})
        self.assertEqual(r.returncode, 3, r.stdout + r.stderr)

    def test_a_blind_scanner_that_prints_nothing_and_exits_0_is_not_run(self) -> None:
        r = self.guard(self.repo(), script(self.root / "blind", "exit 0"))
        self.assertEqual(r.returncode, 3, r.stdout + r.stderr)

    def test_a_scanner_that_covers_part_of_the_history_is_not_run(self) -> None:
        r = self.guard(self.repo(), script(self.root / "partial", 'echo "INF 1 commits scanned." >&2; echo "INF no leaks found" >&2; exit 0'))
        self.assertEqual(r.returncode, 3, r.stdout + r.stderr)
        self.assertIn("scanned 1 commits", r.stdout)

    def test_a_scanner_that_prints_an_error_line_is_not_run_even_after_counting_everything(self) -> None:
        r = self.guard(self.repo(), script(self.root / "erring", 'echo "ERR [git] fatal: bad object" >&2; echo "INF 2 commits scanned." >&2; echo "INF no leaks found" >&2; exit 0'))
        self.assertEqual(r.returncode, 3, r.stdout + r.stderr)


class RepositoryGuards(Tmp):  # the steps that read a directory: each red with its fault, green without
    def write(self, name: str, text: str) -> None:
        p = self.root / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text)

    def step(self, script_name: str, *args: str) -> int:
        return subprocess.run([sys.executable, "-I", str(HERE / script_name), *args], capture_output=True, text=True, check=False).returncode

    def workflow(self, uses: str = f"actions/checkout@{SHA}", top: str = "permissions:\n  contents: read\n", extra: str = "") -> None:
        self.write(".github/workflows/x.yml", f"name: x\non: push\n{top}jobs:\n  j:\n    runs-on: ubuntu-24.04\n{extra}    steps:\n      - uses: {uses}\n        with:\n          persist-credentials: false\n")

    def test_dependency_pins_red_with_an_unpinned_action_green_with_its_sha(self) -> None:
        self.workflow(uses="actions/checkout@v4")
        self.assertEqual(self.step("check_pins.py", str(self.root)), 1)
        self.workflow()
        self.assertEqual(self.step("check_pins.py", str(self.root)), 0)

    def test_dependency_pins_red_with_an_unpinned_python_dependency_green_with_it_pinned(self) -> None:
        self.write("pyproject.toml", '[project]\nname = "x"\nversion = "0"\ndependencies = ["fastapi>=0.100"]\n')
        self.assertEqual(self.step("check_pins.py", str(self.root)), 1)
        self.write("pyproject.toml", '[project]\nname = "x"\nversion = "0"\ndependencies = ["fastapi==0.100.0"]\n')
        self.assertEqual(self.step("check_pins.py", str(self.root)), 0)

    def test_workflow_secret_refs_red_with_an_unlisted_secret_green_when_listed(self) -> None:
        self.workflow(extra="    env:\n      A: ${{ secrets.NOT_LISTED }}\n")
        self.write(".env.example", "OTHER=\n")
        wf, env = str(self.root / ".github/workflows"), str(self.root / ".env.example")
        self.assertEqual(self.step("check_secret_refs.py", wf, env), 1)
        self.write(".env.example", "OTHER=\nNOT_LISTED=\n")
        self.assertEqual(self.step("check_secret_refs.py", wf, env), 0)

    def test_workflow_env_refs_red_with_another_areas_environment_green_without(self) -> None:
        self.workflow(extra="    environment: core-ci\n")
        wf = str(self.root / ".github/workflows")
        self.assertEqual(self.step("check_env_refs.py", wf), 1)
        self.workflow()
        self.assertEqual(self.step("check_env_refs.py", wf), 0)

    def test_workflow_permissions_red_with_a_write_all_token_green_with_read(self) -> None:
        self.workflow(top="permissions: write-all\n")
        wf = str(self.root / ".github/workflows")
        self.assertEqual(self.step("check_workflow_permissions.py", wf), 1)
        self.workflow()
        self.assertEqual(self.step("check_workflow_permissions.py", wf), 0)

    def test_no_rapid_files_red_with_a_committed_counterexample_green_without(self) -> None:
        repo = self.repo()
        commit(repo, "services/x/testdata/rapid/TestP/a.fail", "x\n")
        self.assertEqual(self.step("check_no_rapid_files.py", str(repo)), 1)
        sh(repo, "git", "rm", "-q", "-r", "services")
        sh(repo, "git", "commit", "-q", "-m", "drop")
        self.assertEqual(self.step("check_no_rapid_files.py", str(repo)), 0)

    def test_planted_canaries_red_with_a_blind_scanner_green_with_the_real_one(self) -> None:
        self.assertTrue(GITLEAKS, "GITLEAKS is not set")
        self.assertNotEqual(self.step("run_canaries.py", script(self.root / "blind", "exit 0")), 0)
        self.assertEqual(self.step("run_canaries.py", GITLEAKS), 0)


class Aggregator(unittest.TestCase):
    OK = [sys.executable, "-c", "pass"]

    def test_the_two_scans_run_as_named_steps_so_a_missing_scanner_keeps_the_verdict_off_clean(self) -> None:
        """A2403: a scanner that is absent or cannot start is NOT_RUN on its own row, so no log reads CLEAN without a dependency scan and a code scan."""
        steps = gs.default_steps("gitleaks", "/nonexistent/osv-scanner", "/nonexistent/gosec")
        rec = gs.run([s for s in steps if s[0] in ("dependency-vulnerability-scan", "static-code-security-scan")], gs.ABSENT)
        self.assertEqual({r["step"]: r["result"] for r in rec["steps"]}, {"dependency-vulnerability-scan": "NOT_RUN", "static-code-security-scan": "NOT_RUN"})
        self.assertEqual(rec["verdict"], "NOT_RUN")
        self.assertEqual(gs.finish(rec, str(Path(tempfile.mkdtemp()) / "log.json")), 3)

    def test_nothing_is_recorded_as_absent_any_more(self) -> None:
        self.assertEqual(gs.ABSENT, [])

    def test_exit_codes_map_0_clean_1_findings_anything_else_not_run(self) -> None:
        self.assertEqual([gs.result_of(c) for c in (0, 1, 2, 3, 127, -9)], ["CLEAN", "FINDINGS", "NOT_RUN", "NOT_RUN", "NOT_RUN", "NOT_RUN"])
        rec = gs.run([("a", [sys.executable, "-c", "import sys; sys.exit(3)"]), ("b", [sys.executable, "-I", "/nonexistent/script.py"])])
        self.assertEqual([s["result"] for s in rec["steps"]], ["NOT_RUN", "NOT_RUN"])

    def test_the_log_names_the_commit_and_the_scanner_versions(self) -> None:
        info = gs.versions(GITLEAKS or "gitleaks", "osv-scanner", "gosec")
        self.assertEqual(set(info), {"commit", "gitleaks", "osv-scanner", "gosec", "python"})
        self.assertEqual(gs.run([("a", self.OK)], None, info)["run"], info)

    def test_every_default_step_is_named_so_none_can_be_dropped_unseen(self) -> None:
        names = [n for n, _ in gs.default_steps("gitleaks", "osv-scanner", "gosec")]
        self.assertEqual(names, ["secret-scan-full-history", "planted-canaries", "planted-leak-probe-selftest", "workflow-secret-refs", "workflow-env-refs", "dependency-pins", "workflow-permissions", "neutrality-guard", "no-rapid-files", "dependency-vulnerability-scan", "dependency-scan-planted-selftest", "static-code-security-scan", "code-scan-planted-selftest"])
        self.assertIn("g3_secret_guard.py", " ".join(dict(gs.default_steps("gitleaks", "osv-scanner", "gosec"))["secret-scan-full-history"]))


if __name__ == "__main__":
    unittest.main()
