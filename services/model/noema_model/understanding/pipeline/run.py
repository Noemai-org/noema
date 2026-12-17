"""The fixed DAG (D3): classify, then (enumerated slots | flags | locale | screening | slot values) in parallel, then
normalise, gate, read candidates and rank.

Every step is a stateless function of its arguments; the only I/O is the harness and the candidate source it is given.
The pipeline proposes. It never decides, writes a clarification question or checks policy: when it cannot proceed it
says so in the result and stops, and a provider failure is a typed rejection at the gate, never a heuristic guess
(REQ-INT-002).
"""

import asyncio
from collections.abc import Mapping
from datetime import timedelta
from fractions import Fraction

from noema_model.harness import CallRecord, Harness, HarnessRejection
from noema_model.understanding.pipeline import steps
from noema_model.understanding.pipeline.types import (
    AmountFilter,
    CandidateQuery,
    CandidateRequestInvalid,
    CandidateScopeError,
    CandidateSource,
    CandidateSourceError,
    Filter,
    Gate,
    InputInvalidReason,
    MentionProposal,
    Normalise,
    NormalisedSlots,
    Outcome,
    PipelineConfig,
    PipelineInput,
    PipelineResult,
    Proposal,
    QuantityReading,
    ScreenStage,
    WindowReading,
)
from noema_model.platform.config import ConfigError
from noema_model.understanding.resolution import Candidate, Context, PartyMatcher, RankingConfig, Resolution, Target, rank

GATE_INPUT_INVALID = "INPUT_INVALID"
GATE_EVIDENCE_UNAVAILABLE = "DEPENDENCY_UNAVAILABLE"
GATE_OUT_OF_BOUNDS = "SCHEMA_INVALID"
GATE_TENANT_SCOPE = "TENANT_SCOPE_MISMATCH"


def _stopped(
    outcome: Outcome, calls: list[CallRecord], flags: tuple[str, ...] = (), errors: tuple[str, ...] = (),
    proposal: Proposal | None = None, normalised: NormalisedSlots | None = None,
    signals: Mapping[str, bool] | None = None, screen_not_run: tuple[ScreenStage, ...] = (),
    input_invalid: InputInvalidReason | None = None,
) -> PipelineResult:
    return PipelineResult(
        outcome=outcome, proposal=proposal, normalised=normalised, ambiguity_flags=flags, gate_errors=errors,
        query=None, resolution=None, injection_signals=signals or {}, calls=tuple(calls), screen_not_run=screen_not_run, input_invalid=input_invalid,
    )


def _rejected(rejection: HarnessRejection, calls: list[CallRecord]) -> PipelineResult:
    if rejection.call is not None:
        calls.append(rejection.call)
    return _stopped(Outcome.REJECTED_AT_GATE, calls, errors=(rejection.code,))


def _ranking_of(config: PipelineConfig) -> RankingConfig:
    """The pack's one ranking configuration. A node that searches for candidates implies it (the loader gives both or neither); its absence here is a defect, never a default (A1393)."""
    if config.ranking is None:
        raise ConfigError("the pack configures no ranking, yet a candidate search was asked for")
    return config.ranking


def _matcher_of(config: PipelineConfig) -> PartyMatcher:
    if config.matcher is None:
        raise ConfigError("the pack configures no party matcher, yet a candidate search was asked for")
    return config.matcher


