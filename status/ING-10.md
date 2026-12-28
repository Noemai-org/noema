# ING-10 · effects: request, effect and attempt kept apart (A1923)

Task row: `docs/poc/execution/tasks.csv` on docs `main` (ING-10, owner BO2, REQ-EXE-013, REQ-EXE-009; inputs ING-01, ING-03). The Steward owns its status cell.

## Audit (AGENTS §3, step 3a), 26 Dec 2026, against noema `main` and this branch

| done_when item | What `main` already satisfies | What is missing |
|---|---|---|
| A failing test shows whether the slot's first epoch (`firstSlotEpoch = 1`) makes a governed action usable only once per target | Nothing on `main`. Production keys an effect slot by `slotkey.Derive(family, subject)`, so one resource has one slot | Slice 1 (noema#1776): `slotkey.ForOccurrence` and a ledger test showing that, with an occurrence key, a second occurrence is its own slot. Slice 2: the red through the gate and the grant that issue the production key (EL's finding 1 on #1776) |
| Then the fix separates the occurrence from the attempt | Nothing | Slice 2: the gate derives the key with the occurrence read before the action and stored with it |
| Noema's own change never opens a new occurrence; an empty read never proves that nothing happened | Nothing | Slice 2 and after: tests 10 to 12 of the design |
| Design tests 8 to 12 pass, red first; a crash at each step and lost answers through the hostility proxy end safely | Nothing | Slices 2 and 3 |

# Session 2026-12-26 10:20 WAT · ING-10

## Session summary
- What changed (PR links): noema#1776 (slice 1). New tests for SR's condition 3: an empty family, a family holding `|`, `:` or a space, and an empty resource each form no key. This status file.
- Why: SR's conditions 1 and 3 and EL's findings on #1776 (25 Dec 2026).
- Risks, and how they are contained: nothing in production calls `ForOccurrence` yet, so slice 1 changes no behaviour and adds no autonomy surface.
- Tests added (REQ, INV, US or EC IDs): `TestAnEmptyOrSeparatorBearingFamilyOrAnEmptyResourceFormsNoKey` (REQ-EXE-013, A1923).
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.
- Evidence for EL's finding 1, checked by hand mutants:
  - `ForOccurrence` built with a fixed occurrence (so two occurrences share a key) makes the ledger test `TestASecondOccurrenceOfOneResourceIsANewEffect` fail with `SlotAnswer:REMEDY_SLOT_TAKEN`. That is the bug the body describes, at the level of the key. The test therefore does fail on that bug when the key is wrong.
  - What it cannot show is that production uses this key. That red belongs to slice 2, through the gate.
- Other mutants caught: the empty-family check removed; the family allowed `|` and `:`.

## Pre-work for the next agent
- Exact next step: slice 2. A failing test through the gate and the grant shows a second occurrence refused with the production key (`Derive`); then the gate derives the key with `ForOccurrence`, from the occurrence the operation contract names, read before the action and stored with it.
- Open questions (owner): none.
- Files to read first: `services/core/platform/slotkey/slotkey.go`, `services/core/execution/ledger/governed_write_spend_test.go`, design v4.3 tests 8 to 12.
- Do not touch: other agents' branches.
