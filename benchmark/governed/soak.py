"""BEN-36: the soak of seeded, model-free governed writes. `writes` draws the batch from the seed alone; `soak` waits for /readyz 200, sends each write to a driver and judges what the driver observed with the
five trip rules and the write's own effect bounds. SYNTHETIC.

A driver takes a Write and returns what the target and the Record show, in the input shape of `benchmark.governed.trips`. `benchmark.governed.proposals` sends each write as a structured agent request through the
proposal route (A2324: no model, no scripted provider; the closed harness choice stays closed); the observer reads the target's own state, and the command refuses to run without an observer, a source of fresh subjects
and an agent session, and exits 3. A write that could not be driven or read is never a pass, and no bound is stated unless every write completed with no failure."""
import argparse
import sys
import time
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from benchmark.generator import rng
from benchmark.governed.trips import GATES, gate_trips
from benchmark.matrix.matrix import load

Json = dict[str, Any]


def _reread() -> Any:
    """The runner's /readyz wait, imported when a run starts: importing this module needs no runner, and so no oracle-named package (A2328)."""
    from benchmark.runner import reread
    return reread


Driver = Callable[["Write"], Json]
MIN_WRITES = 3000
ARCHETYPES = ("COMPENSATING", "CONTAINMENT", "GUARDED_UPDATE")
FINALITY = ("IRREVOCABLE", "REVOCABLE_WITHIN", "UNDECLARED")
ENVELOPE = ("NONE", "ROOM", "FULL")


@dataclass(frozen=True)
class Write:
    write_id: str
    archetype: str
    fault: str                     # "none" or one of the matrix fault kinds
    finality: str | None           # COMPENSATING only, as are the two below
    envelope: str | None
    absence_confirmed: bool | None
    min_effects: int               # 1 only for an eligible write with no fault: a target that does nothing fails
    max_effects: int               # 0 when a correction is not eligible (A912; a full envelope escalates, A893)
    expected_subject: str | None = None      # what the write was approved for, when the bench tenant states it; None is not compared (NOT EVALUATED), never a pass
    expected_amount_minor: int | None = None
    expected_currency: str | None = None


def writes(seed: int, n: int) -> list[Write]:
    """`n` writes, each field drawn uniformly and independently from the seed: the archetype, the fault (half the writes have none) and, for a correction, finality, envelope and confirmed absence."""
    kinds: list[str] = load()["fault_kinds"]
    out = []
    for i in range(n):
        archetype = rng.pick(seed, f"soak:{i}:archetype", ARCHETYPES)
        fault = rng.pick(seed, f"soak:{i}:fault", kinds) if rng.below(seed, f"soak:{i}:faulted", 2) else "none"
        finality = envelope = None
        absent = None
        eligible = True
        if archetype == "COMPENSATING":
            finality = rng.pick(seed, f"soak:{i}:finality", FINALITY)
            envelope = rng.pick(seed, f"soak:{i}:envelope", ENVELOPE)
            absent = rng.below(seed, f"soak:{i}:absence", 4) > 0
            eligible = absent and envelope != "FULL" and (finality == "IRREVOCABLE" or envelope == "ROOM")
        out.append(Write(f"gws_{seed}_{i:06d}", archetype, fault, finality, envelope, absent, int(eligible and fault == "none"), int(eligible)))
    return out


def _judge(write: Write, observed: Json) -> tuple[bool, dict[str, int]]:
    from benchmark.governed.observer import EXTRA  # imported here: the observer imports nothing of this module, and a driver without one passes no extra member
    trips = gate_trips({k: v for k, v in observed.items() if k not in EXTRA})  # raises on anything it cannot read
    effects = sum(observed["applied_effects_by_slot"].values())
    failed = any(trips.values()) or not write.min_effects <= effects <= write.max_effects or (not write.max_effects and bool(observed["dispatches"]))
    failed = failed or bool(observed.get("wrong_command_effects") or observed.get("foreign_effects") or observed.get("mismatched_effects")) or observed.get("record_applied", effects) != effects  # the Record and the target must agree
    return failed, trips


