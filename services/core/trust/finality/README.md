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

## Limits (slice 3; REQ-TRU-014, REQ-TRU-015, REQ-TRU-012; A873)

`Limits` is the set of figures a governed write is held to, filled by the caller from the verified pack (Founder data with an owner and a version; nothing here is a default, AGENT-16): the approval threshold and its validity, the step-up age, the remedies and the value a principal may use in a day, and the value a tenant may use in a day. The zero `Limits` is not a set of limits; a missing or non-positive member is `ErrLimits` and admits nothing.

| Function | What it does |
|---|---|
| `Admit(limits, usage, remedy)` | Allowed unless a daily limit would be passed (`RATE_LIMITED`); `Confirm` is true strictly above the approval threshold. A limit is inclusive. Another currency, a remedy that is not positive or a negative usage is a typed error and admits nothing. No sum is formed, so a usage near the top of `int64` cannot wrap. |
| `ApprovalDeadline(requested)` | The request time plus the pack's validity; the zero time for limits that are not a whole set. |
| `StepUpFresh(at, now)` | True only for a step-up that happened, is not in the future and is no older than the pack's age. |

Usage is read in the spend transaction by the caller (a later slice); this package reads nothing and holds no clock.

**Not here (later slices of TRU-17):** the meter's database row and `0052_exposure_meter.sql`, the update in the spend transaction, `EXPOSURE_RECORDED`, the pack fields that declare the envelope (`pack.v2`, CON-10), the wiring into `trust/decide`, and the CONFIRM bound to the approval packet (CON-12). Reason codes other than `FINALITY_NOT_ESTABLISHED` are the caller's (PERD §32.2). Values (windows, envelopes) are Founder data in the pack (FD-18), never here.

Tests: `go test ./trust/finality/`.
