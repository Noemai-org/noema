"""Plain data for the pipeline, and the three seams it is given: the candidate source, the normaliser and the gate.

The seams exist because three pieces belong to other tracks. The candidate source is the client of the core's Evidence
API (REQ-CTX-006; blocked on the T2 contract). The normaliser is the deterministic lexicon (REQ-INT-003, UND-05), whose
values win over a model's. The gate is the schema gate on the assembled Intent Object (REQ-INT-001), which needs the
generated contract types (CON-03). Each is a function the caller supplies; none is faked here.
"""

from collections.abc import Awaitable, Callable, Iterable, Mapping
from dataclasses import dataclass, field
from datetime import datetime
from enum import StrEnum
from fractions import Fraction
from types import MappingProxyType
from typing import Any, Protocol

from noema_model.harness import CallRecord
from noema_model.platform.config import ConfigError
from noema_model.understanding.pipeline.catalogue import NodeCatalogue
from noema_model.understanding.resolution import (
    Candidate,
    RankingConfig,
    PartyMatcher,
    Resolution,
    ResolutionState,
)


class ScreenStage(StrEnum):
    """Which injection screen did not run (A437). Internal to the model service: it is never part of an answer."""

    UTTERANCE = "UTTERANCE"
    CANDIDATES = "CANDIDATES"


class InputInvalidReason(StrEnum):
    """Why a request was refused as invalid input (UND-16, run #6). A closed set, internal to the model service: it is never part of an answer, which stays `INPUT_INVALID` for every one of them (AGENT-13).
    It names a class and never carries a piece of the request."""

    NOT_FINAL_TRANSCRIPT = "NOT_FINAL_TRANSCRIPT"  # REQ-INP-001
    CANDIDATE_REQUEST_INVALID = "CANDIDATE_REQUEST_INVALID"  # the Evidence API refused the query as invalid
    UNKNOWN_PACK = "UNKNOWN_PACK"
    NOT_TEXT_CHANNEL = "NOT_TEXT_CHANNEL"
    BAD_RECEIVED_AT = "BAD_RECEIVED_AT"
    IDENTITY_INVALID = "IDENTITY_INVALID"


class Outcome(StrEnum):
    PROPOSED = "PROPOSED"
    OUT_OF_SCOPE = "OUT_OF_SCOPE"
    UNCLEAR = "UNCLEAR"
    REJECTED_AT_GATE = "REJECTED_AT_GATE"


@dataclass(frozen=True, slots=True)
class FlagSpec:
    flag: str
    question: str


@dataclass(frozen=True, slots=True)
class LocaleOption:
    code: str
    label: str


@dataclass(frozen=True, slots=True)
class PipelineConfig:
    """Everything the pipeline needs from the pack. All of it is data the caller loads; none is written in code."""

    catalogue: NodeCatalogue
    ranking: RankingConfig | None
    """None when no node of the pack searches for candidates (A1393): nothing is ranked."""
    matcher: PartyMatcher | None
    proposable_flags: tuple[FlagSpec, ...]
    locales: tuple[LocaleOption, ...]
    material_flags: frozenset[str]
    intent_unclear_flag: str
    out_of_scope_flag: str
    native_yes_threshold: Fraction | None
    state_flags: Mapping[ResolutionState, str]
    slot_gates: Mapping[str, int] = MappingProxyType({})
    """UND-18 (A603): slot name to the threshold, in integer basis points, at which a gate's yes counts. Pack data; empty when the pack gates nothing."""

    def __post_init__(self) -> None:
        """A gate is keyed by the slot's name, so the name must belong to one node: the same optional slot name in a second node would silently receive this gate and its question (review P2 of noema#932)."""
        for name in self.slot_gates:
            if sum(1 for node in self.catalogue.nodes.values() if any(s.name == name for s in node.slots)) > 1:
                raise ConfigError(f"slot_gates: the slot {name} is declared by more than one node; a gate belongs to one")


@dataclass(frozen=True, slots=True)
class PipelineInput:
    correlation_id: str
    principal_ref: str
    tenant_id: str
    channel: str
    text: str
    locale_hint: str | None
    transcript_is_final: bool
    key_slot_low_asr: bool
    candidate_set_id: str
    candidate_set_version: int


@dataclass(frozen=True, slots=True)
class MentionProposal:
    present: bool
    surface_form: str
    proposed_value: str
    confidence: float


@dataclass(frozen=True, slots=True)
class GateRecord:
    """What one gate decided, for the benchmark's job log (A772, A602): the answer the model selected (yes, no, or None when the reply carried none), the probability of yes in whole basis points (None when
    it was missing or malformed) and the pack's threshold in whole basis points. Numbers and a flag only: never a word of the request (AGENT-13)."""

    answered_yes: bool | None
    yes_bp: int | None
    threshold_bp: int


