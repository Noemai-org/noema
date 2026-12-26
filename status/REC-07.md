# Session 2026-11-19 WAT · REC-07

## Session summary
- What changed (PR links): noema#784. Security kind CONFIRMATION_REFUSED added to record-event.v3 `SecurityKind`, `chain.securityKinds` (new `SecurityKinds()` accessor), the regenerated Go, Pydantic and TypeScript models, and one valid fixture.
- Why: the Founder's order of 19 Nov 2026 (A362 to A376, interim, relayed, not yet committed): a refused confirmation reply is recorded as SECURITY_EVENT CONFIRMATION_REFUSED.
- Risks, and how they are contained: additive enum member; v1 and v2 untouched; no sub-reason field; no body content in the event.
- Tests added (REQ, INV, US or EC IDs): REQ-AUD-001 (set equals schema, typed list, rapid draws the kind, v3 = v2 + one kind, fixture valid).
- Regression cases added: none (no bug).
- Debt entries: none.
- Conflicts raised: none. The vendored PERD 32.2 extract already lists kinds the schema lacks; not touched.

## Pre-work for the next agent
- Exact next step: noema#754's route lane adds `RefusalRecorder.Refuse` (object_ref = confirmation request id, actor = session principal, payload `{}`).
- Open questions (owner): none.
- Files to read first: `services/core/record/chain/types.go`, `contracts/schemas/record-event.v3.json`.
- Do not touch: record-event.v1 and v2.

# Session 2026-12-24 · REC-07 (IO, RELEASE 4: finish REC-07 — A2020)

Branch `feat/REC-07-anchoring-run` from `origin/main` (ac3e6da5c). Red commit `9b65ef9ab`. All data SYNTHETIC. Wording: tamper-evident.

## Audit before build (AGENTS §3a)

tasks.csv REC-07 (owner C2+AG, REQ-AUD-007, inputs REC-05, SEC-14): "Record-head anchoring implemented in the POC: chain heads anchored on a schedule and at every run boundary to the approved write-once store; the verifier proves the chain matches every anchor". Done when: "An offline chain rewrite in a test database is detected against the anchors; the word used is tamper-evident". SEC-16 done_when: the weekly check on the real bucket read green at a named run id, a Founder who restored the six `ANCHOR_*` values named; "until then the status says unknown, not pass". Merged PRs for it on main: #1153 (the library). Branches `feat/REC-07-anchor-publisher` and `feat/REC-07-confirmation-refused-kind` are merged work (the first slice; the CONFIRMATION_REFUSED kind of the 19 Nov session).

| done_when / A2020 item | What `main` satisfied at ac3e6da5c | Missing |
|---|---|---|
| Publisher: head to the store, retries, missed-anchor alert and metric, `Run` on an interval | `record/anchor/publisher.go:116` Publish, `:196` Tick, `:223` Run, `:261` Sleep; tests `publisher_test.go` | nothing (library) |
| Schedule and retry budget with no default | `record/anchor/config.go:34` `LoadConfig(data, packID)` over the pack's `anchor_limits.json` | nothing |
| S3 client, put-only writer and read-only reader, stdlib SigV4 | `record/anchor/s3.go` (`NewS3`, `Put`, `List`, `Get`) | nothing |
| Checker: live chain against every anchor (mismatch, truncated, malformed) | `record/anchor/checker.go:52` `Check` | the newest matching anchor was not named (no "last anchor time") |
| A command that RUNS the anchoring on a required interval, store settings from file-mounted config, refusing on absent values | none (`record/anchor/README.md`: "no command runs it yet"; grep found no importer) | built: `cmd/record-anchor` verbs `publish`, `publish-once` |
| The verifier calls the anchor checker | none (`record/verify/verify.go:212` `check` has no anchor step; comment only) | built: `Verifier.Anchors` |
| A command that verifies a published anchor | none (`cmd/record-verify/job.go:91` verifies the chain only) | built: `cmd/record-anchor verify` |
| A stored verification result | none (`docs/design/console-metrics.md`: "record-verify stores no result") | built: migration 0199 (placeholder number), `verify.PGResultStore` |
| A status read: per tenant last anchor time, last result, CURRENT / STALE / UNKNOWN with a required tolerance | none ("No anchoring status read exists", `docs/design/managed-key-service.md`) | built: `record/anchorstatus`, `cmd/record-anchor status` |
| Anchors at every run boundary | library only (`KindRunBoundary`); no caller in the benchmark runner | NOT done here (not in the brief) |
| SEC-16: the weekly check on the real bucket green | `.github/workflows/anchor-aws.yml`, `aws_integration_test.go`; the six `ANCHOR_*` values are absent | Founder action; stays "unknown, not pass" |

