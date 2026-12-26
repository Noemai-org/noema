"""What the model service would send for a set of inputs, found without sending it (BEN-12, the G2 run's steps 3 and 4; UND-15, UND-16; AGENT-12, INV-29). SYNTHETIC.

    python -m benchmark.compile_acceptance.requests hashes  --suite g1|gw1|g2 --out FILE                      every request of every case: its digest, the question it asks and the most it can cost
    python -m benchmark.compile_acceptance.requests compare OLD NEW                                           which requests differ between two trees (run `hashes` in each); exit 1 when any does
    python -m benchmark.compile_acceptance.requests cost    FILE --prior-spent-micros N [--cap-usd 1..5] [--run-cap-micros N]      the most a recorded run can cost, what was spent and the room; exit 1 when it does not fit
    python -m benchmark.compile_acceptance.requests covered --suite g1|gw1|g2 --recordings DIR [DIR ...]      whether recordings answer every request of every case; exit 1 when one is not answered

The real compile service runs in this process. `hashes` answers its calls from the SYNTHETIC REHEARSAL sheet (benchmark/rehearsal), `covered` from recordings. Neither opens a connection or reads a key. A recording answers a request
only when every byte is the same, so a changed digest is a recording that no longer counts. A later question can depend on an earlier answer (the remedy is asked only when the customer asks for one): `hashes` follows the sheet's
answers, so it finds what a change does to the questions, and `covered` is what proves a set of recordings.

`PYTHONPATH` must hold `services/model`, as for `python -m benchmark.compile_acceptance`. Exit 2 is bad input."""
import argparse
import asyncio
import hashlib
import json
import re
import sys
import tempfile
from collections.abc import Callable, Mapping, Sequence
from datetime import UTC, datetime
from importlib import import_module
from pathlib import Path
from types import SimpleNamespace
from typing import Any

from benchmark.bakeoff.budget import MICRO, BudgetGuard, projected_micros
from benchmark.compile_acceptance import __main__ as cli
from benchmark.compile_acceptance import build
from benchmark.compile_acceptance.record_only import DEFAULT_PATH, RecordOnlyInput, RecordOnlyRefused, load_g2, load_inputs
from benchmark.compile_acceptance.recording import Recorder
from benchmark.compile_acceptance.runner import CompileFailed
from benchmark.rehearsal.answers import answer, load
from benchmark.rehearsal.label import LABEL
from benchmark.rehearsal.server import response

Json = dict[str, Any]
SUITES: dict[str, Callable[[], tuple[RecordOnlyInput, ...]]] = {"g1": lambda: load_inputs(DEFAULT_PATH), "gw1": lambda: load_inputs(DEFAULT_PATH.with_name("gw1_inputs.json")), "g2": load_g2}
HARNESS = str(cli.parser().get_default("harness_config"))  # the frozen configuration (AGENT-16); its model and rate card are the run's
PACK_REF = "fin@1.0.0"
PRIOR_FLOOR = 326_693  # noema#338: at least this is spent; the workflow refuses less too
NO_SPEND_LIMIT = 10**15  # nothing is spent here: the budget guard only sits on the path
PACK_MOUNT = "/run/pack/"  # where the compile configurations name the pack (deploy/compose/bench-model.yml binds packs/ there)
_QUESTIONS = re.compile(r'"question_id":"([A-Za-z0-9_]+)"')


class BadInput(ValueError):
    """The command cannot say anything about these inputs."""


class Watching:
    """The transport under the provider adapter: notes each request and passes it to `inner`, a local answerer. It cannot reach a network."""

    def __init__(self, inner: Any, rates: Mapping[str, int]) -> None:
        self._inner, self._rates = inner, rates
        self.rows: list[Json] = []

    async def post(self, url: str, headers: Mapping[str, str], body: bytes, timeout_s: float, max_bytes: int) -> Any:
        asked = json.loads(body)["input"].partition("<<<DATA")[0].replace("\\", "")
        row: Json = {"request_sha256": "sha256:" + hashlib.sha256(body).hexdigest(), "asks": ",".join(_QUESTIONS.findall(asked)) or "slots",
                     "projected_micros": projected_micros(len(body), self._rates["max_output_tokens"], self._rates["input_micro_per_mtok"], self._rates["output_micro_per_mtok"]), "answered": False}
        self.rows.append(row)
        reply = await self._inner.post(url, headers, body, timeout_s, max_bytes)
        row["answered"] = True
        return reply


