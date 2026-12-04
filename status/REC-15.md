# REC-15 · N12 incident disclosure bundle

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · REC-15

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/record/disclosure/**` (new), `docs/runbooks` entry when the code exists.
- Tests first (seen failing before the code): a tenant-scoped, redacted export of a Record range; the failed controls are taken from the Record's events and the versions in force; another tenant's rows never appear (RLS); redaction masks to the last four digits; the export verifies offline with the REC-12 verifier.
- Faults: a range that crosses a chain break; a range with a redacted field.
- Record events asserted: `DISCLOSURE_BUNDLE_EXPORTED` (check the vocabulary; an additive event type is a CON-10 matter).
- Requirement IDs: REQ-AUD-004; SoT: INV-21, INV-12, AGENT-13.

## Blocker and input
- REC-12 (the exporter and offline verifier) is not merged and has no open PR; the bundle reuses its exporter, so this branch starts with the range selection and the redaction and merges REC-12 in when it lands.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-AUD-004; the plan row of REC-15 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).
