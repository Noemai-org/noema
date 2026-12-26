"""A2183, A2208 item 1: a push to a pull request cancels the older queued and running runs of that pull request, and never the run of a red commit (A1737, A770, A1179).

`tools/ci/cancel_superseded.py` is the one place that decides. The concurrency groups of the workflows hold the head commit (A1179: a green push must never cancel the run of the red commit before it),
so GitHub itself never cancels an older head, and a queue of a thousand runs builds up on the Free plan. This script reads the LIVE head of the pull request, lists the runs of the pull
request that are queued, waiting or running and belong to another head, and cancels each one unless the message of that head's commit says it is a red: contains the word red, `fail`, or `: test`.
The word is matched as a word, so `required`, `wired` and `reduced` do not protect a run (a plain substring would protect most commits and the cancel would do nothing).

The tests use an in-process fake of the GitHub API. They prove behaviour: what is cancelled, what is spared, and what happens on an API refusal. The workflow file that runs the script
is checked too: its token, its pinned checkout, its trigger. Synthetic data only. Usage: python3 -I tools/ci/test_cancel_superseded.py"""
import json
import os
import sys
import tempfile
import unittest
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(HERE))
import cancel_superseded as cs  # noqa: E402
import check_workflow_permissions as perms  # noqa: E402
import yamlload  # noqa: E402

REPO = "o/r"
HEAD = "h" * 40
OLD = "a" * 40
RED = "b" * 40


def run(run_id: int, sha: str, status: str = "queued", event: str = "pull_request", pr: int = 7, name: str = "core") -> dict[str, Any]:
    return {"id": run_id, "name": name, "head_sha": sha, "head_branch": "feat/x", "status": status, "event": event, "pull_requests": [{"number": pr}]}


ApiError = cs.ApiError


class FakeApi:
    """The five calls the script makes. `cancel_status` is what a POST to .../cancel answers."""

    def __init__(self, runs: list[dict[str, Any]], messages: dict[str, str], head: str = HEAD, open_prs: tuple[int, ...] = (7,), cancel_status: int = 202, pr_state: str = "open") -> None:
        self.runs, self.messages, self.head, self.open_prs, self.cancel_status, self.pr_state = runs, messages, head, open_prs, cancel_status, pr_state
        self.cancelled: list[int] = []

    def get(self, path: str, params: dict[str, str] | None = None) -> Any:
        params = params or {}
        if path == f"/repos/{REPO}/pulls":
            return [{"number": n, "head": {"sha": self.head, "ref": "feat/x"}} for n in self.open_prs]
        if path.startswith(f"/repos/{REPO}/pulls/"):
            return {"number": int(path.rsplit("/", 1)[1]), "head": {"sha": self.head, "ref": "feat/x"}, "state": self.pr_state}
        if path == f"/repos/{REPO}/actions/runs":
            wanted = [r for r in self.runs if r["status"] == params.get("status") and r["head_branch"] == params.get("branch", r["head_branch"])]
            return {"total_count": len(wanted), "workflow_runs": wanted if params.get("page", "1") == "1" else []}
        if path.startswith(f"/repos/{REPO}/commits/"):
            sha = path.rsplit("/", 1)[1]
            if sha not in self.messages:
                raise ApiError(404)
            return {"commit": {"message": self.messages[sha]}}
        raise AssertionError(f"unexpected GET {path}")

    def post(self, path: str) -> Any:
        if self.cancel_status >= 400:
            raise ApiError(self.cancel_status)
        self.cancelled.append(int(path.split("/")[-2]))
        return {}


class Message(unittest.TestCase):
    def test_a_red_a_failing_test_and_a_test_commit_are_protected(self) -> None:  # A1737, A770
        for message in (
            "EXE-18: red, the test for the lookup\n\nRed not observed in CI",
            "TRU-15: failing test first",
            "CI-1: the check fails when a file is missing",
            "TRU-25: test the composite key",
            "TRU-25: tests for the composite key",
            "Fix: RED then green",
            "X: a title\n\nbody says the test is red\n\nCo-Authored-By: someone",
            "x: red-green order",
        ):
            self.assertTrue(cs.is_red_message(message), message)

    def test_a_word_that_only_contains_red_does_not_protect_a_run(self) -> None:
        for message in ("EXE-18: wired the settings", "TRU-15: required by the gate", "X: reduced the queue", "X: a hundred files", "X: stored value", "CI-1: ordered the groups", "X: preferred form"):
            self.assertFalse(cs.is_red_message(message), message)

    def test_the_attribution_lines_do_not_count(self) -> None:  # "Co-Authored-By" holds the letters r, e, d; so may a session link (A2183 record, section 2)
        plain = "EXE-18: green, the lookup\n\nCo-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>\nClaude-Session: https://claude.ai/code/session_failred_test"
        self.assertFalse(cs.is_red_message(plain))
        self.assertTrue(cs.is_red_message("EXE-18: red, the lookup\n\nCo-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"))
        self.assertTrue(cs.is_red_message("EXE-18: green\n\nthe first run was red\n\nCo-Authored-By: Claude <noreply@anthropic.com>"))

    def test_the_pattern_is_not_about_the_word_test_alone(self) -> None:
        for message in ("EXE-18: green, the lookup", "X: latest merge of main", "Merge branch 'main' into feat/x"):
            self.assertFalse(cs.is_red_message(message), message)


