# record/replay

**What it does.** Replays past decisions, read-only, and reports whether the policy stage still ends the way the Record says it did. Task REC-11 (N7, OD-P-154). Updated 2 Dec 2026.

**REQs.** REQ-AUD-005 (replay), SoT INV-21 (deterministic and replayable), INV-03, INV-12, INV-16, INV-17.

**How it works.**
- A `Source` (read-only) gives a `Recorded` decision: its outcome, reason codes, composite policy version, sealed snapshot ID and the policy queries its T11 asked (one per capability).
- `Replayer.Replay` runs those queries through the real `intake.Policies` adapter, combines the answers with `intake.CombinePolicies` (the stage's own function, A306) and turns the result into the stage outcome (`REJECT`, `ESCALATE`, `CONFIRM`, `WAIT`, or `CONTINUE` for a PERMIT, where a later step decides). It compares the stage outcome, the reason codes and the composite policy version with the record and returns `SAME`, `DIFFERENT` (with each field that differs), `NOT_REPLAYABLE` (with a note) or `UNKNOWN` (the policy stage could not be evaluated, whatever the Record says, so a failed baseline is never `SAME` and never "not replayable"; counted in `Report.Unknown` and `Report.Failed`). `NOT_REPLAYABLE` is only for a decision with no policy stage by design (no snapshot, no policy query, a clarification). `NOT_REPLAYABLE` and `UNKNOWN` are never a pass. In a set replay a row is `Changed` when the candidate's verdict is `DIFFERENT` or its policy stage differs from the pinned policies' stage, so a candidate that loosens a refusal is reported.
- `ReplaySet` replays a set against the pinned policies and against a candidate and reports, per decision, whether the candidate's stage ends differently from the record.
- `NewCandidatePolicies` loads a candidate pack from bytes into the same adapter with an in-memory publication history: the candidate is the only version, published at time 1, and nothing is written to the publication store.

**What it does not do.**
- It does not re-derive steps T1 to T10 and T12 to T15 (the clocks, the plan, the authority, the budget). A decision that a later step refused replays as `CONTINUE` from the policy stage and is `SAME` when the record's outcome is a refusal that the policy did not make (the note says so). That is the limit of a policy replay.
- It has no production `Source`, `Admissions` or `FactSource`: the Record does not hold the intent version, the node or the capability set T11 was asked about, and the admission time and the facts have no production implementation yet (`status/TRU-adapters-policies-clocks.md`). The tests supply them, as the adapter's own tests do.
- It writes nothing, appends nothing and publishes nothing: no write port exists, and `readonly_test.go` fails if a writer is imported.

**Tests.** `cd services/core && go test -race -count=1 ./record/replay ./trust/intake`. No database is needed.

**Scope for the POC (A839).** Replay stays at the policy stage. Any report or bundle that quotes it states "replay covers the policy stage only" (REC-15's incident bundle does). Input for REC-15: `status/REC-11-replay.md`.

**The replay count.** A set report says how many decisions it replayed and how many failed: `Replayed` (the pinned and the candidate replays both reached a policy stage), `Failed` (either evaluation failed; the same decisions as `Unknown`) and `NotReplayable` (no policy stage by design). `Replayed + Failed + NotReplayable` is the number of rows. **A recorded query must name the recorded snapshot**: a source that answers a query of another snapshot (or none) is refused with `ErrInput`, so a replay never evaluates different evidence than the decision had.
