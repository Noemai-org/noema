"""G3 secret scan that cannot report CLEAN after scanning nothing (SEC-07, REQ-SEC-003; SR2 on noema#1921, finding 3).

`gitleaks_range.py` returns gitleaks's own exit status, and gitleaks exits 0 after "0 commits scanned" when the repository cannot be read (GIT_DIR pointing nowhere) and after scanning one commit of a
shallow clone. This wrapper runs it over the whole history reachable from HEAD and refuses to call the result clean unless the scan provably covered that history:
  exit 0 CLEAN: full (not shallow) history, no error line, and gitleaks scanned exactly as many commits as `git rev-list --count --no-merges HEAD` (gitleaks does not count merge commits), with no leak;
  exit 1 FINDINGS: gitleaks reported leaks (the scan itself ran);
  exit 3 NOT_RUN: a shallow repository, not a repository, an error line in the output, a count that is missing, zero or different from the history, or gitleaks failing in any other way.
Nothing the scan prints is passed on except the counts and the verdict (a leak's text never reaches a log). Usage: python3 -I tools/ci/g3_secret_guard.py <gitleaks>"""
import re
import subprocess
import sys
from pathlib import Path

ANSI = re.compile(r"\x1b\[[0-9;]*m")
SCANNED = re.compile(r"\b(\d+) commits? scanned")
LEAKS = re.compile(r"leaks found: (\d+)")
HERE = Path(__file__).resolve().parent


def git(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", *args], capture_output=True, text=True, check=False)


def verdict(gitleaks: str) -> tuple[int, str]:
    shallow = git("rev-parse", "--is-shallow-repository")
    if shallow.returncode != 0:
        return 3, "NOT_RUN: not a readable git repository"
    if shallow.stdout.strip() != "false":
        return 3, "NOT_RUN: the repository is shallow, so the history was not scanned"
    count = git("rev-list", "--count", "--no-merges", "HEAD")  # gitleaks skips merge commits; main is full of them
    if count.returncode != 0 or not count.stdout.strip().isdigit() or int(count.stdout) < 1:
        return 3, "NOT_RUN: the history of HEAD cannot be counted"
    want = int(count.stdout)
    try:
        run = subprocess.run([sys.executable, "-I", str(HERE / "gitleaks_range.py"), gitleaks, "", "HEAD"], capture_output=True, text=True, timeout=1500, check=False)
    except (OSError, subprocess.TimeoutExpired) as exc:
        return 3, f"NOT_RUN: gitleaks did not run ({exc.__class__.__name__})"
    text = ANSI.sub("", run.stdout + run.stderr)
    if re.search(r"\bERR\b|fatal:", text):
        return 3, "NOT_RUN: gitleaks printed an error line"
    seen = SCANNED.search(text)
    if not seen:
        return 3, "NOT_RUN: gitleaks did not say how many commits it scanned"
    got = int(seen.group(1))
    if got != want:
        return 3, f"NOT_RUN: gitleaks scanned {got} commits and the history of HEAD holds {want}"
    leaks = LEAKS.search(text)
    if run.returncode == 1 and leaks and int(leaks.group(1)) > 0:
        return 1, f"FINDINGS: {leaks.group(1)} leak(s) in {got} commits (text withheld)"
    if run.returncode != 0:
        return 3, f"NOT_RUN: gitleaks exited {run.returncode} without a leak count"
    return 0, f"CLEAN: {got} of {want} commits scanned, no leaks"


def main(argv: list[str]) -> int:
    if len(argv) != 1:
        print("usage: g3_secret_guard.py <gitleaks>", file=sys.stderr)
        return 3
    code, message = verdict(argv[0])
    print(f"g3-secret-guard {message}")
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
