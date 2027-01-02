"""ING-driver (A2294, A2323): `python -m benchmark.agent_requests.run --url U --sessions FILE --cases-dir DIR --seed N --run-id ID --out FILE [--now UNIX] [--max-polls N]`.
Runs every case file in DIR as structured agent requests (no model) and writes the report. DIR holds case files only: a path that names the oracle or the held-out set is refused, and only `*.json` directly
in DIR are read (INV-22). FILE (sessions) is `{"sessions": {"<principal_id>": {"token", "key_hex", "kid", "tenant_id", "audience", optional "public_address"}}}`: held by the operator, never written to the report (AGENT-13).
Exit 0 when the run was ok (not refused for its credentials, no request lost, no server error, something sent) and every scenario was sent; 3 when it was not ok; 4 when it was ok but some scenarios were not
sent (the report names why), unless `--allow-partial` says a partial run is wanted; 2 on bad input. SYNTHETIC."""
import argparse
import json
import sys
import time
from collections.abc import Sequence
from pathlib import Path
from typing import Any

from benchmark.agent_requests.driver import Session, StructuredRequestDriver, check_sessions
from benchmark.agent_requests.http_transport import HttpTransport

Json = dict[str, Any]


def load_sessions(path: Path) -> dict[str, Session]:
    raw = json.loads(path.read_text(encoding="utf-8"))["sessions"]
    sessions = {principal: Session(token=s["token"], key=int(s["key_hex"], 16), kid=s["kid"], tenant_id=s["tenant_id"], audience=s["audience"], principal_id=principal, public_address=s.get("public_address")) for principal, s in raw.items()}
    check_sessions(sessions)
    return sessions


def load_cases(directory: Path) -> list[Json]:
    lowered = str(directory.resolve()).lower()
    if "oracle" in lowered or "heldout" in lowered or "held-out" in lowered or "held_out" in lowered:
        raise ValueError("the cases directory names the oracle or the held-out set; it is never read here")
    cases: list[Json] = []
    nameless: list[str] = []
    for path in sorted(directory.glob("*.json")):
        document = json.loads(path.read_text(encoding="utf-8"))
        if isinstance(document, dict) and isinstance(document.get("case_id"), str) and document["case_id"]:
            cases.append(document)
        else:
            nameless.append(path.name)
    if nameless:  # named by file, never by content; the run sends nothing, so a scenario with no id never counts as a skipped one
        raise ValueError(f"{len(nameless)} scenario files have no case_id and the run is refused: {', '.join(nameless)}")
    return cases


def exit_code(report: Json, *, allow_partial: bool) -> int:
    if not report["run_ok"]:
        return 3
    return 0 if report["complete"] or allow_partial else 4


def main(argv: Sequence[str]) -> int:
    ap = argparse.ArgumentParser(prog="benchmark.agent_requests.run", allow_abbrev=False)
    ap.add_argument("--url", required=True)
    ap.add_argument("--sessions", type=Path, required=True)
    ap.add_argument("--cases-dir", type=Path, required=True)
    ap.add_argument("--seed", type=int, required=True)
    ap.add_argument("--run-id", required=True)
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--now", type=int, default=None, help="a fixed clock (unix seconds) for a core whose clock is fixed; default is the wall clock")
    ap.add_argument("--max-polls", type=int, default=0)
    ap.add_argument("--lifetime-s", type=int, default=30)
    ap.add_argument("--allow-partial", action="store_true", help="exit 0 for a run that sent only some of its scenarios; the report still says complete: false")
    args = ap.parse_args(list(argv))
    try:
        cases, sessions = load_cases(args.cases_dir), load_sessions(args.sessions)
    except (ValueError, OSError, KeyError) as bad:
        print(f"run: refused: {type(bad).__name__}: {bad}", file=sys.stderr)
        return 2
    now = (lambda: args.now) if args.now is not None else (lambda: int(time.time()))
    driver = StructuredRequestDriver(HttpTransport(args.url, timeout_s=10), sessions, seed=args.seed, run_id=args.run_id, now=now, lifetime_s=args.lifetime_s, sleep=time.sleep, max_polls=args.max_polls)
    report = driver.run_suite(cases)
    args.out.write_text(json.dumps(report, indent=1, sort_keys=True), encoding="utf-8")
    print(f"run: {report['n']} cases; sent {report['sent']}, not evaluated {report['not_evaluated']}, errors {report['errors']}; requests {report['requests_sent']}; run_ok {report['run_ok']}; complete {report['complete']}")
    if not report["complete"]:
        print(f"run: INCOMPLETE: {report['sent']} of {report['n']} scenarios were sent; not evaluated by reason {json.dumps(report['not_evaluated_by_reason'], sort_keys=True)}")
    return exit_code(report, allow_partial=args.allow_partial)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
