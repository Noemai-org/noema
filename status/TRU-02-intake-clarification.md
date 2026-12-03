# Session 2026-12-01 · TRU-02 · A803 items 2 to 5, A795 (C1, interim, relayed): an intake CLARIFY is recorded early with its facts

## Session summary
- What changed (noema#1128, stacked on #1120; it also carries #1114's two commits, the migration 0045, so the real-database tests have the early-key CHECK): `trust/intake` records the CLARIFY the evaluation accepted (`recordClarify`, after `EvaluateBound`, as `recordEscalate` does), with the facts of its question: the round (one plus the CLARIFICATION_REQUESTED events of the intent and slot, refused above `ceilings.MaxClarificationRounds`, never clamped), the slot (the first required slot of the intent's declared order, `AdmittedIntent.SlotOrder`, that is not resolved), the expiry (the pack's, added to the evaluation's one clock reading) and, for OPTIONS and ATTRIBUTE only, the candidate set (`TargetCandidates.SetID`) and its version (one plus the earlier CANDIDATES_RESOLVED events of the intent). A new optional `Service.Clarifications` (`ClarificationFacts`: `Asked`, `SetVersion`, `Expiry`) gives them; nil keeps the old behaviour (a CLARIFY returned, not recorded). `trust/recorder` and the Recorder's adapter treat a CLARIFY with an incomplete basis as an early decision (keyed by the turn and the principal, the basis null) and the adapter passes its clarification facts on. `trustport.ClarifyHistory` reads the two counts through `record_read_chain_t` as the tenant's own login (no new login, no migration of mine).
- Why: A803 items 2 to 5 (A795, A786): `RecordRequest.Clarification` had no builder.
- Risks, and how they are contained: every fact that cannot be got (history unreadable, no declared slot order, no set, a version or expiry below one, no turn, a Record that fails or answers what a CLARIFY cannot be) ends in UNKNOWN INTERNAL_ERROR with nothing written. The facts port is optional, so no deployment changes until the composition sets it. `ClarifyHistory` reads the whole chain of the tenant (as the freeze row does; DEBT-60).
- Tests added (REQ-AMB-004, REQ-AMB-006, REQ-TRU-001; INV-12, INV-16, INV-21, EC-E16): `trust/intake/clarify_record_test.go` (eight), `trust/recorder/early_clarify_test.go` (three, real Record), `orchestrator/portadapters/trust/recorder_early_clarify_test.go` (five, two on the real Record) and `clarify_history_internal_test.go` (three). Regression cases: the red at `451adbad7`. Debt entries: none. Conflicts raised: none (the set id form is a question below).
- Hand mutants (A738), each caught: the round without its plus one; the ceiling test off by one; the slot taken alphabetically; a set version not incremented; the slot ignored in the count; a SLOT question given a set.
- The real-database tests need pgsodium, which the local database does not have: CI is their first run.

## Not built (named, with what each needs)
- The composition (`cmd/core`) does not set `Service.Clarifications`: it needs the pack's required members for the question's expiry (A803 item 1, the sibling contracts PR) and the tenant's Record reader.
- The Candidates adapter does not record CANDIDATES_RESOLVED or set `TargetCandidates.SetID` (EL, #1059). A803 item 2 says the set id is "the event's own id"; `common.v1` CandidateSetId is `cns_...` and a Record event id is `evt_...`. This code takes the CANDIDATES_RESOLVED event's object reference as the set id. The Architect is asked to confirm the form.
- T7 does not produce a SLOT CLARIFY (a missing slot with no candidates); it needs the pack slot's `question_key` (AMB-04, #1045, #1069). A SLOT CLARIFY returned by a step is recorded without a set.
- `AdmittedIntent.SlotOrder` is not filled by the intents adapter yet.
- A material flag with every slot resolved has no slot to ask about: refused (UNKNOWN), not guessed.

## Pre-work for the next agent
- Exact next step: set `Clarifications` in `cmd/core/wire_trust.go` with `trustport.NewClarifyHistory` over the tenant's Record reader and the pack's expiry, once the pack members and #1059 land; fill `SlotOrder` in `intents.go`.
- Files to read first: `trust/intake/clarify_record.go`, `orchestrator/portadapters/trust/clarify_history.go`.
- Do not touch: the migration 0045 (#1114's).

# Session 2026-12-01 21:35 WAT · TRU-02 (A803 item 1, A808: the question expiry reads the pack's accessor)

## Session summary
- What changed (PR link: #1128): `intake.LimitsExpiry` answers `ClarificationFacts.Expiry` from the tenant's trust limits through a consumer-side `ExpiryLimits` (the accessor `ClarificationExpiryMS`, merged in #1127). A missing lookup, a missing limits, an accessor error, or a value that is not positive is an error and no duration (fail closed, INV-16); no number is held here (AGENT-16).
- Tests added (REQ-AMB-006; INV-16): `ports_clarify_limits_test.go`. Hand mutants: 3 run (zero accepted, seconds for milliseconds, a lookup error ignored): all killed.
- Open question (Architect): the port has no mode, so every question gets the clarification expiry (72 hours). A803 item 1 may mean the options expiry (10 minutes) for an OPTIONS or ATTRIBUTE question.
- Risks, debt, conflicts: none new.

## Pre-work for the next agent
- Exact next step: the composition builds `ClarificationFacts` (the two Record reads and `LimitsExpiry`) per tenant in `cmd/core`, over the verified pack's limits.
