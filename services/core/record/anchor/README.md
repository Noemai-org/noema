# services/core/record/anchor

Date: 2026-12-24 · Status: built and tested library; `cmd/record-anchor` runs it (REC-07 slices 2 to 4); no real store value is configured, so SEC-16 stays unknown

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
- `StoreSettings` and `LoadStoreSettings` read one store identity (region, bucket, key id, secret) from a file-mounted, strict document: every member required, no default, no value in an error.
- `Checker.Check(tenant, rows)` names the newest anchor that matches the live chain (`Result.Newest`, skipping a stamp after its optional `Clock`), and lists every anchor version, reads each by key and version ID and reports `ANCHOR_MISMATCH`, `ANCHOR_TRUNCATED` or `ANCHOR_MALFORMED`. An unreadable store is an error, never a pass.

## What is not done

- The benchmark runner's run-boundary call is not made.
- The retention check (the store's).
- No real bucket has been read or written by this code: the store's `ANCHOR_*` values are the Founder's to restore (SEC-16).
- The old README says the adopted limits "take force when docs#270 merges (A843)"; the files read do not record that merge.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1. Schedule and retry budget are Founder data (AGENT-16).
- `aws_integration_test.go` runs only with the six `ANCHOR_*` variables of the `anchor-store` Environment; restoring them is a Founder action (SEC-16).

## What it needs

The Founder's store values (SEC-16); the run-boundary call in the benchmark runner.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | rows to compare | [../chain](../chain/README.md) |
| `record/verify` | calls the checker for every tenant and stores the result | [../verify](../verify/README.md) |
| `cmd/record-anchor` | runs the publisher and the verification | [../../cmd/record-anchor](../../cmd/record-anchor/README.md) |
| `record/bundle` | will add an anchor check when this lands in a command | [../bundle](../bundle/README.md) |
| Anchor limits (pack data) | schedule and retry | [../../../../packs/fintech/limits/anchor_limits.json](../../../../packs/fintech/limits/anchor_limits.json) |
| Store spike | S3 Object Lock evaluation | [../../../../deploy/spike/anchor-store](../../../../deploy/spike/anchor-store/README.md) |
| CI | AWS check and core | [anchor-aws.yml](../../../../.github/workflows/anchor-aws.yml), [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race -count=1 ./record/anchor`. The AWS bucket check is skipped without the `ANCHOR_*` variables.

## Sources and gaps

Read: old README, `checker.go`, `status/REC-07-anchor.md`, tasks.csv, workflow header. tasks.csv says REC-07 is Backlog while code and tests are on main: the plan record lags the code.

## The correction anchor (A2241, approved as A2243)

`Correction` is a document of its own kind, stored under the same tenant prefix, that names a wrong anchor by key and store version ID, gives a reason and carries the Record key's signature (`correction.go`). `Checker` reads an object at a correction's key apart from the anchors: it is not counted as an anchor and is never the newest; one that is not a valid correction of this tenant at its own key is a malformed object (`Result.Findings`); the valid ones are returned in `Result.Corrections`. The checker holds no key, so it checks the form only: the signature and the key are the verifier's (`record/verify/corrections.go`). The operator's action that writes one is `record/anchorcorrect`.
