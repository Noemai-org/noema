# Session 2026-12-05 06:10 WAT · EXE-12

## Session summary
- What changed (PR noema#1177): first commit only (A837): `services/core/cmd/ops/SCOPED_BRAKE.md` (route, body, answers, lock order) and `scoped_brake_requests.json` (the pre-approved request list for IL's helper and BO's `benchmark/` copy). No code yet.
- Why: N5, scoped emergency brake (plan v1.35 §10; A837 asks for the interface first so the helper is built from it).
- Risks, and how they are contained: a proposal only; nothing in it takes effect until the PR merges, and the scope sits in the path so a body can never carry an identity (INV-12).
- Tests added: none yet (red commit follows). Regression cases: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: red tests for a scoped engage (open grants voided, new ones refused, queued work cancelled, in-flight work fenced and reconciled, Record names scope and operator); then the green; contract change is optional `scope_kind`/`scope_key` on the kill-switch payloads (OD-P-160 row 3).
- Open questions (EL, Architect): whether the scope key shapes are the tenant's own id shapes; OD-P-152.
- Files to read first: `services/core/cmd/ops/opslistener/listener.go`, `SCOPED_BRAKE.md`.
- Do not touch: the tenant routes' behaviour.
