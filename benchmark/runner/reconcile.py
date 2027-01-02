"""UND-GW1, A1663: the exposure of every case once its watch window has passed and the sweeper has run.

Two commands, run by the workflow after a leg's re-reads and evidence:
- `closes-at --run DIR` prints the latest `closes_at` of the POST_REMEDY_WATCH_OPENED events the run's Records serve (the payload the reconstruction serves, record-event.v4), or `none`.
  The workflow then advances the synthetic host clock past it (A1248: advancing the clock is the only manipulation; the watch window is never shortened, AGENT-16).
- `exposure --run DIR --out FILE` waits `--settle-s` on the monotonic clock, so that more than one round of the core's existing sweeper has run after the advance, then reads every case's
  reconstruction through the audit route (as `reread` does: the same principal and role, each case in its own tenant) and writes `{case: entry}` in the shape of the run's exposure.json, which
  the scorer reads with `--exposure`. While a case is OPEN it reads again every `--poll-s` until `--budget-s` has passed; what it writes is the last read. A case still OPEN then is a real
  finding: the Result step fails on it, and nothing is retried or forced. Every read is recorded in `reconcile-requests.jsonl` beside the run (the core writes a RECORD_ACCESSED line for each).
Nothing here changes the Record or the stack. SYNTHETIC."""
import argparse
import json
import sys
import time
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.governed.exposure import case_exposure
from benchmark.governed.trips import _when
from benchmark.oracle_client.transport import HttpError, TransportError

from .api import PublicApi
from .env import EnvironmentUnavailable, IdpSessionProvider, SessionProvider
from .evidence import ALLOWED_ROLE, probe_principal
from .masked_refs import unmasked
from .reconstruction import ReconstructionError, parse
from .request_log import RequestRecorder

Json = dict[str, Any]
NOT_RUN = 3


def _cases(run: Path) -> dict[str, Json]:
    """The run's reconstructions by case, stamped ({"cases": ..., "stamp": ...}) or not."""
    doc = json.loads((run / "reconstructions.json").read_text(encoding="utf-8"))
    cases = doc.get("cases") if isinstance(doc, dict) and "stamp" in doc else doc
    if not isinstance(cases, dict) or not all(isinstance(v, dict) and isinstance(v.get("initial"), dict) for v in cases.values()):
        raise ValueError("reconstructions.json does not hold an initial read of every case")
    return cases


def latest_closes_at(run: Path) -> str | None:
    """The latest closes_at of a watch on any case's Record (its initial read), or None when no case opened a watch."""
    latest: str | None = None
    for phases in _cases(run).values():
        body = phases["initial"]
        payloads = body.get("payloads") if isinstance(body.get("payloads"), list) else []
        for p in payloads:
            if isinstance(p, dict) and p.get("event_type") == "POST_REMEDY_WATCH_OPENED":
                closes = (p.get("payload") or {}).get("closes_at")
                if not isinstance(closes, str):
                    raise ValueError("a watch is served without its closes_at")
                _when(closes)  # a closes_at that is not a contract time is refused, never skipped
                if latest is None or _when(closes) > _when(latest):
                    latest = closes
    return latest


