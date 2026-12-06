# EXE-15 · connector runtime and tier gate

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · EXE-15

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/migrations/0050_connector_qualification.sql` (Tier 1 migration, number taken here), `services/core/execution/connector/**` (new package), `services/core/execution/controller` (bind and E7 tier check only).
- Tests first (seen failing before the code): a tier-A write does not dispatch through a connector qualified lower for that command; an expired or missing qualification is a shortfall (`CONNECTOR_TIER_INSUFFICIENT`, a CONFIRM or a hand-off, never a write); a tier-C command issues a work order and the outcome is verified independently; the tier is read from the signed qualification record, never from a request or a model.
- Faults: a planted command that fails qualification; an expired record; a qualification record signed by the wrong key.
- Record events asserted: `CONNECTOR_QUALIFIED`, `WORK_ORDER_ISSUED`, the tier-shortfall refusal.
- Requirement IDs: REQ-EXE-010, REQ-OPS-006; SoT: INV-33, INV-34, INV-03, AGENT-08.

## Blocker and input
- CON-11 (IL, Mon 7 Dec): `action-connector.v1` and `qualification-record.v2`; this branch builds against `qualification-record.v1` and merges CON-11 in when it lands.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-EXE-010, REQ-OPS-006; the plan row of EXE-15 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).
