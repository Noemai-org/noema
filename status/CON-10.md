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
