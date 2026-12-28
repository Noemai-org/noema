# ENV-25 status

State: In review (first slice, stacked on noema#1210). Not Done: no qualification run, no `tel` conformance, one guard red (below).

# Session 2026-12-05 · ENV-25

## Session summary
- What changed (PR links): `benchmark/environment/test_mock_record.py` (red first): layout, no import from `services/`, two separate credentials, truth listener on `bench_net` only, no runtime service mounts the bench credential (A862). Two guards hold today.
- Why: A861, A862, REQ-ENV-013.
- Risks, and how they are contained: the tests name the pattern of `synthetic/mock_case` (volume names, `bench_net`), not a protocol; the connector protocol and the record schema wait for CON-11 and ENV-23.
- Tests added (REQ, INV, US or EC IDs): REQ-ENV-013, REQ-ENV-008, INV-14, INV-22.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when CON-11 (`action-connector.v1`) and ENV-23 merge, stack the build: `synthetic/mock_record` (Go module, own Dockerfile and database, runtime and bench listeners), `deploy/compose/services/mock-record.yml` (IL), the `tel` pack data (PCK), the kit qualification (BEN-38).
- Open questions (owner): the `tel` record schema and commands (PCK owner, C1); the compose file is under `deploy/` (IL, SR path).
- Files to read first: `synthetic/mock_case/README.md`, `deploy/compose/services/mock-case.yml`.
- Do not touch: `services/`.

# Session 2026-12-05 (build) · ENV-25

## Session summary
- What changed (PR links): `synthetic/mock_record` (Go module, Dockerfile, README), `synthetic/mock_record/scripts/test_record_conformance.py`, three Makefile targets; the PR stacked on noema#1210 carries the noema#1193 tests unchanged.
- Why: A861, A862, REQ-ENV-013, REQ-CAP-007.
- Risks, and how they are contained: SYNTHETIC test target only; not imported by `services/`; the truth listener is placed beside the database or the service does not start.
- Tests added (REQ, INV, US or EC IDs): Go tests (REQ-ENV-013, INV-31, INV-33, INV-37, INV-22), the live conformance test (REQ-CAP-007).
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: the `vellum|fineract` guard against the ENV-23 and ENV-24 migration comments under `synthetic/` (CONFLICT block in the PR); the guard is not changed.

## Pre-work for the next agent
- Exact next step: SR rules on the guard; then the kit run (BEN-38) against a running mock_record.
- Open questions (owner): the `tel` write command ID and record fields (PCK owner); `tel.cap.recredit_bundle_charge` is provisional. Separate read and write credential volumes in Compose (IL, INV-38). The A864 `status_read` is not yet in the stacked tree's contract, and mock_ledger and mock_customer still say `consistency` (V). A886 `subject_ref` (IL).
- Files to read first: `synthetic/mock_record/README.md`.
- Do not touch: `services/`, `deploy/` (IL).

# Session 2026-12-06 (faults and guards) · ENV-25

## Session summary
- What changed (PR links): noema#1248 (replaces #1193): the seven target-side fault kinds behind the bench-only control route `/truth/v1/faults` (A926, A937); the target-name guard skips a target's own migrations by exact path, and a test for the credential step (A933).
- Why: A926, A937 (target kinds), A933 (guards), A861.
- Risks, and how they are contained: faults are armed only with the bench credential on the bench listener; the six proxy kinds are refused; `stale_read` is the proxy's and is not built.
- Tests added: Go tests for each kind, the proxy-kind refusal and the credential; a live conformance test of the control route; guard tests (exact migration path, nested migration caught, credential step modes and mounts).
- Debt entries: none.
- Conflicts raised: the vellum job failure of run 47578262758 is IL's tenant-ID setting (A934), not this PR.

## Pre-work for the next agent
- Exact next step: the kit run (BEN-38) against a running mock_record with each fault armed; IL splits the read and write tokens in `mock-record.yml` (A933).
- Do not touch: `services/`, `deploy/` (IL).

# Session 2026-12-07 (A958, A959, A951) · ENV-25

## Session summary
- What changed (PR links): noema#1248: the Fineract adapter directory alone is exempt from the target-name guard; any token but the route's own is 401; apply serves one configured tenant (`MOCK_RECORD_TENANT_ID`, required); the truth listener needs a listen setting (`MOCK_RECORD_BENCH_BIND_VIA` and `_PORT`, or an address); the mypy error is fixed; the credential-volume tests follow A933's two volumes. Red-check noema#1343 (07f69e44).
- Why: A958, A959, A951.
- Tests added: adapter exemption with negatives, another tenant refused with nothing written, listen settings and tenant required.
- Conflicts raised: none. `mock-record.yml` does not set `MOCK_RECORD_TENANT_ID`, so the service does not start in Compose until IL adds it (noema#1210).

## Pre-work for the next agent
- Exact next step: IL sets `MOCK_RECORD_TENANT_ID`; then read the vellum job on noema#1248.
- Do not touch: `services/`, `deploy/` (IL).

# Session 2026-12-07 (A960) · ENV-25

## Session summary
- What changed (PR links): noema#1248: the fault control route is now the one IL specified on noema#1198 (`POST /control/v1/faults`, `GET /truth/v1/faults` with fire counts, `POST /control/v1/reset`, faults matched by `match.ref`); `apply_partial` is a true partial commit and the call fails (A960). Red-checks noema#1356 (a73b750e) and noema#1357 (370c082).
- Why: A960, A951.
- Open questions (IL): `status_lag` and `contradictory_settlement` are listed for the rail only in the #1198 table; this target keeps them (A937). The five route kinds on this target are still NOWHERE in `benchmark/environment/target_faults.py` (noema#1212).

# Session 2026-12-07 (A994) · ENV-25

## Session summary
- What changed (PR links): noema#1248: A994's kit controls on the bench listener (`/control/v1/subjects`, `/hold`, `/release`, `/fail-midway`). Red-check noema#1379 (656331d).
- Why: A994.
- Found: the vellum job's `mock-record:8108 did not answer` is a start-up refusal: `MOCK_RECORD_TENANT_ID` is missing from the `mock-record` environment block of `deploy/compose/services/mock-record.yml` (container log of run 47801092980; reproduced with the file's variables). IL's file; not changed.

## Pre-work for the next agent
- Exact next step: IL adds that line (noema#1210); then the kit adapter for mock_record (noema#1207), not built.

# Session 2026-12-09 (A1031 clock) · ENV-25

## Session summary
- What changed (PR links): noema#1248: `POST /control/v1/clock` on the bench listener, in mock_ledger's shape; a dispatch carried past the 10 s in-flight horizon (`store.InFlightHorizonSeconds`) is dropped and never lands. Red 636f7331, red-check noema#1446.
- Why: A1031, A1017; the A1043 race (Codex P2 on noema#1199) is closed here by holding a gate from the horizon check through the commit.
- Tests added (REQ-ENV-013, REQ-ENV-009, INV-22, INV-37): `internal/server/clock_test.go`.
- Hand mutants: 10; 9 killed. Survivor: removing the commit gate's read lock changes no observable answer (the advance also waits for the dispatch); only the race detector would see it.
- Found (V): mock_ledger keeps a held dispatch NOT_YET_KNOWN after the horizon, so the kit's horizon probe (noema#1433) would read it as unmeasured. V's A1043 horizon fix was not pushed when this was written.
- Found, not fixed (older than this session): `synthetic/mock_record/scripts/test_record_conformance.py` fails 1 of 4 here: the contract in the tree requires `subject_ref` on apply (A886), and mock_record does not take it. A contract-valid apply is refused until it does.
- Debt entries: none.

## Pre-work for the next agent
- Exact next step: the kit adapter for mock_record and mock_ledger (notes in the README); V decides whether mock_ledger drops on advance too.
- Do not touch: `services/`, `deploy/` (IL), `contracts/`.

# Session 2026-12-09 (A886 subject_ref) · ENV-25

## Session summary
- What changed (PR links): noema#1248: `apply` and `find_effect` take `subject_ref`, as `action-connector.v1` requires. Parameters naming another subject than the grant are `REFUSED` `SUBJECT_MISMATCH`; a key used for another subject is refused, never `DUPLICATE`; `find_effect` for another subject's key is 409, as on mock_ledger. This closes the finding of the previous session. Red aa24b4f5, red-check noema#1453.
- Why: A886.
- Tests added (REQ-CAP-007, INV-33, INV-37): `internal/server/subject_ref_test.go`; the conformance script sends `subject_ref`.
- Open: the two reads do not yet take `tenant_id`. `contracts` fails on the capability-name guard; it is going to a ruling. No CI job runs `synthetic/mock_record/scripts/test_record_conformance.py` (`.github/workflows/vellum-profile.yml`).

# Session 2026-12-09 · ENV-25 · A1047

- The tel scope scan allows exactly `synthetic/mock_record/` and `status/ENV-25.md` (negative tests; a planted file elsewhere is found). `test_record_conformance.py` moved into `synthetic/mock_record/scripts/` so it falls under that path. The `vellum` job now runs it. Passed 4 of 4 locally against PostgreSQL 17.
