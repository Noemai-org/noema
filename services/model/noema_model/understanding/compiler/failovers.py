"""The provider failovers of one compile, as data for the core's log (UND-08, A790, REQ-INT-002, PUS-04). The compile route collects them around one compile; the compiler notes the
failovers of its calls after its pipeline. They are ids and codes only, never a request, a reply or any text, and nothing in the answer depends on them (INV-02)."""

from __future__ import annotations

from collections.abc import Iterable, Iterator
from contextlib import contextmanager
from contextvars import ContextVar

from noema_model.harness import AttemptOutcome, CallRecord

MAX_FAILOVERS = 32  # the core reads at most this many; more is cut here, so one compile cannot grow its answer without bound

_FOUND: ContextVar[list[dict[str, str]] | None] = ContextVar("compile_failovers", default=None)

# The Record's three reasons of PROVIDER_FAILOVER (record-event.v3, ProviderFailoverReason): a reply that failed the schema check is REFUSED_REPLY, a provider that did not answer in time is
# TIMEOUT, and any other failure (an error, a rate limit, a version that is not the pinned one, an open breaker, a question the provider cannot take) is PROVIDER_ERROR.
_REFUSED = frozenset({AttemptOutcome.OUTPUT_MISMATCH, AttemptOutcome.OUTPUT_TRUNCATED, AttemptOutcome.OUTPUT_REFUSED})


def _reason(outcome: AttemptOutcome) -> str:
    if outcome is AttemptOutcome.TIMEOUT:
        return "TIMEOUT"
    return "REFUSED_REPLY" if outcome in _REFUSED else "PROVIDER_ERROR"


@contextmanager
def collecting() -> Iterator[list[dict[str, str]]]:
    """Collect the failovers noted in this context. Collections nest; each sees only its own."""
    found: list[dict[str, str]] = []
    token = _FOUND.set(found)
    try:
        yield found
    finally:
        _FOUND.reset(token)


def note(calls: Iterable[CallRecord]) -> None:
    """Add the failovers of the calls, in order, to the collection of this context; outside a collection nothing happens."""
    found = _FOUND.get()
    if found is None:
        return
    for call in calls:
        for f in call.failovers:
            if len(found) >= MAX_FAILOVERS:
                return
            found.append({"from_provider": f.from_provider, "to_provider": f.to_provider, "reason": _reason(f.reason)})
