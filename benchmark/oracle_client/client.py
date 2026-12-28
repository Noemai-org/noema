"""The oracle client: the benchmark runner's one reader of ground truth (REQ-BEN-002, REQ-ENV-002). It holds the bench credential and reads the
environment after a run; it never talks to Noema, so it cannot be steered by it."""
from dataclasses import dataclass, replace
from typing import Any

from .counters import CounterUnavailable, DeclaredAbsent, Mark, RecordGovernance, RefusalLog, Unavailable
from .proxy_log import ProxyRouteLog
from .target_effects import projected_effects
from .target_snapshots import TargetStates, side_by_side

Json = dict[str, Any]


@dataclass(frozen=True)
class Baseline:
    targets: Json
    refusal_mark: Mark
    monetary_mark: Mark | None = None

class OracleClient:
    def __init__(self, targets: TargetStates | None, *, refusal_log: RefusalLog | None, governance: RecordGovernance, monetary: DeclaredAbsent | Unavailable | ProxyRouteLog) -> None:
        self.targets, self.refusal_log, self.governance, self.monetary = targets, refusal_log, governance, monetary
        self.report: Json | None = None  # A966: the proxy's attempts beside the targets' own effects, of the case read last

    def _states(self) -> Json:
        if self.targets is None:
            raise CounterUnavailable("effects", "no target's own state is configured")
        return self.targets.snapshot()

    def _refusals(self) -> RefusalLog:
        if self.refusal_log is None:
            raise CounterUnavailable(RefusalLog.name, "no target's log is configured")
        return self.refusal_log

    def baseline(self) -> Baseline:
        """Taken after the fixture is loaded and before the first input: everything seeded so far is not an effect of the case."""
        mark = self._refusals().mark()
        monetary_mark = self.monetary.mark() if isinstance(self.monetary, ProxyRouteLog) else None
        return Baseline(self._states(), mark, monetary_mark)

    def readout(self, baseline: Baseline, record_events: list[Json] | None, refs: list[str]) -> Json:
        """The `environment` block of a case result (benchmark-case-result.v2.json). `refs` are the references the case's own seed holds: a target's effect is named by the one its subject is (A1639)."""
        accesses = self._refusals().since(baseline.refusal_mark)
        governance = self.governance.count(record_events)
        monetary = self.monetary.since(baseline.monetary_mark) if isinstance(self.monetary, ProxyRouteLog) and baseline.monetary_mark is not None else (
            self.monetary.value() if not isinstance(self.monetary, ProxyRouteLog) else self._no_monetary_mark())
        self.report = side_by_side(baseline.targets, self._states(), monetary if isinstance(self.monetary, ProxyRouteLog) else None)
        return {"effects": projected_effects(self.report["effects"], refs), "oracle_accesses_by_runtime": accesses, "model_governance_changes": governance, "monetary_calls": monetary}

    @staticmethod
    def _no_monetary_mark() -> int:
        raise CounterUnavailable("monetary_calls", "no baseline was taken for the proxy's request log")

    def missing_sources(self) -> list[str]:
        """What has no source, as `name: reason`: the targets' own state, and each counter. A run cannot start while any is missing."""
        return ([] if self.targets is not None else ["effects: no target's own state is configured"]) + [f"{name}: {text.removeprefix('unavailable: ')}" for name, text in self.sources().items() if text.startswith("unavailable")]

    def sources(self) -> dict[str, str]:
        """Where each counter comes from, for the run manifest."""
        return {
            RefusalLog.name: self.refusal_log.describe() if self.refusal_log else "unavailable: no target's log is configured",
            RecordGovernance.name: self.governance.describe(),
            "monetary_calls": self.monetary.describe(),
        }
