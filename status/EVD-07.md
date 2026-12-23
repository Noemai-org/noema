# EVD-07 · N2 and N3, built generic, inside G1

The design note for the generic evidence port, and the earlier sections of this file, are on noema#1606's branch (`docs/EVD-07-port-design`, approved by the Architect in A1800). This file did not exist on `main` when slice 1 was cut; when #1606 merges, the two copies conflict: keep both sections.

# Session 2026-12-23 06:00 WAT · EVD-07 (slice 1: the port in platform/sourceread, noema#1635)

## Audit (AGENTS section 3a)

| done_when item | On `main` before this PR | Missing |
|---|---|---|
| US-01 and US-06 run through the composed core with the generic N2 and N3 | the adapter-typed ports (`evidence/portread`, `evidence/caseread`) run US-01 and US-06; no generic port exists | the port (this slice); `portread` onto it (slice 2, which asserts US-01, US-06 and `/readyz` 200) |
| `/readyz` 200 | not changed by this slice | slice 2 |

Overlap (section 3b): #1548 (CAP-01) edits `evidence/layer/classify.go`, `evidence/portread/reader.go` and `evidence/standinsource/adapter.go`; #1464 edits `adapters/case.go` (not edited here; the bridge is a new file). A1800 orders slice 1 from `main`, so this PR is not stacked; the one that merges second merges the other in (#1548's `HealthOf` then reads `sourceread.FailureInvalid` through `sourceread.ErrorOf`).

## Session summary
- What changed (PR links): noema#1635. `platform/sourceread/port.go` (the port of the approved note, with A1800's answers 5 to 7 applied); `adapters/sourceread_bridge.go` (the one bridge: `(*adapters.ReadError).PortError()`, main's TIMEOUT and 429/Retry-After mapping moved there unchanged); `evidence/layer/classify.go` and `evidence/readseal/readseal.go` off `adapters`; `portread.PortScoped` (two methods in `reader.go`, which already imported `adapters`) and the `standinsource` wiring line; the neutrality baseline lowered by those two files.
- Why: A1766 step 2 and A1800 ("open slice 1 from main, one PR per slice").
- Not moved, on purpose: `evidence/epochport/epochport.go`. It is the epoch path (it adapts `portread.Reader.NextEpoch`), and A1800 answer 1 keeps the epoch on the adapter-typed port until NEU-08 reports. Its baseline entry stays. `standinsource` and `effectsource` keep their exemptions (answer 2). No candidate search (answer 3); no ownership check added (answer 4).
- Risks, and how they are contained: a change in how an adapter error classifies would change evidence statuses. Contained by `classify_test.go` (main's table and its mutants), unchanged and green through the bridge, and by the bridge's own table.
- Tests added: `platform/sourceread/port_test.go` (REQ-CTX-001, REQ-CTX-002, INV-12, INV-19); `adapters/sourceread_bridge_test.go` (REQ-CTX-002, INV-19); `evidence/layer/classify_port_test.go` (REQ-CTX-002, INV-19); `evidence/portread/portscoped_test.go` (REQ-CTX-001, INV-12, INV-21).
- Regression cases added: none (no defect).
- Debt entries: none new. `PortScoped` and the bridge are transitional and are deleted in slice 2 (design note section 4).
- Conflicts raised: none.

## Adversarial QA (AGENTS section 12)
- Red: `0240172e5` (stub port bodies, bridge returning nil, `classify.go` as on `main`); locally 7 port tests, the bridge table and `TestClassifyErrorMapsEveryPortFailure` fail. Seen failing in CI at the red head: job `tests (2)` (id 158340547217) fails `TestClassifyErrorMapsEveryPortFailure` (evidence/layer) and seven tests of `platform/sourceread`, first among them `TestAnAnswerThatBreaksAReaderRuleIsMalformedAsAWhole`.
- Hand mutants, each caught by a test (27 run, run with `go test` on the affected packages): bridge Retry-After no longer rate-limits; TIMEOUT checked after Retry-After; RawHash dropped; no nil-receiver guard (panic); an unknown adapter failure read as unavailable; classify unauthorized as malformed; classify invalid as server error; BodyOf ignores the port's hash; Check without the RecordRef rule; repeated sources allowed; observation count unchecked; any JSON value as payload; payload not validated; provenance unchecked; hash not kept on MALFORMED; repeated fill allowed; no fills allowed; scope without principal; a failure added to the closed set; `ReadError.PortError` not itself; PortScoped drops the principal; PortScoped swaps the case-list tenant; readseal drops the case-list principal; readseal invents the transaction principal; EntityReads drops the principal. One mutant survived: removing `c == nil` in `ErrorOf`, because `errors.As` never leaves a matched interface nil; the dead check was removed (`1f9d29e97`).
- Boundary and fault cases: empty answer, empty fills, repeated fill, repeated source (a correction row), extra source, another subject, bare id, id with a colon, kind with a colon, null, array, string, two objects and truncated payloads; timeout, rate-limited (with and without Retry-After, and a 503 with one), malformed bytes, not found, refused credential, unknown failure, typed nil (bare, wrapped, joined); incomplete scope (no tenant, no principal) reads nothing.
- Try to break it: a connector that returns an empty `Answer` with no error fails `Check` (MALFORMED); one that invents a failure name classifies as MALFORMED (UNKNOWN), never KNOWN; a raw code no longer steers the core's class for a port-native error (only the bridge reads it, for main's adapters). Wrong tenant or identity: the scope is the session's, copied unchanged through the shim (portscoped and readseal tests).
- `git diff --stat origin/main...HEAD`: only the paths listed in the PR plan. gitleaks over `origin/main..HEAD`: no leaks. Neutrality guard green after `--write-baseline` (two entries removed, none raised); `--base-baseline` against `main` green. Arch-lint (`tools/lint/run.py`): OK. `hard_code` packcheck: OK.
- Local runs: `go vet ./...`; `go test` of `evidence/...`, `platform/...`, `adapters/...`, `orchestrator/...`, `cmd/...`, `execution/...`, `trust/...`, `understanding/...` green, with the local Postgres that `internal/testpg` starts.

## Pre-work for the next agent
- Exact next step: after SR reads this PR and it merges, slice 2 from `main`: `evidence/portread/reader.go` onto `sourceread.Reader` with three `Target`s (destination fills two sources, A1250) and `Versions` (A1425); red first with the two-observation test and the G1 golden; delete `PortScoped` and the bridge's last user there; lower `reader.go`'s baseline entry. Then close #1466 and #1504 with a link to #1606 (A1800), if not already done.
- Open questions (owner): merge order with #1548 (the Founder); whether `Provenance.Validate`'s synthetic-label rule (carried from `adapters.Provenance` on `main`) should live in the port or stay a connector rule (the Architect; carried as on `main` meanwhile).
- Files to read first: `platform/sourceread/port.go`, `adapters/sourceread_bridge.go`, `evidence/layer/classify.go`, `evidence/portread/reader.go`.
- Do not touch: `evidence/epochport`, `evidence/portread/cases.go`, `evidence/portread/epoch.go`, `evidence/caseread` (A1800 answer 1, until NEU-08 reports); migration files.