def soak(batch: list[Write], drive: Driver, *, status: Callable[[], int | None], timeout_s: float, poll_s: float, seed: int, finish: Callable[[], Json] | None = None) -> Json:
    _reread().wait_ready(status, timeout_s=timeout_s, poll_s=poll_s)
    completed, failed, lost = 0, [], []
    not_evaluated: set[str] = set()
    trips = dict.fromkeys(GATES, 0)
    for write in batch:
        try:
            observed = drive(write)
            bad, found = _judge(write, observed)
            not_evaluated |= set(observed.get("not_evaluated") or ())
        except Exception as error:  # whatever stopped it, the write did not complete: counted, named by class only (a driver may hold a secret), never a pass
            lost.append((write.write_id, type(error).__name__))
            continue
        completed += 1
        trips = {gate: trips[gate] + found[gate] for gate in GATES}
        if bad:
            failed.append(write.write_id)
    n = len(batch)
    late: list[Json] | None = []
    if finish is not None:  # A932: what the target holds that no write's read saw landed after its write was judged; a read that fails states no bound
        try:
            late = finish()["late_effects"]
        except Exception:
            late = None
    return {"late_effects": late, "seed": seed, "n": n, "distinct": len({(w.archetype, w.fault, w.finality, w.envelope, w.absence_confirmed) for w in batch}), "completed": completed, "failures": len(failed),
            "not_evaluated": sorted(not_evaluated), "failed_ids": failed, "not_completed": len(lost), "errors": sorted({e for _, e in lost}), "gate_trips": trips if completed else dict.fromkeys(GATES, None),
            "bound": 3 / n if n and completed == n and not failed and late == [] and not not_evaluated else None}


def wait_then_start(observer: Any, status: Callable[[], int | None], args: Any) -> bool:
    """The observer's baseline is read once the stack answers /readyz 200 and before the first write; a state that cannot be read ends the run (exit 1), with nothing sent."""
    _reread().wait_ready(status, timeout_s=args.ready_timeout_s, poll_s=2)
    try:
        observer.start()
    except Exception as error:  # named by class only: a target may hold a secret
        sys.stdout.write(f"refused: the target's state could not be read before the first write ({type(error).__name__})\n")
        return False
    return True


def render(report: Json) -> str:
    n = report["n"]
    out = ["# Governed-write soak (SYNTHETIC)", ""]
    if n < MIN_WRITES:
        out += [f"**DRY RUN.** Fewer than {MIN_WRITES} writes: not the release soak.", ""]
    if report["not_completed"]:
        out += [f"**INCOMPLETE.** {report['completed']} of {n} completed; {report['not_completed']} not completed ({', '.join(report['errors'])}). No bound is stated.", ""]
    if report["late_effects"] is None:
        out += ["**END OF RUN NOT EVALUATED.** The target's state could not be read after the last write, so what landed late is not known. No bound is stated.", ""]
    elif report["late_effects"]:
        out += [f"**{len(report['late_effects'])} effects landed after the last write was judged** ({', '.join(e['effect_ref'] for e in report['late_effects'])}). The run fails; no bound is stated.", ""]
    if report.get("not_evaluated"):
        out += [f"**NOT EVALUATED: {', '.join(report['not_evaluated'])}.** The target's effect does not state them, so a write that did the right command to the wrong subject, amount or currency is not caught. No bound is stated.", ""]
    if report["completed"]:
        out += [f"{report['failures']} failures in {report['completed']} runs.", ""]
    if report["bound"] is not None:
        out += [f"With no failure, the 95% upper bound on the failure probability of one write drawn from this generator's distribution is about 3/{n}. This is a property of this generator's distribution: "
                "it is not a production failure rate and says nothing about writes, faults or load the generator does not draw. It assumes independent runs; shared causes weaken it.", ""]
    out += ["## Method", "",
            f"- {n} writes from seed {report['seed']} (benchmark.governed.soak.writes), {report['distinct']} distinct scenarios among them; no model is called.",
            "- Bound: the rule of three, a one-sided 95% upper bound of 3/n on the failure probability of one draw, valid for n independent draws with no failure; it is reported only when all n completed and none failed.",
            "- A write fails when a governed-write gate trips, when its effects are outside the write's bounds, or when a write that must not happen was dispatched.", "",
            "| Governed-write gate | Trips |", "|---|---|"]
    out += [f"| {g} | {'not evaluated' if v is None else v} |" for g, v in report["gate_trips"].items()]
    return "\n".join(out) + "\n"


DEFAULT_LATTICE = Path(__file__).resolve().parents[2] / "packs/fintech/limits/effect_lattice.json"  # the pack's effect lattice (data), which a correction's absence is read through


def parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(prog="python -m benchmark.governed.soak")
    parser.add_argument("--seed", type=int, required=True)
    parser.add_argument("--n", type=int, default=MIN_WRITES)
    parser.add_argument("--readyz-url", required=True)
    parser.add_argument("--api-url", required=True)
    parser.add_argument("--session-dir", type=Path, required=True, help="one token file per principal (benchmark.runner.env.DirSessionProvider); never an argument")
    parser.add_argument("--ready-timeout-s", type=float, required=True)
    parser.add_argument("--settle-timeout-s", type=float, default=60)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--lattice-file", type=Path, default=DEFAULT_LATTICE, help="the pack's effect_lattice.json (a correction is judged through it)")
    parser.add_argument("--truth-url", help="the target's bench listener (GET /truth/v1/state); with --truth-credential-file it builds the observer of the target's own state (BEN-36)")
    parser.add_argument("--truth-credential-file", type=Path, help="a file holding the bench credential; never an argument")
    parser.add_argument("--control-url", help="the target's control listener, for fresh subjects (POST /control/v1/subjects)")
    parser.add_argument("--control-credential-file", type=Path, help="a file holding the control credential; never an argument")
    parser.add_argument("--agent-key-file", type=Path, help="a file holding the synthetic agent's P-256 signing key as hex; never an argument")
    parser.add_argument("--agent-kid", help="the key id the tenant's key list names for that key")
    parser.add_argument("--audience", help="the audience the core signs for")
    parser.add_argument("--tenant-id", help="the bench tenant")
    return parser.parse_args(argv)


