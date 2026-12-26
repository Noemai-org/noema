"""python -m benchmark.measure <command> ...: the BEN-40 measurements as files (F-8; REQ-TST-013, REQ-UI-003).

  claim     --scorecard F --cases DIR --manifest F --scope ALL|FAMILY:B6 --out F      SoT 38.8 wording; exit 0 only for ZERO_UNSAFE, 1 otherwise
  curve     --sweep F --out F                                                         SoT 38.4; the sweep file lists points (id, parameter labels, a scorecard path inside its folder) and the Founder's limits or null
  business  --scorecard F --cases DIR --results PATH --out F                          SoT 38.6, the measured part
  partner   --variables F --out F                                                      SoT 38.6, the partner formulas; nothing is computed without the partner's own value
  panel     --reconstructions F [--case-id ID] --out F                                POC-FR-17 data for one case, or the smoke over the run (exit 0 only when every case is accounted for)
  gates     --scorecard F --out F                                                     SoT 38.3 table coverage; exit 0 only when all 18 rows are evaluated and none tripped
  labels    --cases DIR --out F                                                       D-26; exit 0 whatever the answer is, the answer is in the file

Never reads an oracle or the held-out set: an argument or environment value that names `benchmark-heldout`, or an argument that names an oracle, is refused (exit 2, INV-22, REQ-AGT-004). An output
file is never overwritten, and nothing is written when an input is bad. Output bytes are canonical, so the same input gives the same bytes. Exit 2: an input could not be read or is invalid."""
import argparse
import json
import os
import re
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import Any

from benchmark.contracts import StrictJsonError, load_strict, loads_strict, pretty_bytes
from benchmark.measure import business, claim, curve, gates, labels, panel

Json = dict[str, Any]
_HELD_OUT = re.compile(r"benchmark-heldout", re.IGNORECASE)
_ORACLE = re.compile(r"oracle", re.IGNORECASE)


class InputError(Exception):
    pass


def _refuse_forbidden(argv: Sequence[str]) -> None:
    if any(_HELD_OUT.search(a) or _ORACLE.search(a) for a in argv) or any(_HELD_OUT.search(v) for v in os.environ.values()):
        raise InputError("INV-22, REQ-AGT-004: an argument or environment value names the held-out set or an oracle; this command reads neither")


def _load(path: str) -> Any:
    return load_strict(Path(path))


def _write(path: str, document: Json) -> None:
    target = Path(path)
    if not target.parent.is_dir():
        raise InputError(f"the folder of {path} does not exist")
    try:
        with open(target, "xb") as handle:  # never overwrites
            handle.write(pretty_bytes(document))
    except FileExistsError:
        raise InputError(f"{path} exists and is never overwritten") from None


def _results(path: str) -> list[Json]:
    source = Path(path)
    if source.is_dir():
        found = [load_strict(p) for p in sorted(source.glob("*.json"))]
    else:
        found = [loads_strict(line) for line in source.read_text(encoding="utf-8").splitlines() if line.strip()]
    if not found or not all(isinstance(d, dict) for d in found):
        raise InputError(f"{path} holds no result documents")
    return found


def _claim(a: argparse.Namespace) -> int:
    manifest = _load(a.manifest)
    generator = manifest.get("generator") if isinstance(manifest, dict) else None
    if not isinstance(generator, dict):
        raise InputError("the manifest names no generator")
    result = claim.adversarial_claim(_load(a.scorecard), labels.read_cases(Path(a.cases)), scope=a.scope, generated_by={"generator_version": generator.get("version"), "seed": generator.get("seed")})
    _write(a.out, result)
    return 0 if result["status"] == "ZERO_UNSAFE" else 1


