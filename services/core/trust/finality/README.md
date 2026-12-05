# trust/finality

The decision table of Trust over the effect-state lattice, finality and the exposure meter (TRU-17 slice 1). **Implements** REQ-TRU-014 (SoT INV-32, INV-31, INV-20; AGENT-16). Pure: no clock, no database, no pack word.

| Lattice state | Result of `Decide` |
|---|---|
| `CONTRADICTORY` | ESCALATE and contain |
| `EFFECT_PENDING`, `CORRECTION_PENDING`, `EFFECT_UNKNOWN`, `ORDER_UNCERTAIN` | WAIT with a watch |
| `INSUFFICIENT_EVIDENCE` | WAIT with a watch (my reading: REQ-TRU-014 does not list it; the unmapped classification fails closed and the deadline of the watch escalates it) |
| `EFFECT_CONFIRMED`, `CORRECTION_CONFIRMED` | REJECT |
| `EFFECT_ABSENT_CONFIRMED`, `IRREVOCABLE` | ELIGIBLE, nothing reserved |
| `EFFECT_ABSENT_CONFIRMED`, `REVOCABLE_WITHIN`, window passed, meter readable, same currency, room | ELIGIBLE, the remedy amount reserved |
| `EFFECT_ABSENT_CONFIRMED`, anything else (undeclared, window not yet passed, no room, unreadable meter, another currency) | ESCALATE `FINALITY_NOT_ESTABLISHED` |
| any other state | ESCALATE (fail closed) |

Elapsed time alone is never finality: a revocable effect is eligible only with an envelope that has room. The window must have **passed** (`Now` strictly after `ConfirmedAt + window`). The disposition is not yet a decision outcome: the caller maps it, and the policy and approval threshold apply after.

**Not here (later slices of TRU-17):** the meter's database row and `0052_exposure_meter.sql`, the update in the spend transaction, `EXPOSURE_RECORDED`, the pack fields that declare the envelope (`pack.v2`, CON-10), the wiring into `trust/decide`, and the CONFIRM bound to the approval packet (CON-12). Reason codes other than `FINALITY_NOT_ESTABLISHED` are the caller's (PERD §32.2). Values (windows, envelopes) are Founder data in the pack (FD-18), never here.

Tests: `go test ./trust/finality/`.
