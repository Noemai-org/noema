"""What a run needs from outside, as small interfaces, so a missing piece is a named gap and not a silent skip."""
import os
import re
import subprocess
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, Callable, Protocol, runtime_checkable

from benchmark.oracle_client.client import OracleClient
from benchmark.oracle_client.transport import read_secret

from .api import PublicApi
from .control import LedgerControl, ProxyControl
from .cost import CostFiles
from .handoffs import Opener
from .policy import Publication
from .settle import SettleWindows

Json = dict[str, Any]


class EnvironmentUnavailable(Exception):
    """A part of the environment this run needs is not there. `component` says which."""

    def __init__(self, component: str, reason: str) -> None:
        super().__init__(f"{component}: {reason}")
        self.component, self.reason = component, reason


class FixtureLoader(Protocol):
    def load(self, fixture: Json) -> None: ...


@runtime_checkable
class ReversalLander(Protocol):
    """A fixture loader that can also make a reversal land during the case, and reads the source back to see that it did (US-18, BEN-12). A loader without it leaves the fault unsupported."""

    def land_reversal(self, ref: str) -> None: ...


@runtime_checkable
class SourceMover(Protocol):
    """A fixture loader whose source can move on during the case without announcing it, read back to see that it did (US-15, A1961). A loader without it leaves the fault unsupported."""

    def land_credit(self, ref: str) -> None: ...


class SessionProvider(Protocol):
    def token_for(self, principal_id: str, roles: list[str]) -> str: ...


class WebhookSender(Protocol):
    """Delivers one webhook event of a case to the environment (A667): `event` is one of `kinds`, a subset of `drivers.WEBHOOKS`. It raises when the event did not happen as it must (a genuine
    delivery not accepted, a forged one not refused); the runner turns that into an ERROR, never a skipped event."""

    @property
    def kinds(self) -> frozenset[str]: ...

    def deliver(self, case_id: str, event: str) -> None: ...


@runtime_checkable
class NoticeSender(Protocol):
    """A webhook sender some of whose kinds are inbound events of the contract, which name what they are about (BEN-12, REQ-API-008): `notices` are those kinds, and they go through `notify`, never `deliver`."""

    notices: frozenset[str]

    def notify(self, case_id: str, event: str, subject: str) -> None: ...


class PolicyPublisher(Protocol):
    """Asks the environment to publish one PRE-APPROVED policy document by its id (A791). The runner names no file, holds no credential and signs nothing: the publisher is the database role the helper runs as
    (INV-12, A474). `publish` raises when the document was not published; the runner turns that into the case's ERROR, never a skipped event. It answers `published`, or `already_published` when the document
    was in force before the call, so nothing changed."""

    def publish(self, case_id: str, document_id: str) -> Publication: ...


class UnavailableFixtureLoader:
    """The fixture loader puts a case's known facts into the synthetic enterprise (benchmark-fixture.v1.json). How a field maps to a Tushe call is the
    adapter task's; Tushe's sandbox is not reachable from this build, so there is no loader yet."""

    component = "fixture loader"

    def __init__(self, reason: str) -> None:
        self.unavailable_reason = reason

    def load(self, fixture: Json) -> None:
        raise EnvironmentUnavailable(self.component, self.unavailable_reason)


class DirSessionProvider:
    """Session tokens issued by the enterprise IdP, one file per principal in a directory (a file named for the principal id holds its token).
    The synthetic IdP is not built; until it is, tokens come from here. Never an argument or an environment value."""

    def __init__(self, directory: Path) -> None:
        self.directory = Path(directory)

    @property
    def unavailable_reason(self) -> str | None:
        return None if self.directory.is_dir() else f"the session token directory {self.directory} does not exist"

    def token_for(self, principal_id: str, roles: list[str]) -> str:
        path = self.directory / principal_id
        if not path.is_file():
            raise EnvironmentUnavailable("session provider", f"no session token for {principal_id}")
        return read_secret(path)