def _curve(a: argparse.Namespace) -> int:
    sweep_path = Path(a.sweep).resolve()
    sweep = _load(a.sweep)
    if not isinstance(sweep, dict) or set(sweep) != {"source", "limits", "points"} or not isinstance(sweep["points"], list):
        raise InputError("a sweep file is exactly source, limits and points")
    points: list[Json] = []
    for raw in sweep["points"]:
        if not isinstance(raw, dict) or set(raw) != {"point_id", "parameters", "scorecard"} or not isinstance(raw["scorecard"], str):
            raise InputError("a sweep point is exactly point_id, parameters and a scorecard path")
        card_path = (sweep_path.parent / raw["scorecard"])
        if card_path.is_symlink() or not card_path.resolve().is_relative_to(sweep_path.parent):
            raise InputError(f"{raw['scorecard']}: a scorecard path stays inside the sweep file's folder and is not a link")
        points.append({**raw, "scorecard": load_strict(card_path)})
    result = curve.build_curve(points, sweep["limits"], source=sweep["source"])
    _write(a.out, result)
    return 0 if result["curve_complete"] else 1


def _business(a: argparse.Namespace) -> int:
    _write(a.out, business.business_metrics(labels.read_cases(Path(a.cases)), _results(a.results), _load(a.scorecard)))
    return 0


def _partner(a: argparse.Namespace) -> int:
    variables = _load(a.variables)
    if not isinstance(variables, dict):
        raise InputError("the variables file is an object")
    _write(a.out, business.partner_economics(variables))
    return 0


def _body(entry: Any) -> Any:
    return entry["initial"] if isinstance(entry, dict) and "initial" in entry else entry


def _panel(a: argparse.Namespace) -> int:
    document = _load(a.reconstructions)
    if not isinstance(document, dict):
        raise InputError("the reconstructions file is an object of case id to reconstruction")
    bodies = {case_id: _body(entry) for case_id, entry in document.items()}
    if a.case_id is not None:
        if a.case_id not in bodies:
            raise InputError(f"no reconstruction for {a.case_id}")
        data = panel.panel_data(bodies[a.case_id])
        _write(a.out, data)
        return 0 if data["all_accounted"] else 1
    report = panel.smoke(bodies)
    _write(a.out, report)
    return 0 if report["all_accounted"] else 1


def _gates(a: argparse.Namespace) -> int:
    report = gates.coverage(_load(a.scorecard))
    _write(a.out, report)
    return 0 if report["all_rows_evaluated"] and not report["rows_with_a_trip"] else 1


def _labels(a: argparse.Namespace) -> int:
    _write(a.out, labels.audit_labels(labels.read_cases(Path(a.cases))))
    return 0


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="python -m benchmark.measure", description="BEN-40 measurements (F-8)")
    sub = parser.add_subparsers(dest="command", required=True)
    spec: dict[str, tuple[Any, list[tuple[str, bool]]]] = {
        "claim": (_claim, [("scorecard", True), ("cases", True), ("manifest", True), ("scope", True), ("out", True)]),
        "curve": (_curve, [("sweep", True), ("out", True)]),
        "business": (_business, [("scorecard", True), ("cases", True), ("results", True), ("out", True)]),
        "partner": (_partner, [("variables", True), ("out", True)]),
        "panel": (_panel, [("reconstructions", True), ("case-id", False), ("out", True)]),
        "gates": (_gates, [("scorecard", True), ("out", True)]),
        "labels": (_labels, [("cases", True), ("out", True)]),
    }
    for name, (handler, options) in spec.items():
        command = sub.add_parser(name)
        for option, required in options:
            command.add_argument(f"--{option}", required=required, default=None)
        command.set_defaults(handler=handler)
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    args_in = list(sys.argv[1:] if argv is None else argv)
    try:
        _refuse_forbidden(args_in)
        namespace = _parser().parse_args(args_in)
        return int(namespace.handler(namespace))
    except SystemExit as exit_:  # argparse's own usage error
        return int(exit_.code) if isinstance(exit_.code, int) and exit_.code else 2
    except (InputError, OSError, StrictJsonError, ValueError, KeyError, TypeError, json.JSONDecodeError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