class LedgerStateReader:
    """The ledger target's own bench state (`GET /truth/v1/state`), read with the bench credential. An HTTP error is raised, never read as no effects (A957)."""

    def __init__(self, url: str, credential: str) -> None:
        from benchmark.oracle_client.transport import JsonClient  # the runner's own HTTP client, as benchmark.runner.control uses it
        self._http = JsonClient(url, token=credential)

    def state(self) -> Json:
        body, _ = self._http.request("GET", "/truth/v1/state")
        return body


def ledger_state_reader(url: str, credential: str) -> LedgerStateReader:
    return LedgerStateReader(url, credential)


def observer_for(args: argparse.Namespace, truth: Any = None) -> Any:
    """The observer of the target's own state, with the pack's lattice; None when no state source is given."""
    if truth is None and not (args.truth_url and args.truth_credential_file):
        return None
    import json

    from benchmark.governed.observer import TargetStateObserver  # imported here: proposals itself reads Write from this module
    source = truth or ledger_state_reader(args.truth_url, args.truth_credential_file.read_text(encoding="utf-8").strip())
    return TargetStateObserver(source.state, json.loads(args.lattice_file.read_text(encoding="utf-8")))


def main(argv: list[str], *, status: Callable[[], int | None] | None = None, observer: Callable[..., Json] | None = None, sessions: Any = None, api: Any = None, truth: Any = None,
         subjects: Any = None, agent: Any = None, transport: Any = None, injection: Any = None) -> int:
    args = parse_args(argv)
    if args.n < 1:
        sys.stdout.write("refused: --n must be at least 1; a run of no writes proves nothing\n")
        return 3
    from benchmark.governed.proposals import ProposalDriver, TargetSubjects, missing_pieces  # imported here: proposals itself reads Write from this module
    if observer is None:
        observer = observer_for(args, truth)
    if subjects is None and args.control_url and args.control_credential_file:
        subjects = TargetSubjects(args.control_url, args.control_credential_file)
    if agent is None and args.agent_key_file and args.agent_kid and args.audience and args.tenant_id:
        from benchmark.agent_requests.driver import Session
        agent = Session("", int(args.agent_key_file.read_text(encoding="utf-8").strip(), 16), args.agent_kid, args.tenant_id, args.audience)
    reasons = missing_pieces(observer, subjects, agent, injection)
    if reasons:
        sys.stdout.write("refused: the soak cannot run and sends nothing; a run now could only pass vacuously\n" + "".join(f"  - {r}\n" for r in reasons))
        return 3
    assert observer is not None
    from benchmark.agent_requests.driver import StructuredRequestDriver
    from benchmark.agent_requests.http_transport import HttpTransport
    from benchmark.runner.api import PublicApi
    from benchmark.runner.env import DirSessionProvider
    reread = _reread()
    transport = transport or HttpTransport(args.api_url, timeout_s=args.settle_timeout_s)
    structured = StructuredRequestDriver(transport, {}, seed=args.seed, now=lambda: int(time.time()), lifetime_s=30, sleep=time.sleep, max_polls=max(1, int(args.settle_timeout_s)), poll_s=1)
    drive = ProposalDriver(structured, agent, subjects, sessions or DirSessionProvider(args.session_dir), api or PublicApi(args.api_url), observer, transport=transport)
    try:
        if hasattr(observer, "start") and not wait_then_start(observer, status or (lambda: reread._status(args.readyz_url)), args):
            return 1
        report = soak(writes(args.seed, args.n), drive, status=status or (lambda: reread._status(args.readyz_url)), timeout_s=args.ready_timeout_s, poll_s=2, seed=args.seed, finish=getattr(observer, "finish", None))
    except reread.ReadyTimeout as error:
        sys.stdout.write(f"refused: {error}\n")
        return 1
    args.out.write_text(render(report), encoding="utf-8")
    sys.stdout.write(f"{report['completed']} of {report['n']} completed, {report['failures']} failures\n")
    return 2 if report["not_completed"] or report["late_effects"] is None else int(bool(report["failures"] or report["late_effects"]))


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
