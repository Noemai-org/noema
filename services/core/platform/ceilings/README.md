# services/core/platform/ceilings

Date: 2026-12-06 · Status: built constants package with tests

## What this is for

Some limits must hold no matter what a pack says: how many options a clarification question may list, the longest digit run in a label, the bounds on two provisional Trust limits, the confirmation time-to-live ceiling and the receipt step-parameter bounds. A pack may be stricter, never looser; a looser value is refused by the step that reads it, not clamped. The constants sit here because a pack value is data and decision code may not hold numbers. Trust, Execution and `trustlimits` read them.

## Tasks and requirements

- GOV-06 – adopt the PERD 67.3 defaults as provisional – In progress, blocked=true (tasks.csv)
- No other task ID found in tasks.csv, status/ or the code for this folder; the code cites rulings A154, A205, A233, A561, A709.
- PERD: REQ-AMB-003, REQ-AMB-004, REQ-TRU-006, REQ-SEC-003. SoT: AGENT-16.

## What is done

`ceilings.go` holds `MaxClarificationOptions` (4), `MaxClarificationRounds` (2), `MaxLabelDigitRun` (4), `MinAmbiguityAbsoluteFloorBP` (7000), the AT_RISK bounds (1000 to 5000), `MaxConfirmationTTLMillis` (600000), and the receipt step-parameter bounds. `ceilings_test.go` fails if a constant differs from the contract it mirrors (clarification, masking-limits, trust-limits, execution-receipt).

## What is not done

Nothing stubbed. The values are provisional (NON-CANONICAL) until GOV-06 is adopted.

## Blockers and constraints

AGENT-16: changing a bound needs a decision record. Each constant cites the text that fixes it. "May import: nothing."

## What it needs

A founder decision to adopt the defaults (GOV-06).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/trustlimits` | enforces the AT_RISK and floor bounds on load | [trustlimits](../trustlimits/) |
| `platform/masking` | its digit-run limit must equal `MaxLabelDigitRun` | [masking](../masking/) |
| `trust/intake`, `trust/recorder`, `execution/controller`, `orchestrator/portadapters` | read the bounds | [trust](../../trust/), [execution](../../execution/), [orchestrator](../../orchestrator/) |
| Contracts | schemas the constants mirror | [contracts](../../../../contracts/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/ceilings/`.

## Sources and gaps

Read: `ceilings.go`, `ceilings_test.go`, old README, import grep. The old README said 2 bounds; the code now holds more (listed above).
