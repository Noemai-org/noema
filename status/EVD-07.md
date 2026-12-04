# EVD-07 · N2 and N3 built generic inside G1

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · EVD-07

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/evidence/**` (generic, pack-driven), `services/core/cmd/core` composition (G1 path).
- Tests first (seen failing before the code): US-01 and US-06 run through the composed core with the generic N2 and N3 and reach `/readyz` 200; golden equality before and after.
- Faults: the G1 composition fault families of PERD §37.2.
- Record events asserted: unchanged events asserted before and after.
- Requirement IDs: REQ-CTX-001, REQ-AUD-001; SoT: INV-14, INV-12.

## Blocker and input
- CON-10 (#1162, stacked): the additive contract versions; G1 is Wed 9 Dec, so this is the path to the gate.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-CTX-001, REQ-AUD-001; the plan row of EVD-07 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).
