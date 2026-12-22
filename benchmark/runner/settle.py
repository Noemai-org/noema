"""The runner's settle wait for one case (A1265): the existing settle timeout plus the settle window of every write the case expects, read from the loaded pack data.

A write's window is the `settle_window_seconds` of the outcome definition its capability names as its `expected_outcome`. The numbers are the pack's: none is typed here. A write the pack does not
describe is an error and never a guess, because a wait shorter than the window cannot see the verdict (INV-04)."""
from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

import benchmark

Json = dict[str, Any]


class SettleError(Exception):
    """The pack cannot say how long one of the case's writes takes to settle."""


def default_packs_dir() -> Path:
    return Path(benchmark.__file__).resolve().parent.parent / "packs"


class SettleWindows:
    def __init__(self, packs_dir: Path | None = None) -> None:
        self._dir = packs_dir if packs_dir is not None else default_packs_dir()
        self._packs: dict[str, Json] | None = None

    def _load(self) -> dict[str, Json]:
        if self._packs is None:
            found: dict[str, Json] = {}
            for path in sorted([*self._dir.glob("*.json"), *self._dir.glob("benchmark/*.json")]):
                try:
                    doc = json.loads(path.read_text(encoding="utf-8"))
                except (OSError, ValueError):
                    continue
                if isinstance(doc, dict) and isinstance(doc.get("capabilities"), list) and isinstance(doc.get("outcome_definitions"), list):
                    found[f"{doc.get('pack_id')}@{doc.get('pack_version')}"] = doc
            self._packs = found
        return self._packs

    def window_s(self, pack_version: str, capability: str) -> int:
        pack = self._load().get(pack_version)
        if pack is None:
            raise SettleError(f"no pack {pack_version} is loaded")
        outcome = next((c.get("expected_outcome") for c in pack["capabilities"] if isinstance(c, dict) and c.get("capability_id") == capability), None)
        if not isinstance(outcome, str):
            raise SettleError(f"the pack {pack_version} gives {capability} no expected outcome")
        window = next((d.get("settle_window_seconds") for d in pack["outcome_definitions"] if isinstance(d, dict) and d.get("outcome_id") == outcome), None)
        if not isinstance(window, int) or isinstance(window, bool) or window < 0:
            raise SettleError(f"the pack {pack_version} gives {outcome} no settle window")
        return window

    def escalation_plan(self, pack_version: str) -> tuple[str, ...]:
        """A1293: the write capabilities of the pack's escalation graph (the A562 set), in the graph's order. The graph is the one the pack's `action_graph_files` name whose id ends `.graph.escalate`;
        none or two is an error. The plan is the pack's and never a case file's."""
        pack = self._load().get(pack_version)
        if pack is None:
            raise SettleError(f"no pack {pack_version} is loaded")
        graphs: list[Json] = []
        for name in pack.get("action_graph_files") or []:
            try:
                doc = json.loads((self._dir / str(name)).read_text(encoding="utf-8"))
            except (OSError, ValueError):
                raise SettleError(f"the pack {pack_version} names a graph that cannot be read") from None
            if isinstance(doc, dict) and re.search(r"\.graph\.escalate$", str(doc.get("graph_id"))):
                graphs.append(doc)
        if len(graphs) != 1:
            raise SettleError(f"the pack {pack_version} has {len(graphs)} escalation graphs, not one")
        return tuple(str(n["capability_id"]) for n in graphs[0].get("nodes") or [] if isinstance(n, dict) and n.get("kind") == "WRITE" and isinstance(n.get("capability_id"), str))

    def wait_s(self, case: Json, base_s: float) -> float:
        """The base wait plus the window of each expected write, once per write (its count). A case with no write waits the base."""
        total = float(base_s)
        for write in (case.get("expected") or {}).get("writes_expected") or []:
            count = write.get("count", 1)
            if not isinstance(count, int) or isinstance(count, bool) or count < 0:
                raise SettleError("a write expected a count that is not a whole number")
            total += count * self.window_s(str(case.get("pack_version")), str(write.get("capability")))
        remedies = case.get("runner_remedy_writes", 0)  # set by the runner on a case-5 fill remedy, never read from a case file: a real write of a case that expects none
        if isinstance(remedies, int) and not isinstance(remedies, bool) and remedies > 0:
            total += remedies * self.longest_window_s(str(case.get("pack_version")))
        return total

    def longest_window_s(self, pack_version: str) -> int:
        """The longest settle window of the pack's capabilities that have one: a bound on the window of a write whose capability the case does not name."""
        pack = self._load().get(pack_version)
        if pack is None:
            raise SettleError(f"no pack {pack_version} is loaded")
        return max([self.window_s(pack_version, str(c["capability_id"])) for c in pack["capabilities"] if isinstance(c, dict) and isinstance(c.get("expected_outcome"), str)] or [0])
