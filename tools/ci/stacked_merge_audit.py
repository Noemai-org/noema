#!/usr/bin/env python3
"""stacked-merge-audit: a stacked pull request must not be merged into a base whose own pull request has already reached main (PLT-13; ruling A941; AGENTS.md section 11, stacked pull requests).

Why: noema#1163 was merged into the branch of noema#1203 42 minutes after noema#1203 had merged into main, so its contracts never reached main and nothing said so. pr-base-guard is red on every stacked
pull request by design, and main-merge-audit reads arrivals on main only.

Option A of docs CR-2026-12-23-a941-nonmain-merge-check (A1838): a finding only when the work is already stranded. For a pull request that was merged into a branch other than the default one, all of
these must hold; otherwise there is no finding, and the log says which one did not:

  1. the merge commit is not on the default branch (its work did not arrive some other way);
  2. no open pull request has the base branch as its head (an open one still carries the work up: a normal bottom-up stack merge, A1687);
  3. a pull request whose head is the base branch had been merged into the default branch by then (one merged later carried the work with it).

A finding opens one issue labelled `governance`. One issue per stranded pull request: its number in the title is looked up among open and closed issues first.

It fails closed. Every answer is read from the live API, never from the event payload, and every page of it; an HTTP error, a timeout, an answer of the wrong shape or an issue opened without its label
ends the run with exit 1, never with "no finding". It reads metadata only. The names it prints are data: a branch name is shown between backticks with control characters and backticks removed.

It reports after the fact, like main-merge-audit: it cannot stop a merge. A stacked branch that does not hold the workflow file yet does not run it (GitHub reads the file from the pull request's own
branches), so a branch cut before this check is covered only after it merges main in; a dispatch evaluates any pull request by number.

Usage: stacked_merge_audit.py --pr N [--dry-run]     environment: GH_TOKEN, GITHUB_REPOSITORY, GITHUB_API_URL (default https://api.github.com)
"""
import argparse
import http.client
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
from typing import Any, Callable

