# Session 2026-12-25 · SEC-24 outage summary (A2133)

## Session summary
- What changed: one summary Record event after a signing outage, `SIGNING_OUTAGE_RECOVERED` at record-event.v4 minor **4.18** (A2133, A2139, A2141, A2018; all Interim). The port `platform/signoutage`, the tracker `record/outage` over a new table `signing_outage` (migration `0150`, a PLACEHOLDER number), the contract, the served payload, and the four places where a signing failure already refuses work: the Record appender (`RECORD_APPEND_SIGNING`), Trust's Decision Record (`DECISION_RECORD_SIGNING`) and grant issuance (`GRANT_ISSUANCE`), Execution's receipt at E11 and in the sweeper (`RECEIPT_SIGNING`). The sweeper (`controller.Recover`) settles after each pass.
- Why the number is 4.18: noema#1745 holds 4.8 to 4.14, noema#1797 4.15, noema#1839 (A2135) 4.16. Checked with the REST API on 25 Dec 2026 before and after the coordinator's message: no open pull request held 4.18 or higher. The branch merges `origin/feat/TRU-RELEASE-2c-rulings` (#1839), and the pull request is stacked on it.
- Stacked: base `feat/TRU-RELEASE-2c-rulings` (#1839), which contains #1797. #1777's managed signer is NOT merged; the port is what it can implement later.

### Design decisions (the brief asked to decide and document)
1. **Where the start is kept: a table, not the Record.** While a signing service is down the Record cannot be signed either, so a refusal cannot be written to it, and a refusal before dispatch leaves nothing else behind. Deriving the start from `TRUST_REFUSED` or `OUTAGE`-like events is therefore impossible in the one case that matters. `signing_outage` (tenant-scoped, row security forced, immutable start, counts that only grow, never deleted) is the smallest durable thing. Migration number 0150 is a PLACEHOLDER: no open PR used it; the PR that merges takes the next free one (A2008).
2. **What ends an outage.** There is no debounce and no threshold (AGENT-16). An outage is a refusal followed by the recovery of what it refused. Because a managed deployment has one key per power, "any signing success" would end a Trust outage whenever Execution signed, and write one event per refused grant. So each refused class has a flag, set by a success of that class and cleared by a later refusal of it; the outage ends when every class it refused is recovered. A class that never signs again keeps the outage open: the summary waits for it (stated limitation, below).
3. **Exactly one event per outage.** `Settle` locks the oldest ended outage without a summary (`FOR UPDATE`), appends the event with the chain appender in the same transaction and writes the event's ID into the row in that transaction; a unique index (tenant, summary_event_id) and the row guard back it. Two sweepers: the second waits, then finds none. A failed append (signing down, a database error) rolls everything back: the outage stays with its counts and the next call retries.
4. **Tenant.** The database takes the tenant from the login; every function takes the tenant as a check argument and refuses (42501) a different one. An outage is a tenant's; its event is on the tenant's own Record.
5. **The emitter.** `Tracker.WrittenBy` is the emitter of the pool's login (core-execution when the sweeper runs it). The summary's actor is the emitter itself.
6. **The tracker's own signing is not counted.** The `Appender` given to the `Tracker` has no `Outage`, so retries of the summary are not refused work.
7. **A failure to report never changes the refusal**: it is joined to the signing failure (`signoutage.Join`); `Recovered` never fails the signing that succeeded (the tracker logs its own failure).
8. **No new timeout invented**: `Tracker.Timeout` is a required setting with no default (as `Ledger.RollbackTimeout`); a tracker without it refuses to act. The composition of the tracker in `cmd/core` is NOT done (see "Not done").

## Audit (AGENTS 3a)
| done_when (brief) | what `main`/the base already satisfied | what was missing |
|---|---|---|
| A2133 event type, payload, additive minor after #1745 | nothing (no outage type, `OPS_ALERT_RAISED` is a different, unused type) | built: contracts, v4/v5/v6, table row, served payload, fixtures |
| A2018 refusal before dispatch, open attempt after | `controller.Recover` writes OUTCOME_UNKNOWN (`execution/controller/recover.go`); E11 failure returns an error with the attempt open | the report of both, and a summary |
| one event per outage, restart, double recovery | none | table, lock, unique index |
| core + contracts only | | no `.github`, `deploy`, packs or connectors touched |

Overlap check: open PRs touching my non-test paths: #1839 and #1797 (contracts, base), none on `record/outage`, `platform/signoutage`; `trust/recorder`, `execution/controller`, `record/chain/chain.go` are touched by other open branches (EXE-18/G2 stacks) in other places; my changes there are three small hunks (a field and a call at each signing site).

## Tests added
- `tools/contracts/test_sec24_record_event_v418.py` (REQ-AUD-001; AGENT-15): table row, last type, closed object, closed class set, counts, id shape, timestamps, no provider text; fixtures `SigningOutageRecoveredPayload__*` (3 valid, 10 invalid, v4 and v6); pins in the existing contract tests updated by names and counts only.
- `services/core/platform/signoutage` (classes equal the contract's).
- `services/core/record/outage/tracker_test.go` (real PostgreSQL, real chain): summary content; double recovery and four concurrent sweepers write one; nothing refused → no event; a class still down → no event; restart mid-outage; wrong tenant and two tenants; unknown class; clock jump (end before start) refused; table refuses end-before-start, shrinking counts, reopening, delete, truncate, a change after summary; a failed append (signing down; a lying signature) loses nothing and is retried; a crash at each step of Settle; the appender reports a refused append and its recovery; a tracker without its settings refuses.
- `execution/controller/outage_port_test.go` (A2018): receipt signing down after dispatch: written once, attempt open, refusal reported once, sweeper recovers, nothing resent; a failure to report is joined; a good run reports recovery only.
- `trust/recorder/outage_port_test.go`: decision record and grant signing refusals by class, recovery reported, report failure joined.
- Record events asserted: `SIGNING_OUTAGE_RECOVERED` at 4.18 (decoded schema_version, payload, actor, written_by) and the chain verifies.

## Conflicts raised
- None new. Coordinator's number collision (4.16, 0105) resolved by moving to 4.18 and 0150 on the base of #1839.

## Not done, stated
- The `Tracker` is not composed in `cmd/core` (no sweeper caller exists in `cmd/core` today: A2030 / #1748; `Timeout` has no value to give: AGENT-16). Until composed, no writer has an `Outage` and nothing is reported.
- No class for a confirmation request (no confirmation request is signed in this tree; A2009's branch). A new class is a new minor.
- A class that never signs again after an outage keeps it open; a tenant with no further traffic of that class gets its summary at the next success of it. Per process: another process's pending class is learnt from the database when this one first calls `Recovered`.
- The local sandbox has no `pgsodium`; with the shim the database accepts every signature, so `TestAFailedAppendLosesNothingAndIsRetried/lie` (a signer that lies) cannot pass locally (it fails with "Settle wrote 1"); it is judged by logic and by CI.

## Index rows to add (for the IO)
- `services/core/platform/README.md`: `signoutage` — the port by which work that a signing failure refused is reported; `record/outage` — the tracker and the one summary event.
- `services/core/migrations/README.md`: `0150 signing_outage` (PLACEHOLDER) — what a signing outage refused, until its summary event is written (SEC-24, A2133).
- `docs/architecture.md`: `SIGNING_OUTAGE_RECOVERED` (record-event.v4 4.18), `record/outage`, `platform/signoutage`.

## Pre-work for the next agent
- Exact next step: compose `outage.Tracker` and set `Outage` on the appender, the Trust writer and the controller in `cmd/core` once #1748 gives the sweeper its caller and the Founder gives the call timeout; renumber `0150` at merge.
- Do not touch: `0013`, `0072` (A2014).

## Adversarial QA (what was run)
Hand mutants, each reverted after its run; the test that killed it and its first failure line:
| # | Mutant | Killed by | First failure |
|---|---|---|---|
| M1 | summary row never marked | `TestDoubleRecoveryAndTwoSweepersWriteOneEvent` | four sweepers wrote 26304 events |
| M2 | an outage ends when ANY refused class recovers (SQL) | `TestNoEventWhenNothingWasRefusedOrWhileAClassIsStillDown` | grant issuance is still down and Settle wrote 1 |
| M3 | refusal does not check the tenant (SQL) | `TestWrongTenantIsRefusedAndTenantsAreKeptApart` | a refusal counted for another tenant |
| M4 | a second refusal is not counted (SQL) | `TestOneSummaryEventAfterRecoveryGivesStartEndAndWhatWasRefused` | refused GRANT_ISSUANCE = 1, want 2 |
| M5 | a check violation is not read as an end before the start | `TestAnEndBeforeTheStartIsRefusedAndTheOutageStaysOpen` | an end an hour before the start: (raw database error) |
| M6 | the appender does not report a refused append | `TestTheAppenderReportsARefusedAppendAndItsRecovery` | Settle wrote 0 |
| M7 | the appender does not report a recovery | same | Settle wrote 0 |
| M8 | the controller does not report a refused receipt | `TestAReceiptThatCannotBeSignedAfterDispatchIsReportedAndRecoveredBySweeper` | refusals reported [] |
| M9 | the sweeper does not settle | same | recovered [..] settle [] |
| M10 | the report failure is dropped, not joined | `TestARecoveryIsReportedAndAFailureToReportIsJoined` | the error hides one of the failures |
| M11 | a grant signing failure is not reported | `TestAGrantThatCannotBeSignedIsRefusedAndReported` | refused [] |
| M12 | no required timeout | `TestATrackerWithoutItsSettingsRefusesToAct` | no timeout: context deadline exceeded |
| M13 | the summary's start is the end | `TestOneSummaryEventAfterRecoveryGivesStartEndAndWhatWasRefused` | start == end |
| M14 | contract: a count of 0 admitted | `test_sec24_record_event_v418.py` | `test_a_count_is_a_whole_number_of_one_or_more (count=0)` |

Try-to-break pass: a clock that jumps back (end before start refused, outage stays open); a tenant that names another (refused by the database, 42501); a retry storm of one sweeper (one event); a restart in the middle (the counts are in the database); a signer that fails the summary's own append (nothing lost, retried); a crash after the append and before the commit (rolled back together); a refusal that arrives after recovery (a new outage, never reopens the ended one: the table refuses it).

# Session 2026-12-28 · SEC-24 · merge of #1839's head (3856e5711), which carries main a18216d30 and #1797's 944f9fcb5

## Session summary
- What changed: merged `feat/TRU-RELEASE-2c-rulings` (3856e5711). The first to merge keeps its numbers: minor 4.14 (main), 4.15 (#1797) and 4.16 (#1839) stand as they are; this PR keeps only its own minor, **4.18**: the event type SIGNING_OUTAGE_RECOVERED, the last of RecordEventType, after POLICY_NO_RULE_MATCHED (4.14), with SigningOutageId, SigningRefusedCounts and SigningOutageRecoveredPayload. Every list and count that named the last type moved with it (types[-5:], 77 to 78 event types in the versions test, the governed-lists test, schema_versions_test.go, payload allow-list 33 to 34), the versions table gains the row, and `reconstruction.v4.json` carries the SIGNING_OUTAGE_RECOVERED entry LAST in `PayloadEntry.allOf` so the indexes the v1 pin names do not move (the same rule #1797 followed for DECISION_MADE). `chain.Appender` and `recorder.Config` keep both main's fields (Observe, Freezes) and this PR's Outage port. Generated files and the two reconstruct goldens were regenerated, not edited.
- Migrations: `0150_signing_outage.sql` and the inherited `0105_investigation_shadowed_end.sql` keep their numbers (neither collides with main's 0220 to 0225; `Migrate` accepts the gap).
- Tests run: 1083 contract tests; codegen and shape-refusal checks; go vet ./...; `record/reconstruct` (with -update for the goldens, then without), `record/export`, `internal/contracts`. Two tests fail only under the local pgsodium shim, and fail the same on this PR's previous head (`TestAFailedAppendLosesNothingAndIsRetried`, `TestTheDatabaseRefusesAnEventSignedAsAnotherVersion`): CI has the real extension.
- Open: the neutrality guard reports `contracts/schemas/capability-evidence-record.v2.json: workflow_term:case 4 > baseline 0`, inherited from #1839 (see its status file); an Architect decision.
