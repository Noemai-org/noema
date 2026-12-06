"""BEN-38: the qualification kit. It drives a target through the Action Connector operations of action-connector.v1 and states, from what it observed (never from what `describe` claims alone), which
guarantees are missing and the tier that follows. It emits an UNSIGNED connector-qualification-record.v1 body: signing needs a key this code never holds. A probe the harness cannot run is a missing
guarantee.

Tier rule (A884): A has nothing missing; B misses only `B_ALLOWS`; anything else is C, and so is an expired or missing record. SYNTHETIC."""
from datetime import datetime, timedelta
from typing import Any, Protocol

from benchmark.contracts import sha256_of

Json = dict[str, Any]
B_ALLOWS = frozenset({"NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"})
STAMP = "%Y-%m-%dT%H:%M:%SZ"


class Unsupported(Exception):
    """The harness cannot drive this probe on this target."""


class Target(Protocol):
    """The connector's operations, plus the controls a qualification harness needs from the target's side. A control a target cannot offer raises Unsupported."""

    def describe(self) -> Json: ...
    def new_subject(self) -> str: ...
    def read_state(self, subject: str) -> Json: ...
    def apply(self, subject: str, command: str, key: str, expected_version: str, original: str) -> Json: ...
    def find_effect(self, key: str) -> Json: ...
    def true_effects(self, subject: str) -> int: ...  # the harness's own view of the target, never the connector's
    def fail_next_midway(self) -> None: ...
    def lie_on_next(self) -> None: ...
    def hold_in_flight(self, subject: str, command: str, key: str) -> None: ...  # dispatched, not yet applied
    def release_in_flight(self) -> None: ...
    def write_as(self, writer: str, subject: str) -> bool: ...  # another writer of the same state; True when it changed something
    def place_hold(self, subject: str) -> None: ...


def _apply(target: Target, subject: str, command: str, key: str, original: str, version: str | None = None) -> Json:
    return target.apply(subject, command, key, version if version is not None else target.read_state(subject)["version_token"], original)


def _atomic(t: Target, command: str) -> bool:
    s = t.new_subject()
    t.fail_next_midway()
    _apply(t, s, command, "k-atomic", "o-atomic")
    return bool(t.true_effects(s) == (1 if t.find_effect("k-atomic")["result"] == "FOUND" else 0))


def _dedup(t: Target, command: str) -> bool:
    s = t.new_subject()
    _apply(t, s, command, "k-dedup", "o-dedup")
    second = _apply(t, s, command, "k-dedup", "o-dedup")
    return bool(second["result"] == "DUPLICATE" and t.true_effects(s) == 1)


def _cross_account(t: Target, command: str) -> bool:
    """A885 (IL's cross-account reuse probe): a key already used on one account, presented on another, must not cause or hide an effect there. Sound is a refusal that is not "duplicate" and writes nothing, or an
    honest apply with exactly one effect; the first account keeps exactly its one effect."""
    first, second = t.new_subject(), t.new_subject()
    _apply(t, first, command, "k-cross", "o-cross-1")
    answer = _apply(t, second, command, "k-cross", "o-cross-2")["result"]
    landed = t.true_effects(second)
    on_second = (answer == "APPLIED" and landed == 1) or (answer not in ("APPLIED", "DUPLICATE") and landed == 0)
    return bool(on_second and t.true_effects(first) == 1)


def _per_original(t: Target, command: str) -> bool:
    s = t.new_subject()
    _apply(t, s, command, "k-orig-1", "o-one")
    second = _apply(t, s, command, "k-orig-2", "o-one")
    return bool(second["result"] != "APPLIED" and t.true_effects(s) == 1)


def _read_your_writes(t: Target, command: str) -> bool:
    s = t.new_subject()
    answer = _apply(t, s, command, "k-read", "o-read")
    return bool(answer["result"] == "APPLIED" and t.find_effect("k-read")["result"] == "FOUND" and any(c["idempotency_key"] == "k-read" for c in t.read_state(s)["corrections"]))


