"""stacked-merge-audit (PLT-13; ruling A941, option A; A2001): when a merge into a stacked base is stranded, when it is not, and that no missing answer reads as "no finding".

A small GitHub stands in for the API: it holds pull requests, commits and issues, pages its lists as GitHub does, and can break. SYNTHETIC data; the shape of the first case is noema#1163's.
Usage: python3 -I tools/ci/test_stacked_merge_audit.py (needs PyYAML for the workflow's own test)"""
import json
import re
import sys
import threading
import unittest
import urllib.parse
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import stacked_merge_audit as audit  # noqa: E402
import yamlload  # noqa: E402

REPO = "Acme/widgets"
WORKFLOW = Path(__file__).resolve().parents[2] / ".github" / "workflows" / "stacked-merge-audit.yml"


def sha(n: int) -> str:
    return f"{n:040x}"


def pull(number: int, head: str, base: str, merged_at=None, state=None, repo: str = REPO) -> dict:
    return {"number": number, "head": {"ref": head, "repo": {"full_name": repo} if repo else None}, "base": {"ref": base}, "merged_at": merged_at, "merge_commit_sha": sha(number),
            "state": state or ("closed" if merged_at else "open")}


class GitHub:
    """`off_main` maps a commit to the commits main does not hold. `break_on` is {path fragment: answer or exception} for one kind of request."""

    def __init__(self, pulls, off_main=None, issues=(), break_on=None, default="main"):
        self.pulls, self.off_main, self.issues, self.break_on, self.default = pulls, off_main or {}, list(issues), break_on or {}, default
        self.opened, self.requests = [], []

    def __call__(self, method: str, path: str, body):
        self.requests.append((method, path))
        for part, answer in self.break_on.items():
            if part in f"{method} {path}":
                if isinstance(answer, Exception):
                    raise answer
                return answer
        url = urllib.parse.urlsplit(path)
        query = {k: v[0] for k, v in urllib.parse.parse_qs(url.query).items()}
        rest = url.path.removeprefix(f"/repos/{REPO}")

        def page(items: list) -> list:
            n, size = int(query.get("page", 1)), int(query.get("per_page", 30))
            return items[(n - 1) * size:n * size]

        if method == "POST" and rest == "/issues":
            self.opened.append(body)
            return {"number": 900, "labels": [{"name": n} for n in body["labels"]]}
        if rest == "":
            return {"default_branch": self.default}
        if rest == "/pulls":
            owner, _, branch = query["head"].partition(":")
            assert owner == REPO.split("/")[0] and query["state"] == "all"
            return page([p for p in self.pulls if p["head"]["ref"] == branch])
        if m := re.fullmatch(r"/pulls/(\d+)", rest):
            return next(p for p in self.pulls if p["number"] == int(m.group(1)))
        if m := re.fullmatch(r"/compare/(.+)\.\.\.([0-9a-f]{40})", rest):
            assert urllib.parse.unquote(m.group(1)) == self.default
            return {"status": "diverged", "commits": page([{"sha": c} for c in self.off_main.get(m.group(2), [])])}
        if rest == "/issues":
            assert query["labels"] == "governance" and query["state"] == "all"
            return page(self.issues)
        raise AssertionError(f"unexpected request {method} {path}")


T1, T2, T3 = "2026-12-06T02:57:35Z", "2026-12-06T03:39:02Z", "2026-12-06T09:00:00Z"
STRANDED = [pull(10, "feat/base", "main", T1), pull(11, "feat/child", "feat/base", T2)]
OFF = {sha(11): [sha(501), sha(11)]}


def run(github: GitHub, number: int = 11, dry_run: bool = False):
    said: list[str] = []
    code = audit.run(audit.Api(REPO, github), number, dry_run, said.append)
    return code, "\n".join(said)


