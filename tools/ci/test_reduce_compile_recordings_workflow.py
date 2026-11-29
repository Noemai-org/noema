"""The reducer workflow (UND-15; A261, A784): by hand, from main only, one named artifact, C2's reducer, then a push of the reduced files to one new branch. The write token is on the push job
alone, that job runs no repository code, nothing is forced, and no pull request is opened. Read like the other workflow guards; the workflow is not run here.
Usage: python3 -I tools/ci/test_reduce_compile_recordings_workflow.py (needs PyYAML)"""
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import yamlload  # noqa: E402

WORKFLOW = Path(__file__).resolve().parents[2] / ".github" / "workflows" / "reduce-compile-recordings.yml"


class ReduceWorkflow(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text()
        self.script = "\n".join(line for line in self.text.splitlines() if not line.lstrip().startswith("#"))
        self.doc = yamlload.load(self.text, WORKFLOW.name)

    def test_by_hand_and_from_main_only(self) -> None:  # A784
        self.assertRegex(self.script, r"(?m)^on:\n  workflow_dispatch:\n")
        self.assertEqual(set(self.doc.get("on", self.doc.get(True))), {"workflow_dispatch"})
        for job in self.doc["jobs"].values():
            self.assertEqual(job["if"], "github.ref == 'refs/heads/main'")

    def test_only_the_push_job_can_write_and_it_runs_no_repository_code(self) -> None:  # A784
        self.assertEqual(self.doc["permissions"], {"contents": "read"})
        self.assertEqual(self.doc["jobs"]["reduce"]["permissions"], {"contents": "read", "actions": "read"})
        self.assertEqual(self.doc["jobs"]["push"]["permissions"], {"contents": "write", "actions": "read"})
        push = "\n".join(str(step.get("run", "")) for step in self.doc["jobs"]["push"]["steps"])
        self.assertNotRegex(push, r"python|pip |make |npm |go test|bash \./|sh \./")
        for job in self.doc["jobs"].values():  # PLT-05: no checkout leaves the token on disk; the push step takes it from its own environment
            self.assertEqual(job["steps"][0]["with"], {"persist-credentials": False})
        self.assertIn("GH_TOKEN: ${{ github.token }}", self.text)

    def test_one_named_artifact_the_reducer_and_its_check(self) -> None:  # A784, A261
        self.assertRegex(self.script, r'SOURCE_RUN_ID: "46196532115"')
        self.assertRegex(self.script, r'gh run download "\$SOURCE_RUN_ID" -n "bench-live-compile-\$SOURCE_RUN_ID"')
        self.assertRegex(self.script, r"python -m benchmark\.compile_acceptance\.fixtures reduce .* --head-sha \"\$HEAD_SHA\"")
        self.assertRegex(self.script, r"python -m benchmark\.compile_acceptance\.fixtures check ")

    def test_a_new_branch_never_forced_and_no_pull_request(self) -> None:  # A784
        self.assertRegex(self.script, r"FIXTURE_BRANCH: fixtures/compile-run-10")
        self.assertRegex(self.script, r'git ls-remote --exit-code --heads origin "\$FIXTURE_BRANCH"')
        self.assertRegex(self.script, r'git push "https://x-access-token:\$\{GH_TOKEN\}@github\.com/\$\{GH_REPO\}\.git" "\$FIXTURE_BRANCH"')
        self.assertNotRegex(self.script, r"--force|-f origin|\+refs|--force-with-lease")
        self.assertNotRegex(self.script, r"gh pr |pulls|create-pull-request|gh api -X POST|pull-requests")

    def test_only_files_under_the_replay_fixtures_are_pushed(self) -> None:  # A784
        self.assertRegex(self.script, re.escape("grep -v '^\\./services/model/tests/fixtures/replay/'"))
        self.assertRegex(self.script, re.escape("git add services/model/tests/fixtures/replay"))


if __name__ == "__main__":
    unittest.main()
