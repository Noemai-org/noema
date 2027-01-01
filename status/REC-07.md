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

# Session 2026-12-26 · REC-07 · A2261: every all-tenant reader holds SELECT only

## Session summary
- What changed: new `tenant_readers_select_only_test.go` in `platform/db`: for every role in `allTenantReaders` it reads the effective privilege from the catalog (table level, then column by column; through membership and PUBLIC) over every relation of the public schema, and fails on any INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES or TRIGGER that is not in `reviewedReaderWrites`; a listed write the catalog no longer shows fails too. The `allTenantReaders` comment now says what is true.
- Red `REC-07: red, every all-tenant reader holds SELECT only` (seen locally with the pgsodium shim): `record_verify UPDATE on tenant.kill_switch`. The result INSERT is already off record_verify (migration 0200, this PR), so the test finds one write.
- Decision (A2223), for the Architect to confirm: that UPDATE has a reviewed reason that is already committed: the verifier halts a tenant on a proven break (REC-05, REQ-AUD-005, Founder decision D5, A71; migrations 0006, 0017, 0030), and A2240 keeps that halt for a mismatch or a truncation. Removing the privilege would need a second verifier login and its wiring (a design change), so I kept it as the one listed exception and added `TestTheVerifierHaltIsSetOnly` (the guard trigger is ENABLE ALWAYS; the policy's WITH CHECK is `kill_switch`), so the exception stays a set and never a clear. If the Architect wants the halt moved to its own login, it is a separate change.
- Regression cases added: `TestEveryAllTenantReaderHoldsSelectOnly`, `TestTheVerifierHaltIsSetOnly`.

## Pre-work for the next agent
- C1 reads migrations 0200 onward (A2261). SR reads the PLT-11 change.

# Session 2026-12-26 · REC-07 (IO, agent R4: the Record event contract of a correction, own PR; #1882 is not edited)

Branch `io/anchor-contract` from `origin/main`. Ruling (A2301 to A2306 message): the Record event of a correction is SECURITY_EVENT with kind ANCHOR_CORRECTED, in its own contract PR (AGENT-15, additive). All data SYNTHETIC.

## Session summary
- What changed: `ANCHOR_CORRECTED` added to `SecurityKind` of record-event v3, v4, v5, v6 (in place, additive: the rule of FIELD_TRUNCATED); `chain.securityKinds`; regenerated Go/Pydantic/TS; one valid fixture per version, three invalid v3 fixtures; shape refusals; `v1-public-surface.json` (reconstruction.v3/v4 list the kinds by reference); pins updated as for FIELD_TRUNCATED; `contracts/README.md` section with the migration note; INVENTORY row.
- Red: commit `28da27891b1d874a6a057fd5edd9b859ce72913e` (tests only). First failing assertions: `test_security_kinds_v3.AnchorCorrectedKind` (kind absent from the four schemas, no fixture), `test_record_event_v3` (the exact list), Go `TestTheSecurityKindsAre...AnchorCorrected` (`types_test.go:157`, the writer's kinds lack ANCHOR_CORRECTED). Run locally; red not observed in CI (A1737).
- Shape (smallest safe): no new member, no payload definition. tenant = tenant_id; correction = object_ref `cor_<32 hex>` (stem of the correction's key, derived from the wrong key and version ID); corrector = actor; time = at; body = {} (the reason stays in the signed document: no free text).
- Open points (not decided): (1) emitter: `admin` + operator actor in the fixture; the Architect may want `core-record`; (2) `SECURITY_EVENT` stays 3.0 in record-event-versions.json (no per-kind payload slot), a typed payload is a later change; (3) #1882's adapter matches by object_ref alone.
- Risks: the v3 file is edited in place (precedent: FIELD_TRUNCATED, A664), so its pinned hash moved in two tests; a consumer with a closed kind list must add the value.
- Not run: CI; the Playwright console suite (no UI change).

## What #1882 must change to emit it (not edited here)
- `anchorcorrect.Recorder.RecordCorrection(ctx, actor, doc)`: append SECURITY_EVENT, `kind=ANCHOR_CORRECTED`, `object_ref = "cor_" + <32 hex of doc.Key(), i.e. correction-<hex>.json>`, `actor` = the operator principal, payload `{}`, emitter per open point (1). Written before the object is stored (PERD 32.4).
- `verify.CorrectionEvidence.Holds(ctx, tenant, fc)`: a read on the Record for a SECURITY_EVENT of that tenant with `kind=ANCHOR_CORRECTED` and `object_ref = "cor_" + <32 hex of fc.Key>`.
- Merge this PR first (or stack on it): `chain` refuses an unlisted kind.

## Pre-work for the next agent
- Exact next step: #1882 builds the Recorder adapter and the Holds read against this shape.
- Do not touch: record-event.v1 and v2.

# Session 2026-12-26 · REC-07 (IO, agent R6: #1882 emits and reads ANCHOR_CORRECTED)

Branch `io/anchor-emit` from `origin/feat/REC-07-correction-anchor` (#1882, head `1a56d43d6`), merged with `origin/feat/REC-07-anchor-corrected-kind` (#1934, the contract; one conflict, in this file, both sections kept). Ruling A2301 to A2306 (IO's message of 26 Dec 2026): the Record event of a correction is SECURITY_EVENT kind ANCHOR_CORRECTED. All data SYNTHETIC. Local commits only.

## Audit (section 3a)
| done_when | main / branch already has | missing |
|---|---|---|
| the Recorder appends the event before the object is stored | `Corrector.Correct` calls `Recorder.RecordCorrection` before `Store.Put` (correct.go, test `TestACorrectionIsSignedWithTheRecordKeyRecordedFirstAndThenStored`, with a double) | the production Recorder |
| the verifier honours a correction only on Record evidence | `verify.CorrectionEvidence` port, nil is fail closed (`corrections.go`, B1) | the production port |
Overlap check (3b): paths touched are `record/anchor/correction.go`, `record/anchorcorrect/*`, `record/verify/*`, `cmd/record-anchor/pg.go`, all on #1882's own branch; #1934 touches the contract only. No other open PR was found on `anchorcorrect` or `verify/correction*`.

## What changed
- `anchor.CorrectionRef(key)`: "cor_" and the 32 hex of `correction-<32 hex>.json`; false for any key that is not a correction's (one derivation for the writer and the reader).
- `anchorcorrect.RecordWriter` (the Recorder): appends SECURITY_EVENT, kind ANCHOR_CORRECTED, object_ref = the reference, no payload, actor `admin:<principal>`, emitter `admin`, in one transaction of the operator's tenant on `controlplane.Logins` (the tenant admin emitter login), then commits. Refuses: any part not configured (no defaults), no principal, a document of another tenant than the operator's (INV-12). `Corrector.Correct` was already record-then-store, so a failed append stores nothing (PERD 32.4, EC-E16).
- `verify.RecordEvidence` (the production `CorrectionEvidence`): one SELECT EXISTS on `record_event` for the tenant, event_type SECURITY_EVENT, kind ANCHOR_CORRECTED, object_ref = the reference, as the verifier's own login. False for no event, another tenant, another correction, another kind or type, and for a key that is not a correction's or not under the tenant's prefix (no question put to the database). An error for a Record that cannot be read or a port with no database.
- `cmd/record-anchor/pg.go`: the verifier it builds wires `RecordEvidence` on its existing login. (Not wired in `cmd/record-verify`: that command has no anchors, so no correction reaches it.)
- Stale comments in `correct.go` and `corrections.go` ("adapter not built") corrected.
- Identity: no new key and no new identity. The emitter is `admin`, the identity that already writes the operator's security events (`controlplane.Switch`, KILL_SWITCH_CLEARED), with the same tenant admin login and the same appender signer.
- Grants: none needed. `record_verify` already holds SELECT on `record_event` with an all-tenant policy (migrations 0006, 0018). No migration.

## Red-first evidence
- Red `e1d5be56c` (tests plus compiling stubs), run locally on PostgreSQL with the pgsodium shim (not committed); red not observed in CI (A1737). First failing assertion: `recorder_test.go:124` ("anchorcorrect: not built") in `TestTheRecorderAppendsTheCorrectionsEventAsTheAdminEmitterNamingTheOperator`; also failing: `TestWhenTheAppendFailsNothingIsStoredAndARetryRecordsOnce`, `TestWhatTheCorrectorRecordsIsWhatTheVerifiersEvidenceReads`, `TestTheEvidenceHoldsWhenTheRecordHoldsTheCorrectionsEvent` (`correction_evidence_test.go:71`), `TestAnotherTenantsEventIsNotEvidence` (control), `TestAMalformedKeyOrReferenceIsNotEvidence` (control), `TestWhenTheRecordCannotBeReadTheEvidenceIsAnError` (`:161`), `TestTheVerifierHonoursACorrectionOnlyOnTheRecordsEvent` (the "holds the event" and "cannot be read" cases).
- Green `93d8865b7`.
- Wiring red `a800e1c96`: `pg_wiring_test.go:19`, "Corrections is <nil>"; green `939b7543c`.

## Adversarial QA checklist
- Hand mutants (script `scratchpad/mutR6/run.py`; the touched packages' tests): KILLED: M1 evidence ignores the tenant; M2 ignores the kind; M4 ignores the reference; M5 true on a query error; M6 no tenant-prefix check; M7 reference accepts any key; M9 always true; M10 nil DB is false; M11 reference without `cor_`; M12 recorder skips the tenant check; M14 actor is the emitter, not the operator; M15 never commits; M19 no logins proceeds; M20 no correlation source proceeds; M21 another kind. DETECTED BY A HANG (the mutant leaves a transaction open, the next append waits; the run was stopped at 300 s and counts as a failure): M13 append error swallowed; M18 no appender proceeds. SURVIVED, all four equivalent behind another check: M3 (no event_type filter: the chain refuses a kind on any event but SECURITY_EVENT, so the filter is defence in depth), M8 (no row is false: `SELECT EXISTS` always returns one row), M16 (no principal: the appender refuses the actor "admin:" anyway), M17 (zero timeout: `context.WithTimeout(0)` fails the call anyway). I kept the redundant checks; the survivors are not weaknesses of a test.
- Boundary and fault cases: wrong tenant (document of another tenant; another tenant's event under the same reference; a key under another tenant's prefix), another correction (other version, other key), other kind and other event type under the same reference, upper-case and short references, empty key, a path in the key, the Record unreadable (error, and through the verifier: ERROR report, nothing honoured), the append failing (nothing stored, chain unchanged, a retry records once and stores once), no login for the tenant, an incomplete writer, no principal.
- Try-to-break: an attacker who can write the anchor store can plant a correction document but cannot make the Record hold its event (the document must also verify under the Record key); an event for another tenant or another correction does not count; a retry after a failed store appends a second event of the same reference (harmless: the evidence is "exists").
- Not done / open: see the list below.

## Open points (updated)
1. Emitter: `admin` with the operator as actor (as KILL_SWITCH_CLEARED). The Architect may want `core-record`; the evidence matches by tenant, kind and reference only, not by `written_by`, so a move needs one new writer and no change in the reader. Left as the brief orders.
2. A correction that is stored twice (a retry after a failed store) leaves two events with the same reference; the Record holds both (append-only). Not a problem for the evidence.
3. The Recorder is not yet composed into any command or route (the operator's console action and the token's verifier are not built); only the verifier side is wired (`cmd/record-anchor`).
4. A2301 to A2306 are the IO's message of 26 Dec 2026, not yet committed to `docs/decisions/`.
5. Still open from the earlier sections: the tolerance value, whether a malformed anchor should halt, the verifier's separate login for the result writes.

## Pre-work for the next agent
- Exact next step: compose `anchorcorrect.RecordWriter{Logins: <the ops composition's tenant admin logins>, Appender, CorrelationID, Timeout}` where the operator action's route is built (UI/ops stack), after the contract PR #1934 merges (the chain refuses an unlisted kind).
- Do not touch: the merged migrations, record-event v1 and v2.

Secret scan note: gitleaks flagged a SYNTHETIC S3 version ID literal in the red test (generic-api-key); the string was replaced by a derived value and the local history of the five commits was rewritten before anything was pushed (the SHAs above are the rewritten ones). `gitleaks_range.py` over `origin/feat/REC-07-correction-anchor..HEAD`: no leaks found.
Not run: the UI typecheck and Playwright (no UI change), the contract tests beyond `tools/contracts/validate.py` (no contract change here; #1934 owns it), CI. The `record/chain`, `record/keyannounce` and six `platform/db` failures are the known pgsodium-shim set (signature-forgery and receipt tests); `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` failed once on this change and passes after the inventory line was added.


---

# Session 2026-12-29 · REC-07 (the void column, its own small PR)

## Session summary
- Built: migration `0239_record_verification_result_voided.sql` (the number is a claim above the open claims 0230 to 0238; main's highest is 0229; the first to merge keeps it, A2304, A2355). `record_verification_result` gains `anchor_voided` (integer, NOT NULL, default 0, at most `anchors_checked`). Test: `platform/db/record_verification_voided_test.go`. No role, grant or policy change: the writer's table-level INSERT of 0228 covers the column; the verifier and a tenant's trust login read it.
- Why a count and no per-finding table: the verifier (the correction PR's `AnchorReport.Voided`) keeps a voided finding as a marker count; a row per finding would be a second Record-like store with no reader. The Record's own evidence of a voiding is the correction's `ANCHOR_CORRECTED` event and the earlier FINDINGS row, both append-only.
- Not built (stacked on the correction PR, which owns `AnchorReport.Voided` and the verifier): `PGResultStore.Store` writing the count and the status reader reading it. They land after that PR merges, in the same small shape: one more column in the INSERT and the SELECT. Until then every row has the default 0 and reads as before.
- Red `5c0ee4277` (the column did not exist; first failing assertion: `the column anchor_voided: no rows in result set`; red not observed in CI: queue).
- Tests (REQ-AUD-007, REQ-SEC-004, INV-11, INV-12): the column shape; good and bad counts (more voided than anchors read, negative, NULL, on NO_ANCHORS, NOT_CHECKED and ERROR results); a voided finding is never deleted or unmarked (an UPDATE lowering or raising it, a DELETE of the row and a TRUNCATE are refused for the writer, the verifier and the administrator, and the row and its count are still there); the verifier cannot write a result; the verifier and the tenant's own trust login read the count; the writer holds INSERT and nothing else on the column.

## Attack
- Hand mutants of the migration, each caught: no `voided_part` check; no `>= 0`; nullable column. A fourth, a check that voided exists only on OK or FINDINGS, survived because 0199 already makes the other outcomes read none (so `voided_part` covers them); it was removed, not kept as dead text.
- Replay and concurrency: the column is part of one INSERT; nothing reads then writes. Wrong tenant: row security is unchanged (a tenant's trust login reads its own rows only; asserted). Wrong identity: the verification login still holds no INSERT (asserted). Forgery: a writer that is taken over can write a count, as it can write any result; that is the A2240 trade, and the count only ever adds a marker (a count cannot make a finding disappear: findings are their own column and the status reads them).
- Not run: the six `platform/db` tests that need the real pgsodium extension (`sig_test.go`) fail under the local shim and are not related; CI runs them. `record/chain` tests (no change).

## Pre-work for the next agent
- Exact next step: after the correction PR (REC-07 operator action) merges, write `AnchorReport.Voided` in `PGResultStore.Store` and read it in `record/anchorstatus`, test first. Renumber 0239 if another migration merged first.
- Do not touch: merged migrations 0199 and 0228.


---

# Session 2026-12-29 · REC-07 (the void store write and the reader)

## Session summary
- Built (STACKED ON [#1959](https://github.com/Noemai-org/noema/pull/1959), also folds in [#2008](https://github.com/Noemai-org/noema/pull/2008)'s branch by merge commit, A2381): `PGResultStore.Store` writes `AnchorReport.Voided` into `anchor_voided` (one more column and parameter in the INSERT); `PGSource.Latest` reads it; `anchorstatus.Record.Voided` and `Status.Voided` are `*int`, so nil is "No data" and never zero; `record-anchor status` prints `anchors_voided` (a number, or `null`). A voided count never changes the state (it is not a finding, so it does not halt).
- Red `0a6c437c5` (first failing assertion: `stored voided counts [0], want [1]` in `TestTheVoidedCountOfARunIsStoredWithItsResult`; the anchorstatus and record-anchor tests did not compile; red not observed in CI: queue).
- Tests (REQ-AUD-007, REQ-AUD-005, REQ-SEC-004; INV-11, INV-12, INV-21): `record/verify/corrections_void_store_test.go` (a run that voided one stores 1; a run that voided none stores 0); `record/anchorstatus` (`TestTheVoidedCountIsCarriedAndNeverInventedAsZero`, `TestAVoidedCountDoesNotChangeTheState`, `TestTheStoredVoidedCountIsReadBack` through a tenant's own login); `cmd/record-anchor` (`TestStatusShowsTheVoidedCountAndNullWhereThereIsNone`: 2, stored 0, not carried, no result).

## Attack
- Hand mutants, each caught: the INSERT writes a constant 0 (verify test); the source drops the count (`r.Voided = nil`, pg test); the reader replaces nil with a zero (`new(int)`, status test); the status line omits the count (job test).
- Wrong tenant and wrong identity: the read goes through the same `record_verification_result` query, bound to the login's tenant by row security (unchanged, asserted by the existing test); the verifier's own login still cannot store a result (existing test).
- Replay and clock skew: each run is its own appended row and the newest by insertion order is read, as before; a skewed clock changes no count. A taken-over writer can write any count, as it can write any result (the A2240 trade, in 0239's notes); the count cannot hide a finding, which has its own column that decides the state.
- Not run: the six `platform/db` tests that need the real pgsodium extension fail under the local shim (unrelated); `record/chain`; CI.

## Pre-work for the next agent
- Exact next step: the console metric that shows `anchors_voided` (UI-08 owns the `console_read` grant); renumber 0239 if another migration merges first.
- Do not touch: merged migrations 0199 and 0228.
# Session 2026-12-29 · REC-07 (C1, A2389: the identity id of record_verification_result)

## Session summary
- What changed: new forward migration `0230_record_verification_result_id.sql` and its tests `services/core/platform/db/record_verification_result_id_test.go`. Finding of the independent read of 0199 (https://github.com/Noemai-org/noema/pull/1793): any role holding INSERT may set the GENERATED ALWAYS identity `id` with `OVERRIDING SYSTEM VALUE`, and `record/anchorstatus/pg.go:27` reads the newest result as `ORDER BY id DESC LIMIT 1`. A BEFORE INSERT trigger now replaces the id with the sequence's next value. 0199 and 0228 are not edited.
- Audit (AGENTS 3a): main had no guard on the id: `record_verify_result` (0228) holds INSERT; the table has no id trigger. Nothing else in the done-when exists on main.
- Why: a taken-over result writer could hide every later verification behind one high id (and collide with the sequence later).
- Risks, and how they are contained: the trigger function is SECURITY DEFINER (needed: the writer has no sequence privilege), search_path pinned, no EXECUTE for anyone but the owner (probed on a real non-superuser migration login: the writer cannot call the function or `nextval`). ENABLE ALWAYS, so `session_replication_role = replica` does not skip it (a test). Each row takes two sequence values (the identity default, then the trigger): ids are monotone with gaps; nothing reads an id except to order by it. The number is a claim (A2383).
- Tests added (REQ-AUD-007, REQ-SEC-004; INV-11, INV-21): `TestAnIdTheWriterNamesIsReplacedByTheSequencesNext`, `TestAnIdNamedUnderReplicaRoleIsReplacedToo`. Red commit `665fa39b5` (locally: stored id 9000000000, second run id 1, the newest by id is the first run); green is the next commit.
- Checked locally: those two tests, the guard tests (`TestEveryTenantTable*`, `TestEverySecurityDefiner*`, `TestRolePermissionMatrix`, `TestNoMigrationAfter0001CreatesARole`), the writer and reader tests of 0228, and `record/anchorstatus`; plus a probe as the real non-superuser migration login (override insert and plain insert both succeed, stored ids 1 and 3, trigger state `A`). Not run: tests that need `pgsodium` (`record/verify`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`): they fail here on the missing schema and CI is the authority.
- Regression cases added: the two tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL's independent read of 0230; renumber at merge if another migration took 0230 first (a renumber needs no new read).
- Files to read first: `services/core/migrations/0230_record_verification_result_id.sql`.
- Do not touch: 0199 and 0228 (merged).
