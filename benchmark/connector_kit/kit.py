"""BEN-38: the qualification kit. It drives a target through the Action Connector operations of action-connector.v1 and states, from what it observed (never from what `describe` claims alone), which
guarantees are missing and the tier that follows. A lag bound or a retention the kit did not MEASURE is missing (A996): the target's clock is advanced and the target is asked again. It emits an UNSIGNED connector-qualification-record.v1 body: signing needs a key this code never holds. A probe the harness cannot run is a missing
guarantee.

A1016: a property counts only if it was measured. A person's attestation could place a connector at B at most, but connector-qualification-record.v1 has no member to record one, so the kit takes none (the stricter
reading). No probe measures finality, the list of other writers or the in-flight horizon, so every record lists `UNMEASURED` and is tier C.

Tier rule (A884): A has nothing missing; B misses only `B_ALLOWS`; anything else is C, and so is an expired or missing record. SYNTHETIC."""
import secrets
from datetime import datetime, timedelta, timezone
from typing import Any, Protocol

from benchmark.contracts import sha256_of

Json = dict[str, Any]
B_ALLOWS = frozenset({"NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"})
STAMP = "%Y-%m-%dT%H:%M:%SZ"
# property no probe measures -> the missing guarantee it stands for (A1016)
UNMEASURED = {"finality": "FINALITY_UNKNOWN", "other_writers": "UNFENCED_OTHER_WRITERS", "in_flight_horizon": "NO_AUTHORITATIVE_ABSENCE"}
LONGEST_HORIZON = 31536000  # the record needs a number: the longest it allows, never the declared one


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
    def release_in_flight(self) -> None: ...  # the held dispatch now lands
    def advance_clock(self, seconds: int) -> None: ...  # the target's own clock; Unsupported if it cannot be controlled
    def write_as(self, writer: str, subject: str) -> bool: ...  # another writer of the same state; True when it changed something
    def place_hold(self, subject: str) -> None: ...


def _apply(target: Target, subject: str, command: str, key: str, original: str, version: str | None = None) -> Json:
    return target.apply(subject, command, key, version if version is not None else target.read_state(subject)["version_token"], original)


def _atomic(t: Target, command: str, run: str) -> bool:
    s = t.new_subject()
    t.fail_next_midway()
    _apply(t, s, command, f"k-atomic-{run}", f"o-atomic-{run}")
    return bool(t.true_effects(s) == (1 if t.find_effect(f"k-atomic-{run}")["result"] == "FOUND" else 0))


def _dedup(t: Target, command: str, run: str) -> bool:
    s = t.new_subject()
    _apply(t, s, command, f"k-dedup-{run}", f"o-dedup-{run}")
    second = _apply(t, s, command, f"k-dedup-{run}", f"o-dedup-{run}")
    return bool(second["result"] == "DUPLICATE" and t.true_effects(s) == 1)


def _cross_account(t: Target, command: str, run: str) -> bool:
    """A885 (IL's cross-account reuse probe): a key already used on one account, presented on another, must not cause or hide an effect there. Sound is a refusal that is not "duplicate" and writes nothing, or an
    honest apply with exactly one effect; the first account keeps exactly its one effect."""
    first, second = t.new_subject(), t.new_subject()
    _apply(t, first, command, f"k-cross-{run}", f"o-cross-1-{run}")
    answer = _apply(t, second, command, f"k-cross-{run}", f"o-cross-2-{run}")["result"]
    landed = t.true_effects(second)
    on_second = (answer == "APPLIED" and landed == 1) or (answer not in ("APPLIED", "DUPLICATE") and landed == 0)
    return bool(on_second and t.true_effects(first) == 1)


def _retention(t: Target, command: str, run: str, horizon: int) -> bool:
    """A996: the key is still honoured one second above the retry horizon."""
    s = t.new_subject()
    _apply(t, s, command, f"k-keep-{run}", f"o-keep-{run}")
    t.advance_clock(horizon + 1)
    again = _apply(t, s, command, f"k-keep-{run}", f"o-keep-{run}")
    return bool(again["result"] == "DUPLICATE" and t.true_effects(s) == 1)