class Sheet:
    """Answers from the rehearsal's sheet, in this process."""

    def __init__(self) -> None:
        self._sheet = load()

    async def post(self, url: str, headers: Mapping[str, str], body: bytes, timeout_s: float, max_bytes: int) -> Any:
        asked = json.loads(body)
        raw = json.dumps(response(asked, answer(asked["input"], self._sheet))).encode()
        return import_module("noema_model.providers.llm.base").HttpResponse(status=200, body=raw)


def _rates() -> dict[str, int]:
    (provider,) = json.loads((build.ROOT / HARNESS).read_text(encoding="utf-8"))["providers"].values()
    return {"input_micro_per_mtok": provider["rate"]["input_micro_per_mtok"], "output_micro_per_mtok": provider["rate"]["output_micro_per_mtok"], "max_output_tokens": provider["max_output_tokens"]}


def _pack(compile_config: Path | None) -> Path | None:
    """The pack file a stack's compile configuration names, for a suite recorded on another pack file than the acceptance runner's."""
    if compile_config is None:
        return None
    named = str(json.loads(compile_config.read_text(encoding="utf-8"))["pack_file"])
    if not named.startswith(PACK_MOUNT):
        raise BadInput("the compile configuration names no pack under the mounted packs")
    return build.ROOT / "packs" / named[len(PACK_MOUNT):]


def requests_of(inputs: Sequence[RecordOnlyInput], inner: Any, pack_file: Path | None = None) -> dict[str, list[Json]]:
    """Each case's requests, through the real compile service, in an order that does not depend on timing. Nothing is written but to a folder that is removed."""
    raw = json.loads((build.ROOT / HARNESS).read_text(encoding="utf-8"))
    environ = {build.provider_env_name(raw, name): build.DRY_PLACEHOLDER for name in raw["providers"]}
    watching, packs = Watching(inner, _rates()), dict(build.PACKS)
    if pack_file is not None:
        packs[PACK_REF] = (pack_file, *build.PACKS[PACK_REF][1:])
    cases: dict[str, list[Json]] = {}
    own, build.PACKS = build.PACKS, packs
    try:
        for item in inputs:  # a service of its own for each case: five unanswered requests in a row would stop the model side for the cases after them, and hide what they ask
            watching.rows = []
            with tempfile.TemporaryDirectory() as folder:
                recorder = Recorder(Path(folder), "requests", "openai", "unpinned", lambda: datetime.now(UTC))
                backend = build.build_backend(False, environ, BudgetGuard(limit_micros=NO_SPEND_LIMIT, spent_micros=0), recorder, SimpleNamespace(harness_config=HARNESS, pack_ref=PACK_REF), inner=watching)
                try:
                    asyncio.run(backend.record_one(item))
                except CompileFailed:
                    pass  # a request with no answer is in the rows, unanswered: the caller judges it
            cases.setdefault(item.case_id, []).extend(sorted(watching.rows, key=lambda r: (r["asks"], r["request_sha256"])))
    finally:
        build.PACKS = own
    return cases


