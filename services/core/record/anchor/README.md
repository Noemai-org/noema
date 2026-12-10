# services/core/record/anchor

Date: 2026-12-06 · Status: built and tested library (slice 1 of REC-07); no command runs it yet

## What this is for

A hash chain kept only in Postgres can be rewritten by someone with database power. This package copies each tenant's chain head to a write-once object store outside Postgres (S3 Object Lock) and later proves the live chain still matches every stored anchor. It makes a rewrite detectable; it does not prevent one, so the wording stays "tamper-evident" (D20).

## Tasks and requirements

- REC-07 – Record-head anchoring in the POC – Backlog, blocked=true (tasks.csv); `status/REC-07-anchor.md` says slice 1 was in review (noema#1153) and the package is on main
- SEC-14 – Evaluation of the write-once anchor store – Done
- SEC-16 – Anchoring confirmed running (a Founder restores the `ANCHOR_*` values) – Unassessed
- PERD REQs: REQ-AUD-007 (D19), REQ-AUD-005, REQ-AUD-006, REQ-OPS-003. SoT: INV-11, INV-21, OD-06.

## What is done

- `Document` (tenant, sequence, head hash, kind `SCHEDULED` or `RUN_BOUNDARY`, optional run ID, time from the clock) is written as RFC 8785 bytes at `anchors/v1/<tenant>/<seq>-<kind>[-<run>].json`.
- `Publisher.Publish` reads the head, writes with a put-only `Putter` and returns only when the store gives a version ID. It retries with doubling backoff; when spent it raises `Alerts.AnchorMissed`, counts `noema_record_anchor_total{kind,result}` and returns `ErrMissed`. `Tick` anchors every tenant as `SCHEDULED`; `Run` ticks on an interval.
- `Config` has no defaults. The adopted values (A838: 1 hour, 5 attempts, 15 s per attempt, backoff 2 s doubling to 60 s) are pack data in `packs/fintech/limits/anchor_limits.json`; `LoadConfig(data, packID)` reads and validates them; the caller passes the id of the pack it loaded, which has no default and is compared with the document's `pack_id` (A1050, INV-14).
- `S3` speaks plain S3 with SigV4 from the standard library (no new dependency); the endpoint derives from the region. The writer credential is put-only, the verifier's is separate and read-only.
- `Checker.Check(tenant, rows)` lists every anchor version, reads each by key and version ID and reports `ANCHOR_MISMATCH`, `ANCHOR_TRUNCATED` or `ANCHOR_MALFORMED`. An unreadable store is an error, never a pass.

## What is not done

- No command runs the publisher, and the benchmark runner's run-boundary call is not made (grep finds no importer outside this folder).
- `record/verify` does not call the checker, its kill switch or its alert (slice 2).
- The retention check (the store's).
- The old README says the adopted limits "take force when docs#270 merges (A843)"; the files read do not record that merge.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1. Schedule and retry budget are Founder data (AGENT-16).
- `aws_integration_test.go` runs only with the six `ANCHOR_*` variables of the `anchor-store` Environment; restoring them is a Founder action (SEC-16).

## What it needs

A composition command (EL); the verify integration; the Founder's store credentials; the run-boundary call in the benchmark runner.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | rows to compare | [../chain](../chain/README.md) |
| `record/verify` | will call the checker | [../verify](../verify/README.md) |
| `record/bundle` | will add an anchor check when this lands in a command | [../bundle](../bundle/README.md) |
| Anchor limits (pack data) | schedule and retry | [../../../../packs/fintech/limits/anchor_limits.json](../../../../packs/fintech/limits/anchor_limits.json) |
| Store spike | S3 Object Lock evaluation | [../../../../deploy/spike/anchor-store](../../../../deploy/spike/anchor-store/README.md) |
| CI | AWS check and core | [anchor-aws.yml](../../../../.github/workflows/anchor-aws.yml), [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race -count=1 ./record/anchor`. The AWS bucket check is skipped without the `ANCHOR_*` variables.

## Sources and gaps

Read: old README, `checker.go`, `status/REC-07-anchor.md`, tasks.csv, workflow header. tasks.csv says REC-07 is Backlog while code and tests are on main: the plan record lags the code.