def reconciled_exposure(run: Path, api: PublicApi, sessions: SessionProvider, *, settle_s: float, poll_s: float, budget_s: float,
                        sleep: Callable[[float], None] = time.sleep, now: Callable[[], float] = time.monotonic) -> tuple[Json, int]:
    """Every case's exposure after the settle wait, read again while any is OPEN until the budget is spent. Returns the entries and the number of rounds read."""
    cases = _cases(run)
    correlations = json.loads((run / "correlations.json").read_text(encoding="utf-8"))
    if not isinstance(correlations, dict) or any(c not in correlations for c in cases):
        raise ValueError("a case has no correlation id")
    by_tenant: dict[str, Any] = {}

    def session_of(case: str) -> Any:
        tenant = cases[case]["initial"].get("tenant_id")
        if not isinstance(tenant, str) or tenant == getattr(sessions, "tenant_id", tenant) or not hasattr(sessions, "for_tenant"):
            return sessions
        if tenant not in by_tenant:
            by_tenant[tenant] = sessions.for_tenant(tenant)
        return by_tenant[tenant]

    sleep(settle_s)
    start, rounds, recorder = now(), 0, RequestRecorder()
    api.recorder = recorder
    entries: Json = {}
    try:
        while True:
            rounds += 1
            for case in cases:
                recorder.begin(case)
                try:
                    body = api.reconstruction(session_of(case).token_for(probe_principal(), [ALLOWED_ROLE]), correlations[case])
                    entries[case] = case_exposure(parse(unmasked(body)).with_payloads or [])
                except (ReconstructionError, EnvironmentUnavailable, HttpError, TransportError) as error:
                    entries[case] = {"state": "NOT_EVALUATED", "reason": f"the Record could not be read after the advance ({error.__class__.__name__})"}
                finally:
                    recorder.end(case, correlations[case])
            if not any(e.get("state") == "OPEN" for e in entries.values()) or now() - start >= budget_s:
                return entries, rounds
            sleep(poll_s)
    finally:
        own = run / "reconcile-requests.jsonl"  # the reconcile's own record: it starts it, since the runner writes only requests.jsonl (gw1-run-93, gw1-run-94)
        own.touch(exist_ok=True)
        recorder.append(own)


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="benchmark.runner.reconcile", description=__doc__, allow_abbrev=False)
    p.add_argument("command", choices=("closes-at", "exposure"))
    p.add_argument("--run", type=Path, required=True)
    p.add_argument("--out", type=Path)
    p.add_argument("--api-url")
    p.add_argument("--idp-key", type=Path)
    p.add_argument("--idp-binary", type=Path)
    p.add_argument("--idp-kid")
    p.add_argument("--idp-audience")
    p.add_argument("--idp-issuer")
    p.add_argument("--tenant-id")
    p.add_argument("--settle-s", type=float)
    p.add_argument("--poll-s", type=float)
    p.add_argument("--budget-s", type=float)
    a = p.parse_args(argv)
    if not a.run.is_dir():
        print("refused: --run must be an existing run directory")
        return 2
    if a.command == "closes-at":
        try:
            print(latest_closes_at(a.run) or "none")
        except (OSError, ValueError) as error:
            print(f"failed: {error.__class__.__name__}")
            return 2
        return 0
    if a.out is None or not a.api_url or not all(isinstance(x, float) and x > 0 for x in (a.settle_s, a.poll_s, a.budget_s)):
        print("refused: exposure needs --out, --api-url and positive --settle-s, --poll-s and --budget-s")
        return 2
    idp = [a.idp_key, a.idp_binary, a.idp_kid, a.idp_audience, a.tenant_id]
    if not all(idp):
        print("NOT RUN: no IdP session settings (--idp-key, --idp-binary, --idp-kid, --idp-audience, --tenant-id); the runner does not fake an audit session")
        return NOT_RUN
    sessions = IdpSessionProvider(a.idp_binary, a.idp_key, kid=a.idp_kid, audience=a.idp_audience, tenant_id=a.tenant_id, issuer=a.idp_issuer)
    try:
        entries, rounds = reconciled_exposure(a.run, PublicApi(a.api_url), sessions, settle_s=a.settle_s, poll_s=a.poll_s, budget_s=a.budget_s)
    except (OSError, ValueError) as error:
        print(f"failed: {error.__class__.__name__}")
        return 2
    a.out.write_text(json.dumps(entries, indent=2, sort_keys=True) + "\n", encoding="utf-8", newline="\n")
    still = sorted(c for c, e in entries.items() if e.get("state") != "RECONCILED")
    print(f"rounds read: {rounds}; cases not RECONCILED: {len(still)}")
    for case in still:
        print(f"  {case}: {entries[case].get('state')}")
    return 1 if still else 0


if __name__ == "__main__":
    sys.exit(main())
