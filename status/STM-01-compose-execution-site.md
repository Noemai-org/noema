# Session 2026-12-09 WAT · STM-01 (A1037: the case Site of the Execution side, Dispatcher and Revalidator)

## Session summary
- What changed (PR: stacked on #1292): `execution/casesource` (new builder; `cmd/core` never imports adapters, A949) builds a `bridge.CaseSite` over `synthetic_tushe.NewCaseClient` from two required settings, `NOEMA_CASE_URL` and `NOEMA_CASE_RUNTIME_TOKEN_FILE`; `cmd/core/compose_execution_site.go` (`completeCaseSeams`) fills the nil Dispatcher and Revalidator seams, keeps a given seam, names a missing setting in fixed text (`execution: <NAME> missing`) and turns an unusable setting into an error that names the settings and quotes no value; `compose.go` calls it before `buildWritePath` and appends its gap lines.
- Why: A707 (`bridge.Site`), A949, A1037; the write path's `execution: dispatcher missing` and `execution: revalidator missing` gaps.
- Risks, and how they are contained: building only; nothing is dialled and no write path opens (intent source, plan source, verifier and bindings are still named gaps). `Records` stays nil, so evidence and complaint capabilities have no mapping, as `CaseDispatcher` already says. No default URL or token.
- Tests added (REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-13, AGENT-16): `execution/casesource/casesource_test.go`, `cmd/core/compose_execution_site_test.go`.
- Regression cases added: none (new code).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the **Outcome verifier** (`execution: verifier not built`). Needs a production `verifier.CaseReader` over the case client, and rulings or Founder data (AGENT-16) on: the backoff and MaxPages numbers, the Outcome verdict signing key setting, the `ip.Scope` source for the `case` entity, the tenant router, the Waiter and the receipt public keys. No TLS setting for the case URL without a ruling.
- Open questions (Architect): the two setting names (no ruling names them); whether `casesource` under `execution/` (a Tier 1 path) is the right home for the builder.
- Files to read first: `execution/bridge/site.go`, `cmd/core/execution_side.go`, `cmd/core/compose_writepath.go`.
- Do not touch: `adapters/synthetic_tushe`, the stand-in source of the Evidence adapter.

# Session 2026-12-09 WAT · STM-01 (A1046, A1047: the Outcome verifier, end to end)

## Session summary
- What changed (same PR, #1441): `cmd/core/compose_verifier.go` builds the write path's Verifier from six required settings (`NOEMA_OUTCOME_KEY_DIR`, `NOEMA_OUTCOME_KEY_MAX_ACTIVE`, `NOEMA_OUTCOME_READ_BACKOFFS_MS`, `NOEMA_OUTCOME_READ_MAX_PAGES`, `NOEMA_OUTCOME_ROLLBACK_TIMEOUT_MS`, `NOEMA_OUTCOME_VERIFY_TIMEOUT_MS`) plus the two case settings and the verified pack: Outcome's own verdict ring (`core-outcome`, under the new `signing.OutcomeVerdictTag`), the receipt public keys of the Execution ring, the pack's outcome definitions and bindings (`packOutcomes`: the subject variable is the one SUBJECT source), `evidence/caseread` (Outcome's read-only CaseReader over the case adapter) and one verifier for each tenant on that tenant's own outcome login behind the per-tenant request router of `wire_outcome_requests.go`. Missing parts are fixed gap lines; bad settings are errors that name the setting and quote no value. Bench values (SYNTHETIC) are in `deploy/compose/bench-stack.yml` and pinned in `netcheck/profiles.py` with two canaries.
- Why: A1046 (every G1 PR merges into #1292), A1047 (C2 builds all of the verifier's inputs; backoff and MaxPages are required settings, bench values SYNTHETIC).
- Risks, and how they are contained: nothing dials at build. The write runner gives the verifier no deadline, so the router bounds each verification by `NOEMA_OUTCOME_VERIFY_TIMEOUT_MS`. A binding with no single SUBJECT variable (the pack's `route_to_internal_owner` and `record_investigation_evidence`) is refused at verification (`ErrOutcomeBinding`), never guessed: it needs a pack-declared subject variable. The compose does not mount the case credential in the bench: `mock_case_runtime_credential` is an ORACLE credential volume in the TEN-01 matrix (`netcheck/matrix.py`), so the bench core has no `NOEMA_CASE_URL` or token and `/readyz` names the two.
- Tests added (REQ-VER-001, REQ-VER-002, REQ-OUT-001; INV-04, INV-12, INV-14, AGENT-13, AGENT-16): `cmd/core/compose_verifier_test.go`, `evidence/caseread/caseread_test.go`, `execution/signing/signing_test.go` (verdict tag).
- Regression cases added: none (new code). Local red recorded at `83e84925`: 9 failing tests in `cmd/core`, 4 in `evidence/caseread`, 1 in `execution/signing`, all on behaviour.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a live US-01 and US-06 run needs the bench core to hold the case URL and a case credential (TEN-01 decision above), and the `core-outcome` public key registered in `signing_key` (purpose `outcome-verdict`) by the deploy step. The DB-backed paths (`store.Reader`, `store.Store`) are covered by `outcome/store` tests in CI; no cmd/core test reaches them (pgsodium is CI only).
- Do not touch: `outcome/verifier`, `outcome/request`, `outcome/store` (their contracts are unchanged).
