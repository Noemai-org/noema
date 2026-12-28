# services/core/internal/testpg

Date: 2026-12-06 · Status: test-only helper; used by 117 test files

## What this is for

Starts a throwaway PostgreSQL server for tests that need a real database (no in-memory fakes, REQ-TST-004). If `NOEMA_TEST_DATABASE_URL` is set it uses that; otherwise it starts a server from PostgreSQL binaries on the machine on a private directory and free port, and removes it at exit. If neither exists the test fails; it never silently skips. It also makes per-tenant logins and runs an end-of-test scan of the Record.

## Tasks and requirements

- DEBT-01, DEBT-04, DEBT-05, DEBT-07 – cited in code; debt register ids, not in tasks.csv.
- EVD-03 – Sealed context snapshots – Done (tasks.csv); REC-05 – Chain verification – In progress, blocked; EXE-08 – receipt verification – In progress, blocked.
- PERD: REQ-TST-004. SoT: AGENT-12, AGENT-13.

## What is done

`testpg.go`: `Main` (call from `TestMain`), `ServerURL`, `NewDatabase`, `VerifierLogin`, `EvidenceVerifyLogin`, `TenantLogin`, `EmitterLogin`, `DecisionDocJSON`. `intent.go`: `AdmitIntent` stores the SYNTHETIC intent a stand-in's grant is for, because a spend refuses a grant with none (INP-01). `scan.go`: after every test database, `ScanRecord` fails the test if a stored Record event holds a payload string with a digit run over four (A184, A154); `AllowUnguardedRecord` exempts a test that does it on purpose. `bootstrap_test.go` checks many databases can be made at once on a fresh server.

## What is not done

Nothing stubbed found. Tests that append Record events also need the pgsodium extension in the server (stated for `cmd/record-verify`); this package does not provide it.

## Blockers and constraints

Tests only; no production code imports it. `AllowUnguardedRecord` may be called only by the test that needs it and must explain why in a comment.

## What it needs

PostgreSQL server binaries or `NOEMA_TEST_DATABASE_URL`; pgsodium for Record tests.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/db`, `platform/outbox` and most store packages | test callers | [db](../../platform/db/) |
| `record/payloadguard` | defines the scan rule | [payloadguard](../../record/payloadguard/) |
| `migrations` | applied to each test database | [migrations](../../migrations/) |
| CI | `core` workflow builds a database image for tests | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./internal/testpg/`.

## Sources and gaps

Read: `testpg.go` header and function list, `scan.go` header, import grep. How CI supplies pgsodium: not read in detail.
