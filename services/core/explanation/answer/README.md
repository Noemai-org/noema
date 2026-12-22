# services/core/explanation/answer

Date: 2026-12-06 · Status: built and tested library; no importer outside its own tests found

## What this is for

The customer app must not decide what is "verified". `Build(Input)` assembles the customer answer (`customer-answer.v1`) in the core and sets two things itself: `done.verified` is true only when there is at least one verdict and every verdict is ACHIEVED, and `case_ref_masked` is present only when the case-opened outcome has an ACHIEVED verdict. The UI renders what it is given and derives nothing.

## Tasks and requirements

- EXP-01 – Template-only explanations (the answer builder, noema#618, ruling A237) – In progress, blocked=true (tasks.csv); see `status/EXP-01-answer.md`
- PERD REQs: REQ-UI-001, REQ-EXP-001, REQ-EXP-002, REQ-SEC-003. SoT: INV-13, INV-14.

## What is done

- `Build(Input) (contracts.CustomerAnswerV1, error)` and `Verified([]Verdict) bool` in `answer.go`.
- Texts enter only as `Text` values made by `FromRendered` from the explanation's rendered output; a text that breaks the contract is an error, never trimmed or masked here.
- `check` refuses digit runs through `record/payloadguard`, the one definition (A194).
- Tests: `answer_test.go`; per the status file, eight tests written red first and eight mutants killed (not re-run here).

## What is not done

- Nothing in the repository (outside tests) imports this package yet (grep), so the route that serves the answer is not found.

## Blockers and constraints

- Must never name an outcome or an industry term (the pack gives the case-opened outcome ID, INV-14), show an unmasked reference, read the Record, a clock or a store, or import decision, grant or verdict code (SoT section 51). It may import only the standard library, `internal/contracts`, `explanation` (output type) and `record/payloadguard`.

## What it needs

A caller in the orchestrator or the edge; the pack's case-opened outcome ID.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `explanation` | source of rendered text | [../README.md](../README.md) |
| `record/payloadguard` | digit definition | [../../record/payloadguard](../../record/payloadguard/README.md) |
| Contract | `customer-answer.v1` | [../../../../contracts/schemas](../../../../contracts/schemas/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./explanation/answer/`.

## Sources and gaps

Read: `answer.go` header, `status/EXP-01-answer.md`, grep of importers. This folder had no README before. Not recorded: the serving route.
