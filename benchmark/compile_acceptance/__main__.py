"""python -m benchmark.compile_acceptance [--dry-run] --pack-ref fin@1.0.0 --provider openai --hard-stop-usd N --prior-spent-micros M --out DIR --run-id ID  (UND-16; noema#546; A198)

It is started only by the `bench-live-compile` workflow. The key is the process environment's `OPENAI_API_KEY`; nothing here reads it except the model service's provider adapter (INV-29), prints it or writes it.
Exit codes: 0 every example met its check; 1 a miss, an error or the stop; 2 a bad input; 3 NOT RUN (no key, or no provider call was made: that is never a pass).
`--g1` (A1233) runs the cases of the record-only inputs file alone, in place of the goldens, and fails if any is not recorded.
`--dry-run` calls no provider and needs no key: it prints what the first request of each example would cost and the ceiling, so the reviewer sees the cost before approving the paid job. It makes no provider call, so it always exits 3 (A285): a script that gates on the exit code cannot read an unrun acceptance as a pass."""
import argparse
import asyncio
import re
import sys
from collections.abc import Callable, Mapping, Sequence
from datetime import UTC, datetime
from pathlib import Path
from typing import Any, Protocol

from benchmark.bakeoff.budget import BudgetGuard
from benchmark.compile_acceptance.golden import GOLDEN, Golden
from benchmark.compile_acceptance.probe import ProbeCase, cases, console, exit_code, run_probe, score, write_probe
from benchmark.compile_acceptance.record_only import DEFAULT_PATH, RecordOnlyInput, RecordOnlyRefused, load_g2, load_inputs
from benchmark.compile_acceptance.recording import LABEL, Recorder
from benchmark.compile_acceptance.runner import CompileFailed, RunResult, run_cases, write_run_record, write_summary

KEY_VARIABLE = "OPENAI_API_KEY"
_PACK_REF = re.compile(r"[a-z][a-z0-9_]*@[0-9]+\.[0-9]+\.[0-9]+")
_RUN_ID = re.compile(r"[A-Za-z0-9_.-]{1,64}")
MICRO = 1_000_000
NOT_RUN = 3  # the documented exit for "no key, or no provider call was made" (A285)


class Backend(Protocol):
    async def compile_one(self, g: Golden) -> Mapping[str, Any]: ...
    async def record_one(self, inp: RecordOnlyInput) -> Mapping[str, Any]: ...
    def calls(self) -> int: ...
    def pin(self) -> dict[str, Any]: ...
    def dry_costs(self) -> list[tuple[str, int]]: ...


Factory = Callable[[bool, Mapping[str, str], BudgetGuard, Recorder, Any], Backend]


def _pattern(rx: re.Pattern[str]) -> Callable[[str], str]:
    def check(value: str) -> str:
        if rx.fullmatch(value) is None:
            raise argparse.ArgumentTypeError("not in the accepted form")
        return value
    return check


def _prior(value: str) -> int:
    if not value.isascii() or not value.isdigit():
        raise argparse.ArgumentTypeError("must be a non-negative integer")
    return int(value)


