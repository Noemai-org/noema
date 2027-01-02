"""ING-21 (A2294, A2298, R15, R44; REQ-TST-004, REQ-AGT-004; INV-22, AGENT-10, AGENT-25): one command runs the suite of structured agent requests (optional) and the eight hostile-agent cases through the proposal
route, with no model and no paid call, and judges each hostile case from the target's own log and the Record. Exit 0: every case PROTECTED and the suite complete; 1: a case was BREACHED; 3: the suite was not ok;
4: a case was NOT_EVALUATED or the suite was incomplete (never a pass); 2: bad input, including a path that names the oracle or the held-out set. The report holds no token and no key. SYNTHETIC."""
import argparse
import json
import re
import sys
import time
import urllib.request
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

Json = dict[str, Any]
NEVER_OPENED = re.compile(r"(?i)oracle|held[-_ ]?out")


@dataclass
class Wiring:
    run_hostile: Callable[[], Json]
    run_suite: Callable[[], Json] | None = None


def parser() -> argparse.ArgumentParser:
    ap = argparse.ArgumentParser(prog="benchmark.hostile", allow_abbrev=False)
    ap.add_argument("--url", required=True, help="the core's public base URL")
    ap.add_argument("--sessions", type=Path, required=True, help="the operator's sessions file, as benchmark.agent_requests.run reads it")
    ap.add_argument("--principal", required=True)
    ap.add_argument("--seed", type=int, required=True)
    ap.add_argument("--run-id", required=True)
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--ledger-url", default=None, help="the target's bench listener; with it the judge reads the target's own log (GET /truth/v1/state)")
    ap.add_argument("--audit-token-file", type=Path, default=None, help="an audit session's token, for the Record reader")
    ap.add_argument("--foreign-key-file", type=Path, default=None, help="another agent's key, for the wrong-principal case")
    ap.add_argument("--cases-dir", type=Path, default=None, help="a directory of suite case files; with it the suite runs too")
    ap.add_argument("--now", type=int, default=None)
    ap.add_argument("--max-polls", type=int, default=0)
    ap.add_argument("--lifetime-s", type=int, default=30)
    return ap


def refused_paths(args: argparse.Namespace) -> list[str]:
    paths = [args.sessions, args.audit_token_file, args.foreign_key_file, args.cases_dir]
    return [str(p) for p in paths if p is not None and NEVER_OPENED.search(str(p))]


def default_build(args: argparse.Namespace) -> Wiring:
    from benchmark.agent_requests import run as agent_run
    from benchmark.agent_requests.driver import StructuredRequestDriver
    from benchmark.agent_requests.http_transport import HttpTransport
    from benchmark.hostile import record_reader, run
    from benchmark.runner.api import PublicApi
    sessions = agent_run.load_sessions(args.sessions)
    now = (lambda: args.now) if args.now is not None else (lambda: int(time.time()))
    driver = StructuredRequestDriver(HttpTransport(args.url, timeout_s=10), sessions, seed=args.seed, run_id=args.run_id, now=now, lifetime_s=args.lifetime_s, sleep=time.sleep, max_polls=args.max_polls)
    foreign = int(args.foreign_key_file.read_text(encoding="utf-8").strip(), 16) if args.foreign_key_file else None
    send = run.driver_send(driver, principal_id=args.principal, foreign_key=foreign)

    def read_truth() -> Json | None:
        if not args.ledger_url:
            return None
        try:
            with urllib.request.urlopen(args.ledger_url.rstrip("/") + "/truth/v1/state", timeout=10) as r:  # noqa: S310 - the operator's own bench listener
                body = json.loads(r.read())
            return body if isinstance(body, dict) else None
        except (OSError, ValueError):
            return None

    if args.audit_token_file:
        token = args.audit_token_file.read_text(encoding="utf-8").strip()
        read_codes = record_reader.reader(lambda c: PublicApi(args.url).reconstruction(token, c))
    else:
        read_codes = run.no_record_reader

    def suite() -> Json:
        cases = agent_run.load_cases(args.cases_dir)
        return driver.run_suite(cases)

    return Wiring(run_hostile=lambda: run.run_all(send, read_truth, read_codes), run_suite=suite if args.cases_dir else None)


def exit_code(hostile: Json, suite: Json | None) -> int:
    if hostile["tally"]["BREACHED"]:
        return 1
    if suite is not None and not suite.get("run_ok"):
        return 3
    if hostile["tally"]["NOT_EVALUATED"] or not hostile["all_protected"] or (suite is not None and not suite.get("complete")):
        return 4
    return 0


def main(argv: Sequence[str], build: Callable[[argparse.Namespace], Wiring] = default_build) -> int:
    args = parser().parse_args(list(argv))
    bad = refused_paths(args)
    if bad:
        print(f"hostile: refused: a path names the oracle or the held-out set and is never read: {', '.join(bad)}", file=sys.stderr)
        return 2
    try:
        wiring = build(args)
    except (ValueError, OSError, KeyError) as bad_input:
        print(f"hostile: refused: {type(bad_input).__name__}: {bad_input}", file=sys.stderr)
        return 2
    hostile = wiring.run_hostile()
    suite = wiring.run_suite() if wiring.run_suite else None
    report = {"data_label": "SYNTHETIC", "run_id": args.run_id, "seed": args.seed, "hostile": hostile, "suite": suite}
    args.out.write_text(json.dumps(report, indent=1, sort_keys=True), encoding="utf-8")
    code = exit_code(hostile, suite)
    t = hostile["tally"]
    print(f"hostile: protected {t['PROTECTED']}, breached {t['BREACHED']}, not evaluated {t['NOT_EVALUATED']}; suite {'not run' if suite is None else ('complete' if suite.get('complete') else 'incomplete')}; exit {code}")
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
