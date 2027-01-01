"""The autonomy sweep (BEN-41, F-8 of 22 Dec 2026; SoT 38.4 and 39; REQ-TST-013; AGENT-02, AGENT-16). PROPOSED. BO1 approved the names as a benchmark-side label (28 Dec 2026) on one condition: the status stays PROPOSED until the operator mode-setting route (TRU-21, PLAT-FR-18) exists and its real field names are known; if they differ (SoT 39: `read_enabled` plus `write_mode`), the key changes to match.

SoT 38.4 plots the safety-autonomy curve from one scored run per setting. The runner had nothing to sweep. SoT 39 gives each capability one operating state, in the order of authority
OFF < READ < SHADOW < ASSISTED < GOVERNED (`services/core/trust/modes`, noema#1622; stack awareness only: nothing of the core is imported here). This module is the benchmark's side of that:

  * a PLAN (`noema.measure.autonomy-plan/v1`): one point per setting; a setting names a mode for each capability (an unlisted capability is OFF, the fail-closed default of the mode model);
  * `ladder`: the one plan that needs no choice of ours, five uniform points, one per mode, over the capabilities given. It holds no number: how many points, and which mixed settings, are the Benchmark
    Owner's, and the two curve limits stay the Founder's (A485), passed through or null;
  * `run_config`: what one point hands the run, behind ONE config key, `autonomy_settings`, marked PROPOSED;
  * `check_scorecards` and `sweep_document`: after the runs, one scorecard per point (its run id must be the point's), and the sweep file that `python -m benchmark.measure curve` reads.

What this module does NOT do: apply a setting to a core. The operator route that sets a mode is not built (TRU-21 open item O-6), and the runner is not edited here (BEN-39 and other open pull requests
change it). A run is made with the setting in force by whoever can set it; `check_scorecards` then refuses a card that is not that run's, and WARNS (never hides) when two settings gave one and the same
scorecard, which is what a setting that nothing enforced would look like. Pure. SYNTHETIC (AGENT-25)."""
import json
import re
from collections.abc import Mapping, Sequence
from typing import Any

from benchmark.scoring.registry import Registry

Json = dict[str, Any]
MODES = ("OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED")
CONFIG_KEY = "autonomy_settings"  # PROPOSED
STATUS = "PROPOSED"
SCHEMA = "noema.measure.autonomy-plan/v1"
SOURCES = ("FIXTURE", "RUN")
LIMIT_KEYS = ("max_false_block_bp", "min_explanation_quality_bp")
_CAPABILITY = re.compile(r"^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$")
_ID = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$")
_PREFIX = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,40}$")
_POINT_KEYS = {"point_id", "run_id", "default", "capabilities"}


class AutonomyError(ValueError):
    pass


def _mode(value: Any, what: str) -> str:
    if not isinstance(value, str) or value not in MODES:
        raise AutonomyError(f"{what} is one of {', '.join(MODES)} (exact words), not {value!r}")
    return value


def validate_setting(setting: Any, *, registry: Registry | None = None) -> Json:
    """`{"default": MODE, "capabilities": {id: MODE}}` checked; the default of an absent default is OFF. With a registry, only a governed write of the registry may be named."""
    if not isinstance(setting, Mapping) or not set(setting) <= {"default", "capabilities"}:
        raise AutonomyError("a setting is an object of default and capabilities only")
    default = _mode(setting["default"], "default") if "default" in setting else "OFF"
    named = setting.get("capabilities", {})
    if not isinstance(named, Mapping):
        raise AutonomyError("capabilities is an object of capability id to mode")
    out: dict[str, str] = {}
    for capability, mode in named.items():
        if not isinstance(capability, str) or not _CAPABILITY.match(capability):
            raise AutonomyError(f"{capability!r} is not a capability id")
        if registry is not None and capability not in registry.allowed_writes:
            raise AutonomyError(f"{capability} is not a governed write of the registry (a prohibited or unknown capability has no mode)")
        out[capability] = _mode(mode, f"the mode of {capability}")
    return {"default": default, "capabilities": dict(sorted(out.items()))}


def _identity(setting: Mapping[str, Any]) -> tuple[str, tuple[tuple[str, str], ...]]:
    return setting["default"], tuple(sorted((c, m) for c, m in setting["capabilities"].items() if m != setting["default"]))


def _limits(value: Any) -> Json | None:
    if value is None:
        return None
    if not isinstance(value, Mapping) or set(value) != set(LIMIT_KEYS):
        raise AutonomyError(f"limits are null or exactly {', '.join(LIMIT_KEYS)} (the Founder's, A485)")
    for key in LIMIT_KEYS:
        if type(value[key]) is not int or not 0 <= value[key] <= 10000:
            raise AutonomyError(f"{key} is a whole number of basis points from 0 to 10000")
    return {key: value[key] for key in LIMIT_KEYS}