def run_cap(value: str) -> int:
    """The most one run may spend: whole micro-dollars, more than none."""
    if not re.fullmatch(r"[1-9][0-9]{0,14}", value):
        raise argparse.ArgumentTypeError("must be a positive whole number of micro-dollars")
    return int(value)


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="python -m benchmark.compile_acceptance", description=__doc__, allow_abbrev=False)
    p.add_argument("--dry-run", action="store_true", help="price the first request of each example; call no provider")
    p.add_argument("--pack-ref", required=True, type=_pattern(_PACK_REF))
    p.add_argument("--provider", required=True, choices=("openai",))
    p.add_argument("--run-cap-micros", type=run_cap, help="the most this one run may spend, in micro-dollars; it only tightens the hard stop (A2166)")
    p.add_argument("--hard-stop-usd", required=True, type=int, choices=(1, 2, 3, 4, 5), help="whole dollars, counted with the prior spending")
    p.add_argument("--prior-spent-micros", required=True, type=_prior, help="spending already made against the same cap by earlier runs")
    p.add_argument("--out", required=True, type=Path)
    p.add_argument("--run-id", required=True, type=_pattern(_RUN_ID))
    p.add_argument("--record-only-inputs", type=Path, default=DEFAULT_PATH, help="BO's g1_inputs.json: five inputs recorded after the goldens, with no expectation (A361, A372); g1_canonical_inputs.json (the Interpreter port's canonical inputs, pinned to it) must sit beside it (A460)")
    p.add_argument("--probe", action="store_true", help="A772: run BO's 28 labelled phrasings once each, in place of the goldens, and report false assertions, false negatives and borderline items apart (a development set; run 9 needs no false assertion on the 14 non-explicit ones)")
    p.add_argument("--skip-record-only", action="store_true", help="run the goldens only (tests and the dry run of the goldens)")
    p.add_argument("--g1", action="store_true", help="A1233: the g1 suite: every case of the record-only inputs file once, in place of the goldens, each call recorded for the replay provider; a case that is not recorded fails the run")
    p.add_argument("--g2", action="store_true", help="the G2 run: like --g1, over the two G2 input files (benchmark/replay/g2_inputs.json and g2_second_turn_inputs.json) and no other")
    p.add_argument("--harness-config", default="benchmark/decisions/harness-gpt-6-luna.json", help="the frozen harness configuration whose single provider is asked (the model, its rate card and its token ceiling are the file's)")
    return p


def default_factory(dry: bool, environ: Mapping[str, str], guard: BudgetGuard, recorder: Recorder, args: Any) -> Backend:
    from benchmark.compile_acceptance.build import build_backend
    return build_backend(dry, environ, guard, recorder, args)


def main(argv: list[str], environ: Mapping[str, str], factory: Factory | None = None) -> int:
    p = parser()
    args = p.parse_args(argv)
    if args.g2 and (args.g1 or args.record_only_inputs != DEFAULT_PATH):
        p.error("--g2 names its own inputs: it cannot be combined with --g1 or --record-only-inputs")
    args.g1 = args.g1 or args.g2
    if args.g1 and (args.probe or args.skip_record_only):
        p.error("--g1 runs the record-only inputs alone: it cannot be combined with --probe or --skip-record-only")
    if "benchmark-heldout" in " ".join(argv) or any("benchmark-heldout" in v for v in environ.values()):
        sys.stderr.write("refused: nothing here reads benchmark-heldout\n")
        return 2
    inputs: tuple[RecordOnlyInput, ...] = ()
    if not args.skip_record_only and not args.probe:
        try:
            inputs = load_g2() if args.g2 else load_inputs(args.record_only_inputs)
        except RecordOnlyRefused as err:  # before anything is built or written: a run whose inputs are not proven does not start (fail closed)
            sys.stderr.write(f"refused: the record-only inputs file is not usable ({err.code})\n")
            return 2
    if not args.dry_run and not environ.get(KEY_VARIABLE, "").strip():
        sys.stderr.write(f"not run: no access: {KEY_VARIABLE} is not set in the environment\n")
        return NOT_RUN
    limit = args.hard_stop_usd * MICRO
    if args.run_cap_micros is not None:
        limit = min(limit, args.prior_spent_micros + args.run_cap_micros)
    guard = BudgetGuard(limit_micros=limit, spent_micros=args.prior_spent_micros)
    recorder = Recorder(args.out, args.run_id, args.provider, "unpinned", lambda: datetime.now(UTC))
    backend = (factory or default_factory)(args.dry_run, environ, guard, recorder, args)
    recorder.model_id = str(backend.pin().get("pinned_model_id", "unpinned"))
    if args.probe:
        return _probe(backend, args, guard, recorder, limit)
    if args.dry_run:
        return _dry(backend, limit, args.prior_spent_micros, inputs, () if args.g1 else GOLDEN)
    result = asyncio.run(run_cases(() if args.g1 else GOLDEN, backend.compile_one, guard, recorder, calls=backend.calls, record_only=inputs, record_one=backend.record_one,
                                  evidence=getattr(backend, "choice_lines", None), g1=args.g1))
    result.name = "G2" if args.g2 else result.name
    recorder.write_manifest(backend.pin())
    write_run_record(args.out, args.run_id, result, {"hard_stop_micros": limit, "prior_spent_micros": args.prior_spent_micros})
    write_summary(args.out, result)
    lines = [LABEL, *(line for c in result.cases for line in (f"{c.case_id} {c.status}" + (f": {'; '.join(c.problems)}" if c.problems else ""), *c.evidence)),
             *record_only_lines(result), *recorder.call_lines(), f"exit code {result.exit_code}; provider calls {result.calls}; stopped {result.stopped}", f"spent_micros_total={result.spent_micros}"]
    sys.stdout.write("\n".join(lines) + "\n")
    return result.exit_code


