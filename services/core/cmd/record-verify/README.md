# services/core/cmd/record-verify

Date: 2026-12-06 · Status: built job command with CI tests; has no persistent database to verify yet

## What this is for

The chain verifier job. It is a small command over the Record verifier (`record/verify`): it recomputes every hash, projection column and payload hash, checks every signature and the chain head, and on a break counts it, turns that tenant's kill switch on and raises the alert (REC-05). CI runs it on every merge against the CI database; a nightly workflow runs it again on a freshly built database. The Record is tamper-evident within the POC threat model, never immutable.

## Tasks and requirements

- REC-06 – Chain verifier run in CI on every merge and nightly – Ready (tasks.csv; code and CI steps exist)
- REC-05 – Chain verification – In progress, blocked=true; REC-08 – Authenticated Record writers – Done; REC-07 – Record-head anchoring – Backlog, blocked=true
- PERD: REQ-AUD-001, REQ-AUD-005, REQ-AUD-006. SoT: INV-11, POC-FR-12. DEC-2026-10-17 (OD-06).

## What is done

- Reads only `NOEMA_RECORD_VERIFY_DATABASE_URL` (a credential: never printed). `preflight` refuses any login that is not a `record_verify` member, is a superuser, or holds INSERT, UPDATE, DELETE or TRUNCATE on `record_event` or `record_chain_head`.
- Runs `verify.Verifier.Run` under a 10-minute deadline; prints one `RECORD_CHAIN_BREAK` per finding and a last `RECORD_VERIFY_RESULT`; never a finding's description or event content.
- Exit 0: every tenant verified and at least one existed. 1: a chain break (wins over unreadable). 2: could not verify (no URL, refused login, unreachable database, no tenant). Unknown is never a pass.
- `TestRecordVerifyCI*` in `ci_test.go` build a SYNTHETIC Record with the real appender and run this command as its own process: the clean Record exits 0 and each planted tampering (edited row, edited hash, edited payload, broken prior hash, missing sequence, reordered pair, dropped tail) exits 1. The `core` workflow step "Chain verifier job on the CI database (REC-06)" runs them; `record-verify-nightly.yml` runs the command on a schedule.

## What is not done

- It does not verify a persistent database (GitHub runners have none); the nightly job verifies one it builds.
- It does not file an issue or page anyone; the alert routing is open on REC-06 (`status/REC-06.md`).
- It does not check the chain head against an exported checkpoint (REC-07) or replay decisions; it never repairs a chain.
- It is not built into the core image (Dockerfile).

## Blockers and constraints

Protected CODEOWNERS path (both founders); Tier 1. Needs the pgsodium extension for tests that append events (the Record trigger fails closed without it). AGENT-13: no secret or event content in output.

## What it needs

A persistent environment database and a verification login; REC-07 for anchoring; alert routing decisions.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/verify`, `record/chain` | verifier and appender used | [record](../../record/) |
| Nightly workflow | scheduled run | [record-verify-nightly.yml](../../../../.github/workflows/record-verify-nightly.yml) |
| Core workflow | per-merge run | [core.yml](../../../../.github/workflows/core.yml) |
| `internal/testpg`, `internal/recordsig` | build the test Record | [internal](../../internal/) |

## How to run its tests

`cd services/core && go test -race -count=1 ./cmd/record-verify`. Against a database: `NOEMA_RECORD_VERIFY_DATABASE_URL=... go run ./cmd/record-verify`.

## Sources and gaps

Read: old README (kept), file list, workflow step names. Not run: tests. tasks.csv says REC-06 is Ready although the CI wiring exists.
