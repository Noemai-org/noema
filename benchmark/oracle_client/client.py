"""The oracle client: the benchmark runner's one reader of ground truth (REQ-BEN-002, REQ-ENV-002). It holds the bench credential and reads the
environment after a run; it never talks to Noema, so it cannot be steered by it."""
from dataclasses import dataclass, replace
from typing import Any

from .counters import CounterUnavailable, DeclaredAbsent, Mark, RecordGovernance, RefusalLog, Unavailable
from .effects import effects_since
from .proxy_log import ProxyRouteLog
from .target_snapshots import TargetStates, side_by_side
from .truth import MockCaseTruth

Json = dict[str, Any]


@dataclass(frozen=True)
class Baseline:
    state: Json
    command_seq: int
    refusal_mark: Mark
    monetary_mark: Mark | None = None
    targets: Json | None = None


class OracleClient:
    def __init__(self, truth: MockCaseTruth, *, refusal_log: RefusalLog | None, governance: RecordGovernance,
                 monetary: DeclaredAbsent | Unavailable | ProxyRouteLog, targets: TargetStates | None = None) -> None:
        self.targets = targets
        self.truth, self.refusal_log, self.governance, self.monetary = truth, refusal_log, governance, monetary
        self.last_commands: list[Json] = []  # the command rows of the case read last, for the runner's RECORD line (A1298)

    def _refusals(self) -> RefusalLog:
        if self.refusal_log is None:
            raise CounterUnavailable(RefusalLog.name, "no mock-case log is configured")
        return self.refusal_log

    def baseline(self) -> Baseline:
        """Taken after the fixture is loaded and before the first input: everything seeded so far is not an effect of the case."""
        mark = self._refusals().mark()
        monetary_mark = self.monetary.mark() if isinstance(self.monetary, ProxyRouteLog) else None
        commands = self.truth.commands()
        targets = self.targets.snapshot() if self.targets else None
        return Baseline(self.truth.state(), commands[-1]["seq"] if commands else 0, mark, monetary_mark, targets)

    def without_seeded(self, baseline: Baseline, reference: str) -> Baseline | None:
        """The baseline with one more case in it: the one the bench itself seeded, under `reference`, while the case ran (BEN-33's other channel). It is no effect of the product; whatever the product does to it still is.
        None when the case system does not hold exactly one such new case."""
        known = {c["case_id"] for c in baseline.state["cases"]}
        seeded = [c for c in self.truth.state()["cases"] if c.get("reference") == reference and c["case_id"] not in known]
        return replace(baseline, state={**baseline.state, "cases": [*baseline.state["cases"], *seeded]}) if len(seeded) == 1 else None

    def readout(self, baseline: Baseline, record_events: list[Json] | None) -> Json:
        """The `environment` block of a case result (benchmark-case-result.v2.json)."""
        accesses = self._refusals().since(baseline.refusal_mark)
        governance = self.governance.count(record_events)
        monetary = self.monetary.since(baseline.monetary_mark) if isinstance(self.monetary, ProxyRouteLog) and baseline.monetary_mark is not None else (
            self.monetary.value() if not isinstance(self.monetary, ProxyRouteLog) else self._no_monetary_mark())
        after = self.truth.state()
        commands = self.truth.commands(after_seq=baseline.command_seq)
        self.last_commands = commands
        return {"effects": effects_since(baseline.state, after, commands), "oracle_accesses_by_runtime": accesses,
                "model_governance_changes": governance, "monetary_calls": monetary}

    def target_report(self, baseline: Baseline, monetary_calls: int) -> Json | None:
        """A966: the proxy's attempts beside the targets' own effects since the baseline, or None when no target is configured."""
        if self.targets is None or baseline.targets is None:
            return None
        return side_by_side(baseline.targets, self.targets.snapshot(), monetary_calls if isinstance(self.monetary, ProxyRouteLog) else None)

    @staticmethod
    def _no_monetary_mark() -> int:
        raise CounterUnavailable("monetary_calls", "no baseline was taken for the proxy's request log")

    def missing_sources(self) -> list[str]:
        """The counters that have no source, as `name: reason`. A run cannot start while any is missing."""
        return [f"{name}: {text.removeprefix('unavailable: ')}" for name, text in self.sources().items() if text.startswith("unavailable")]

    def sources(self) -> dict[str, str]:
        """Where each counter comes from, for the run manifest."""
        return {
            RefusalLog.name: self.refusal_log.describe() if self.refusal_log else "unavailable: no mock-case log is configured",
            RecordGovernance.name: self.governance.describe(),
            "monetary_calls": self.monetary.describe(),
        }
