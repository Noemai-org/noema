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