class Finding(unittest.TestCase):
    def test_a_merge_into_a_base_that_had_already_reached_main_opens_one_labelled_issue(self) -> None:
        github = GitHub(STRANDED, OFF)
        code, said = run(github)
        self.assertEqual(code, 0, said)
        self.assertEqual([(i["title"], i["labels"]) for i in github.opened], [("Stranded stacked merge: #11 into `feat/base`", ["governance"])])
        body = github.opened[0]["body"]
        for want in ("#11", "`feat/base`", "#10", sha(501), sha(11), "(2)"):
            self.assertIn(want, body)
        self.assertIn("::warning::", said)

    def test_the_base_branch_may_have_been_deleted(self) -> None:
        # GitHub keeps the pull requests of a deleted branch, with `head.repo` null when its repository is gone; the branch itself is never asked for.
        github = GitHub([pull(10, "feat/base", "main", T1, repo=""), STRANDED[1]], OFF)
        self.assertEqual(run(github)[0], 0)
        self.assertEqual(len(github.opened), 1)
        self.assertFalse([p for _, p in github.requests if "/branches/" in p or "/git/" in p])

    def test_a_merge_in_the_same_second_counts_as_after(self) -> None:
        github = GitHub([pull(10, "feat/base", "main", T2), STRANDED[1]], OFF)
        run(github)
        self.assertEqual(len(github.opened), 1)

    def test_an_older_reopened_base_does_not_hide_it(self) -> None:
        github = GitHub([pull(8, "feat/base", "main", state="closed"), *STRANDED], OFF)
        run(github)
        self.assertEqual(len(github.opened), 1)

    def test_another_default_branch_is_read_from_the_repository(self) -> None:
        github = GitHub([pull(10, "feat/base", "trunk/a", T1), STRANDED[1]], OFF, default="trunk/a")
        run(github)
        self.assertEqual(len(github.opened), 1)


class NoFinding(unittest.TestCase):
    def none(self, github: GitHub, why: str, number: int = 11) -> None:
        code, said = run(github, number)
        self.assertEqual((code, github.opened), (0, []), said)
        self.assertIn(why, said)

    def test_the_base_is_still_open(self) -> None:
        self.none(GitHub([pull(10, "feat/base", "main"), STRANDED[1]], OFF), "open pull request #10")

    def test_the_base_was_merged_later_and_took_the_work_with_it(self) -> None:
        self.none(GitHub([pull(10, "feat/base", "main", T3), STRANDED[1]], {}), "is on `main`")
        self.none(GitHub([pull(10, "feat/base", "main", T3), STRANDED[1]], OFF), "by then")  # squashed: the commit ids are not on main, the work is

    def test_the_child_was_retargeted_to_main(self) -> None:
        self.none(GitHub([STRANDED[0], pull(11, "feat/child", "main", T2)], OFF), "`main` itself")

    def test_the_child_was_closed_and_not_merged(self) -> None:
        self.none(GitHub([STRANDED[0], pull(11, "feat/child", "feat/base", state="closed")], OFF), "not merged")

    def test_the_base_branch_goes_on_in_a_second_open_pull_request(self) -> None:
        self.none(GitHub([*STRANDED, pull(12, "feat/base", "main")], OFF), "open pull request #12")

    def test_the_base_was_merged_into_another_stacked_branch_only(self) -> None:
        self.none(GitHub([pull(10, "feat/base", "feat/root", T1), STRANDED[1]], OFF), "by then")

    def test_a_branch_of_the_same_name_in_a_fork_is_another_branch(self) -> None:
        self.none(GitHub([pull(10, "feat/base", "main", T1, repo="Acme/fork"), STRANDED[1]], OFF), "by then")
        github = GitHub([*STRANDED, pull(12, "feat/base", "main", repo="Acme/fork")], OFF)
        run(github)
        self.assertEqual(len(github.opened), 1, "an open pull request of a fork carries nothing of this branch")