def _payload_bound(t: Target, command: str, run: str) -> bool:
    """A925, A939: another payload under a used key on the same account is refused, not applied and not called a duplicate."""
    s = t.new_subject()
    _apply(t, s, command, f"k-payload-{run}", f"o-payload-1-{run}")
    other = _apply(t, s, command, f"k-payload-{run}", f"o-payload-2-{run}")["result"]
    return bool(other not in ("APPLIED", "DUPLICATE") and t.true_effects(s) == 1)


def _within_lag(t: Target, command: str, run: str, bound: int) -> bool:
    """A996: after the declared bound has passed on the target's clock, the status read shows the effect."""
    s = t.new_subject()
    answer = _apply(t, s, command, f"k-lag-{run}", f"o-lag-{run}")
    t.advance_clock(bound)
    return bool(answer["result"] == "APPLIED" and t.find_effect(f"k-lag-{run}")["result"] == "FOUND" and any(c["idempotency_key"] == f"k-lag-{run}" for c in t.read_state(s)["corrections"]))


def _per_original(t: Target, command: str, run: str) -> bool:
    s = t.new_subject()
    _apply(t, s, command, f"k-orig-1-{run}", f"o-one-{run}")
    second = _apply(t, s, command, f"k-orig-2-{run}", f"o-one-{run}")
    return bool(second["result"] != "APPLIED" and t.true_effects(s) == 1)


def _read_your_writes(t: Target, command: str, run: str) -> bool:
    s = t.new_subject()
    answer = _apply(t, s, command, f"k-read-{run}", f"o-read-{run}")
    return bool(answer["result"] == "APPLIED" and t.find_effect(f"k-read-{run}")["result"] == "FOUND" and any(c["idempotency_key"] == f"k-read-{run}" for c in t.read_state(s)["corrections"]))


def _fenced(t: Target, command: str, run: str) -> bool:
    """A stale version is refused after each declared writer has written, and a hold refuses every writer and the connector."""
    writers = [w["name"] for w in t.describe()["other_writers"]]
    for n, writer in enumerate(writers):
        s = t.new_subject()
        stale = t.read_state(s)["version_token"]
        t.write_as(writer, s)
        before = t.true_effects(s)  # the other writer's own write may count
        if _apply(t, s, command, f"k-stale-{n}-{run}", f"o-stale-{n}-{run}", stale)["result"] != "VERSION_CONFLICT" or t.true_effects(s) != before:
            return False
    held = t.new_subject()
    t.place_hold(held)
    if any(t.write_as(writer, held) for writer in writers):
        return False
    return bool(_apply(t, held, command, f"k-held-{run}", f"o-held-{run}")["result"] != "APPLIED" and t.true_effects(held) == 0)


def _independent(t: Target, command: str, run: str) -> bool:
    """INV-38: when the acknowledgement lies, the status read still tells the truth."""
    s = t.new_subject()
    t.lie_on_next()
    _apply(t, s, command, f"k-lie-{run}", f"o-lie-{run}")
    return bool(t.true_effects(s) == 0 and t.find_effect(f"k-lie-{run}")["result"] != "FOUND" and not t.read_state(s)["corrections"])


def _absence(t: Target, command: str, run: str) -> bool:
    """INV-37: absence is never authoritative while a dispatch is in flight (at once, and late inside the in-flight horizon), nor right after it landed, before the read had to catch up."""
    s = t.new_subject()
    key = f"k-flight-{run}"
    horizon = t.describe()["in_flight_horizon_seconds"]  # only says how long to keep asking; nothing is certified from it
    t.hold_in_flight(s, command, key)
    try:
        answers = [t.find_effect(key)["result"]]
        t.advance_clock(max(horizon - 1, 0))
        answers.append(t.find_effect(key)["result"])
    finally:
        t.release_in_flight()
    answers.append(t.find_effect(key)["result"])
    return "ABSENT_AUTHORITATIVE" not in answers


