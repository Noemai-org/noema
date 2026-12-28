"""Waiting for one Record event of a case (A796): the policy trigger polls the case's reconstruction until GRANT_ISSUED appears, then asks the helper to publish a document. SYNTHETIC; bench profile only.

`await_event(read, name, ...)` calls `read()` (the event types of the case's Record so far) until `name` is among them or `timeout_s` has passed on `now()`. A read that fails is "not yet", never an error: the reconstruction of
a case that is still running may not be readable yet; only the timeout ends the wait, with `TriggerTimeout`."""
from collections.abc import Callable


class TriggerTimeout(Exception):
    """The event did not appear in the Record in time."""


def await_event(read: Callable[[], list[str]], name: str, *, timeout_s: float, poll_s: float, sleep: Callable[[float], None], now: Callable[[], float]) -> None:
    deadline = now() + timeout_s
    while True:
        try:
            if name in read():
                return
        except Exception:  # noqa: BLE001 (a Record that cannot be read yet is "not yet"; the deadline decides)
            pass
        if now() >= deadline:
            raise TriggerTimeout(f"{name} did not appear in the Record within {timeout_s:g} s")
        sleep(poll_s)
