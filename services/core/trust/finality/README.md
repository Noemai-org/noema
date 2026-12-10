# trust/finality

The decision table of Trust over the effect-state lattice, finality and the exposure meter (TRU-17 slice 1). **Implements** REQ-TRU-014 (SoT INV-32, INV-31, INV-20; AGENT-16). Pure: no clock, no database, no pack word.

**Magnitude and unit (PCK-07; A1069 = D3).** Finality and exposure are a bounded magnitude (`Magnitude{Value, Unit}`: an integer and a unit string the pack declares). A currency's minor unit is one kind of unit; items, hours and seats are others. The table and the limits compare units for equality and nothing else, and the meter is keyed by (tenant, unit) in the database (`0063_exposure_unit.sql`). No threshold, margin, limit or window changes with the rename. Examples: `Magnitude{Value: 200, Unit: "tst.unit.items"}` against a `Meter{Unit: "tst.unit.items", ...}` fits; against a meter of another unit it escalates.

| Lattice state | Result of `Decide` |
|---|---|
| `CONTRADICTORY` | ESCALATE and contain |
| `EFFECT_PENDING`, `CORRECTION_PENDING`, `EFFECT_UNKNOWN`, `ORDER_UNCERTAIN` | WAIT with a watch |
| `INSUFFICIENT_EVIDENCE` | WAIT with a watch (my reading: REQ-TRU-014 does not list it; the unmapped classification fails closed and the deadline of the watch escalates it) |
| `EFFECT_CONFIRMED`, `CORRECTION_CONFIRMED` | REJECT |
| `EFFECT_ABSENT_CONFIRMED`, final absence (`IRREVOCABLE`, or `REVOCABLE_WITHIN` with the authoritative read dated after the window closed), no envelope declared | ELIGIBLE, nothing reserved (A912 (a), FINALITY-01) |
| `EFFECT_ABSENT_CONFIRMED`, an envelope declared, readable, same unit, room | ELIGIBLE, the remedy amount reserved, whatever the finality (A893; A912 (b): a read inside the window is eligible on room alone) |
| `EFFECT_ABSENT_CONFIRMED`, an envelope declared and no room (full, unreadable, another unit) | ESCALATE, nothing reserved; `FINALITY_NOT_ESTABLISHED` when absence is not final either, no reason code from the table when it is (FINALITY-03) |
| `EFFECT_ABSENT_CONFIRMED`, no envelope declared and absence not final, or an undeclared finality | ESCALATE `FINALITY_NOT_ESTABLISHED` (FINALITY-02) |
| any other state | ESCALATE (fail closed) |

Elapsed time alone is never finality, and the table reads no clock: `Input` carries `EffectAt` (where the declared window starts) and `ReadAt` (the date of the authoritative read that recorded the absence), and the read is final only when it is dated strictly **after** `EffectAt + window` (A912 (a)). Absence is required on both grounds. The disposition is not yet a decision outcome: the caller maps it, and the policy and approval threshold apply after.

## Limits (slice 3; REQ-TRU-014, REQ-TRU-015, REQ-TRU-012; A873)

`Limits` is the set of figures a governed write is held to, filled by the caller from the verified pack (Founder data with an owner and a version; nothing here is a default, AGENT-16): the approval threshold and its validity, the step-up age, the remedies and the magnitude a principal may use in a day, and the magnitude a tenant may use in a day, all in one unit. The zero `Limits` is not a set of limits; a missing or non-positive member is `ErrLimits` and admits nothing.

| Function | What it does |
|---|---|
| `Admit(limits, usage, remedy)` | Allowed unless a daily limit would be passed (`RATE_LIMITED`); `Confirm` is true strictly above the approval threshold. A limit is inclusive. Another unit (`ErrUnit`), a remedy that is not positive or a negative usage (`ErrMagnitude`) is a typed error and admits nothing. No sum is formed, so a usage near the top of `int64` cannot wrap. |
| `ApprovalDeadline(requested)` | The request time plus the pack's validity; the zero time for limits that are not a whole set. |
| `StepUpFresh(at, now)` | True only for a step-up that happened, is not in the future and is no older than the pack's age. |

Usage is read in the spend transaction by the caller (a later slice); this package reads nothing and holds no clock.

**Not here (later slices of TRU-17):** the meter's database row and `0052_exposure_meter.sql`, the update in the spend transaction, `EXPOSURE_RECORDED`, the pack fields that declare the envelope (`pack.v2`, CON-10), the wiring into `trust/decide`, and the CONFIRM bound to the approval packet (CON-12). Reason codes other than `FINALITY_NOT_ESTABLISHED` are the caller's (PERD §32.2). Values (windows, envelopes) are Founder data in the pack (FD-18), never here.

`ParseLimits` reads the pack's governed-write limits file; the file's own member names (`amount_minor`, `currency`) meet the package's `Value` and `Unit` in one type, `magnitudeDoc`, and the file's declared unit is still a three-capital code (a unit that is not one needs a new version of that file, which is a pack change).

Tests: `go test ./trust/finality/`.