class Selection(unittest.TestCase):
    def pick(self, runs: list[dict[str, Any]], messages: dict[str, str]) -> list[int]:
        return sorted(r["id"] for r in cs.select_runs(runs, 7, HEAD, lambda sha: messages[sha]))

    def test_a_superseded_run_is_cancelled_and_the_live_head_is_not(self) -> None:
        runs = [run(1, OLD), run(2, HEAD), run(3, OLD, status="in_progress"), run(4, OLD, status="waiting")]
        self.assertEqual(self.pick(runs, {OLD: "EXE-18: green, the lookup"}), [1, 3, 4])

    def test_the_run_of_a_red_commit_is_not_cancelled(self) -> None:  # A1737
        runs = [run(1, OLD), run(2, RED), run(3, RED, status="in_progress")]
        self.assertEqual(self.pick(runs, {OLD: "EXE-18: wired", RED: "EXE-18: red, the lookup"}), [1])

    def test_a_run_that_is_done_or_of_another_pull_request_or_not_a_pull_request_run_is_left_alone(self) -> None:
        runs = [run(1, OLD, status="completed"), run(2, OLD, pr=8), run(3, OLD, event="push"), run(4, OLD, event="workflow_dispatch"), run(5, OLD, event="schedule")]
        self.assertEqual(self.pick(runs, {OLD: "x: plain"}), [])

    def test_a_head_whose_message_cannot_be_read_is_spared(self) -> None:  # fail safe: never cancel what cannot be classified
        def unreadable(sha: str) -> str:
            raise ApiError(404)

        self.assertEqual(cs.select_runs([run(1, OLD)], 7, HEAD, unreadable), [])

    def test_a_run_with_no_pull_request_list_is_left_alone(self) -> None:
        bare = run(1, OLD)
        bare["pull_requests"] = []
        self.assertEqual(self.pick([bare], {OLD: "x: plain"}), [])

    def test_the_message_of_one_head_is_read_once(self) -> None:
        calls: list[str] = []

        def message(sha: str) -> str:
            calls.append(sha)
            return "x: plain"

        cs.select_runs([run(i, OLD) for i in range(1, 6)], 7, HEAD, message)
        self.assertEqual(calls, [OLD])


class Cancelling(unittest.TestCase):
    def test_it_cancels_the_older_runs_and_spares_the_red_and_the_live_head(self) -> None:
        api = FakeApi([run(1, OLD), run(2, RED), run(3, HEAD), run(4, OLD, status="in_progress")], {OLD: "x: plain", RED: "x: red"})
        self.assertEqual(sorted(cs.cancel_for_pr(api, REPO, 7)), [1, 4])
        self.assertEqual(sorted(api.cancelled), [1, 4])

    def test_it_reads_the_live_head_not_the_event_head(self) -> None:  # two quick pushes: the first one's canceller must not cancel the second one's runs
        api = FakeApi([run(1, OLD), run(2, HEAD)], {OLD: "x: plain"}, head=HEAD)
        self.assertEqual(cs.cancel_for_pr(api, REPO, 7), [1])

    def test_a_closed_pull_request_is_left_alone(self) -> None:
        api = FakeApi([run(1, OLD)], {OLD: "x: plain"}, pr_state="closed")
        self.assertEqual(cs.cancel_for_pr(api, REPO, 7), [])
        self.assertEqual(api.cancelled, [])


