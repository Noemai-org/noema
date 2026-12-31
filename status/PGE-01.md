# PGE-01 to PGE-03 · the Principal's pages, contracts first

# Session 2026-12-31 · HO · the four contracts

## Audit (AGENTS 3a, 3b)
| Item | On `main` | Missing |
|---|---|---|
| Canonical confirmation packet for the Principal | `approval-packet-view.v1` and `GET /v1/confirmations/{id}/packet` serve the operator's approval (not audited line by line) | `principal-confirmation-view.v1` and `-answer.v1` (here) |
| Standing permission change | none | `standing-permission-change.v1` (here); routes, storage |
| Security report | none | `security-report.v1` (here); route |
Overlap: no open pull request adds these names (checked the open list by title). Cut from `origin/main`.

## Session summary
- What changed: four schemas, 23 fixtures, regenerated Go and Pydantic models, INVENTORY rows, README section.
- Checks run here: `tools/contracts/validate.py` (all pass), `tools/contracts` unittest (1194 tests OK), `codegen --check`, `shape_refusals --check`, `go build ./...`.
- Not done: the routes, storage and the digest code; the test that changes a payload after display and sees the approval refused (it needs the route, next PR); a view of a standing permission and its history.
- Task prefix: PGE is not yet accepted by `check_pr_trace.py` (IO's small PR); the body cites UI-07 and names PGE-01 to PGE-03.

## Pre-work for the next agent
- Exact next step: PGE-01 route that builds the view, computes `binding_digest` over the canonical document, and refuses an answer whose digest differs.
- Do not touch: `confirmation-answer.v1` (operator console).
