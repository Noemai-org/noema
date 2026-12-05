# Status · CON-10 · contracts, part 1 (Core Engineer 2)

Updated 2026-12-04. All data is SYNTHETIC. State: first slice in progress (errors.v4, capability-descriptor.v3, integration-contract.v2); red head pushed, green follows.

# Session 2026-12-04 23:00 WAT · CON-10

## Session summary
- What changed: three new contract versions beside the old ones (not edited), their fixtures and `tools/contracts/test_con10_part1.py`. PR link: added to the PR body when it opens (`feat/CON-10-contracts-part1`).
- Why: plan v1.35 task CON-10 (C2, due Tue 8 Dec); PERD v1.32 REQ-CAP-006, REQ-CAP-007; A849 allows additive contract versions before G1; A858 (nothing here un-prohibits a capability).
- Risks, and how they are contained: the field names of `governed_write` are my smallest default (AGENT-02), because PERD v1.32 lists the five things and names no fields; both Founders confirm by approving the contract change.
- Tests added (REQ-CAP-006, REQ-CAP-007, INV-38): `tools/contracts/test_con10_part1.py`; fixtures under `contracts/fixtures/{valid,invalid}/{errors.v4,capability-descriptor.v3,integration-contract.v2}`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: `enums.v2` and `record-event.v4` need the docs state registry and `perd-32-2-event-types.md` to carry the new values first, then a vendored re-point (REQ-OPS-005) and `tools/contracts/drift.py` extended to the new versions. `pack.v2`, `money.v2`, `intent-slot.v3`, `decision-record.v3` and `fault-plan.v3` need an [OPEN] entry with a proposed default (AGENT-02), because no committed text gives their fields.
- Open questions (owner): the field names of `governed_write` and the `WRITE` credential (Architect, Founders); whether AMBIGUOUS_SUBJECT replaces or sits beside AMBIGUOUS_COUNTERPARTY (Architect; this slice adds, never removes).
- Files to read first: `tools/contracts/test_con10_part1.py`, `tools/contracts/drift.py`, PERD v1.32 sections 25.1, 32.2, 39.5.
- Do not touch: `errors.v3`, `capability-descriptor.v2`, `integration-contract.v1` (bytes pinned).


# Session 2026-12-05 15:30 WAT · CON-10 (second slice)

## Session summary
- What changed (PR links): added to the PR body when it opens (`feat/CON-10-governed-writes-lists`, stacked on noema#1162): `enums.v2`, `record-event.v4`, the drift guard for both, `capability-descriptor.v3` completed (A869), the vendored registry and event-type copies re-pointed to docs bea8eed.
- Why: A863 to A880 (A869, A870, A871, A879); the registry now holds the values.
- Risks, and how they are contained: the PERD README still names v1.23 as current, so the PERD extract lacks the sixteen events; the guard reads them from the registry (A870 names it). `adapter_binding` value shapes are my default (AGENT-02).
- Tests added (REQ-EXE-009, REQ-VER-007, REQ-CAP-007, INV-31, INV-32, INV-34, INV-37, INV-38): `tools/contracts/test_con10_governed_lists.py`; fixtures under `contracts/fixtures/{valid,invalid}/{enums.v2,record-event.v4}` and the new descriptor cases.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: the PERD README's "Current" row names v1.23 while v1.34 exists (reported to the Steward).

## Pre-work for the next agent
- Exact next step: `benchmark-case.v3` and the judge's gate list (five names, each needs a trip rule and a mutation), then `money.v2`, `intent-slot.v3`, `decision-record.v3`, `fault-plan.v3` (thirteen kinds, annex section 7), and part 2 (OD-P-162 to OD-P-168).
- Files to read first: `tools/contracts/drift.py`, `docs/engineering/state-registry.md` section 11, OD-P-162 to OD-P-168.
- Do not touch: `enums.v1`, `record-event.v3`, `reconstruction.v3` (bytes pinned).
