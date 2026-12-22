"""BEN-03 (A966; A903, A932): the runner reads each target's own state at a case's start and at its end, and reports the proxy's attempts beside the target's effects. A mismatch is reported, never reconciled.

A state that cannot be read, or has no effects list, is unavailable and never empty. The counting is `target_effects.py` (ENV-21). Mocks only (`GET /truth/v1/state`, each with its own bench credential read from a
file); Fineract's snapshot needs the list of accounts a case touches, which the runner does not have. Generated layer only; no oracle expectation or held-out data is read (INV-22)."""
import re
from pathlib import Path
from typing import Any

from benchmark.oracle_client.counters import CounterUnavailable
from benchmark.oracle_client.proxy_log import CLIENT_UPDATES
from benchmark.oracle_client.target_effects import effects_between, mock_snapshot
from benchmark.oracle_client.transport import HttpError, JsonClient, TransportError, read_secret

Json = dict[str, Any]
ROUTE = "/truth/v1/state"
NAME = "target_effects"
MOCKS = ("mock-ledger", "mock-customer", "mock-record", "mock-switch", "mock-destination")
_TENANT = re.compile(r"^ten_[a-z0-9]{1,40}$")


def split_target(name: str) -> tuple[str, str | None]:
    """A1480: `mock-ledger` is a target; `mock-ledger@ten_beta` is the same kind of target as that tenant's own (a reference target serves one tenant). Anything else is a ValueError."""
    base, sep, tenant = name.partition("@")
    if base not in MOCKS or (sep and not _TENANT.fullmatch(tenant)):
        raise ValueError("a target is one of the mocks, optionally followed by @ and a tenant id")
    return base, (tenant if sep else None)


# A target whose `apply` is a client update (A932): its effects are listed, and are not monetary effects.
_NOT_MONETARY = frozenset(target for target, operation in CLIENT_UPDATES if operation == "apply")


class TargetStates:
    def __init__(self, targets: dict[str, tuple[str, Path]], *, timeout: float = 10.0) -> None:
        self._clients = {name: JsonClient(url, token=read_secret(credential), timeout=timeout) for name, (url, credential) in targets.items()}

    def snapshot(self) -> Json:
        out: Json = {}
        for name, client in self._clients.items():
            try:
                body, _ = client.request("GET", ROUTE)
                if "effects" not in body or not isinstance(body["effects"], (list, type(None))):
                    raise CounterUnavailable(NAME, f"{name}'s state has no effects list")
                out[name] = mock_snapshot(body)
            except (HttpError, TransportError) as error:
                raise CounterUnavailable(NAME, f"{name}'s state cannot be read: {error}") from None
            except (KeyError, TypeError):
                raise CounterUnavailable(NAME, f"{name}'s state has an effect row that cannot be read") from None
        return out


def side_by_side(before: Json, after: Json, attempts: int | None) -> Json:
    """`attempts` is the proxy's count, or None when there is no proxy log; then nothing is compared."""
    effects = effects_between(before, after)
    monetary = sum(e["count"] for e in effects if e["target"] not in _NOT_MONETARY)
    return {"attempts": attempts, "effects": effects, "monetary_effects": monetary, "mismatch": None if attempts is None else attempts != monetary}
