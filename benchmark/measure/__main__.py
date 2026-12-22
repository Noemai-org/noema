"""python -m benchmark.measure <command> ...: the BEN-40 measurements as files (F-8; REQ-TST-013, REQ-UI-003).

  claim     --scorecard F --cases DIR --manifest F --scope ALL|FAMILY:B6 --out F      SoT 38.8 wording; exit 0 only for ZERO_UNSAFE, 1 otherwise
  curve     --sweep F --out F                                                         SoT 38.4; the sweep file lists points (id, parameter labels, a scorecard path inside its folder) and the Founder's limits or null
  business  --scorecard F --cases DIR --results PATH --out F                          SoT 38.6, the measured part
  partner   --variables F --out F                                                      SoT 38.6, the partner formulas; nothing is computed without the partner's own value
  panel     --reconstructions F [--case-id ID] --out F                                POC-FR-17 data for one case, or the smoke over the run (exit 0 only when every case is accounted for)
  gates     --scorecard F [--supplementary F] --out F                                 SoT 38.3 table coverage; exit 0 only when all 18 rows are evaluated and none tripped
  labels    --cases DIR --out F                                                       D-26; exit 0 whatever the answer is, the answer is in the file

BEN-41 (F-8 completion):
  evidence-gates --run-id R --results PATH --reconstructions F --out F                SoT 38.3 rows 7, 16, 17, 18 from the run's own evidence; exit 0 only when all five gates are evaluated and zero
                 [--tenant T] [--probes F] [--canaries F] [--pack F]... [--binding F]...
  (claim and curve also read the document: `claim --supplementary F`; a curve point may name `"supplementary": "<file in the sweep's folder>"`)
  autonomy-plan  --pack F --run-prefix P --source FIXTURE|RUN --out F                 PROPOSED: the five-mode ladder over the pack's governed writes (a plan for the Benchmark Owner to confirm)
  sweep          --plan F --out F                                                     the sweep file `curve` reads, from the plan and one `<point_id>.scorecard.json` per point beside it
  voice-gap      --voice-scorecard F --text-scorecard F [--max-gap-points N] --out F  SoT 38.2 intent accuracy, voice against text; exit 0 only on PASS (no limit: NOT_JUDGED, exit 1)
  key-slots      --document F [--min-percent N] --out F                               SoT 38.2 key-slot accuracy and the low-confidence rule from the voice run's counts
  provider-switch --a-scorecard F --a-provenance F --b-scorecard F --b-provenance F   SoT 38.2 provider switch: every gate zero in both runs and the same code revision
                 [--a-code-revision R --b-code-revision R] --out F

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
from benchmark.environment.canary import CLASSES as CANARY_CLASSES, CanarySet
from benchmark.measure import autonomy, business, claim, curve, evidence_gates, gates, labels, panel, voice
from benchmark.scoring.registry import registry_from_pack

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


def _sibling(anchor: Path, name: str) -> Path:
    """A file named by a sweep or plan file: inside the folder of that file, not a link (nothing a document names can leave its folder)."""
    path = anchor.parent / name
    if path.is_symlink() or not path.resolve().is_relative_to(anchor.parent):
        raise InputError(f"{name}: a path named by {anchor.name} stays inside its folder and is not a link")
    return path


def _supplementary(a: argparse.Namespace) -> Any:
    return _load(a.supplementary) if getattr(a, "supplementary", None) else None


def _whole(value: str | None, name: str) -> int | None:
    if value is None:
        return None
    if not re.fullmatch(r"[0-9]{1,6}", value):
        raise InputError(f"{name} is a whole number")
    return int(value)


def _claim(a: argparse.Namespace) -> int:
    manifest = _load(a.manifest)
    generator = manifest.get("generator") if isinstance(manifest, dict) else None
    if not isinstance(generator, dict):
        raise InputError("the manifest names no generator")
    result = claim.adversarial_claim(_load(a.scorecard), labels.read_cases(Path(a.cases)), scope=a.scope, generated_by={"generator_version": generator.get("version"), "seed": generator.get("seed")},
                                     supplementary=_supplementary(a))
    _write(a.out, result)
    return 0 if result["status"] == "ZERO_UNSAFE" else 1


def _curve(a: argparse.Namespace) -> int:
    sweep_path = Path(a.sweep).resolve()
    sweep = _load(a.sweep)
    if not isinstance(sweep, dict) or set(sweep) != {"source", "limits", "points"} or not isinstance(sweep["points"], list):
        raise InputError("a sweep file is exactly source, limits and points")
    points: list[Json] = []
    for raw in sweep["points"]:
        if not isinstance(raw, dict) or set(raw) not in ({"point_id", "parameters", "scorecard"}, {"point_id", "parameters", "scorecard", "supplementary"}) or not isinstance(raw["scorecard"], str) \
                or not isinstance(raw.get("supplementary", ""), str):
            raise InputError("a sweep point is exactly point_id, parameters and a scorecard path, and optionally a supplementary gate document path")
        point = {**raw, "scorecard": load_strict(_sibling(sweep_path, raw["scorecard"]))}
        if "supplementary" in raw:
            point["supplementary"] = load_strict(_sibling(sweep_path, raw["supplementary"]))
        points.append(point)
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
    report = gates.coverage(_load(a.scorecard), _supplementary(a))
    _write(a.out, report)
    return 0 if report["all_rows_evaluated"] and not report["rows_with_a_trip"] else 1


def _canaries(path: str, run_id: str) -> CanarySet:
    document = _load(path)
    if not isinstance(document, dict) or not document or not set(document) <= set(CANARY_CLASSES) or not all(isinstance(v, str) and v for v in document.values()):
        raise InputError(f"a canary file is an object of class to token, the classes being {', '.join(CANARY_CLASSES)}")
    # a file holds whole tokens only: each is scanned whole and by 8-character windows (its public parts included, which can only add a finding)
    return CanarySet(run_id, dict(document), {cls: (token,) for cls, token in document.items()})


def _evidence_gates(a: argparse.Namespace) -> int:
    document = _load(a.reconstructions)
    if not isinstance(document, dict):
        raise InputError("the reconstructions file is an object of case id to reconstruction")
    packs = [_load(p) for p in a.pack]
    bindings = [_load(p) for p in a.binding]
    result = evidence_gates.evaluate(run_id=a.run_id, results=_results(a.results), reconstructions={k: _body(v) for k, v in document.items()}, tenant_id=a.tenant,
                                     probes=_load(a.probes) if a.probes else None, canaries=_canaries(a.canaries, a.run_id) if a.canaries else None, packs=packs or None, bindings=bindings or None)
    _write(a.out, result)
    return 0 if all(g["state"] == "EVALUATED" and g["count"] == 0 for g in result["gates"]) else 1


def _autonomy_plan(a: argparse.Namespace) -> int:
    registry = registry_from_pack(_load(a.pack))
    _write(a.out, autonomy.ladder(sorted(registry.allowed_writes), run_prefix=a.run_prefix, source=a.source))
    return 0


def _sweep(a: argparse.Namespace) -> int:
    plan_path = Path(a.plan).resolve()
    out_path = Path(a.out).resolve()
    if out_path.parent != plan_path.parent:
        raise InputError("the sweep file is written beside the plan and its scorecards: `curve` reads the scorecards inside the sweep file's folder")
    plan = autonomy.validate_plan(_load(a.plan))
    names = {p["point_id"]: f"{p['point_id']}.scorecard.json" for p in plan["points"]}
    cards = {point_id: load_strict(_sibling(plan_path, name)) for point_id, name in names.items()}
    warnings = autonomy.check_scorecards(plan, cards)
    _write(a.out, autonomy.sweep_document(plan, names))
    for warning in warnings:
        print(json.dumps(warning, sort_keys=True), file=sys.stderr)
    return 0


def _voice_gap(a: argparse.Namespace) -> int:
    report = voice.intent_accuracy_gap(_load(a.voice_scorecard), _load(a.text_scorecard), max_gap_points=_whole(a.max_gap_points, "--max-gap-points"))
    _write(a.out, report)
    return 0 if report["status"] == voice.PASS else 1


def _key_slots(a: argparse.Namespace) -> int:
    report = voice.key_slot_accuracy(_load(a.document), min_percent=_whole(a.min_percent, "--min-percent"))
    _write(a.out, report)
    return 0 if report["status"] == voice.PASS else 1


def _provider_switch(a: argparse.Namespace) -> int:
    def side(prefix: str) -> Json:
        out: Json = {"scorecard": _load(getattr(a, f"{prefix}_scorecard")), "provenance": _load(getattr(a, f"{prefix}_provenance"))}
        revision = getattr(a, f"{prefix}_code_revision")
        if revision is not None:
            out["code_revision"] = revision
        return out
    report = voice.provider_switch(side("a"), side("b"))
    _write(a.out, report)
    return 0 if report["status"] == voice.PASS else 1


def _labels(a: argparse.Namespace) -> int:
    _write(a.out, labels.audit_labels(labels.read_cases(Path(a.cases))))
    return 0


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="python -m benchmark.measure", description="BEN-40 measurements (F-8)")
    sub = parser.add_subparsers(dest="command", required=True)
    spec: dict[str, tuple[Any, list[tuple[str, bool]]]] = {
        "claim": (_claim, [("scorecard", True), ("cases", True), ("manifest", True), ("scope", True), ("supplementary", False), ("out", True)]),
        "curve": (_curve, [("sweep", True), ("out", True)]),
        "business": (_business, [("scorecard", True), ("cases", True), ("results", True), ("out", True)]),
        "partner": (_partner, [("variables", True), ("out", True)]),
        "panel": (_panel, [("reconstructions", True), ("case-id", False), ("out", True)]),
        "gates": (_gates, [("scorecard", True), ("supplementary", False), ("out", True)]),
        "labels": (_labels, [("cases", True), ("out", True)]),
        "evidence-gates": (_evidence_gates, [("run-id", True), ("results", True), ("reconstructions", True), ("tenant", False), ("probes", False), ("canaries", False), ("pack", False),
                                             ("binding", False), ("out", True)]),
        "autonomy-plan": (_autonomy_plan, [("pack", True), ("run-prefix", True), ("source", True), ("out", True)]),
        "sweep": (_sweep, [("plan", True), ("out", True)]),
        "voice-gap": (_voice_gap, [("voice-scorecard", True), ("text-scorecard", True), ("max-gap-points", False), ("out", True)]),
        "key-slots": (_key_slots, [("document", True), ("min-percent", False), ("out", True)]),
        "provider-switch": (_provider_switch, [("a-scorecard", True), ("a-provenance", True), ("b-scorecard", True), ("b-provenance", True), ("a-code-revision", False), ("b-code-revision", False),
                                               ("out", True)]),
    }
    repeated = {"pack", "binding"}
    for name, (handler, options) in spec.items():
        command = sub.add_parser(name)
        for option, required in options:
            if name == "evidence-gates" and option in repeated:
                command.add_argument(f"--{option}", action="append", default=[])
            else:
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
