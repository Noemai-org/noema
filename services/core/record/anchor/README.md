# record/anchor

**What it does.** Anchors each tenant's chain head outside Postgres and proves the live chain still matches every anchor. Task REC-07. Updated 2 Dec 2026.

**REQs.** REQ-AUD-007 (D19), with REQ-AUD-005 and REQ-AUD-006. SoT: INV-11, INV-21, OD-06. The wording stays "tamper-evident" (D20): an anchor lets a later reader find a rewrite; it does not prevent one.

**How it works.**
- `Document` (tenant, sequence, head hash, kind `SCHEDULED` or `RUN_BOUNDARY`, run ID, time from the clock) is written as RFC 8785 bytes at `anchors/v1/<tenant>/<seq>-<kind>[-<run>].json`.
- `Publisher.Publish` reads the head, writes the document with the put-only `Putter`, and returns it only when the store answered with a version ID. Any failure is retried with doubling backoff up to `Config.MaxBackoff`; when the attempts are spent it raises `Alerts.AnchorMissed`, counts `noema_record_anchor_total{kind,result}` and returns `ErrMissed`. A missed anchor is never reported as anchored (SEC-14 A6).
- `Publisher.Tick` anchors every tenant as `SCHEDULED`; `Run` ticks on `Config.Interval`. A run boundary calls `Publish(..., KindRunBoundary, runID)`.
- `Config` has no defaults: schedule and retry budget are Founder data (AGENT-16). The adopted values (A838: 1 hour, 5 attempts, 15 s per attempt, backoff 2 s doubling to 60 s) are pack data in `packs/fintech/limits/anchor_limits.json`, pinned by the pack manifest; `LoadConfig` reads and validates them. They take force when docs#270 merges (A843).
- `S3` speaks plain S3 with SigV4 from the standard library (no new dependency). The endpoint is `https://s3.<region>.amazonaws.com`, derived from the region; nothing else sets it. The writer credential is put-only; the verifier's is a separate read-only one (SEC-14 P3, P4).
- `Checker.Check(tenant, rows)` lists every anchor version with ListObjectVersions, reads each by key and version ID and compares it with the live chain: `ANCHOR_MISMATCH` (the hash at that sequence differs), `ANCHOR_TRUNCATED` (the chain is shorter), `ANCHOR_MALFORMED` (the object is not the document its key names). An unreadable store is an error, never a pass.

**Not built here.** The call from `record/verify` and its kill switch and alert (slice 2); the command that runs the publisher and the run-boundary call from the benchmark runner (composition, EL); the retention check (the store's, P5).

**Tests.** `cd services/core && go test -race -count=1 ./record/anchor`. The AWS test bucket check needs the six `ANCHOR_*` variables of the `anchor-store` Environment and is skipped otherwise.
