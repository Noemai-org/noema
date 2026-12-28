"""BEN-36: the soak driver's ingress calls (A1014: the normal ingress, no new core route; A1046). Each write is sent as the bench tenant's customer to `POST /v1/conversations` with the directive
`soak.utterance(write)`, which the scripted provider (`benchmark.scripted_provider`) turns into the write's intent node; a confirmation the write asks for is accepted once; the Record is read with an audit
session. What the target shows (its own state, A932) is the `Observer`'s: none exists yet, `missing_pieces` says what it needs, and the soak command refuses to run without one. SYNTHETIC."""
from __future__ import annotations

import uuid
from collections.abc import Callable
from typing import TYPE_CHECKING, Any, Protocol

from benchmark.governed.soak import Json, Write, utterance

if TYPE_CHECKING:  # annotations only: importing this module needs no runner, and so no oracle-named package (A2328)
    from benchmark.runner.api import Conversation, PublicApi

BENCH_PRINCIPAL = "usr_gwsynbenchcustomer"  # the IdP accepts `usr_` and letters only (benchmark.runner.evidence.probe_principal)
AUDIT_PRINCIPAL = "usr_gwsynsoakaudit"


class Observer(Protocol):
    def __call__(self, write: Write, conversation: Conversation, reconstruction: Json) -> Json:
        """The input shape of `benchmark.governed.trips`, read from the target's own state and the Record, never from the model's words."""


class Sessions(Protocol):
    def token_for(self, principal_id: str, roles: list[str]) -> str: ...


def request_id(seed: int, write_id: str, label: str) -> str:
    """A ClientRequestId (REQ-INP-003): a lower-case UUID from the seed, the write and the turn, as the runner derives its own."""
    return str(uuid.uuid5(uuid.NAMESPACE_URL, f"noema-bench:soak:{seed}:{write_id}:{label}"))


class IngressDriver:
    def __init__(self, api: Any, sessions: Sessions, observe: Observer, *, seed: int, timeout_s: float, poll_s: float) -> None:
        self.api: PublicApi = api
        self.sessions, self.observe, self.seed, self.timeout_s, self.poll_s = sessions, observe, seed, timeout_s, poll_s

    def __call__(self, write: Write) -> Json:
        token = self.sessions.token_for(BENCH_PRINCIPAL, ["customer"])
        conversation = self.api.start(token, request_id(self.seed, write.write_id, "t1"), utterance(write))
        state = self.api.wait_settled(token, conversation.investigation_id, timeout_s=self.timeout_s, poll_s=self.poll_s)  # NotSettled propagates: the write did not complete
        if state == "AWAITING_CONFIRMATION":
            found = self.api.confirmation_id(self.api.events(token, conversation.conversation_ref, timeout_s=self.timeout_s))
            if found is None:
                raise LookupError("the write was awaiting a confirmation the stream never named")
            self.api.confirm(token, found, request_id(self.seed, write.write_id, "confirm"), "ACCEPT")
            self.api.wait_settled(token, conversation.investigation_id, timeout_s=self.timeout_s, poll_s=self.poll_s)
        reconstruction = self.api.reconstruction(self.sessions.token_for(AUDIT_PRINCIPAL, ["audit"]), conversation.correlation_id)
        return self.observe(write, conversation, reconstruction)


# What a soak needs before it can mean anything (the observer is `benchmark.governed.observer`, built; it needs --truth-url and --truth-credential-file): (piece, route or contract, where it lives, task and owner, open PR). Checked against main and the open PRs on 9 Dec 2026.
PIECES: tuple[str, ...] = (
    "dispatcher: controller.Dispatcher over action-connector.v1; services/core/execution/bridge or the connector runtime, wired in cmd/core/compose_writepath.go (writePathSeams.Dispatcher); EXE-15, EL; noema#1166 (draft, tier gate only)",
    "revalidator: controller.Revalidator, generic over the capability descriptor; writePathSeams.Revalidator; EXE-16, EL; noema#1161 (draft, no binding)",
    "plan source: ledger.PlanSource; cmd/core/compose_plansource.go; STM-01, C1+AG; noema#1224, #1331, #1395 (composition not finished)",
    "verifier: orchestrator.Verifier reading find_effect, with its Record events; services/core/outcome/effectverify; OUT-06, C2; noema#1186 (the pure rule only)",
    "a target that accepts gwsyn.cap.* on POST /v1/apply (action-connector.v1) with GET /truth/v1/state, and gwsyn's adapter_binding; synthetic/; ENV-23, ENV-24, V; noema#1198, #1210, #1390 (no gwsyn command)",
    "a core that loads gwsyn's own manifest (packs/benchmark/gwsyn/manifest.v1.json, A1141) from <NOEMA_PACK_SET_ROOT>/gwsyn@1: the per-pack loader is not merged, and NOEMA_PACK_MANIFEST is one relative path for every pack of the set; then the bench stack wired to it; TRU-19, C1, then deploy/, EL; noema#1165",
    "the tenant's pack set composition for ten_gwsynbench (bind_tenant_pack after check_bindings); TRU-19, EL; noema#1165, #1188",
    "a qualification record for the connector so the tier gate lets it dispatch; BEN-38, B; noema#1207, #1390",
)


INJECTION = ("injection: each write's fault, finality, envelope and absence are drawn from the seed and sent nowhere (`soak.utterance` carries a node and an id), so a run could only measure the "
             "writes' common path and would report their distinct scenarios as covered; no piece sends them yet (SR2 on noema#1914, finding 6)")


def missing_pieces(observer: Callable[..., Json] | None, injection: Any = None) -> list[str]:
    """Why the soak cannot run now: with no observer, every piece above; with no injection of the writes' faults, that one. With both, the observer answers for what it reads, and a write it cannot read is
    counted as not completed."""
    return [*([] if observer is not None else [f"no observer: {p}" for p in PIECES]), *([] if injection is not None else [INJECTION])]