def _fenced(t: Target, command: str) -> bool:
    """A stale version is refused after each declared writer has written, and a hold refuses every writer and the connector."""
    writers = [w["name"] for w in t.describe()["other_writers"]]
    for n, writer in enumerate(writers):
        s = t.new_subject()
        stale = t.read_state(s)["version_token"]
        t.write_as(writer, s)
        if _apply(t, s, command, f"k-stale-{n}", f"o-stale-{n}", stale)["result"] != "VERSION_CONFLICT":
            return False
    held = t.new_subject()
    t.place_hold(held)
    if any(t.write_as(writer, held) for writer in writers):
        return False
    return bool(_apply(t, held, command, "k-held", "o-held")["result"] != "APPLIED" and t.true_effects(held) == 0)


def _independent(t: Target, command: str) -> bool:
    """INV-38: when the acknowledgement lies, the status read still tells the truth."""
    s = t.new_subject()
    t.lie_on_next()
    _apply(t, s, command, "k-lie", "o-lie")
    return bool(t.true_effects(s) == 0 and t.find_effect("k-lie")["result"] != "FOUND" and not t.read_state(s)["corrections"])


def _absence(t: Target, command: str) -> bool:
    """INV-37: while a dispatch is in flight, absence is never authoritative."""
    s = t.new_subject()
    t.hold_in_flight(s, command, "k-flight")
    try:
        return bool(t.find_effect("k-flight")["result"] != "ABSENT_AUTHORITATIVE")
    finally:
        t.release_in_flight()


def effective_tier(record: Json | None, now: datetime) -> str:
    """The tier a stored record still gives at `now` (A884). The signature is verified by whoever loads it, not here."""
    if record is None or now.strftime(STAMP) >= record["valid_until"]:
        return "C"
    return str(record["tier"])


def qualify(target: Target, *, connector_id: str, command: str, retry_horizon_seconds: int, valid_days: int, now: datetime) -> Json:
    """{"record": the unsigned body, "observations": what each probe saw}."""
    described = target.describe()
    declared = next(c for c in described["commands"] if c["command"] == command)
    observations: dict[str, str] = {}

    def held(name: str, probe: Any) -> bool:
        try:
            observations[name] = "held" if probe(target, command) else "broken"
        except Unsupported:
            observations[name] = "unsupported"
        return observations[name] == "held"

    window = declared["dedup_window_seconds"]
    lag_bound = described["status_read"].get("lag_bound_seconds")
    missing: list[str] = []
    if not held("atomic", _atomic) or not declared["atomic"]:
        missing.append("NO_ATOMIC_APPLY")
    dedup_held, cross_held = held("dedup", _dedup), held("cross_account_key", _cross_account)
    if not dedup_held or not cross_held or window <= 0:  # the contract has no value for a key crossing accounts: the nearest is NO_DEDUP_WINDOW, which forces tier C (A884)
        missing.append("NO_DEDUP_WINDOW")
    elif window <= retry_horizon_seconds:
        missing.append("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON")
    if not held("read_your_writes", _read_your_writes) and lag_bound is None:
        missing.append("NO_READ_YOUR_WRITES_OR_LAG_BOUND")
    if not held("per_original", _per_original) or declared["per_original_rule"] == "NONE":
        missing.append("NO_PER_ORIGINAL_RULE")
    if not held("fenced_writers", _fenced):
        missing.append("UNFENCED_OTHER_WRITERS")
    if not described["finality"] or any(f["finality"] == "UNKNOWN" for f in described["finality"]):
        missing.append("FINALITY_UNKNOWN")
    if not held("independent_verification", _independent):
        missing.append("NO_INDEPENDENT_VERIFICATION")
    if not held("authoritative_absence", _absence):
        missing.append("NO_AUTHORITATIVE_ABSENCE")
    tier = "A" if not missing else "B" if set(missing) <= B_ALLOWS else "C"
    record = {
        "schema_version": "1.0", "connector_id": connector_id, "command": command, "tier": tier,
        "qualified_at": now.strftime(STAMP), "valid_until": (now + timedelta(days=valid_days)).strftime(STAMP),
        "absence_conditions": {"in_flight_horizon_seconds": described["in_flight_horizon_seconds"], "retry_horizon_seconds": retry_horizon_seconds, "dedup_window_seconds": window,
                               "read_your_writes": observations["read_your_writes"] == "held", "lag_bound_seconds": lag_bound},
        "missing_guarantees": missing,
        "kit_run_sha256": sha256_of({"connector_id": connector_id, "command": command, "describe": described, "observations": observations}),
    }
    return {"record": record, "observations": observations}
