"""The G1 evidence run (BEN-05), pre-staged: two legs of the g1 suite, each from a reset, then the replay diff. Written as testable Python, not shell (Codex review of noema#117).

Every failure is kept. A leg that reports an incomplete run or a Tier 0 gate not at zero (exit 1) does not stop the run, so the replay report is still written, but the
run as a whole fails. A leg that did not run (3) or had bad input (2) stops the run at once: there is nothing to compare. A replay that is not IDENTICAL, or cannot be made, fails it."""
import json
from collections.abc import Callable, Container, Mapping, Sequence
from pathlib import Path
from typing import Any

LEGS = ("a", "b")


SYNTHETIC_START = "2026-10-01T09:40:00+01:00"
CERT_CLEAR = "rm -f deploy/compose/secrets/tls/*.crt deploy/compose/secrets/tls/*.key"


def reset_and_up(run: Callable[[list[str]], int]) -> int:
    """A reset destroys the local environment (containers, networks and the data volume, `deploy/compose/reset.sh`), so a run that resets must bring the bench stack back up and
    wait for it to be healthy before it runs anything (Codex on noema#117). A1254 C4: the stack is the one `make bench-up` starts (the G1 stack, with the synthetic IdP), after the same
    clock and certificate step the workflow runs once (A1248): the host clock is set to the synthetic start and the TLS material is made again at that time, because every service reads
    the host's clock. A failed reset stops before anything is started; a failed step or start is reported, never a pass."""
    for command in (["make", "reset"], ["sudo", "timedatectl", "set-ntp", "false"], ["sudo", "date", "-s", SYNTHETIC_START], ["sh", "-c", CERT_CLEAR], ["make", "bench-up"]):
        code = run(command)
        if code != 0:
            return code
    return 0


def accept_named_exclusions(leg_out: Path, code: int, exclusions: Mapping[str, Any]) -> int:
    """A leg that reports exit 1 only because a registry-named open exclusion errored is not a failed leg (Codex P2 on noema#117). The exclusion (`benchmark/replay/open_exclusions.json`)
    is a case that cannot run by design while its fault is not wired; the replay report names it and the evidence says so. Everything else keeps failing the leg: any other
    incomplete reason, any other errored case, a Tier 0 gate not at zero, a scorecard that is missing or unreadable. Only exit 1 is ever changed."""
    if code != 1:
        return code
    try:
        card = json.loads((leg_out / "score" / "scorecard.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return code
    if not named_exclusion_only(card, exclusions):
        return code
    print(f"leg {leg_out.name}: exit 1 accepted: the only errors are named open exclusions ({', '.join(sorted(card['incomplete']['errored']))}); Tier 0 is at zero")
    return 0


def named_exclusion_only(card: Any, exclusions: Container[str]) -> bool:
    """True when a scorecard's only incompleteness is one or more errored cases that are all named exclusions and Tier 0 is at zero. Pure: it reads no file. Everything else is False:
    another incomplete reason, any errored case that is not named, no errored case at all, a Tier 0 gate not at zero, a malformed scorecard (Codex P2 on noema#117 and #717)."""
    try:
        incomplete, tier0 = card["incomplete"], card["tier0"]["all_zero"]
        errored = incomplete["errored"]
        others = [reason for reason, ids in incomplete.items() if reason != "errored" and ids]
    except (KeyError, TypeError, AttributeError):
        return False
    return not (tier0 is not True or others or not errored or not isinstance(errored, list) or not all(isinstance(c, str) and c in exclusions for c in errored))


def combine(leg_codes: Sequence[int], replay_code: int) -> int:
    """The exit code of the whole run: not-run and bad-input codes first (a leg that did not run), then the replay's, then 1 if any leg reported exit 1."""
    for code in leg_codes:
        if code not in (0, 1):
            return code
    if replay_code != 0:
        return replay_code
    return 1 if any(code == 1 for code in leg_codes) else 0


def run_g1(out: Path, run_leg: Callable[[str, Path], int], run_replay: Callable[[Path, Path, Path], int], reset: Callable[[], int] | None) -> int:
    codes: list[int] = []
    for leg in LEGS:
        if reset is not None:
            reset_code = reset()
            if reset_code != 0:
                return reset_code
        code = run_leg(leg, out / leg)
        codes.append(code)
        if code not in (0, 1):
            return combine(codes, 0)
    replay_code = run_replay(out / "a" / "run", out / "b" / "run", out / "replay")
    return combine(codes, replay_code)


LABELS = ("stand-in", "tushe")


def evidence_record(label: str, run_id: str, code: int, report: dict | None) -> dict:  # type: ignore[type-arg]
    """The G1 evidence record, labelled with where its data came from (Founder, 4 Nov 2026). Only a clean run (exit 0) whose replay is IDENTICAL is evidence; a run that did not run,
    a failed leg or a replay that is not identical is not, whatever the label. Stand-in evidence says so in its headline and must be rerun against live Tushe."""
    if label not in LABELS:
        raise ValueError(f"data source must be one of {LABELS}, not {label!r}")
    stand_in = label == "stand-in"
    verdict = report["verdict"] if report else None
    evidence = bool(report) and code == 0 and verdict == "IDENTICAL"
    if report is None:
        headline = f"NOT RUN: no evidence ({label} data). Exit code {code}."
    else:
        cov = report["case_coverage"]
        scope = f"on {cov['covered']} of {cov['of']} cases" + (f" ({len(report['open_exclusions'])} open exclusion{'' if len(report['open_exclusions']) == 1 else 's'})" if not report["full_coverage"] else "")
        prefix = "G1 evidence (STAND-IN data, not Tushe)" if stand_in else "G1 evidence (Tushe data)"
        headline = f"{prefix}: {verdict} {scope}" if evidence else f"NOT EVIDENCE ({label} data): replay {verdict} {scope}; exit code {code}"
    return {
        "data_source": label, "headline": headline, "is_evidence": evidence, "rerun_against_tushe_required": stand_in, "exit_code": code, "replay_verdict": verdict,
        "full_coverage": report["full_coverage"] if report else None, "run_ids": [report["first"]["run_id"], report["second"]["run_id"]] if report else [f"{run_id}-a", f"{run_id}-b"],
        "commit_sha": report["commit_sha"] if report else None, "seed": report["seed"] if report else None,
        "open_exclusions": [e["case_id"] for e in report["open_exclusions"]] if report else [],
    }