class Entry(unittest.TestCase):
    def go(self, api: FakeApi, argv: list[str], event: dict[str, Any] | None = None) -> tuple[int, str]:
        import contextlib
        import io

        with tempfile.TemporaryDirectory() as tmp:
            env = {"GITHUB_REPOSITORY": REPO, "GITHUB_TOKEN": "synthetic-token"}
            if event is not None:
                path = Path(tmp) / "event.json"
                path.write_text(json.dumps(event), encoding="utf-8")
                env["GITHUB_EVENT_PATH"] = str(path)
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = cs.main(argv, env, api)
            return code, out.getvalue()

    def test_a_pull_request_event_cancels_that_pull_requests_older_runs(self) -> None:
        api = FakeApi([run(1, OLD)], {OLD: "x: plain"})
        code, out = self.go(api, ["cancel_superseded.py"], {"pull_request": {"number": 7}})
        self.assertEqual((code, api.cancelled), (0, [1]))
        self.assertIn("cancelled 1", out)

    def test_a_dispatch_with_a_number_cancels_that_pull_request_and_without_one_every_open_pull_request(self) -> None:
        api = FakeApi([run(1, OLD), run(2, OLD, pr=9)], {OLD: "x: plain"}, open_prs=(7, 9))
        self.assertEqual(self.go(api, ["cancel_superseded.py", "7"])[0], 0)
        self.assertEqual(api.cancelled, [1])
        api = FakeApi([run(1, OLD), run(2, OLD, pr=9)], {OLD: "x: plain"}, open_prs=(7, 9))
        self.assertEqual(self.go(api, ["cancel_superseded.py", "all"])[0], 0)
        self.assertEqual(sorted(api.cancelled), [1, 2])

    def test_a_dry_run_names_the_runs_and_cancels_none(self) -> None:
        api = FakeApi([run(1, OLD), run(2, RED)], {OLD: "x: plain", RED: "x: red"})
        code, out = self.go(api, ["cancel_superseded.py", "--dry-run", "7"])
        self.assertEqual((code, api.cancelled), (0, []))
        self.assertIn("would cancel 1", out)

    def test_a_refused_cancel_on_a_read_only_token_is_a_warning_not_a_failure(self) -> None:  # a pull request from a fork gets a read-only token
        api = FakeApi([run(1, OLD)], {OLD: "x: plain"}, cancel_status=403)
        code, out = self.go(api, ["cancel_superseded.py"], {"pull_request": {"number": 7}})
        self.assertEqual(code, 0)
        self.assertIn("::warning::", out)

    def test_any_other_api_failure_fails_the_job(self) -> None:  # never silent
        api = FakeApi([run(1, OLD)], {OLD: "x: plain"}, cancel_status=500)
        self.assertEqual(self.go(api, ["cancel_superseded.py"], {"pull_request": {"number": 7}})[0], 1)

    def test_no_pull_request_and_no_argument_is_a_usage_error(self) -> None:
        self.assertEqual(self.go(FakeApi([], {}), ["cancel_superseded.py"], {"schedule": {}})[0], 2)
        self.assertEqual(self.go(FakeApi([], {}), ["cancel_superseded.py", "not-a-number"])[0], 2)

    def test_the_token_is_never_printed(self) -> None:
        api = FakeApi([run(1, OLD)], {OLD: "x: plain"}, cancel_status=500)
        self.assertNotIn("synthetic-token", self.go(api, ["cancel_superseded.py"], {"pull_request": {"number": 7}})[1])


class Workflow(unittest.TestCase):
    """The workflow that runs the script (A2183): least permission, a pinned checkout, no secret, never a pull_request_target."""

    @classmethod
    def setUpClass(cls) -> None:
        path = ROOT / ".github" / "workflows" / "cancel-superseded.yml"
        cls.text = path.read_text(encoding="utf-8")
        cls.doc = yamlload.load(cls.text, path.name)
        cls.on = cls.doc.get("on", cls.doc.get(True))

    def test_it_runs_when_a_pull_request_gets_a_new_commit_and_by_hand(self) -> None:
        self.assertEqual(sorted(self.on), ["pull_request", "workflow_dispatch"])
        self.assertEqual(self.on["pull_request"]["types"], ["opened", "synchronize", "reopened"])
        self.assertNotIn("paths", self.on["pull_request"])
        self.assertIn("pr_number", self.on["workflow_dispatch"]["inputs"])

    def test_it_holds_the_one_write_permission_it_needs_and_nothing_else(self) -> None:
        self.assertEqual(self.doc["permissions"], {"actions": "write", "contents": "read"})
        self.assertIn(("cancel-superseded.yml", "actions"), perms.ALLOW_WRITE)
        self.assertEqual(perms.scan("cancel-superseded.yml", self.text)[0], [])

    def test_its_one_job_has_a_pinned_checkout_a_short_timeout_and_the_token_only_in_the_environment(self) -> None:
        (job,) = self.doc["jobs"].values()
        self.assertLessEqual(job["timeout-minutes"], 10)
        steps = job["steps"]
        self.assertRegex(steps[0]["uses"], r"^actions/checkout@[0-9a-f]{40}( |$)")
        self.assertIs(steps[0]["with"]["persist-credentials"], False)
        script = [s for s in steps if "cancel_superseded.py" in str(s.get("run", ""))]
        self.assertEqual(len(script), 1)
        self.assertTrue(script[0]["run"].startswith("python3 -I tools/ci/cancel_superseded.py"))
        self.assertEqual(script[0]["env"]["GITHUB_TOKEN"], "${{ secrets.GITHUB_TOKEN }}")
        self.assertEqual(script[0]["env"]["PR_NUMBER"], "${{ github.event.pull_request.number || inputs.pr_number || 'all' }}")
        self.assertNotIn("secrets.", script[0]["run"])
        self.assertNotIn("secrets.", json.dumps([s for s in steps if s is not script[0]]))

    def test_its_group_is_the_one_every_pull_request_workflow_has(self) -> None:  # A1179: the head commit is in the group; tools/ci/test_workflow_concurrency.py holds the rest
        group = self.doc["concurrency"]
        self.assertEqual(group["group"], "${{ github.workflow }}-${{ github.event.pull_request.number || github.run_id }}-${{ github.event.pull_request.head.sha }}")
        self.assertEqual(group["cancel-in-progress"], "${{ github.event_name == 'pull_request' }}")

    def test_it_is_not_a_required_check_and_never_runs_on_main(self) -> None:
        self.assertNotIn("push", self.on)


if __name__ == "__main__":
    os.environ.pop("GITHUB_OUTPUT", None)
    unittest.main()