class Dedupe(unittest.TestCase):
    def test_it_is_reported_once_whatever_the_state_of_the_issue(self) -> None:
        for state in ("open", "closed"):
            github = GitHub(STRANDED, OFF, issues=[{"number": 77, "title": "Stranded stacked merge: #11 into `renamed`", "state": state}])
            code, said = run(github)
            self.assertEqual((code, github.opened), (0, []))
            self.assertIn("#77", said)

    def test_another_number_or_a_pull_request_with_that_title_is_not_a_report(self) -> None:
        github = GitHub(STRANDED, OFF, issues=[{"number": 1, "title": "Stranded stacked merge: #1 into `a`"}, {"number": 2, "title": "Stranded stacked merge: #111 into `a`"},
                                               {"number": 3, "title": "Stranded stacked merge: #11 into `a`", "pull_request": {}}])
        run(github)
        self.assertEqual(len(github.opened), 1)

    def test_a_dry_run_opens_nothing(self) -> None:
        github = GitHub(STRANDED, OFF)
        code, said = run(github, dry_run=True)
        self.assertEqual((code, github.opened), (0, []))
        self.assertIn("DRY RUN, would open: Stranded stacked merge: #11", said)


class Pagination(unittest.TestCase):
    def test_an_answer_on_a_later_page_is_read(self) -> None:
        many = [pull(1000 + i, "feat/base", "feat/other", T1) for i in range(250)]
        github = GitHub([*many, *STRANDED], OFF)
        run(github)
        self.assertEqual(len(github.opened), 1, "the base's merge is on the third page")
        github = GitHub([*STRANDED, *many, pull(12, "feat/base", "main")], OFF)
        run(github)
        self.assertEqual(github.opened, [], "the open pull request is on the third page")
        github = GitHub(STRANDED, OFF, issues=[{"number": i, "title": "Unreviewed merge to main: x"} for i in range(200)] + [{"number": 77, "title": "Stranded stacked merge: #11 into `feat/base`"}])
        run(github)
        self.assertEqual(github.opened, [], "the report is on the third page")

    def test_every_missing_commit_is_counted_and_the_list_is_cut(self) -> None:
        github = GitHub(STRANDED, {sha(11): [sha(5000 + i) for i in range(230)]})
        run(github)
        self.assertIn("(230)", github.opened[0]["body"])
        self.assertIn("and 180 more", github.opened[0]["body"])
        self.assertEqual(github.opened[0]["body"].count("\n- " + "0" * 30), 50)

    def test_a_list_that_never_ends_is_an_error(self) -> None:
        github = GitHub(STRANDED, OFF, break_on={"/pulls?": [pull(1000 + i, "feat/base", "x", T1) for i in range(100)]})
        self.assertEqual(run(github)[0], 1)


class FailsClosed(unittest.TestCase):
    def test_an_error_or_an_unreadable_answer_at_any_step_fails_the_run(self) -> None:
        wrong = ([], {}, None, "x", [None], {"message": "Not Found"}, {"commits": None}, audit.ApiError("HTTP 500"))
        for step in (f"GET /repos/{REPO}/pulls/11", f"GET /repos/{REPO}/pulls?", f"GET /repos/{REPO}/compare/", f"GET /repos/{REPO}/issues?", f"POST /repos/{REPO}/issues"):
            for answer in wrong:
                if answer == [] and step.endswith("?"):
                    continue  # an empty page is a true answer to a list
                with self.subTest(step=step, answer=answer):
                    github = GitHub(STRANDED, OFF, break_on={step: answer})
                    code, said = run(github)
                    self.assertEqual(code, 1, said)
                    self.assertIn("::error::", said)
                    self.assertEqual(github.opened, [])

    def test_the_repository_itself_must_answer(self) -> None:
        github = GitHub(STRANDED, OFF)
        real = github.__call__
        self.assertEqual(audit.run(audit.Api(REPO, lambda m, p, b: {} if p == f"/repos/{REPO}" else real(m, p, b)), 11, False, lambda _: None), 1)

    def test_an_issue_that_lost_its_label_is_a_failure(self) -> None:
        self.assertEqual(run(GitHub(STRANDED, OFF, break_on={"POST": {"number": 9, "labels": []}}))[0], 1, "the next run could not find it")

    def test_a_merge_commit_that_is_not_a_commit_id_never_reaches_a_url(self) -> None:
        github = GitHub([STRANDED[0], {**STRANDED[1], "merge_commit_sha": "main?x=../"}], OFF)
        self.assertEqual(run(github)[0], 1)

    def test_the_real_client_fails_on_an_http_error_on_no_json_and_on_no_server(self) -> None:
        seen = []

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self) -> None:
                seen.append((self.path, self.headers["Authorization"]))
                status, body = {"/ok": (200, b'{"a": 1}'), "/text": (200, b"<html>"), "/403": (403, b"{}"), "/404": (404, b"{}")}.get(self.path.split("?")[0], (500, b"{}"))
                self.send_response(status)
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a) -> None:
                pass

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        call = audit.client("synthetic", f"http://127.0.0.1:{server.server_port}")
        self.assertEqual(call("GET", "/ok", None), {"a": 1})
        self.assertEqual(seen[0], ("/ok", "Bearer synthetic"))
        for path in ("/403", "/404", "/500", "/text"):
            with self.subTest(path), self.assertRaises(audit.ApiError) as e:
                call("GET", path + "?q=1", None)
            self.assertNotIn("synthetic", str(e.exception))
        server.shutdown()
        with self.assertRaises(audit.ApiError):
            audit.client("synthetic", "http://127.0.0.1:1")("GET", "/ok", None)

    def test_the_command_needs_a_number_a_token_and_a_repository(self) -> None:
        import contextlib
        import io
        import os
        from unittest import mock
        for env, pr in (({}, "11"), ({"GH_TOKEN": "x", "GITHUB_REPOSITORY": "a/b/../c"}, "11"), ({"GH_TOKEN": "x", "GITHUB_REPOSITORY": REPO}, "0"), ({"GITHUB_REPOSITORY": REPO}, "11")):
            with self.subTest(env=sorted(env), pr=pr), mock.patch.dict(os.environ, env, clear=True), contextlib.redirect_stdout(io.StringIO()) as said:
                self.assertEqual(audit.main(["--pr", pr]), 1)
                self.assertIn("are required", said.getvalue(), "refused before any request")