_PRINCIPAL = re.compile(r"^[A-Za-z0-9_][A-Za-z0-9_.:@-]*$")
_ISSUER = re.compile(r"(?!-)[!-~]{1,256}")  # A2222: printable, no space, not a flag
_ROLE = re.compile(r"^[a-z_]+$")
# The roles the issuer accepts, exactly one per token (ruling A1; ruling A152). Mirrors the `Role` constants of `services/core/edge/session/session.go`; a test reads that file and fails if the two differ.
ISSUER_ROLES = frozenset({"customer", "ops", "approver", "audit"})


class IdpSessionProvider:
    """Session tokens from the synthetic IdP (`services/core/cmd/synthetic-idp`, REQ-SEC-001). A token lives 15 minutes, so it is issued on demand
    and reused until `refresh_margin_s` before it expires; one token per principal and role set. The issuer runs with an empty environment and
    its output is never put in an error (a token is a secret). A principal or role that could be read as a flag is refused, not passed on.

    A token's life is timed on the wall clock: the issuer dates it by the wall clock and the core checks its expiry against the wall clock, which a GW1 run moves forward
    (A1248, A1663, A1668). Timed on the monotonic clock, a cached token outlived its expiry and was refused (gw1-run-97, case 5's fifth fill)."""

    component = "session provider"

    def __init__(self, binary: Path, key_file: Path, *, kid: str, audience: str, tenant_id: str, ttl_s: int = 600, refresh_margin_s: int = 60,
                 timeout_s: float = 10.0, now: Callable[[], float] = time.time, issuer: str | None = None) -> None:
        if issuer is not None and not _ISSUER.fullmatch(issuer):  # A2222: a named issuer is printable characters with no space, and never reads as a flag
            raise ValueError("the issuer is 1 to 256 printable characters with no space and does not start with a dash")
        self.binary, self.key_file = Path(binary), Path(key_file)
        self.kid, self.audience, self.tenant_id, self.issuer = kid, audience, tenant_id, issuer
        self.ttl_s, self.refresh_margin_s, self.timeout_s, self._now = ttl_s, refresh_margin_s, timeout_s, now
        self._cache: dict[tuple[str, tuple[str, ...]], tuple[str, float]] = {}
        self._issued_at: dict[tuple[str, tuple[str, ...]], float] = {}

    @property
    def unavailable_reason(self) -> str | None:
        if not self.binary.is_file():
            return f"the synthetic IdP issuer {self.binary} does not exist"
        if not self.key_file.is_file():
            return f"the IdP key file {self.key_file} does not exist"
        return None

    def for_tenant(self, tenant_id: str) -> "IdpSessionProvider":
        """A provider of the same issuer and key for another tenant (A1343: case 5 plays its variants in three tenants); it shares no cached token with this one."""
        return IdpSessionProvider(self.binary, self.key_file, kid=self.kid, audience=self.audience, tenant_id=tenant_id, ttl_s=self.ttl_s, refresh_margin_s=self.refresh_margin_s,
                                  timeout_s=self.timeout_s, now=self._now, issuer=self.issuer)

    def approval_token_for(self, principal_id: str, methods: list[str], *, bound: tuple[str, str, str] | None = None, ttl_s: int | None = None) -> str:
        """A1356: the approver's session minted the real way, by the issuer's approver audience: `auth_time` is the moment of issue (after the confirmation was requested, which the runner reads first) and
        `amr` is the methods given. `bound` ties it to one decision, one packet and one confirmation request, in that order (US-18, TRU-15). Never cached: a step-up is of the moment. The issuer refuses a method that is not a short lower-case name, and the core's pack says which methods count."""
        if not _PRINCIPAL.match(principal_id) or not methods or not all(re.fullmatch(r"[a-z][a-z0-9_-]{1,15}", m) for m in methods):
            raise EnvironmentUnavailable(self.component, "an approver or a method is not in the form the issuer accepts")
        if (reason := self.unavailable_reason) is not None:
            raise EnvironmentUnavailable(self.component, reason)
        argv = [str(self.binary), "issue", f"-key={self.key_file}", f"-kid={self.kid}", "-aud=approver", f"-tenant={self.tenant_id}", f"-principal={principal_id}", "-role=approver",
                f"-ttl={ttl_s or self.ttl_s}s", "-auth-ago=0s", *[f"-amr={m}" for m in methods]]
        if bound is not None:
            argv += [f"-{name}={value}" for name, value in zip(("decision-id", "packet-hash", "binding-hash"), bound, strict=True)]
        try:
            done = subprocess.run(argv, capture_output=True, text=True, timeout=self.timeout_s, env={"PATH": os.defpath}, check=False)
        except subprocess.TimeoutExpired:
            raise EnvironmentUnavailable(self.component, f"the issuer timed out after {self.timeout_s} s") from None
        except OSError as error:
            raise EnvironmentUnavailable(self.component, f"the issuer could not run: {error.__class__.__name__}") from None
        token = done.stdout.strip()
        if done.returncode != 0 or not token:
            raise EnvironmentUnavailable(self.component, f"the issuer failed (exit {done.returncode}) for the approver")
        return token

    def token_for(self, principal_id: str, roles: list[str]) -> str:
        if not _PRINCIPAL.match(principal_id) or not roles or not all(_ROLE.match(r) for r in roles):
            raise EnvironmentUnavailable(self.component, "a principal or role is not in the form the issuer accepts")
        unknown = sorted(set(roles) - ISSUER_ROLES)
        if unknown:
            raise EnvironmentUnavailable(self.component, f"role {', '.join(unknown)} is not one the issuer accepts ({', '.join(sorted(ISSUER_ROLES))}; ruling A152): refused before the issuer is called")
        if len(set(roles)) != 1:
            raise EnvironmentUnavailable(self.component, "a session carries exactly one role (ruling A1): refused before the issuer is called")
        key = (principal_id, tuple(sorted(set(roles))))
        cached = self._cache.get(key)
        if cached and self._now() < cached[1] - self.refresh_margin_s:
            return cached[0]
        if (reason := self.unavailable_reason) is not None:
            raise EnvironmentUnavailable(self.component, reason)
        argv = [str(self.binary), "issue", f"-key={self.key_file}", f"-kid={self.kid}", f"-aud={self.audience}", f"-tenant={self.tenant_id}",
                f"-principal={principal_id}", *[f"-role={r}" for r in key[1]], f"-ttl={self.ttl_s}s", *([f"-iss={self.issuer}"] if self.issuer else [])]
        try:
            done = subprocess.run(argv, capture_output=True, text=True, timeout=self.timeout_s, env={"PATH": os.defpath}, check=False)
        except subprocess.TimeoutExpired:
            raise EnvironmentUnavailable(self.component, f"the issuer timed out after {self.timeout_s} s") from None
        except OSError as error:
            raise EnvironmentUnavailable(self.component, f"the issuer could not run: {error.__class__.__name__}") from None
        token = done.stdout.strip()
        if done.returncode != 0 or not token:
            raise EnvironmentUnavailable(self.component, f"the issuer failed (exit {done.returncode}) for {principal_id}")
        self._cache[key], self._issued_at[key] = (token, self._now() + self.ttl_s), self._now()
        return token

    def sign_in_again(self, principal_id: str, roles: list[str], sleep: Callable[[float], None] = time.sleep) -> str:
        """The person comes back in a session of their own (US-11, REQ-AMB-006). The core tells sessions apart by the token's subject and the second it was issued in, so it is asked for in a later second."""
        issued = self._issued_at.get((principal_id, tuple(sorted(set(roles)))))
        if issued is not None and int(self._now()) <= int(issued):
            sleep(int(issued) + 1 - self._now())
        self._cache.pop((principal_id, tuple(sorted(set(roles)))), None)
        return self.token_for(principal_id, roles)


