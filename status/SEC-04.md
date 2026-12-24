# SEC-04 · the control plane is separate from the data plane

# Session 2026-12-24 · SEC-04 · G2 · the outcome_e2e harness

## Session summary
- What changed (PR links): test code only, not yet a pull request. `services/core/adapters/outcome_e2e/policy_store_test.go`: the harness asks the database which login may publish a policy version and publishes as that login.
- Why: A1963 takes the publication right from Trust's runtime login (migration 0078, branch `fix/SEC-04-publish-revoke`). The harness published as that login. A change under `adapters/` and a change in the core are two pull requests (A1053), so this one merges first and passes with and without the migration.
- Risks, and how they are contained: the helper could publish by the wrong login; the database decides, and a login without the right is refused (ADV-14, in the next pull request).
- Tests added (REQ, INV, US or EC IDs): none; the seven tests that publish keep every assertion (REQ-TRU-005, REQ-EXE-001, US-08, US-20).
- Regression cases added: none.
- Debt entries: none. The Trust branch of the helper can go once migration 0078 is on `main`.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge this, then `fix/SEC-04-publish-revoke`, which contains it.
- Open questions (owner): none.
- Files to read first: `services/core/adapters/outcome_e2e/policy_store_test.go`.
- Do not touch: merged migrations.