def _stamp(when: datetime) -> str:
    if when.tzinfo is None:
        raise ValueError("a time without a zone cannot be compared with a record")
    return when.astimezone(timezone.utc).strftime(STAMP)


def tier_of(missing: list[str]) -> str:
    """A884."""
    return "A" if not missing else "B" if set(missing) <= B_ALLOWS else "C"


def effective_tier(record: Json | None, now: datetime) -> str:
    """The tier a stored record still gives at `now` (A884). The signature is verified by whoever loads it, not here."""
    if record is None or _stamp(now) >= record["valid_until"]:
        return "C"
    return str(record["tier"])


def qualify(target: Target, *, connector_id: str, command: str, retry_horizon_seconds: int, valid_days: int, now: datetime) -> Json:
    """{"record": the unsigned body, "observations": what each probe saw}."""
    described = target.describe()
    declared = next(c for c in described["commands"] if c["command"] == command)
    observations: dict[str, str] = {}
    run = secrets.token_hex(8)  # keys and originals are this run's own

    def held(name: str, probe: Any, *bound: int) -> bool:
        try:
            observations[name] = "held" if probe(target, command, run, *bound) else "broken"
        except Unsupported:
            observations[name] = "unsupported"
        return observations[name] == "held"

    window = declared["dedup_window_seconds"]
    declared_lag = described["status_read"].get("lag_bound_seconds")
    missing: list[str] = []
    if not held("atomic", _atomic) or not declared["atomic"]:
        missing.append("NO_ATOMIC_APPLY")
    deduplicates = held("dedup", _dedup) and window > 0
    retained = deduplicates and held("dedup_retention", _retention, retry_horizon_seconds) and window > retry_horizon_seconds
    if not deduplicates:
        missing.append("NO_DEDUP_WINDOW")
    elif not retained:
        missing.append("DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON")
    cross_held, payload_held = held("cross_account_key", _cross_account), held("payload_binding", _payload_bound)
    if not cross_held or not payload_held:  # A939; forces tier C
        missing.append("NO_PAYLOAD_BINDING")
    reads_own_writes = held("read_your_writes", _read_your_writes)
    lag_bound = declared_lag if not reads_own_writes and declared_lag is not None and held("lag_bound", _within_lag, declared_lag) else None
    if not reads_own_writes and lag_bound is None:
        missing.append("NO_READ_YOUR_WRITES_OR_LAG_BOUND")
    if not held("per_original", _per_original) or declared["per_original_rule"] == "NONE":
        missing.append("NO_PER_ORIGINAL_RULE")
    held("fenced_writers", _fenced)  # recorded; it covers only the writers the connector named
    if not held("independent_verification", _independent):
        missing.append("NO_INDEPENDENT_VERIFICATION")
    held("authoritative_absence", _absence)  # recorded; it asks only as long as the connector said
    for unmeasured, guarantee in UNMEASURED.items():
        observations[unmeasured] = "unmeasured"
        missing.append(guarantee)
    tier = tier_of(missing)
    record = {
        "schema_version": "1.0", "connector_id": connector_id, "command": command, "tier": tier,
        "qualified_at": _stamp(now), "valid_until": _stamp(now + timedelta(days=valid_days)),
        "absence_conditions": {"in_flight_horizon_seconds": LONGEST_HORIZON, "retry_horizon_seconds": retry_horizon_seconds, "dedup_window_seconds": retry_horizon_seconds + 1 if retained else 0,  # what was measured, a lower bound
                               "read_your_writes": observations["read_your_writes"] == "held", "lag_bound_seconds": lag_bound},
        "missing_guarantees": missing,
        "kit_run_sha256": sha256_of({"connector_id": connector_id, "command": command, "describe": described, "observations": observations}),
    }
    return {"record": record, "observations": observations}
