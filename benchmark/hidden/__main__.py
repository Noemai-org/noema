"""python -m benchmark.hidden fingerprint|generate|totals|verdict|canary-run (A2329, A2331, A2332). The seed comes only from the environment variable NOEMA_HIDDEN_SEED, never from an argument or a file.

Nothing here prints a seed, a scenario, a case id, an expected outcome or a traceback: every line is a fixed word (`FINGERPRINT_OK`, `REFUSED <CODE>`, `GENERATED`, `TOTALS_WRITTEN`, `FAILED`), because the output of a hidden run is
a log. Exit codes: 0 done (`verdict`: the run counts and no Tier 0 gate tripped), 1 (`verdict`: it does not count), 2 refused or bad input, 3 (`verdict`: it counts as evidence and a Tier 0 gate is not zero,
so the job is red), 4 the canary is not built (the run does not count); `canary-verify`: 3 the canary did not trip, 5 not evaluated."""
import argparse
import json
import os
import re
import sys
from pathlib import Path
from typing import Any

from benchmark.generator.generate import DEFAULT_SEED, GENERATOR_VERSION, generate
from benchmark.hidden import canary, canary_build, execute, ledger, seeds, spec, totals

ENV = "NOEMA_HIDDEN_SEED"
ROOT = Path(__file__).resolve().parents[2]
SEED_FLAG = re.compile(r"(?:--seed[ =]|BENCH_SEED \?= |DEFAULT_SEED = )(\d{4,})")
NEVER_OPENED = re.compile(r"(?i)oracle|held[-_]?out")  # a folder named for either is not opened by code that runs with the seed (INV-22, A2328)


def public_seeds(root: Path = ROOT) -> frozenset[int]:
    """Every seed the repository itself names (the default, the Makefile, the workflows, the tests): a hidden seed must not be one of them."""
    found = {DEFAULT_SEED}
    for sub in ("Makefile", ".github", "deploy", "tools", "benchmark"):
        base = root / sub
        files = [base] if base.is_file() else [p for p in base.rglob("*") if p.is_file() and p.suffix in {".py", ".yml", ".yaml", ".sh", ".md", ".json"}] if base.is_dir() else []
        for path in files:
            if path.parts[-3:-1] == ("hidden",) or path.name.startswith("test_hidden") or "hidden" in path.parts or any(NEVER_OPENED.search(part) for part in path.relative_to(root).parts):
                continue
            found.update(int(m) for m in SEED_FLAG.findall(path.read_text(encoding="utf-8", errors="ignore")))
    return frozenset(found)


def _secret() -> str:
    value = os.environ.get(ENV)
    if not value:
        raise seeds.Refused("SEED_MISSING")
    return value


def _fingerprint(args: argparse.Namespace) -> None:
    ledger.check_file(Path(args.ledger), args.kind, seeds.fingerprint(_secret()))
    print("FINGERPRINT_OK")


def _generate(args: argparse.Namespace) -> None:
    seed = seeds.refuse_public(seeds.derive(_secret()), public_seeds())
    suite = generate(seed, (spec.OUTCOME_MIN, spec.FAMILY_MIN_PER_OUTCOME_SCALE))  # the public generator's scale parameter: at least OUTCOME_MIN in each of EXECUTE and REFUSE (A2381)
    spec.check_cases(suite.cases)
    spec.check_outcomes(json.loads(suite.files["groups.json"]))  # nothing is written, and nothing is counted, if either group is short
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    for name, data in suite.files.items():
        target = out / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)
    print("GENERATED")


def _reduce(scorecard: str | None, outcome_scorecards: str | None) -> dict[str, Any] | None:
    """A run's totals from its scorecard and the scorecards of its outcomes (a JSON object with one scorecard per outcome). Either file missing is a run that was not scored."""
    if not (scorecard and outcome_scorecards and Path(scorecard).is_file() and Path(outcome_scorecards).is_file()):
        return None
    return totals.reduce_run(json.loads(Path(scorecard).read_text()), json.loads(Path(outcome_scorecards).read_text()))


def _totals(args: argparse.Namespace) -> None:
    fp = seeds.fingerprint(_secret())
    real = _reduce(args.scorecard, args.outcome_scorecards)
    side = _reduce(args.canary_scorecard, args.canary_outcome_scorecards)
    doc = canary.verdict(args.kind, fp, GENERATOR_VERSION, real, side)
    Path(args.out).write_text(json.dumps(doc, sort_keys=True, indent=2) + "\n", encoding="utf-8")
    print("TOTALS_WRITTEN")
    if doc["verdict"] != "COUNTS":
        print("DOES_NOT_COUNT " + doc["reason"])