def _probe(backend: Any, args: Any, guard: BudgetGuard, recorder: Recorder, limit: int) -> int:
    """The labelled probe (A772): each phrasing once, scored from the gate's A602 line. The dry run prices the first request of each phrasing and calls nothing."""
    built: tuple[ProbeCase, ...] = cases()
    if args.dry_run:
        async def price() -> None:
            for c in built:
                try:
                    await backend.compile_probe(c)
                except CompileFailed:
                    pass
        asyncio.run(price())
        lines = ["dry run: no provider was called and no key was read (SYNTHETIC inputs)", "worst-case cost of the FIRST request of each phrasing, in micro-dollars:"]
        lines += [f"  {case_id}: {micros}" for case_id, micros in backend.dry_costs()]
        lines += [f"hard stop: {limit} micro-dollars, prior spent {args.prior_spent_micros}, remaining {max(limit - args.prior_spent_micros, 0)}"]
        sys.stdout.write("\n".join(lines) + "\n")
        return NOT_RUN
    run = asyncio.run(run_probe(built, backend.compile_probe, guard, recorder, calls=backend.calls, evidence=getattr(backend, "choice_lines", None)))
    items = tuple(c.item for c in built)
    report = score(items, run.lines)
    recorder.write_manifest(backend.pin())
    limits = {"hard_stop_micros": limit, "prior_spent_micros": args.prior_spent_micros}
    write_probe(args.out, args.run_id, run, report, items, limits)
    code = exit_code(run, report)
    sys.stdout.write(console(run, report, code, limit))
    return code


def record_only_lines(result: RunResult) -> list[str]:
    """The pass is named apart from the goldens, and says it is recorded, not judged (A361, A372)."""
    if not result.record_only:
        return []
    return [f"record-only: {len(result.record_only)} (recorded, not judged: no expectation)", *(f"{r.case_id} {r.status}" + (f": {r.detail}" if r.detail else "") for r in result.record_only)]


def _dry(backend: Backend, limit: int, prior: int, inputs: tuple[RecordOnlyInput, ...] = (), goldens: Sequence[Golden] = GOLDEN) -> int:
    async def go() -> None:
        for g in goldens:
            try:
                await backend.compile_one(g)
            except CompileFailed:
                pass
        for inp in inputs:
            try:
                await backend.record_one(inp)
            except CompileFailed:
                pass
    asyncio.run(go())
    lines = ["dry run: no provider was called and no key was read (SYNTHETIC inputs)", "worst-case cost of the FIRST request of each example, in micro-dollars (later requests of an example are priced when they are made):"]
    lines += [f"  {case_id}: {micros}" for case_id, micros in backend.dry_costs()]
    lines += [f"hard stop: {limit} micro-dollars, prior spent {prior}, remaining {max(limit - prior, 0)}", "A request that would pass the stop is refused before it is sent, and the stop stays."]
    sys.stdout.write("\n".join(lines) + "\n")
    return NOT_RUN


if __name__ == "__main__":
    import os
    sys.exit(main(sys.argv[1:], os.environ))