### Overlap check (§3b)

Open PRs (186 on two pages of `gh api repos/noemai-org/noema/pulls?state=open`) were scanned file by file. Paths I touch: `record/anchor/*` (no open PR), `record/verify/*` (none), `cmd/record-verify` (none, unchanged), `platform/db/tenant_isolation_test.go` (none), `migrations/0199*` (none), new `record/anchorstatus/`, `cmd/record-anchor/`. `record/chain`: I add one new file (`read_tenant.go`); #1777, #1745, #1710, #1696 edit `chain.go`/`types.go`, so there is no textual overlap. #1540 touches `record/bundle/anchors.go` only. No stack needed: cut from `origin/main`.

## Session summary
- What changed: one new command, `cmd/record-anchor` (verbs `publish`, `publish-once`, `verify`, `status`); `record/anchor` gains `LoadStoreSettings` (file-mounted store identity) and `Result.Newest`; `record/chain` gains the exported `ReadTenantChain`; `record/verify` gains `Anchors` (the anchor check, in the same snapshot) and `Results` (append-only stored result) and three break kinds; new package `record/anchorstatus` (the typed status read and the PG source); migration `0199_record_verification_result.sql` (PLACEHOLDER number, A2008) and one reviewed exception in the tenant-isolation guard.
- Why: A2020 and the REC-07 done-when; A1894 needs "Record chain heads anchored" to be checkable.
- Risks, and how they are contained: see "Decisions" below. The verifier's login gains INSERT on one table (the reviewed `verificationAppends` exception: exact policy `FOR INSERT TO record_verify WITH CHECK (true)`, grant INSERT only, UPDATE/DELETE/TRUNCATE refused by the 0001 triggers). `cmd/record-verify` is unchanged and writes nothing.
- Tests added (REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001, REQ-OPS-003; INV-11, INV-12): `record/anchor/newest_test.go`, `settings_test.go`; `record/verify/anchors_test.go`; `record/anchorstatus/status_test.go`, `pg_test.go`; `platform/db/record_verification_result_test.go`; `cmd/record-anchor/job_test.go`, `ci_test.go`.
- Regression cases added: none (no defect found in existing code).
- Debt entries: none new. Conflicts raised: one reading to confirm (below), no CONFLICT block.

## Decisions I took (each for the Architect to confirm or replace)
1. **Stored result is an append-only table, not a Record event.** The verifier is read-only on the Record and a result about the Record written into the Record is circular; the console wants a stored source (`health.record_verification`). The table is tenant-keyed, forced row security, triggers refuse update/delete/truncate, newest by insertion order (a clock that jumped back keeps its newest run last).
2. **Tolerance is a duration** (`NOEMA_ANCHOR_CURRENCY_TOLERANCE_S`, required, no default). `docs/design/managed-key-service.md` says "the anchor interval times a Founder-set tolerance"; the Founder sets one value either way, and no number is in the code. CURRENT needs both the newest matching anchor AND the verification that saw it within the tolerance, so a stale verification can never carry a fresh-looking anchor.
3. **`ANCHOR_MALFORMED` does not stop the tenant; `ANCHOR_MISMATCH` and `ANCHOR_TRUNCATED` do.** A malformed object under a tenant's prefix cannot be removed from a write-once store, so halting on it would stop the tenant for ever. It is alerted, counted and stored (the status is then STALE, never CURRENT). Safer reading otherwise: all three halt; say so if preferred.
4. **Chain outcome is stored apart from the anchor outcome**, so an anchor finding is never shown as a chain break.
5. **A tenant with events and no anchor, an unreadable store and an unchecked store are never a clean `verify`** (exit 2). A tenant with no events has no head, so its status reads STALE `NO_ANCHORS` (nothing to anchor is not "current").
6. **Least privilege per process:** `publish*` reads only the writer's file, `verify` only the verifier's, `status` no store file at all. `status` needs no store value: with none stored every tenant is UNKNOWN.
7. **The migration number is a placeholder (0199).** A2008: renumber at merge time; nothing else in the file changes.