def build_query(inp: PipelineInput, normalised: NormalisedSlots, resource_kind: str | None, config: PipelineConfig) -> CandidateQuery:
    """REQ-AMB-002: the time window widened by the pack tolerance, and the amount exact, or widened when uncertain."""
    tolerance = timedelta(seconds=_ranking_of(config).time_tolerance_seconds)
    filters: dict[str, Filter] = {}
    for name, reading in normalised.slots.items():  # one filter per slot the lexicon read, under the pack's own slot name
        if isinstance(reading, QuantityReading):
            delta = 0
            if reading.uncertain:
                wide = Fraction(reading.value) * _ranking_of(config).amount_tolerance_ratio
                delta = -(-wide.numerator // wide.denominator)  # rounded up, so the search is never narrower than the ramp
            filters[name] = AmountFilter(max(0, reading.value - delta), reading.value + delta, reading.unit)
        elif isinstance(reading, WindowReading):
            filters[name] = WindowReading(reading.start - tolerance, reading.end + tolerance)
        else:
            filters[name] = reading
    return CandidateQuery(
        correlation_id=inp.correlation_id,
        principal_ref=inp.principal_ref,
        tenant_id=inp.tenant_id,
        resource_kind=resource_kind,
        filters=filters,
    )


async def run_pipeline(
    inp: PipelineInput,
    config: PipelineConfig,
    harness: Harness,
    source: CandidateSource,
    normalise: Normalise,
    gate: Gate,
) -> PipelineResult:
    if inp.channel == "voice" and not inp.transcript_is_final:
        return _stopped(Outcome.REJECTED_AT_GATE, [], errors=(GATE_INPUT_INVALID,), input_invalid=InputInvalidReason.NOT_FINAL_TRANSCRIPT)  # REQ-INP-001: only final transcripts
    calls: list[CallRecord] = []

    # 1. The node.
    try:
        node_id, node_probabilities, call = await steps.classify_node(harness, config.catalogue, inp)
    except HarnessRejection as rejection:
        return _rejected(rejection, calls)
    calls.append(call)
    if node_id is None:
        return _stopped(Outcome.UNCLEAR, calls, flags=(config.intent_unclear_flag,))
    if node_id == config.catalogue.out_of_scope_node:
        return _stopped(Outcome.OUT_OF_SCOPE, calls, flags=(config.out_of_scope_flag,))
    node = config.catalogue.nodes[node_id]

    # 2. The independent steps, together. A rejection in any of them stops the turn, the screening included (A372): a screen that
    # did not run leaves no signal, and no signal must never read as 'screened and clean'.
    gathered = await asyncio.gather(
        steps.enumerated_slots(harness, config.catalogue, node, inp, config.slot_gates),
        steps.gate_slots(harness, node, inp, config.slot_gates),
        steps.propose_flags(harness, config.proposable_flags, inp, config.native_yes_threshold),
        steps.detect_locale(harness, config.locales, inp),
        steps.slot_mentions(harness, node, inp),
        steps.screen_strings(harness, {"utterance": inp.text}, inp, config.native_yes_threshold),
        return_exceptions=True,
    )
    rejections = [g for g in gathered if isinstance(g, HarnessRejection)]
    others = [g for g in gathered if isinstance(g, BaseException) and not isinstance(g, HarnessRejection)]
    if others:
        raise others[0]
    if rejections:
        # Every call that was made is accounted for, in the order the steps were started, whether or not it succeeded.
        for g in gathered:
            made = g.call if isinstance(g, HarnessRejection) else g[-1]  # type: ignore[index]
            if made is not None:
                calls.append(made)
        # A437: the utterance screen is the last of the five steps; if it is among the refusals it is named, whatever else was refused (the turn keeps the first refusal's code).
        not_run = (ScreenStage.UTTERANCE,) if isinstance(gathered[-1], HarnessRejection) else ()
        return _stopped(Outcome.REJECTED_AT_GATE, calls, errors=(rejections[0].code,), screen_not_run=not_run)
    (slot_values, slot_probs, c_slots), (gate_passed, gate_probs, gate_records, c_gate), (flags, flag_probs, c_flags), (locale, switching, locale_probs, c_locale), (
        mentions, c_mentions), (signals, c_screen) = gathered  # type: ignore[misc]
    calls.extend(c for c in (c_slots, c_gate, c_flags, c_locale, c_mentions, c_screen) if c is not None)
    slot_values, slot_probs = dict(slot_values), {**slot_probs, **gate_probs}

    # 2b. Stage 2 of a gated slot (UND-18, A603): the pick, only for the gates that passed, with no abstention. A slot whose gate did not pass is absent: doubt abstains.
    for slot in steps.gated_slots(node, config.slot_gates):
        slot_values[slot.name] = None
    if gate_passed:
        try:
            picked, pick_probs, pick_calls = await steps.pick_gated(harness, config.catalogue, node, inp, gate_passed)
        except HarnessRejection as rejection:
            return _rejected(rejection, calls)
        calls.extend(pick_calls)
        slot_values.update(picked)
        slot_probs.update(pick_probs)

    raised = set(flags)
    if steps.required_reference_gaps(node, slot_values):
        raised.add(config.intent_unclear_flag)
    probabilities: dict[str, Mapping[str, float]] = {"intent_node": node_probabilities, **slot_probs, "flags": flag_probs, "locale": locale_probs}
    proposal = Proposal(
        intent_node=node_id,
        reference_slots=slot_values,
        mentions=mentions,
        ambiguity_flags=tuple(sorted(raised)),
        locale=locale,
        code_switching=switching,
        probabilities=probabilities,
        gates=dict(gate_records),
    )

    # 3. The deterministic lexicon, then the gate.
    normalised = normalise(inp, proposal)
    errors = gate(proposal, normalised)
    if errors:
        return _stopped(Outcome.REJECTED_AT_GATE, calls, flags=proposal.ambiguity_flags, errors=errors,
                        proposal=proposal, normalised=normalised, signals=signals)

    # 4. Candidates and ranking, for a node that resolves a resource.
    search = next((s for s in node.slots if s.candidate_search), None)
    if search is None:
        return PipelineResult(Outcome.PROPOSED, proposal, normalised, proposal.ambiguity_flags, (), None, None, signals, tuple(calls))
    query = build_query(inp, normalised, search.resource_kind, config)
    if query.time_window is None:
        # A535 (interim): no default window and no refusal (AGENT-16). The Evidence read needs a window (REQ-CTX-006), so with none nothing is read and there is no resolution; the
        # proposal carries the resource slot UNRESOLVED and the time slot as the lexicon read it, and Trust asks the user (CLARIFY). NO_TRANSACTION_MATCH (REQ-AMB-002) stays for a search that ran and came back empty.
        return PipelineResult(Outcome.PROPOSED, proposal, normalised, proposal.ambiguity_flags, (), None, None, signals, tuple(calls))
    try:
        candidates = await source.fetch(query)
    except CandidateScopeError:
        return _stopped(Outcome.REJECTED_AT_GATE, calls, flags=proposal.ambiguity_flags, errors=(GATE_TENANT_SCOPE,),
                        proposal=proposal, normalised=normalised, signals=signals)
    except CandidateRequestInvalid:
        return _stopped(Outcome.REJECTED_AT_GATE, calls, flags=proposal.ambiguity_flags, errors=(GATE_INPUT_INVALID,),
                        proposal=proposal, normalised=normalised, signals=signals, input_invalid=InputInvalidReason.CANDIDATE_REQUEST_INVALID)
    except CandidateSourceError:
        return _stopped(Outcome.REJECTED_AT_GATE, calls, flags=proposal.ambiguity_flags, errors=(GATE_EVIDENCE_UNAVAILABLE,),
                        proposal=proposal, normalised=normalised, signals=signals)
    if len(candidates) > _ranking_of(config).max_raw_candidates:
        return _stopped(Outcome.REJECTED_AT_GATE, calls, flags=proposal.ambiguity_flags, errors=(GATE_OUT_OF_BOUNDS,),
                        proposal=proposal, normalised=normalised, signals=signals)

    screening = asyncio.create_task(steps.screen_strings(harness, _party_texts(candidates, config), inp, config.native_yes_threshold))
    try:
        resolution = _rank(candidates, normalised, proposal, inp, config)
    finally:
        screened: tuple[Mapping[str, bool], CallRecord | None] | BaseException = (await asyncio.gather(screening, return_exceptions=True))[0]
    if isinstance(screened, HarnessRejection):
        # The candidates' display names are enterprise text. If their screening did not run the turn is not resolved on it (A372).
        if screened.call is not None:
            calls.append(screened.call)
        return _stopped(Outcome.REJECTED_AT_GATE, calls, flags=proposal.ambiguity_flags, errors=(screened.code,),
                        proposal=proposal, normalised=normalised, signals=signals, screen_not_run=(ScreenStage.CANDIDATES,))
    if isinstance(screened, BaseException):
        raise screened
    candidate_signals, c_candidate_screen = screened
    if c_candidate_screen is not None:
        calls.append(c_candidate_screen)
    all_signals = {**signals, **{f"candidate:{k}": v for k, v in candidate_signals.items()}}

    final_flags = set(proposal.ambiguity_flags)
    state_flag = config.state_flags.get(resolution.state)
    if state_flag is not None:
        final_flags.add(state_flag)
    return PipelineResult(
        Outcome.PROPOSED, proposal, normalised, tuple(sorted(final_flags)), (), query, resolution, all_signals, tuple(calls)
    )


def _party_texts(candidates: tuple[Candidate, ...], config: PipelineConfig) -> dict[str, str]:
    """The enterprise text the pack's party feature reads, by candidate id: what is screened before it can steer a resolution (A372). No such feature, no text."""
    feature = _ranking_of(config).feature_of_kind("alias")
    if feature is None:
        return {}
    return {c.candidate_id: text for c in candidates if isinstance(text := c.fields.get(feature.field), str)}


def _expected(normalised: NormalisedSlots, config: PipelineConfig) -> dict[str, str]:
    """The value the intent expects of a candidate, for the field the pack's categorical feature reads. Absent when the request carries none."""
    feature = _ranking_of(config).feature_of_kind("categorical")
    if feature is None or normalised.expected_direction is None:
        return {}
    return {feature.field: normalised.expected_direction}


def _rank(
    candidates: tuple[Candidate, ...], normalised: NormalisedSlots, proposal: Proposal, inp: PipelineInput, config: PipelineConfig
) -> Resolution:
    target = Target(normalised.amount_minor, normalised.currency, normalised.window, normalised.counterparty_surface, _expected(normalised, config))
    context = Context(
        material_flag_present=bool(set(proposal.ambiguity_flags) & config.material_flags),
        key_slot_low_asr=inp.key_slot_low_asr,
        phonetic=inp.channel == "voice",
    )
    return rank(
        candidates, target, context, _ranking_of(config), _matcher_of(config),
        candidate_set_id=inp.candidate_set_id, candidate_set_version=inp.candidate_set_version,
    )
