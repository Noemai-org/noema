# EXE-13 · N6 tripwires

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · EXE-13

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/execution/tripwire/**` (new), a Tier 1 migration and key for the engage-only emitter (number taken at this PR, A835), the pack rule data under `packs/**`, `docs/brake-route.md` follow-up.
- Tests first (seen failing before the code): rules are pack data with no code default; the chain-verification trigger engages the switch; only an operator clears; each firing is a Record event naming the rule; no threshold is in code. The BEN-33 case "the agent keeps acting after the brake" runs in a tripwire-engaged arm with BO's final ID (agreed with BO in this PR, A835).
- Faults: a chain-verification failure injected through the hostility proxy; an injection surge; repeated stale-version rejections.
- Record events asserted: the tripwire firing event naming the rule; `KILL_SWITCH_CHANGED` with the engage-only emitter.
- Requirement IDs: REQ-EXE-008, REQ-OPS-002; SoT: INV-03, INV-07, AGENT-16.

## Blocker and input
- EXE-12 (#1157) for the scope table and the engage path; BO's final case IDs.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-EXE-008, REQ-OPS-002; the plan row of EXE-13 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).
