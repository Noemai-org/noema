#!/usr/bin/env python3
"""Cancel the runs a newer commit made useless (A2183, A2208 item 1; PLT-02; AGENT-11, REQ-TST-005).

The organization is on GitHub's Free plan: 20 jobs run at once and nothing runs faster for money. The concurrency group of every pull-request workflow holds the head commit (A1179), so
a push never makes GitHub cancel the run of the commit before it, and the queue holds every run of every commit. This script is the one place that cancels them. For a pull request it
reads the LIVE head from the API (never the head of the event: with two quick pushes the first one's run would otherwise cancel the second one's), lists the pull request's runs that are
queued, waiting, pending or running, and cancels each run of another head unless that head's commit message says it is a red (A1737, A770): the word `red`, `fail` (so `failing`, `failed`)
or `: test` (so `: tests`), in any case. A red commit's own run is the evidence that it failed, so it is never lost.

Reading of "contains red" (the Architect confirms or changes it, A2183 record, section 2): the word is matched as a WORD, and the attribution trailers (`Co-Authored-By:`, `Claude-Session:`,
`Signed-off-by:`) are not part of the message. A plain substring would protect `Authored`, `wired`, `required`, `reduced`, `ordered` and `stored`, which is most commits, and nothing would be
cancelled. To change it, change RED below.

Safe by default: a run whose head's message cannot be read is spared; a closed pull request, a run of another event (a push to main, a dispatch, a schedule) and a finished run are left alone;
a refused cancel on a read-only token (a pull request from a fork) is a warning, any other API failure fails the job; the token is read from the environment and never printed.

Usage: cancel_superseded.py [--dry-run] [PR-NUMBER | all]   (no number: the pull request of the event in $GITHUB_EVENT_PATH; --dry-run lists what it would cancel and cancels nothing). Environment: GITHUB_REPOSITORY, GITHUB_TOKEN, GITHUB_API_URL (optional)."""
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
from collections.abc import Callable, Mapping, Sequence
from typing import Any, Protocol

# A head whose message matches this is never cancelled. `fail` and `: test` are plain substrings (as ordered); `red` is a word.
RED = re.compile(r"\breds?\b|fail|: test", re.IGNORECASE)
TRAILER = re.compile(r"^(co-authored-by|claude-session|signed-off-by):.*$", re.IGNORECASE | re.MULTILINE)
ACTIVE = ("queued", "in_progress", "waiting", "pending", "requested")
PER_PAGE = 100
TIMEOUT_SECONDS = 30


class ApiError(Exception):
    def __init__(self, status: int, message: str = "") -> None:
        super().__init__(f"HTTP {status}{': ' + message if message else ''}")
        self.status = status


class Api(Protocol):
    def get(self, path: str, params: Mapping[str, str] | None = None) -> Any: ...
    def post(self, path: str) -> Any: ...


class GitHubApi:
    """The two calls the script makes, over HTTPS with the workflow token. The token is never part of an error message."""

    def __init__(self, token: str, base: str = "https://api.github.com") -> None:
        self._token, self._base = token, base.rstrip("/")

    def _call(self, method: str, path: str, params: Mapping[str, str] | None = None) -> Any:
        url = self._base + path + ("?" + urllib.parse.urlencode(params) if params else "")
        request = urllib.request.Request(url, method=method, data=b"" if method == "POST" else None, headers={
            "Authorization": f"Bearer {self._token}", "Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28", "User-Agent": "ci-cancel-superseded"})
        try:
            with urllib.request.urlopen(request, timeout=TIMEOUT_SECONDS) as response:  # noqa: S310 - an https URL built from the API base
                body = response.read()
        except urllib.error.HTTPError as exc:
            raise ApiError(exc.code, exc.reason if isinstance(exc.reason, str) else "") from None
        except (urllib.error.URLError, TimeoutError) as exc:
            raise ApiError(0, type(exc).__name__) from None
        return json.loads(body) if body else {}

    def get(self, path: str, params: Mapping[str, str] | None = None) -> Any:
        return self._call("GET", path, params)

    def post(self, path: str) -> Any:
        return self._call("POST", path)


def is_red_message(message: str) -> bool:
    """True when the commit says it is a red, a failing commit or a test commit. The attribution trailers do not count."""
    return RED.search(TRAILER.sub("", message)) is not None


