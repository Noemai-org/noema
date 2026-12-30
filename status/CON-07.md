# Session 2026-12-28 · CON-07 · outbound guard on GET /v1/investigations/{id}

## Audit (AGENTS 3a, 3b)
Done when item built here: "an outbound edge response with an unmasked digit run is refused by the guard".

| Item | What `main` (a27d88f95) satisfies | Missing |
|---|---|---|
| Contract, fixtures, schema of the investigation response | `contracts/schemas/investigation-response.v1.json`, generated `InvestigationResponseV1` (complete) | none |
| Route answers `{schema_version, state, last_answer}` | `services/core/cmd/core/investigation.go` (A1957 `lastAnswer`) | none |
| A generic outbound guard on the route | none: only per-route checks existed (approval packet `payloadguard.Mask`, events, agentkeys) | built here |
| `case_ref_masked` written by the core | not written; the route sets only `last_answer` and `state` | not in scope (allowlist) |

Overlap (3b): the open pull requests were listed with the GitHub API and each file list read; none touches `cmd/core/investigation*`. Cut from `origin/main`. `edge/edge.go` is not touched.

## Session summary
- What changed: `investigation.go` runs `payloadguard.Check` (the one record guard, every string member at any depth, typed IDs and money strings handled as the Record does) over the encoded body before any byte is written. A violation is the safe 500 `INTERNAL_SAFETY_BLOCK` envelope with the correlation ID and `Cache-Control: no-store`; the guard's error is dropped unread and nothing is logged.
- Why: a recorded answer is model-composed text from the Record; the route trusted it. REQ-SEC-003, AGENT-13.
- Risks, and how they are contained: a legitimate answer with a long number now becomes a 500 and the person sees no answer. That is the safe direction; the explainer already masks, so this is a second line. The handler closure was over 60 lines before this change and grew by two lines; a split is a separate refactor PR.
- Tests added (REQ-API-001, REQ-SEC-003, INV-12): `TestTheExplanationRouteRefusesAnExplanationWithADigitRun` (ten answers: each of the eight string members, a spaced run, five digits), `TestTheExplanationRouteLeavesACleanExplanationUnchanged` (byte for byte; four digits pass), `TestTheRefusalOfAnAnswerLogsNoValue`.
- Red first: commit `0f868c7d7` (test only). First failing assertion: `not_known.why: 200 {...}; want the safe 500 shape and nothing of the answer`, and `status 200, log ""; want a refusal`.
- Regression cases added: the three tests above.
- Debt entries: none. Conflicts raised: none.

## Attack on the work (hand mutants and tries)
| Mutant | Caught by |
|---|---|
| Guard removed (condition made always false) | the refusal test and the log test fail |
| Bound widened (runs under six pass) | the refusal test (five digits, 4111 runs) fails |
| Guard only the top-level members (checks `{"schema_version":"1.0"}`) | the refusal test fails for every nested member |
| Guard only when there is no answer (skips the 200-with-answer path) | the refusal test fails |
| Tries: spaced run `4111 1111 1111 1111`; each of eight members including the `*string` `next.when`; the refusal body; the log output | covered by the tests |
Not covered: `case_ref_masked` (the core never writes it, so no test can reach it from this route); a guard on other routes (out of allowlist).
Full `go test ./cmd/core/...` passes at the green head.

## Pre-work for the next agent
- Exact next step: EL reads the PR, marks it Ready when the head is green.
- Open questions (EL): whether the core should write `case_ref_masked` (a separate task).
- Files to read first: `services/core/cmd/core/investigation.go`, `services/core/record/payloadguard/guard.go`.
- Do not touch: `services/core/edge/edge.go`.

# Session 2026-12-30 · CON-07 · taken over from EL: wording

- Taken over by HO on the Architect's order of 30 Dec 2026. The added wording says "explanation" where it said "investigation answer"; the two new test names follow. The route path, the contract name `investigation-response.v1` and the generated type keep their names: a rename of a shipped contract is a new major and its own change (A2382, A2224). The digit-run refusal is untouched; no assertion was edited.