## Red-first evidence
Red commit `9b65ef9ab` (tests plus compiling stubs). Run locally with the sandbox shim: 38 tests failed in 5 packages (list in the PR body), each on an assertion (stub returns, absent table). A770: "red not observed in CI: queue" for that commit; I re-ran it locally and its failure is the evidence. Test corrections made in the green commits (none weakens a check): a test clock that can run backwards for the clock-jump case (`clock.Manual` ignores negative steps), the PG test's FINDINGS row given its one finding (the table now enforces it), the clean-run fake reporting its anchor outcome, a fixed instant instead of `time.Now` in the db test (golint `clock` rule), and `status` taking the required run timeout like the other verbs.

## Adversarial QA checklist (what I ran)
- Hand mutants (22; script `scratchpad/mut/run.py`, each edit shown with the test that killed it, all KILLED): M1 future stamp counted newest; M2 mismatching anchor can be newest; M3 empty secret accepted; M4 malformed halts; M5 anchor check skipped; M6 store failure swallowed; M7 truncation reported as mismatch; M8 `>=` at the tolerance; M9 no tolerance allows CURRENT; M10 future stamp allowed; M11 newest by stamp not by order; M12 stale verification allowed; M13 trust reads every tenant's result; M14 verifier granted UPDATE; M15 OK outcome that read no anchor accepted; M16 status exits 0 with an UNKNOWN tenant; M17 verify ignores a tenant with no anchor; M18 nothing anchored exits 0; M19 login check lets the administrator through; M20 publisher reads the verifier's file; M21 a default run timeout; M22 the store's error text printed.
- Boundary and fault cases: wrong tenant (another tenant's anchors and results never count; RLS refuses a read across tenants), replay (a second run appends, never overwrites), crash/failure at each step (head read, put, alert, store of the result: a failed store is an error and the other tenants are still stored), a lying store (hidden newest anchor only makes the tenant look older; a stamp from the future is never the newest), clock jump (back and forward, in the checker, the verifier and the reader), empty and oversized inputs (empty file, bad region/bucket, oversized tolerance), a login that can write the Record (refused), a credential or store error in the output (markers planted, never printed).
- Try-to-break: an attacker with database power who rewrites the tail and moves the head back passes the chain verifier (test proves it passes without anchors) and is caught by the anchor (`ANCHOR_TRUNCATED`, tenant stopped); an attacker who can write the store can only add objects (the store is write-once), a forged matching anchor needs the head hash; a store outage cannot make a tenant look current.
- `gofmt -l` empty; `go vet ./...` clean; `go build ./...`; golint `[]`; neutrality guard exit 0 with the same 3370 findings as `main`; `GOTOOLCHAIN=go1.24.13 go test -race -count=1` on the touched packages (see the PR body for the counts); the shim-affected failing set is identical on `main` and on this branch for `platform/db`, `migrations`, `record/chain` and `record/keyannounce`.

## Index rows to add (for the IO's one index change)
- `services/core/README.md` / `docs/architecture.md`: `cmd/record-anchor` (REC-07, REQ-AUD-007: runs the anchoring, verifies against the anchors, prints the status); `record/anchorstatus` (REC-07: the typed status read); migration `0199_record_verification_result.sql` (placeholder number).
- `docs/db_schema.md` (generated): table `record_verification_result`.

## Pre-work for the next agent
- Exact next step: the Founder restores the store's `ANCHOR_*` values (SEC-16), then the `anchor-store` Environment runs `anchor-aws.yml`; a deployment mounts the writer, verifier and DSN files and sets the limits file, the pack id, the run timeout and the tolerance (all Founder or deployment values). Trust's key-and-anchoring check (SEC-24 PR 7) calls `anchorstatus.Reader`; UI-08 grants the `console_read` login SELECT on `record_verification_result`.
- Open questions (owner): the run-boundary call in the benchmark runner (not in this brief); the tolerance value and its form (Founder, Architect); whether a malformed anchor should halt (Architect).
- Files to read first: `services/core/cmd/record-anchor/README.md`, `record/anchorstatus/status.go`.
- Do not touch: `cmd/record-verify` (unchanged on purpose), the merged migrations.

## 2026-12-25 · SR blocking finding, EL P1/P2 (A2220)
- Finding: the verifier read the chain from its snapshot and listed the anchors live afterwards, so an anchor published in between named a sequence the snapshot lacked and read as `ANCHOR_TRUNCATED`; `halts()` then stopped a healthy tenant.
- Red first (own commit, run locally on Postgres with the pgsodium shim, which is not committed): `TestAnAnchorPublishedWhileTheVerifierWorksIsNotATruncationAndDoesNotHaltTheTenant` (the store publishes one more anchor, and the events it anchors, during its first listing). It failed with a BREAK, 2 anchors, 1 finding.
- Fix: `anchor.Checker` gains `List` and `CheckListed` (`Check` is both, unchanged for other callers); `verify.AnchorChecker` is those two; `Verifier.check` lists before it opens the snapshot and compares after. A listing that fails is still an ERROR report after the chain is checked. The offline-rewrite test (a truncated Record against a listed anchor) still gives `ANCHOR_TRUNCATED` and stops the tenant. Hand mutant: listing inside the snapshot again fails the new test.
- SR's runbook line: added to `services/core/cmd/record-anchor/README.md` ("When the verifier stops a tenant"). The recovery rule for a well-formed but wrong anchor is an open Architect decision and is stated as open, not invented.
- EL P2 (`ANCHOR_MALFORMED` does not halt): decision 3 above stands (a malformed object in a write-once store cannot be removed, so halting would stop the tenant for ever); owner Architect, still open. EL P2 (`record_verify` holds INSERT on the result table and the publisher uses the same login, so a compromised publisher can append a forged OK row): not changed here; a separate login for the verifier's writes is a migration and role change that needs the Architect's ruling. Flagged, not fixed.
- Migration 0199 is a placeholder and takes the next free number at merge (A2220). Independent migration read: C1.
- Tests: `record/verify`, `record/anchor`, `record/anchorstatus`, `cmd/record-anchor` pass locally with the shim.

# Session 2026-12-26 10:50 WAT · REC-07 · G2 · `main` is red on the tenant tests

## Session summary
- What changed: the reviewed lists of PLT-11 name `record_verification_result`; the test that seeds each tenant table leaves an identity column to the database. Tests only.
- Why: noema#1793 merged with the table of 0199 while the PLT-11 lists of `main` did not know it. `TestEveryTenantTableHasOnlyTheReviewedGrants` and `TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt` fail on `main` `d95897061`.
- Found by the whole suite: `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` and `TestPoolsAreOpenedOnlyInTheReviewedFiles` fail too. `cmd/record-anchor/pg.go`, `record/anchorstatus/pg.go` and `record/verify/anchors.go` are now listed. All three run on the one pool of `cmd/record-anchor`, the `record_verify` login; its preflight refuses any other login.
- What was reviewed: 0199 grants SELECT and INSERT to `record_verify` and SELECT to `trust_rw`, which reads its own tenant's rows; C1 read the migration (noema#1793). The lists say that and no more.
- Risks, and how they are contained: a list entry that is too wide or too narrow fails the test (tried: `record_verify` with SELECT only).
- Tests added: none; the two tests above are the red. No assertion is weakened. Debt entries: none.
- Conflicts raised: 0199 was a placeholder number (A2008) and merged as it was. It stays, because an applied migration is never renamed. Migrations 0103 to 0127, still to merge, apply after it: a database that holds 0199 first ends with the same catalog as a fresh one (a scratch test on noema#1830's files, not committed).

## Pre-work for the next agent
- Exact next step: none here. Open questions (owner): whether later migrations keep the free numbers below 0199 (Architect).
- Files to read first: `services/core/platform/db/tenant_matrix_spec_test.go`.