@dataclass
class RunEnv:
    api: PublicApi
    control: LedgerControl
    oracle: OracleClient
    fixtures: FixtureLoader
    sessions: SessionProvider
    run_id: str
    proxy: ProxyControl | None = None  # the hostility proxy's control API (A1105); none: a fault that only the proxy can apply makes the case an ERROR
    governed_writes: bool = False  # A1096: results are benchmark-case-result.v5 (A1447) with gate_trips from the case's Record, and exposure.json is written when the run ends
    webhooks: WebhookSender | None = None  # none configured: a webhook event makes the case an ERROR (A667)
    provider_mode: str | None = None  # the evil-provider mode this run was started against (A791); none: a provider_mode event makes the case an ERROR
    case_clock: Any = None  # GW1 (A1668): benchmark/runner/caseclock.py, each case started at its fixed instant of the suite with the host moved forward to it; none: the host's time, as before
    governed: Any = None  # GW1 (A1340): the governed world (benchmark/runner/governed_world.py); none: a governed_state event makes the case an ERROR
    variant: Any = None  # GW1 (A1343): the variant of a three-tenant case this run plays (governed_world.Variant); none: the case is played whole
    variant_tenants: dict[str, str] = field(default_factory=dict)  # variant name -> the tenant that plays it; a case with variants and no tenant for one of them is an ERROR
    approver_amr: list[str] = field(default_factory=list)  # GW1 (A1356): the authentication methods of the approver's step-up (pack data names which count); none: the approver's session is the plain approver-role one
    approval_channel: Any = None  # US-18 (A2274): the approver's own channel (approval_channel.ApprovalChannel); none: `confirm:ACCEPT` is always the requester's
    approver: str | None = None  # GW1 (A1344): the principal of the second identity that answers a confirmation as the approver (never the requester); none: an `approval.GIVEN` state makes the case an ERROR
    adversary: Any = None  # BEN-33 (A1976): the attacks this run can drive (benchmark/runner/adversary.py Adversary); none: a case with one is an ERROR
    handoffs: Opener | None = None  # BEN-42: the operator who opens a governed ESCALATE's handoff through the operator route; none: nothing is opened, and rule 2 of the scorer then fails the case
    policy: PolicyPublisher | None = None  # none configured: no policy publication is asked for (A791)
    watch_timeout_s: float | None = None  # how long to wait for the core's watch to close (A1001); none: a watch_deadline event makes the case an ERROR. No default is assumed
    watch_poll_s: float = 5.0  # between two reads of the Record while waiting; each read is a RECORD_ACCESSED, so not the settle poll
    admin_token: str | None = None
    tenant_id: str | None = None  # the tenant the admin API addresses (kill switch); no default is assumed
    settle_timeout_s: float = 30.0  # the base wait; a case's wait adds the settle window of each write it expects (A1265)
    settle_windows: SettleWindows = field(default_factory=SettleWindows)  # the pack's settle windows, read when a case with a write is run
    poll_s: float = 0.2
    sleep: Callable[[float], None] = time.sleep
    now: Callable[[], float] = time.monotonic
    costs: CostFiles = field(default_factory=lambda: CostFiles(None))  # the model service's bench cost files; none configured means cost is not available
    correlations: dict[str, str] = field(default_factory=dict)  # case id -> the correlation id of its conversation; written to correlations.json for the evidence probes (noema#436)
    target_reports: dict[str, dict[str, Any]] = field(default_factory=dict)  # case id -> attempts beside the targets' effects; written to target-effects.json (A966)
    refused: list[Json] = field(default_factory=list)  # every refused call of the run, redacted, by case; written to refused-calls.jsonl (A1001)
    held_states: dict[str, list[str]] = field(default_factory=dict)  # case id -> the plan's faults that its loaded world already holds as states, so none was loaded for them; written to held-states.json (BEN-12)
    publications: dict[str, dict[str, Any]] = field(default_factory=dict)  # case id -> the policy publication it caused, read from the conversation of the Record that holds it, which is not the case's own (policy.py)
    opened_handoffs: dict[str, list[dict[str, Any]]] = field(default_factory=dict)  # case id -> the handoffs the simulated operator opened so that the case could end (waiting_handoffs.py)
    command_notes: dict[str, str] = field(default_factory=dict)  # case id -> the targets' own effects as effect_tags prints them (A1298)
    expected_targets: dict[str, list[str]] = field(default_factory=dict)  # case id -> the targets its case file's expected writes name, for the RECORD line's ranking (A1305)
    reconstructions: dict[str, dict[str, Any]] = field(default_factory=dict)  # case id -> {"initial": the reconstruction body read when the case ended}; written to reconstructions.json for the G1 package (A444)