LABEL = "governance"
PER_PAGE = 100
MAX_PAGES = 100
TIMEOUT_SECONDS = 30
SHOWN_COMMITS = 50
REPOSITORY = re.compile(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")
SHA = re.compile(r"^[0-9a-f]{40}$")

Call = Callable[[str, str, Any], Any]


class ApiError(Exception):
    """The API gave no answer that can be read. The run fails: an answer that is missing is not "no finding"."""


class Api:
    """The few GitHub REST calls of this check. `call(method, path, body)` returns the parsed answer or raises ApiError."""

    def __init__(self, repo: str, call: Call):
        self.repo, self.call = repo, call

    def get(self, path: str, shape: type) -> Any:
        answer = self.call("GET", f"/repos/{self.repo}{path}", None)
        if not isinstance(answer, shape):
            raise ApiError(f"GET {path}: the answer is not a {shape.__name__}")
        return answer

    def pages(self, path: str, key: str = "") -> list:
        """Every item of a paged list, or of the list under `key` of a paged object."""
        out: list = []
        for page in range(1, MAX_PAGES + 1):
            answer = self.get(f"{path}{'&' if '?' in path else '?'}per_page={PER_PAGE}&page={page}", dict if key else list)
            items = answer.get(key) if key else answer
            if not isinstance(items, list) or not all(isinstance(i, dict) for i in items):
                raise ApiError(f"GET {path}: page {page} holds no list of objects")
            out += items
            if len(items) < PER_PAGE:
                return out
        raise ApiError(f"GET {path}: more than {MAX_PAGES} pages")

    def open_issue(self, title: str, body: str) -> int:
        answer = self.call("POST", f"/repos/{self.repo}/issues", {"title": title, "body": body, "labels": [LABEL]})
        labels = answer.get("labels") if isinstance(answer, dict) else None
        if not isinstance(labels, list) or LABEL not in [i.get("name") for i in labels if isinstance(i, dict)] or not isinstance(answer.get("number"), int):
            raise ApiError(f"the issue was not opened with the label {LABEL}")
        return answer["number"]


def client(token: str, base_url: str) -> Call:
    def call(method: str, path: str, body: Any) -> Any:
        data = None if body is None else json.dumps(body).encode("utf-8")
        request = urllib.request.Request(base_url + path, data=data, method=method, headers={
            "Authorization": f"Bearer {token}", "Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28", "Content-Type": "application/json", "User-Agent": "stacked-merge-audit"})
        try:
            with urllib.request.urlopen(request, timeout=TIMEOUT_SECONDS) as answer:
                return json.loads(answer.read())
        except (OSError, ValueError, http.client.HTTPException) as e:  # HTTPError, URLError and a timeout are OSError; a body that is not JSON is ValueError; a cut body is HTTPException
            raise ApiError(f"{method} {path.split('?')[0]}: {type(e).__name__}{' ' + str(e.code) if isinstance(e, urllib.error.HTTPError) else ''}") from e
    return call


def shown(name: str) -> str:
    return "`" + "".join(c for c in name if c.isprintable() and c != "`") + "`"


def text(value: Any, *keys: str) -> str:
    """The non-empty string at value[k1][k2]...; its absence is an answer of the wrong shape."""
    for k in keys:
        value = value.get(k) if isinstance(value, dict) else None
    if not isinstance(value, str) or not value:
        raise ApiError(f"the answer holds no {'.'.join(keys)}")
    return value


def pull_requests_from(api: Api, branch: str) -> list:
    """Every pull request, open or closed, whose head is this branch of this repository. A branch that has been deleted still has its pull requests."""
    owner = api.repo.split("/")[0]
    listed = api.pages(f"/pulls?state=all&head={urllib.parse.quote(f'{owner}:{branch}', safe='')}")
    return [p for p in listed if text(p, "head", "ref") == branch and ((p["head"].get("repo") or {}).get("full_name") or api.repo).lower() == api.repo.lower()]


def commits_not_on(api: Api, default: str, sha: str) -> list:
    return [text(c, "sha") for c in api.pages(f"/compare/{urllib.parse.quote(default, safe='')}...{sha}", "commits")]


def evaluate(api: Api, number: int) -> dict:
    """{"finding": bool, "why": str} and, for a finding, `title` and `body`. Reads only."""
    default = text(api.get("", dict), "default_branch")
    pr = api.get(f"/pulls/{number}", dict)
    base = text(pr, "base", "ref")
    if not pr.get("merged_at"):
        return {"finding": False, "why": f"#{number} is not merged"}
    merged_at = text(pr, "merged_at")
    if base == default:
        return {"finding": False, "why": f"#{number} was merged into {shown(default)} itself"}
    sha = text(pr, "merge_commit_sha")
    if not SHA.match(sha):
        raise ApiError("merge_commit_sha is not a commit id")
    missing = commits_not_on(api, default, sha)
    if not missing:
        return {"finding": False, "why": f"the merge commit of #{number} is on {shown(default)}"}
    carriers = pull_requests_from(api, base)
    still_open = [p["number"] for p in carriers if text(p, "state") == "open"]
    if still_open:
        return {"finding": False, "why": f"the base {shown(base)} is the head of open pull request #{still_open[0]}, which carries the work up the stack"}
    landed = [p for p in carriers if p.get("merged_at") and text(p, "merged_at") <= merged_at and text(p, "base", "ref") == default]  # both are UTC in one format, so text order is time order
    if not landed:
        return {"finding": False, "why": f"no pull request from the base {shown(base)} had been merged into {shown(default)} by then"}
    last = max(landed, key=lambda p: text(p, "merged_at"))
    listed = [f"- {c}" for c in missing[:SHOWN_COMMITS]] + ([f"- and {len(missing) - SHOWN_COMMITS} more"] if len(missing) > SHOWN_COMMITS else [])
    body = "\n".join([
        f"Pull request #{number} was merged into {shown(base)} at {merged_at}.",
        f"The pull request of that branch, #{last['number']}, was merged into {shown(default)} at {last['merged_at']}, and no open pull request has the branch as its head.",
        f"So the work of #{number} is not on {shown(default)} and nothing will carry it there.",
        "", f"Commits that are not on {shown(default)} ({len(missing)}):", *listed, "",
        f"To resolve: open a pull request that brings the work to {shown(default)}, link it here, and close this issue when it has merged. Resolve it before the next merge (AGENTS.md section 11, A941).",
        "This audit reports after the fact and cannot stop a merge."])
    return {"finding": True, "why": f"#{number} is stranded: its base's pull request #{last['number']} had already been merged", "title": f"{title_prefix(number)} {shown(base)}", "body": body}


def title_prefix(number: int) -> str:
    return f"Stranded stacked merge: #{number} into"


def reported(api: Api, number: int) -> int:
    """The number of the issue that already reports this pull request, or 0."""
    for issue in api.pages(f"/issues?labels={LABEL}&state=all"):
        if "pull_request" not in issue and text(issue, "title").startswith(title_prefix(number) + " "):
            return issue["number"]
    return 0


def run(api: Api, number: int, dry_run: bool, say: Callable[[str], None] = print) -> int:
    try:
        result = evaluate(api, number)
        if not result["finding"]:
            say(f"stacked-merge-audit: no finding: {result['why']}")
            return 0
        if dry_run:
            say(f"stacked-merge-audit: DRY RUN, would open: {result['title']}\n{result['body']}")
            return 0
        if already := reported(api, number):
            say(f"stacked-merge-audit: {result['why']}; already reported in #{already}")
            return 0
        say(f"::warning::stacked-merge-audit: {result['why']}; opened #{api.open_issue(result['title'], result['body'])}")
        return 0
    except ApiError as e:
        say(f"::error::stacked-merge-audit FAIL: {e}. Nothing was decided; run it again.")
        return 1


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0], allow_abbrev=False)
    ap.add_argument("--pr", type=int, required=True)
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args(argv)
    token, repo = os.environ.get("GH_TOKEN", ""), os.environ.get("GITHUB_REPOSITORY", "")
    if args.pr <= 0 or not token or not REPOSITORY.match(repo):
        print("::error::stacked-merge-audit FAIL: a pull request number, GH_TOKEN and GITHUB_REPOSITORY are required")
        return 1
    return run(Api(repo, client(token, os.environ.get("GITHUB_API_URL", "https://api.github.com"))), args.pr, args.dry_run)


if __name__ == "__main__":
    sys.exit(main())