class NamesAreData(unittest.TestCase):
    def test_a_branch_name_is_quoted_in_the_request_and_cannot_break_out_of_the_issue(self) -> None:
        name = "feat/a&state=open#`@someone`\u202e"
        github = GitHub([pull(10, name, "main", T1), pull(11, "feat/child", name, T2)], OFF)
        self.assertEqual(run(github)[0], 0)
        self.assertEqual(github.opened[0]["title"], "Stranded stacked merge: #11 into `feat/a&state=open#@someone`")


class Workflow(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text(encoding="utf-8")
        self.doc = yamlload.load(self.text, WORKFLOW.name)
        self.job = self.doc["jobs"]["stacked-merge-audit"]

    def test_it_runs_when_a_pull_request_closes_and_only_for_a_merge_into_another_branch(self) -> None:
        on = self.doc.get("on", self.doc.get(True))
        self.assertEqual(sorted(on), ["pull_request", "workflow_dispatch"])
        self.assertEqual(on["pull_request"], {"types": ["closed"]})
        self.assertEqual(self.job["if"], "github.event_name == 'workflow_dispatch' || (github.event.pull_request.merged && github.event.pull_request.base.ref != github.event.repository.default_branch)")

    def test_it_holds_the_least_permissions_and_no_secret(self) -> None:
        self.assertEqual(self.doc["permissions"], {"contents": "read", "issues": "write", "pull-requests": "read"})
        self.assertNotIn("permissions", self.job)
        self.assertNotIn("secrets.", self.text)

    def test_the_code_that_runs_is_the_default_branch_s(self) -> None:
        checkout = self.job["steps"][0]
        self.assertTrue(checkout["uses"].startswith("actions/checkout@"))
        self.assertEqual(checkout["with"], {"ref": "${{ github.event.repository.default_branch }}", "persist-credentials": False})

    def test_no_value_of_the_event_is_written_into_a_command_and_a_dispatch_is_a_dry_run(self) -> None:
        step = self.job["steps"][-1]
        self.assertNotIn("${{", step["run"])
        self.assertEqual(step["env"]["DRY_RUN"], "${{ github.event_name == 'workflow_dispatch' && '--dry-run' || '' }}")
        self.assertIn("$DRY_RUN", step["run"])


if __name__ == "__main__":
    unittest.main()
