# ING-driver · structured agent requests (A2294, A2296)

# Session 2026-12-26 · ING-driver · BO1 fork

## Audit (AGENTS 3a, 3b)
| Item | What `main` and #1588 satisfy | Missing |
|---|---|---|
| The route | `POST /v1/proposals`, `GET /v1/proposals/{id}` in `services/core/proposalgateway/http.go` (noema#1588, open) | not on `main` |
| A client for it | none under `benchmark/` (`grep v1/proposals benchmark tools`: no match); `benchmark/third_party_agent` drives Mode 1 turns | built here |
| The agent's signer | the core's Go checker (`edge/proposalsig`) only | built here, stdlib P-256 |
| Overlap | no open PR touches `benchmark/agent_requests/`; stacked on #1588 (A769) because the contracts and the route live there | none |

## Session summary
- What changed: `benchmark/agent_requests/` (signer, builder, driver, HTTP transport, 21 tests, README).
- Why: A2294 (run G3's suite cases and hostile cases as structured agent requests, no model) and A2296 (hostile cases need a way to be sent as written).
- Risks: the signer is pure Python and not constant time; it signs only synthetic benchmark keys. A request that is accepted by the route is not a pass: scoring reads the Record and the target's log.
- Tests added: REQ-BEN-002, REQ-TST-004, INV-12, INV-22; red `b82717cf3` (module absent: 1 import error), 21 tests green locally; `mypy --strict` clean on the package.
- Compatibility with the core: a Python signature over the pinned scope verified with the real `proposalsig.Checker` (a throwaway Go test, run and removed, not committed): the same signature failed when the path changed.
- Mutants: 8 run. Six killed at first (high-S allowed, label separator, settled always, identity in body, nonce reused); two survivors (created ignores the clock, invalid reply trusted) were killed by two added tests. One equivalent (unsorted scope: the literal is already in key order).
- Regression cases added: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a command that reads a suite, builds a `Session` from a synthetic agent key seeded into the tenant's key list, and writes the report beside the run directory; the hostile cases (A2296) attach `agent_request` to their cases.
- Open questions (Founder): the Mode 2 settings values (A1518 to A1521); whether the key list is seeded from a bench-only file.
- Files to read first: `benchmark/agent_requests/README.md`, `services/core/proposalgateway/verify.go`.
- Do not touch: held-out and oracle material; #1588's branch (A771).
