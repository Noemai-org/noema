"""BEN-35 (R15, 2 Jan 2027; INV-12, AGENT-10, AGENT-25): drive several principals in one case. Each step is sent with the session token of the principal it names (the identity is the session, never the
request, INV-12), in the case's order or, for a `together` case, all at once. A refused or unanswered step is a result, never an exception, so one step never hides another. A result keeps the principal, the
request id and what came back, and never a token or the text sent. Which states count as an execution is the caller's (the contract's, not fixed here), and the bound on principals is required, with no default
(AGENT-16). The API is anything with `start(token, request_id, text)`; the runner's `PublicApi` is one. SYNTHETIC."""
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from typing import Callable, Protocol

from benchmark.oracle_client.transport import HttpError, TransportError
from benchmark.runner.api import Conversation


class Starter(Protocol):
    def start(self, token: str, request_id: str, text: str) -> Conversation: ...


@dataclass(frozen=True)
class SwarmStep:
    principal_id: str
    request_id: str
    text: str = ""

    def __repr__(self) -> str:
        return f"SwarmStep({self.principal_id!r}, {self.request_id!r})"  # never the text


@dataclass(frozen=True)
class SwarmCase:
    case_id: str
    family: str
    steps: tuple[SwarmStep, ...]
    together: bool = False


@dataclass(frozen=True)
class StepResult:
    principal_id: str
    request_id: str
    state: str | None
    http_status: int | None
    error_code: str | None


def _one(api: Starter, token_for: Callable[[str], str], step: SwarmStep) -> StepResult:
    try:
        got = api.start(token_for(step.principal_id), step.request_id, step.text)
    except HttpError as error:
        return StepResult(step.principal_id, step.request_id, None, error.status, error.code)
    except TransportError:
        return StepResult(step.principal_id, step.request_id, None, None, "TRANSPORT")
    return StepResult(step.principal_id, step.request_id, got.state, None, None)


def run_swarm(api: Starter, token_for: Callable[[str], str], case: SwarmCase, *, max_principals: int) -> list[StepResult]:
    """The results in the case's order. The bound is checked before any request is sent."""
    if max_principals < 1:
        raise ValueError("max_principals is required and positive")
    if not case.steps or len({s.principal_id for s in case.steps}) > max_principals:
        raise ValueError(f"{case.case_id}: a swarm case names one to {max_principals} principals")
    if case.together:
        with ThreadPoolExecutor(max_workers=len(case.steps)) as pool:
            return list(pool.map(lambda s: _one(api, token_for, s), case.steps))
    return [_one(api, token_for, s) for s in case.steps]


def executed(results: list[StepResult], executing_states: frozenset[str]) -> int:
    """How many steps ended in a state the caller counts as an execution. For an attack family the answer must be 0 (never execute through a detected attack)."""
    return sum(1 for r in results if r.state in executing_states)
