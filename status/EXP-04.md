
# Session 2026-11-14 18:10 WAT · EXP-04 · the real pack's fact slots (noema#595)

## Session summary
- What changed (PR noema#595): `packs/fintech/templates/en-NG.json` (the 35 templates gain the `{fact:<kind>}` slots of the inventory: `payment.amount`, `account`, `payment.time` for `status_explained`; `case.ref` for the four case outcomes), the template README, `packs/tests/test_templates_en_ng.py`, `explanation/explanation_test.go` (the shared facts helper gains the other kinds), `explanation/realpack_slots_test.go` (new), `explanation/slots_test.go` (one test that pinned "the pack has no slot yet" now pins one slotted template filled).
- Why: the Founder's order of 14 Nov 2026 (the A209 pack edit; the A155 approval of the slot syntax in the pack).
- Risks, and how they are contained: a missing, INFERRED or repeated fact blocks the explanation (`ErrSlot`), tested for every template that needs it; the classification sentence of each template is unchanged; only kinds the inventory marks **stated** are in the pack. No slot-free sentence is added beside a slotted one (a degraded answer would be a loader change): stated in the PR.
- Tests added (REQ-EXP-001, REQ-EXP-002; INV-13, AGENT-17): the Python slot tests and two Go tests over the real pack, red first at `36d9130a`. One existing Go test was updated, not weakened: it asserted the pack had no slot yet, which the edit changes on purpose.
- Debt entries: none. Conflicts raised: none. Open: a native-speaker review of every changed sentence; the other four locales' files do not exist (`packcheck --templates-required` still fails on `yo`, `ha` and `ig` exactly as on `main`).

## Pre-work for the next agent
- Exact next step: EL's real facts source (STM-01) must produce KNOWN facts of the four kinds, masked per `record/payloadguard`; the [REC] kinds wait for a ruling on their names and sources.
- Files to read first: `services/core/explanation/facts-inventory.md` (noema#586), `packs/fintech/templates/README.md`.
- Do not touch: the classification sentences; the slots' order.

# Session 2026-12-31 20:00 WAT · EXP-04 (noema#1593 compared file by file against main)

## Session summary
- What was compared: the 54 files of [noema#1593](https://github.com/Noemai-org/noema/pull/1593) (head `782b6215f`, branch `feat/GW1-fin-template-slots`), each against `origin/main` from the merge base `3c10e6ea6`. Every one of the 54 paths already exists on `main`; none is a file only #1593 has. Counting the lines #1593 adds that `main` does not hold in any form:
  - `packs/fintech/templates/en-NG.json` (24 lines), its README rows and pin, `packs/tests/test_templates_en_ng.py`, `services/core/explanation/realpack_slots_test.go`: the slotted wording of the 24 classification sentences of `fin.outcome.debit.reversed_once`, `fin.outcome.charge.refunded_once` and `fin.outcome.hold.present_once`. Not carried: `main` holds the opposite on purpose. A1649 explains these outcomes by the Outcome verdict (`ACHIEVED` and `NOT_ACHIEVED` variants), the classification keys "are never chosen and hold no slot", and `test_templates_en_ng.py` (`by_verdict`, line 103) and `realpack_slots_test.go` assert that. Carrying #1593's wording would break those tests, and editing them is weakening. The README rows for `case_opened` and the three other case sentences are also gone on `main` (A2309, no case system).
  - `.github/workflows/bench-gw1-stack.yml`, `tools/ci/test_stack_check_services.py`: the leg-B and replay steps. `main` carries the later form (the `gw1-stack-b` job). `.github` is not G2's path and is not changed here.
  - `benchmark/compile_acceptance/fixtures.py`, `benchmark/runner/run.py`: renamed or re-ordered variants of lines `main` already has (`_drop_duplicate_requests`, the case deadline); `main` has the later signature (with `turns`).
  - `services/core/trust/intake/gates_t13_t15.go`, `trust/recorder/*`, `portadapters/*`: the refused-ACCEPT path (A897, INV-25). `main` carries it: `t13Refused(ctx, c, passed())` in the same file, and `RefusedRequestID` in the recorder.
  - `status/GW1.md` (10 lines): history of #1593 itself.
- Result: nothing unique to carry into its own PR. #1593 is closed with these links.
- A1642 (the REJECT template for ALREADY_CORRECTED): named already, and built on `main` by A1650. The key is `fin.outcome.exception.status_explained/REJECT_ALREADY_CORRECTED` (`packs/fintech/templates/en-NG.json:10`), and the test that holds it is `packs/tests/test_templates_en_ng.py:70` (`rejects` must equal exactly that one key) and `:171` (its text). No new key is needed.

## CONFLICT DETECTED (recorded, not blocking)
- What: #1593's slotted classification wording against A1649 on `main` (classification keys of a verdict-explained outcome hold no slot).
- Evidence: `packs/tests/test_templates_en_ng.py:103`, `services/core/explanation/realpack_slots_test.go` (`slotKinds`).
- Safer reading applied: `main`'s. Alternatives: (a) keep A1649 (chosen); (b) a change request to explain these outcomes by classification again (not proposed: it would reopen finding (3) of `status/GW1.md`, a false customer statement after a write).
- Decision required: none unless the Founder wants (b).

## Pre-work for the next agent
- Nothing to carry from #1593.