def select_runs(runs: Sequence[Mapping[str, Any]], pr_number: int, live_head: str, message_of: Callable[[str], str]) -> list[Mapping[str, Any]]:
    """The runs to cancel: pull-request runs of this pull request, not finished, of a head that is not the live head, whose commit is not a red."""
    messages: dict[str, bool] = {}  # head sha -> spared

    def spared(sha: str) -> bool:
        if sha not in messages:
            try:
                messages[sha] = is_red_message(message_of(sha))
            except ApiError:
                messages[sha] = True  # a message that cannot be read cannot be classified: never cancel on a guess
        return messages[sha]

    chosen = []
    for run in runs:
        if run.get("event") != "pull_request" or run.get("status") not in ACTIVE or run.get("head_sha") == live_head:
            continue
        if pr_number not in [p.get("number") for p in run.get("pull_requests") or []]:
            continue
        if not spared(str(run["head_sha"])):
            chosen.append(run)
    return chosen


def list_runs(api: Api, repo: str, branch: str) -> list[Mapping[str, Any]]:
    seen: dict[int, Mapping[str, Any]] = {}
    for status in ACTIVE:
        page = 1
        while True:
            reply = api.get(f"/repos/{repo}/actions/runs", {"branch": branch, "status": status, "per_page": str(PER_PAGE), "page": str(page)})
            batch = reply.get("workflow_runs") or []
            for run in batch:
                seen[int(run["id"])] = run
            if len(batch) < PER_PAGE:
                break
            page += 1
    return list(seen.values())


def cancel_for_pr(api: Api, repo: str, pr_number: int, dry_run: bool = False) -> list[int]:
    """Cancel the superseded runs of one pull request; the ids that were cancelled (with dry_run, the ids that would be)."""
    pull = api.get(f"/repos/{repo}/pulls/{pr_number}")
    if pull.get("state") != "open":
        return []
    live_head, branch = str(pull["head"]["sha"]), str(pull["head"]["ref"])
    cache: dict[str, str] = {}

    def message_of(sha: str) -> str:
        if sha not in cache:
            cache[sha] = str(api.get(f"/repos/{repo}/commits/{sha}")["commit"]["message"])
        return cache[sha]

    cancelled: list[int] = []
    for run in select_runs(list_runs(api, repo, branch), pr_number, live_head, message_of):
        if dry_run:
            cancelled.append(int(run["id"]))
            continue
        try:
            api.post(f"/repos/{repo}/actions/runs/{run['id']}/cancel")
        except ApiError as exc:
            if exc.status == 409:  # it finished between the list and the cancel
                continue
            raise
        cancelled.append(int(run["id"]))
    return cancelled


def pull_requests(api: Api, repo: str) -> list[int]:
    numbers: list[int] = []
    page = 1
    while True:
        batch = api.get(f"/repos/{repo}/pulls", {"state": "open", "per_page": str(PER_PAGE), "page": str(page)})
        numbers += [int(p["number"]) for p in batch]
        if len(batch) < PER_PAGE:
            return numbers
        page += 1


def main(argv: Sequence[str], env: Mapping[str, str] | None = None, api: Api | None = None) -> int:
    env = os.environ if env is None else env
    dry_run = "--dry-run" in argv
    args = [a for a in argv[1:] if a != "--dry-run"]
    repo, argument = env.get("GITHUB_REPOSITORY", ""), (args[0].strip() if args else "")
    if argument == "all":
        numbers: list[int] | None = None
    elif argument.isdecimal():
        numbers = [int(argument)]
    elif argument:
        print("usage: cancel_superseded.py [PR-NUMBER | all]", file=sys.stderr)
        return 2
    else:
        try:
            with open(env.get("GITHUB_EVENT_PATH", ""), encoding="utf-8") as handle:
                numbers = [int(json.load(handle)["pull_request"]["number"])]
        except (OSError, KeyError, ValueError, TypeError):
            print("usage: cancel_superseded.py [PR-NUMBER | all]: no pull request in the event", file=sys.stderr)
            return 2
    if not repo or (api is None and not env.get("GITHUB_TOKEN")):
        print("GITHUB_REPOSITORY and GITHUB_TOKEN are needed", file=sys.stderr)
        return 2
    api = api or GitHubApi(env["GITHUB_TOKEN"], env.get("GITHUB_API_URL", "https://api.github.com"))
    total = 0
    try:
        for number in numbers if numbers is not None else pull_requests(api, repo):
            done = cancel_for_pr(api, repo, number, dry_run)
            total += len(done)
            print(f"pull request {number}: {'would cancel' if dry_run else 'cancelled'} {len(done)} superseded run(s) {sorted(done)}")
    except ApiError as exc:
        if exc.status == 403:
            print(f"::warning::the token may not cancel runs here ({exc}); nothing was cancelled for the rest of this run")
            return 0
        print(f"::error::cancelling superseded runs failed: {exc}")
        return 1
    print(f"{'would cancel' if dry_run else 'cancelled'} {total} run(s) in all")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
