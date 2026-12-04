# PCK-09 · acct pack v1

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · PCK-09

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `packs/acct/**` (manifest, capability `acct.cap.update_contact_channel` as GUARDED_UPDATE, rules, evidence mapping, limits, bench seeds), `packs/README.md`.
- Tests first (seen failing before the code): `packcheck` green on the new pack; a contact-substitution case is refused (the new value is a substitution of the person's own channel by another, not an update the person asked for); no `fin.*` term appears in `packs/acct`, no `acct.*` term in core (INV-14).
- Faults: a pack that reuses a core reason code; a capability outside its namespace.
- Record events asserted: `PACK_LOADED`; `DECISION_RECORDED` with the refusal reason.
- Requirement IDs: REQ-CAP-001, REQ-TRU-016; SoT: INV-14, INV-05, BD-08.

## Blocker and input
- TRU-19 (stacked) and `capability-descriptor.v3` governed-write members from CON-10 (archetype, slot key, minimum tier, blind spot).

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-CAP-001, REQ-TRU-016; the plan row of PCK-09 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).