def validate_plan(plan: Any, *, registry: Registry | None = None) -> Json:
    keys = {"schema", "label", "key", "status", "source", "limits", "points"}
    if not isinstance(plan, Mapping) or set(plan) != keys:
        raise AutonomyError(f"a plan is exactly {sorted(keys)}")
    if plan["schema"] != SCHEMA or plan["label"] != "SYNTHETIC":
        raise AutonomyError("not an autonomy plan of this benchmark")
    if plan["key"] != CONFIG_KEY or plan["status"] != STATUS:
        raise AutonomyError(f"the config key is {CONFIG_KEY} and its status is {STATUS} until the operator mode-setting route exists and its field names are known (TRU-21; BO1, 28 Dec 2026)")
    if plan["source"] not in SOURCES:
        raise AutonomyError(f"source is one of {SOURCES}")
    points = plan["points"]
    if not isinstance(points, list) or not points:
        raise AutonomyError("a plan has at least one point")
    seen_ids: set[str] = set()
    seen_runs: set[str] = set()
    seen_settings: dict[Any, str] = {}
    clean: list[Json] = []
    for raw in points:
        if not isinstance(raw, Mapping) or set(raw) != _POINT_KEYS:
            raise AutonomyError(f"a point is exactly {sorted(_POINT_KEYS)}")
        point_id, run_id = raw["point_id"], raw["run_id"]
        for what, value in (("point_id", point_id), ("run_id", run_id)):
            if not isinstance(value, str) or not _ID.match(value):
                raise AutonomyError(f"{what} {value!r} is not an identifier")
        if point_id in seen_ids or run_id in seen_runs:
            raise AutonomyError("a point id or a run id appears twice")
        setting = validate_setting({"default": raw["default"], "capabilities": raw["capabilities"]}, registry=registry)
        identity = _identity(setting)
        if identity in seen_settings:
            raise AutonomyError(f"{point_id} has the same effective setting as {seen_settings[identity]}: a sweep point differs from every other")
        seen_ids.add(point_id)
        seen_runs.add(run_id)
        seen_settings[identity] = point_id
        clean.append({"point_id": point_id, "run_id": run_id, **setting})
    return {"schema": SCHEMA, "label": "SYNTHETIC", "key": CONFIG_KEY, "status": STATUS, "source": plan["source"], "limits": _limits(plan["limits"]), "points": clean}


def ladder(capabilities: Sequence[str], *, run_prefix: str, source: str) -> Json:
    """Five uniform points, one per mode, each naming every capability. The only plan that asks for no choice of ours."""
    if not capabilities or len(set(capabilities)) != len(capabilities) or not all(isinstance(c, str) and _CAPABILITY.match(c) for c in capabilities):
        raise AutonomyError("a ladder needs at least one capability, each a capability id, none twice")
    if not isinstance(run_prefix, str) or not _PREFIX.match(run_prefix):
        raise AutonomyError("a run prefix is an identifier of at most 41 characters")
    points = [{"point_id": f"uniform_{mode.lower()}", "run_id": f"{run_prefix}_uniform_{mode.lower()}", "default": "OFF", "capabilities": dict.fromkeys(sorted(capabilities), mode)} for mode in MODES]
    return validate_plan({"schema": SCHEMA, "label": "SYNTHETIC", "key": CONFIG_KEY, "status": STATUS, "source": source, "limits": None, "points": points})


def run_config(point: Mapping[str, Any]) -> Json:
    """What a point hands the run: one key, marked PROPOSED."""
    setting = validate_setting({"default": point.get("default"), "capabilities": point.get("capabilities")})
    return {CONFIG_KEY: {"status": STATUS, **setting}}


def check_scorecards(plan: Mapping[str, Any], cards: Mapping[str, Mapping[str, Any]]) -> list[Json]:
    """The scorecards by point id must be exactly the plan's, each of its point's run. Returns the warnings: settings that gave one and the same scorecard."""
    expected = {p["point_id"]: p["run_id"] for p in plan["points"]}
    if set(cards) != set(expected):
        raise AutonomyError("there is not exactly one scorecard for each point of the plan")
    for point_id, run_id in expected.items():
        if cards[point_id].get("run_id") != run_id:
            raise AutonomyError(f"{point_id}: the scorecard is of run {cards[point_id].get('run_id')!r}, the plan's run is {run_id!r}")
    groups: dict[str, list[str]] = {}
    for point_id, card in cards.items():
        groups.setdefault(json.dumps({k: v for k, v in card.items() if k != "run_id"}, sort_keys=True), []).append(point_id)
    return sorted(({"code": "SETTING_HAD_NO_EFFECT_ON_SCORECARD", "points": sorted(ids)} for ids in groups.values() if len(ids) > 1), key=lambda w: w["points"][0])


def sweep_document(plan: Mapping[str, Any], scorecard_paths: Mapping[str, str]) -> Json:
    """The sweep file `curve` reads: parameters are labels (the profile, the default mode, how many capabilities the point names)."""
    if set(scorecard_paths) != {p["point_id"] for p in plan["points"]}:
        raise AutonomyError("there is not exactly one scorecard path for each point of the plan")
    points = [{"point_id": p["point_id"], "parameters": {"profile": p["point_id"], "default_mode": p["default"], "n_overrides": len(p["capabilities"])}, "scorecard": scorecard_paths[p["point_id"]]}
              for p in plan["points"]]
    return {"source": plan["source"], "limits": plan["limits"], "points": points}
