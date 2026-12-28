# services/core/platform/trustlimits

Date: 2026-12-06 · Status: built and used by `cmd/core` (limits and clarification times); values are provisional

## What this is for

Reads `trust-limits.v3`, the pack's document of limits Trust needs as data: the ambiguity absolute floor, the clock AT_RISK share, the confirmation TTL ceiling, three clarification times, the optional speech confidence threshold (A1970; "not set" when the pack has none), the optional number of repeats of a failed evaluation (A2160; "not set" when the pack has none), and four optional routing members. `Load(r, packID)` has no default and refuses a document that is not exactly the contract or is for another pack. The zero `Limits` is "not loaded" and its accessors return an error, never a number. `LoadPackFile(files, path, wantPackID)` is the start-up form over `Pack.Limits`.

## Tasks and requirements

- GOV-06 – adopt PERD 67.3 defaults as provisional – In progress, blocked=true (tasks.csv)
- TRU-06 – Clocks and SLA evaluation – In progress, blocked=true
- PERD: REQ-AMB-003, REQ-TRU-006. SoT: AGENT-16. Rulings A166, A205 Q1, A233, A544, A612.

## What is done

`limits.go` (accessors `AmbiguityAbsoluteFloorBP`, `ClockAtRiskRemainingBP`, `ConfirmationTTLCeilingMS`, `ClarificationOptionsExpiryMS`, `ClarificationDormancyMS`, `ClarificationExpiryMS`, `Label`, `Loaded`), `packfile.go`, `routing.go` (shape checks), with 31 test functions. Bounds: floor 7000 to 10000, AT_RISK 1000 to 5000, from `platform/ceilings`; 0 is refused. Callers: `cmd/core/compose_clocks.go` (`LoadPackFile`, A330) and `orchestrator/portadapters/trust` (reads the AT_RISK value through `intakesources`). The old README said no Trust step read it; that is out of date.

## What is not done

- The auto-resolve margin and candidate cap are not here; they live in the pack's intent nodes.
- Values stay NON-CANONICAL until GOV-06 is adopted; the label may be SYNTHETIC.
- Whether every accessor has a production reader was not checked.

## Blockers and constraints

May import the standard library, `internal/contracts` and `platform/ceilings`. Must hold no threshold of its own, default no member, use no float, and quote no document in an error (AGENT-13, AGENT-16). The package names no pack file (INV-14).

## What it needs

GOV-06 adoption by the founders.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/ceilings` | holds the bounds enforced on load | [ceilings](../ceilings/) |
| `platform/packload` | supplies `Pack.Limits` | [packload](../packload/) |
| `cmd/core` | loads at start-up | [cmd/core](../../cmd/core/) |
| `orchestrator/portadapters/trust` | reads AT_RISK share | [trust adapters](../../orchestrator/portadapters/trust/) |
| Contract | `trust-limits.v3` | [contracts/schemas](../../../../contracts/schemas/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -count=1 ./platform/trustlimits/`.

## Sources and gaps

Read: `limits.go`, `packfile.go`, `routing.go` headers, old README, `cmd/core/compose_clocks.go`, import grep. Not run: tests.