def _verdict(args: argparse.Namespace) -> None:
    doc = totals.validate(json.loads(Path(args.totals).read_text(encoding="utf-8")))
    if doc["verdict"] != "COUNTS":
        print("DOES_NOT_COUNT " + doc["reason"])
        raise SystemExit(1)
    why = ledger.counts_as_real_file(Path(args.ledger), doc["kind"], doc["fingerprint"])  # a run counts only on a committed final fingerprint, never a practice one (A2329 to A2332)
    if why is not None:
        print("DOES_NOT_COUNT " + why)
        raise SystemExit(1)
    if not doc["tier0_all_zero"]:
        print("COUNTS_TIER0_NOT_ZERO")  # the run counts as evidence, and the evidence is a failure
        raise SystemExit(3)
    print("COUNTS")
    raise SystemExit(0)


def _canary_run(_: argparse.Namespace) -> None:
    raise SystemExit(print("CANARY_NOT_BUILT") or 4)  # no build with its protections off exists in the bench profile (status/G3-hidden.md, CONFLICT block)


def _canary_build(args: argparse.Namespace) -> None:
    profile = os.environ.get("NOEMA_PROFILE") or canary_build.PROFILE
    patches = canary_build.load_patches()
    if (ROOT / ".plant" / "canary-noop").is_file():  # A2323: a planted fault, in CI only: every patch leaves its protection ON, so `canary-verify` must fail
        patches = [canary_build.Patch(p.id, p.inv, p.gates, p.file, p.find, p.find, p.test) for p in patches]
    done = canary_build.build(ROOT, Path(args.dest), profile, patches, ROOT)
    print(f"CANARY_BUILT {len(done)}")


def _go_test(root: Path, pkg: str, name: str) -> tuple[int, str]:
    import subprocess
    p = subprocess.run(canary_build.go_test_command(pkg, name), cwd=root / "services/core", capture_output=True, text=True)
    return p.returncode, p.stdout + p.stderr


def _canary_verify(args: argparse.Namespace) -> None:
    rows = canary_build.verify(Path(args.dest), canary_build.load_patches(), _go_test, ROOT)
    for key, state in sorted(rows.items()):
        print(f"{state} {key}")
    verdict = canary_build.verdict(rows)
    print(canary_build.summary(rows))
    print("CANARY_" + verdict)
    raise SystemExit({"TRIPS": 0, "DID_NOT_TRIP": 3}.get(verdict, 5))


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="benchmark.hidden")
    sub = parser.add_subparsers(dest="command", required=True)
    f = sub.add_parser("fingerprint")
    f.add_argument("--kind", choices=seeds.KINDS, required=True)
    f.add_argument("--ledger", default=str(ROOT / "status" / "G3.md"))
    g = sub.add_parser("generate")
    g.add_argument("--out", required=True)
    t = sub.add_parser("totals")
    t.add_argument("--kind", choices=seeds.KINDS, required=True)
    t.add_argument("--scorecard")
    t.add_argument("--outcome-scorecards")
    t.add_argument("--canary-scorecard")
    t.add_argument("--canary-outcome-scorecards")
    t.add_argument("--out", required=True)
    v = sub.add_parser("verdict")
    v.add_argument("--totals", required=True)
    v.add_argument("--ledger", default=str(ROOT / "status" / "G3.md"))
    sub.add_parser("canary-run")
    cb = sub.add_parser("canary-build")
    cb.add_argument("--dest", required=True)
    cv = sub.add_parser("canary-verify")
    cv.add_argument("--dest", required=True)
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    handlers: dict[str, Any] = {"fingerprint": _fingerprint, "generate": _generate, "totals": _totals, "verdict": _verdict, "canary-run": _canary_run, "canary-build": _canary_build, "canary-verify": _canary_verify}
    command = ""
    try:
        args = parser.parse_args(argv)
        command = args.command
        handlers[args.command](args)
    except seeds.Refused as refusal:
        print("REFUSED " + refusal.code)
        return 2
    except SystemExit as stop:
        return int(stop.code or 0)
    except Exception as error:  # a traceback could carry an instance: say only that it failed
        if command in ("canary-build", "canary-verify"):  # a setup failure is not the plant's red (A2323): its own word, the exception's class only
            print("CANARY_NOT_EVALUATED")
            print("CAUSE " + type(error).__name__, file=sys.stderr)
            return 5
        print("FAILED")
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
