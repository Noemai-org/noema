"""TST-02 (REQ-TST-005; A1485): split a named suite into the cases the runner can drive and the cases it cannot, and compare the second set with a committed list.

The runner makes a case with an event or fault it cannot drive an ERROR, never a pass (benchmark/runner/support.py). A per-PR smoke therefore selects only the drivable cases, and the
cases left out are a named debt (`smoke_blocked.json`). The comparison is two-way so the debt cannot drift: a case that newly cannot be driven, a listed case that became drivable and a
changed reason all fail. The environment is the one the G1 stack gives the runner: no webhook sender and no policy publisher. Generated layer only (INV-22)."""
import json
from pathlib import Path
from typing import Any

from benchmark.runner.suite import load_suite
from benchmark.runner.support import reasons_for

Json = dict[str, Any]


def split(suite_root: Path, ids: list[str]) -> tuple[list[str], dict[str, list[str]]]:
    by_id = {lc.case["case_id"]: lc for lc in load_suite(suite_root).cases}
    runnable: list[str] = []
    blocked: dict[str, list[str]] = {}
    for case_id in ids:
        reasons = sorted(reasons_for(by_id[case_id], webhooks=False, policy=False))
        if reasons:
            blocked[case_id] = reasons
        else:
            runnable.append(case_id)
    return runnable, blocked


def drift(found: dict[str, list[str]], listed: dict[str, list[str]]) -> list[str]:
    problems = [f"{c}: cannot be driven now ({'; '.join(r)}) and is not listed in the blocked file" for c, r in sorted(found.items()) if c not in listed]
    problems += [f"{c}: listed as blocked but the runner can drive it now" for c in sorted(listed) if c not in found]
    problems += [f"{c}: the reasons changed (listed: {'; '.join(listed[c])}; now: {'; '.join(r)})" for c, r in sorted(found.items()) if c in listed and listed[c] != r]
    return problems


def load_blocked(path: Path) -> dict[str, list[str]]:
    data: Json = json.loads(path.read_text(encoding="utf-8"))
    return {str(k): sorted(v) for k, v in data["blocked"].items()}