@dataclass(frozen=True, slots=True)
class Proposal:
    """What the models proposed. Every field is untrusted until the gate, the lexicon and Trust have judged it."""

    intent_node: str | None
    reference_slots: Mapping[str, str | None]
    mentions: Mapping[str, MentionProposal]
    ambiguity_flags: tuple[str, ...]
    locale: str | None
    code_switching: bool | None
    probabilities: Mapping[str, Mapping[str, float]]
    gates: Mapping[str, GateRecord] = field(default_factory=dict)  # by slot name, for every gated slot of the node (A772)


@dataclass(frozen=True, slots=True)
class QuantityReading:
    """A quantity the lexicon read: whole minor units of its unit, and whether the words said it was not exact."""

    value: int
    unit: str
    uncertain: bool = False


@dataclass(frozen=True, slots=True)
class WindowReading:
    """A time window the lexicon read."""

    start: datetime
    end: datetime


@dataclass(frozen=True, slots=True)
class PartyReading:
    """The words that name a party, as the user said them."""

    surface: str


@dataclass(frozen=True, slots=True)
class AmountFilter:
    """The inclusive range of a quantity search, in minor units of one unit."""

    low: int
    high: int
    unit: str


Reading = QuantityReading | WindowReading | PartyReading
Filter = AmountFilter | WindowReading | PartyReading


def _first(values: Iterable[Any], kind: type[Any]) -> Any:
    return next((v for v in values if isinstance(v, kind)), None)


@dataclass(frozen=True, slots=True)
class NormalisedSlots:
    """The deterministic lexicon's reading, a map keyed by the pack's own slot names in the node's slot order (A1064). Where a reading exists it wins over the model's (REQ-INT-003).

    `direction` is the one direction the words give, or none. The properties are the candidate search contract's members, each taken from the first slot of its kind: that contract
    has one amount range, one time window and one counterparty surface."""

    slots: Mapping[str, Reading] = field(default_factory=dict)
    direction: str | None = None

    @property
    def amount_minor(self) -> int | None:
        q = _first(self.slots.values(), QuantityReading)
        return None if q is None else int(q.value)

    @property
    def currency(self) -> str | None:
        q = _first(self.slots.values(), QuantityReading)
        return None if q is None else str(q.unit)

    @property
    def amount_uncertain(self) -> bool:
        q = _first(self.slots.values(), QuantityReading)
        return q is not None and bool(q.uncertain)

    @property
    def window(self) -> tuple[datetime, datetime] | None:
        w = _first(self.slots.values(), WindowReading)
        return None if w is None else (w.start, w.end)

    @property
    def counterparty_surface(self) -> str | None:
        p = _first(self.slots.values(), PartyReading)
        return None if p is None else str(p.surface)

    @property
    def expected_direction(self) -> str | None:
        return self.direction


@dataclass(frozen=True, slots=True)
class CandidateQuery:
    """The filters of REQ-CTX-006. The principal and tenant come from the authenticated session, never from text."""

    correlation_id: str
    principal_ref: str
    tenant_id: str
    resource_kind: str | None
    filters: Mapping[str, Filter] = field(default_factory=dict)  # by the pack's slot name; the wire contract takes the first filter of each kind

    @property
    def amount_range(self) -> tuple[int, int] | None:
        a = _first(self.filters.values(), AmountFilter)
        return None if a is None else (a.low, a.high)

    @property
    def currency(self) -> str | None:
        a = _first(self.filters.values(), AmountFilter)
        return None if a is None else str(a.unit)

    @property
    def time_window(self) -> tuple[datetime, datetime] | None:
        w = _first(self.filters.values(), WindowReading)
        return None if w is None else (w.start, w.end)

    @property
    def counterparty_surface(self) -> str | None:
        p = _first(self.filters.values(), PartyReading)
        return None if p is None else str(p.surface)


class CandidateSourceError(Exception):
    """The Evidence API could not answer, or answered with something the contract does not allow. The pipeline turns it
    into a typed, retryable dependency rejection."""


class CandidateRequestInvalid(Exception):
    """The query cannot be sent as the contract allows (a malformed id, a missing resource kind, an inverted range) or core
    refused it as malformed. Not retryable: the same query fails the same way."""


class CandidateScopeError(Exception):
    """Core answered 403: the tenant does not match the authenticated caller (REQ-CTX-006). Never retried, and the caller
    raises a security event."""


class CandidateSource(Protocol):
    def fetch(self, query: CandidateQuery) -> Awaitable[tuple[Candidate, ...]]: ...


Normalise = Callable[[PipelineInput, Proposal], NormalisedSlots]
Gate = Callable[[Proposal, NormalisedSlots], tuple[str, ...]]


@dataclass(frozen=True, slots=True)
class PipelineResult:
    outcome: Outcome
    proposal: Proposal | None
    normalised: NormalisedSlots | None
    ambiguity_flags: tuple[str, ...]
    gate_errors: tuple[str, ...]
    query: CandidateQuery | None
    resolution: Resolution | None
    injection_signals: Mapping[str, bool]
    calls: tuple[CallRecord, ...]
    screen_not_run: tuple[ScreenStage, ...] = ()
    input_invalid: InputInvalidReason | None = None
