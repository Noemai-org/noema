# UND-08 · provider outage

Updated 2026-11-28. All data is SYNTHETIC. Owner: C2 (plan row UND-08; order A777 to A783, "Start G2", relayed; the committed record names no detail, so the plan row, PERD REQ-INT-002, PUS-04 and EC-E15 are the specification).

## Task card
- Task: UND-08 · REQ-INT-002 (PUS-04, EC-E15) · SoT: INV-02, INV-16, AGENT-07, AGENT-28, BD-16 · Needs: UND-03.
- Done when (plan): PUS-04 and EC-E15 pass. **Not met by this PR.**
- Allowlist: `services/core/understanding/{gate.go,interpreter/interpreter.go,interpreter/interpreter_test.go,interpreter/provider_outage_test.go}`, this file.
- Acceptance criteria for this slice: when every provider errors, times out or returns a refused reply (the model service's `PROVIDER_UNAVAILABLE` envelope), the Interpreter records `INTENT_REJECTED_AT_GATE` with the reason `PROVIDER_UNAVAILABLE` first, returns the gate's `*understanding.Rejection` (so the run ends `REJECTED_AT_GATE`, a safe "try again"), and saves nothing; any other model-service failure is unchanged.

## State
- **Built:** `understanding.ReasonProviderUnavailable`; `Interpreter.providerUnavailable`. Before this, a provider outage was a bare `CompileFailure` error: the orchestrator's run returned an error and the investigation stayed in INTERPRETING with nothing recorded. The port (`portadapters/interpreter`) already maps a `*Rejection` to `GateFailed`, so the run now ends `REJECTED_AT_GATE` with no change there.
- **One existing assertion changed (disclosed):** `TestEveryWayTheModelServiceCanFailIsClassifiedAndNothingIsRecordedOrSaved` listed `FailureProviderUnavailable` among the four classes that stay an unrecorded `CompileFailure`; REQ-INT-002 now says it is `REJECTED_AT_GATE (PROVIDER_UNAVAILABLE)`, so that class is removed from that loop and covered by the new, stricter tests. The three other classes keep their assertions.
- **Not built, and why:**
  1. `PROVIDER_FAILOVER` in the Record (PUS-04: `noema_provider_failover_total` incremented). The metric and the telemetry event exist in the model service (`harness/core.py`); the core never writes `PROVIDER_FAILOVER` to the Record, because the model service holds no Record credential (INV-29) and the compile response carries no failovers. Decision needed (AGENT-02, a contract change): an optional `failovers` member of the compile response (provider ids and `ProviderFailoverReason` only, additive v1, AGENT-15) that the core's Interpreter records. **Smallest safe default:** that member. **Invalidated by** the Architect choosing to leave the Record without the event and keep the metric only.
  2. EC-E15 end to end: a failover that reads the turn differently is a new Intent Object version (INP-01's version identity and the contradiction flag already make the version and flag a change); resolution and Trust running again, and the refusal of the old decision, confirmation or grant at its next use (E3, `INTENT_SUPERSEDED`), exist in pieces but no test runs the whole story. It needs the composition of INP-01 (EL's list, A783).
  3. A model service that cannot be reached (`UNAVAILABLE`), answers badly (`MALFORMED`) or refuses the input (`INPUT_INVALID`) is still an unrecorded error and leaves the run in INTERPRETING. REQ-INT-002 speaks only of every provider failing; the "try again" for these is a separate decision (Architect).

## Session 2026-11-28 · C2 · UND-08

### Session summary
- What changed (PR links): the provider outage path of the Interpreter (this PR).
- Why: REQ-INT-002 says the result is REJECTED_AT_GATE (PROVIDER_UNAVAILABLE), never a heuristic guess.
- Risks, and how they are contained: a new reason code in an existing recorded event (`reason_codes` is a free upper-case list; `Recorder.Rejected` already validates the shape). The Record comes first: if it cannot take the event the result is `ErrRecord`, never a "try again".
- Tests added (REQ-INT-002, INV-16): `provider_outage_test.go` (3). Red at `b55a84b89` (assertions; CI red not observed: queue). Hand mutants: 4 run (no mapping, every class mapped, Record error ignored, wrong reason), 4 killed.
- Regression cases added: none beyond the tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Architect rules item 1 (the failovers member) and item 3; then EL composes INP-01 and the EC-E15 story is run.
- Files to read first: `services/core/understanding/interpreter/interpreter.go` (`providerUnavailable`), `services/model/noema_model/harness/core.py` (failover accounting).
- Do not touch: the model service's failover order or timeouts (AGENT-28).