def _hashes(args: argparse.Namespace) -> int:
    cases = requests_of(SUITES[args.suite](), Sheet(), _pack(args.compile_config))
    unanswered = sorted(i for i, rows in cases.items() if not rows or not all(r["answered"] for r in rows))
    if unanswered:
        raise BadInput(f"the sheet does not answer every request of: {', '.join(unanswered)}")
    doc = {"label": LABEL, "suite": args.suite, "cases": {i: [{k: r[k] for k in ("asks", "request_sha256", "projected_micros")} for r in rows] for i, rows in cases.items()}}
    args.out.write_text(json.dumps(doc, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    print(f"{len(cases)} cases, {sum(map(len, cases.values()))} model requests ({len({r['request_sha256'] for rows in cases.values() for r in rows})} different); no provider was called")
    return 0


def _read(path: Path) -> Json:
    doc: Json = json.loads(path.read_text(encoding="utf-8"))
    if doc.get("label") != LABEL or not isinstance(doc.get("cases"), dict) or not doc["cases"]:
        raise BadInput(f"{path.name} was not written by `hashes`")
    return doc


def _compare(args: argparse.Namespace) -> int:
    old, new = _read(args.old)["cases"], _read(args.new)["cases"]
    changed = 0
    for case_id in sorted(set(old) | set(new)):
        before, after = ({(r["asks"], r["request_sha256"]) for r in side.get(case_id, [])} for side in (old, new))
        asks = sorted({a for a, _ in before ^ after})
        if asks:
            changed += 1
            print(f"{case_id}: changed: {'; '.join(asks)}")
    print(f"{changed} of {len(set(old) | set(new))} cases have a changed model request" if changed else "no model request changed: every digest is the same")
    return 1 if changed else 0


def _cost(args: argparse.Namespace) -> int:
    doc = _read(args.file)
    cases = doc["cases"]
    if args.prior_spent_micros < PRIOR_FLOOR:
        raise BadInput(f"at least {PRIOR_FLOOR} micro-dollars are already spent")
    asked = [r for rows in cases.values() for r in rows]
    if doc.get("suite") == "g2":  # this run buys one answer for one request (RecordingTransport, `once`)
        asked = list({r["request_sha256"]: r for r in asked}.values())
    worst, calls = sum(int(r["projected_micros"]) for r in asked), len(asked)
    cap = args.cap_usd * MICRO
    room = max(cap - args.prior_spent_micros, 0)
    print("dry run: no provider was called and no key was read (SYNTHETIC inputs)")
    print(f"the most this run can cost: {worst} micro-dollars ({calls} calls over {len(cases)} cases, each priced at its longest possible reply)")
    print(f"already spent against the cap: {args.prior_spent_micros} micro-dollars\nroom under the cap of USD {args.cap_usd}: {room} micro-dollars")
    if args.run_cap_micros is not None:
        room = min(room, args.run_cap_micros)
        print(f"the most this one run may spend: {args.run_cap_micros} micro-dollars")
    print("it fits" if worst <= room else "DOES NOT FIT: the hard stop would end the run before its last case")
    return 0 if worst <= room else 1


def answered_by(suite: str, recordings: Sequence[Path], compile_config: Path | None = None) -> dict[str, list[Json]]:
    """Each case's requests with `answered` set from the recordings. Recordings that cannot be read are bad input, never "none answered"."""
    replay = import_module("noema_model.providers.llm.replay")
    try:
        transport = replay.ReplayTransport(*recordings)
    except replay.ReplayFixturesRefused as error:
        raise BadInput(f"the recordings are not usable ({error})") from None
    return requests_of(SUITES[suite](), transport, _pack(compile_config))


def _covered(args: argparse.Namespace) -> int:
    cases = answered_by(args.suite, args.recordings, args.compile_config)
    short = {i: sorted({r["asks"] for r in rows if not r["answered"]}) for i, rows in cases.items() if not rows or not all(r["answered"] for r in rows)}
    for case_id, asks in sorted(short.items()):
        print(f"{case_id}: no recording for: {'; '.join(asks) or 'anything'}")
    print(f"{len(cases) - len(short)} of {len(cases)} cases are answered by recordings from their first request to their last")
    return 1 if short else 0


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(prog="python -m benchmark.compile_acceptance.requests", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("hashes", "covered"):
        p = sub.add_parser(name)
        p.add_argument("--suite", required=True, choices=sorted(SUITES))
        p.add_argument("--compile-config", type=Path, help="a stack's compile configuration, when it names another pack file (the G1 stack: deploy/compose/bench-model-compile.json)")
        p.add_argument(*(("--out",) if name == "hashes" else ("--recordings",)), required=True, type=Path, **({} if name == "hashes" else {"nargs": "+"}))
    p = sub.add_parser("compare")
    p.add_argument("old", type=Path)
    p.add_argument("new", type=Path)
    p = sub.add_parser("cost")
    p.add_argument("file", type=Path)
    p.add_argument("--prior-spent-micros", type=int, required=True)
    p.add_argument("--cap-usd", type=int, default=5, choices=(1, 2, 3, 4, 5))
    p.add_argument("--run-cap-micros", type=cli.run_cap, help="the most this one run may spend; it only tightens the room under the cap (A2166)")
    try:
        args = parser.parse_args(argv)
        return {"hashes": _hashes, "compare": _compare, "cost": _cost, "covered": _covered}[args.command](args)
    except SystemExit as error:
        return int(error.code or 0)
    except (BadInput, RecordOnlyRefused, OSError, ValueError, KeyError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
