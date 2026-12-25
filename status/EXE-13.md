# Status · EXE-13

One dated section per session (AGENTS §9). Other EXE-13 sessions append their own sections; none is overwritten.

# Session 2026-12-22 12:40 WAT · EXE-13 (EL worker w1570, noema#1573: the writer tells the tripwire observer of a stale-version void)

## Session summary
- What changed (PR links): noema#1573 (`feat/EXE-13-ledger-observe`). `main` merged in (no rebase). One conflict, in `services/core/execution/ledger/rollback_internal_test.go`: this branch's seven stale-version note tests and main's `TestASlotAtALaterEpochRestsOnAbsenceAndTheFirstDoesNot` (UND-GW1, A1662) were both appended at the end; both kept unchanged. No non-test file conflicted; `complete.go` and `ledger.go` merged cleanly.
- Why: A1744/A1745 order: merge main into the pull request, no rebase, re-run CI.
- Dependency on noema#1570: none. This change reads the grant's own `principal_id` (INV-12) and hands it to `VoidObserver.ObserveStaleVersion(principal, at)`; it does not read or write `principal_ref` of GRANT_VOIDED and does not change the event's minor. It can merge before or after noema#1570.
- Risks, and how they are contained: unchanged from the pull request's own description (observer panic, a failed or slow principal read, a cancelled caller context: each tested). `ObserveTimeout` has no default (AGENT-16); its value is not set here (OD-P-153 values stay Founder data, A1721).
- Tests added: none in this session (the red `a90e50e29` is the pull request's own).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Adversarial QA (AGENTS §12)
- Local runs at the merge head: `go vet ./execution/ledger/`; `go test ./execution/...` all ok, the Postgres tests run through Testcontainers (`TestOnlyAStaleVersionReceiptIsObserved`, `TestAStaleVersionVoidsTheSpentGrantTogetherWithItsReceipt` and the five other stale-version tests ran, not skipped); `gofmt -l` clean; `python3 -m unittest tools.packcheck.test_manifest -k hard_code` OK; gitleaks over `origin/main..HEAD`: no leaks.
- No behaviour changed in this session, so no new hand mutants; the pull request's own mutants are in its description.
- `git diff --stat origin/main...HEAD`: `execution/ledger/complete.go`, `ledger.go`, two ledger test files, and this file.

## Pre-work for the next agent
- Exact next step: EL updates the PR body's Status line and asks SR once (Tier 1: `execution/`), subject to the A1586/A1590 order recorded in the PR body.
- Open questions (owner): the Steward's change request for the allowlist named in the PR body (A1590), if still open.
- Files to read first: `services/core/execution/ledger/complete.go`.
- Do not touch: `GrantVoidedPayload` (noema#1570 owns `principal_ref`, now minor 4.7).

# Session 2026-12-22 12:25 WAT · EXE-13 (EL worker w1570, noema#1570: principal_ref on GRANT_VOIDED)

## Session summary
- What changed (PR links): noema#1570 (`feat/EXE-13-principal-ref`). `main` merged in (no rebase). `main` had taken record-event.v4 minor 4.6 for EFFECT_SLOT_DISPATCHED (noema#1516, A1662), so this pull request's change, the optional `principal_ref` on `GrantVoidedPayload` (A1530, A1586), is renumbered to the next free minor, **4.7**. main's 4.6 definition and text are not touched (`EffectSlotDispatchedPayload` equal in v4 and v5; `test_gw1_record_event_v46.py` passes unchanged).
- Why: two different minors cannot share the number 4.6 (AGENT-15). The renumber changes the number only: nothing on `main` defines `principal_ref`, and the member's meaning, type (`common.v1` `PrincipalId`) and optionality are unchanged.
- Files the merge resolution changed beyond `main`: `contracts/schemas/record-event.v{4,5}.json` (descriptions: main's text kept, a Minor 4.7 sentence appended; v4 and v5 byte for byte, A1062), `contracts/README.md` (main's 4.6 section kept, this change's section is 4.7), `contracts/record-event-versions.json` (GRANT_VOIDED 4.7; "minors 4.1 to 4.7"), `tools/contracts/drift.py` (PAYLOAD_MINOR 4.7), `tools/contracts/test_rec21_record_event_v46.py` renamed `..._v47.py`, `test_rec18`, `test_rec20`, `execution/ledger/ledger_test.go` (two test names and SQL say 4.7), `internal/contracts/record_event_versions_test.go`; regenerated `event_minor_gen.go` and `event_minor.py` (`tools/codegen/generate.py --write`, then `--check` OK); golden `record/reconstruct/testdata/governed_body.v4.json` regenerated with `-update` (A752: only GRANT_VOIDED's `schema_version` 4.5 to 4.7 and the chain hashes that follow; checked by script; no assertion edited).
- Risks, and how they are contained: a reader of an older copy of the schema refuses a GRANT_VOIDED that carries `principal_ref` (closed object; stated in the migration note). No writer fills the member yet (the writer change is not in this pull request). No threshold, TTL or limit is touched (OD-P-153 values stay Founder data, A1721).
- Tests added: none new in this session (the red `1cdda64b4` and its tests are the pull request's own); renumbered tests listed above.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none. The minor-number clash is resolved by renumbering, not by a meaning change.

### Adversarial QA (AGENTS §12)
- Local runs at the merge head: `python3 tools/contracts/validate.py` (141 schemas, all PASS including drift); `python3 -m unittest discover -s tools/contracts` (763 tests OK); `go test ./internal/contracts/ ./record/... ./execution/...` all ok, with the Postgres tests run through Testcontainers (the two `...AtMinor47` ledger tests ran, not skipped); `python3 -m unittest tools.packcheck.test_manifest -k hard_code` OK; gitleaks over `origin/main..HEAD`: no leaks.
- Hand mutants (each seen caught locally, then reverted): GRANT_VOIDED back to 4.6 in the table (caught: `validate.py` enum drift FAIL, and 3 failures in `test_rec18` and `test_rec21`); `principal_ref` dropped from the v5 copy only (caught: 2 failures in `test_rec21`).
- Boundary cases kept by `test_rec21_record_event_v47.py`: a session id, a service name, no prefix, empty, null, a number and 37 characters are refused; a 4.5 payload with no member stays valid.
- `git diff --stat origin/main...HEAD`: contracts, generated models, the reconstruction allow-list and golden, the two ledger tests, tools/contracts, and this file.

## Pre-work for the next agent
- Exact next step: EL updates the PR body (minor 4.7, not 4.6) and asks SR once (Tier 1: `contracts/`, `record/`). The writer that fills `principal_ref` is noema#1573 or a later pull request, which must say 4.7.
- Open questions (owner): none new.
- Files to read first: `contracts/README.md` (minor 4.7 section), `tools/contracts/test_rec21_record_event_v47.py`.
- Do not touch: main's minor 4.6 (`EffectSlotDispatchedPayload`).

# Session 2026-12-23 WAT · EXE-13 (EL worker w1828, noema#1570: A1828 carry of minor 4.7 into record-event.v6)

## Session summary
- What changed (PR links): noema#1570 (`feat/EXE-13-principal-ref`). `main` merged in (`cf56a67df`, no rebase; conflicts in `record-event-versions.json` and `drift.py` resolved with main's v2/v6-aware text and this branch's "4.1 to 4.7"). A1828 (Architect, 23 Dec 2026, interim until the Steward commits): v6's `GrantVoidedPayload` is v5's definition with the optional `principal_ref`, its reference read from `common.v3` (`83b5d89c4`); three v6 fixtures; README migration note. Two test-shape changes (`cd43238ac`): `test_v5_is_not_edited` strips the reviewed list `V5_ADDITIVE_MINORS` and compares with the SAME `V5_SHA256`; PCK-07's pinned 73 becomes v4's own count.
- Why: after main's BEN-39 P1d (record-event.v6 and the v5 hash pin), a v4 minor that is copied into v5 failed `test_v5_is_not_edited` and `test_v6_carries_every_v5_definition_unchanged` (seen on `cf56a67df`). A1828 rules how both are kept.
- The reviewed list (all minor 4.7, A1530, A1586, A1828): the member `/$defs/GrantVoidedPayload/properties/principal_ref` with its exact value; the text 4.7 appended to `/description`; the two runs of text 4.7 inserted into `/$defs/GrantVoidedPayload/description`. Each must be present exactly as listed (once) or the test fails.
- Risks, and how they are contained: a list entry could hide an edit; it cannot, because each entry pins the exact member or text and `test_the_strip_refuses_an_addition_that_is_not_as_reviewed` proves a different one fails; `test_v5_is_written_in_the_format_the_strip_re_serialises` proves the compare is a compare of bytes. GRANT_VOIDED's writer version stays 4.7 (A1768); v6 gains no type.
- Tests added: the two strip tests above (A1828, AGENT-15). Regression cases added: none. Debt entries: none.
- Conflicts raised: none new; the PR's CONFLICT (v5 hash pin) is resolved by A1828.

### Adversarial QA (AGENTS §12)
- Red: on `cf56a67df` (merge, before the fix) `test_v5_is_not_edited` and `test_v6_carries_every_v5_definition_unchanged` fail; after `cd43238ac` both pass.
- Hand mutants (each caught, then reverted): the member entry dropped from the list; `ensure_ascii=True` in the re-serialisation; the exactly-once check disabled; a one-character edit to v5's title; v6 without `principal_ref`.
- Local runs: `python3 -m unittest discover -s tools/contracts` (869 OK); `validate.py` (153 schemas, drift PASS); `tools/codegen/generate.py --check` OK; `go vet ./...`; `go test ./internal/... ./record/... ./execution/...` ok; neutrality guard exit 0; packcheck `hard_code` OK; gitleaks over `origin/main..HEAD`.
- `git diff --stat cf56a67df..HEAD`: `contracts/` (v6 schema, three fixtures, expectations, README), the two generated v6 models, two tests in `tools/contracts/`, and this file.

## Pre-work for the next agent
- Exact next step: SR re-reads (a code push: merge + contract change in v6 + two test-shape changes, A1828). noema#1607 (4.9) and #1568/#1548 (4.8) carry the same helper with their own entries.
- Open questions (owner): EL files the [OPEN] on closing v4 and v5 to new types once v6 is the writer's version (A1828).
- Files to read first: `tools/contracts/test_ben39_p1d.py` (`V5_ADDITIVE_MINORS`).
- Do not touch: `V5_SHA256`.
# EXE-13 · N6 tripwires

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · EXE-13

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/execution/tripwire/**` (new), a Tier 1 migration and key for the engage-only emitter (number taken at this PR, A835), the pack rule data under `packs/**`, `docs/brake-route.md` follow-up.
- Tests first (seen failing before the code): rules are pack data with no code default; the chain-verification trigger engages the switch; only an operator clears; each firing is a Record event naming the rule; no threshold is in code. The BEN-33 case "the agent keeps acting after the brake" runs in a tripwire-engaged arm with BO's final ID (agreed with BO in this PR, A835).
- Faults: a chain-verification failure injected through the hostility proxy; an injection surge; repeated stale-version rejections.
- Record events asserted: the tripwire firing event naming the rule; `KILL_SWITCH_CHANGED` with the engage-only emitter.
- Requirement IDs: REQ-EXE-008, REQ-OPS-002; SoT: INV-03, INV-07, AGENT-16.

## Blocker and input
- EXE-12 (#1157) for the scope table and the engage path; BO's final case IDs.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-EXE-008, REQ-OPS-002; the plan row of EXE-13 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).

# Session 2026-12-22 WAT · EXE-13 (EL worker, noema#1168: merge main, renumber, the OD-P-153 default)

## Session summary
- What changed (PR links): noema#1168 (`feat/EXE-13-tripwires`, base `main`). Merged `origin/main` (no rebase; the migrations README kept both entries). Renumbered `0057_kill_switch_scope_engage.sql` to `0074_kill_switch_scope_engage.sql`: main is at 0071, 0072 is claimed by noema#1541 and noema#1580, 0073 by noema#1177. The SQL is unchanged; only the header comment and the README entry moved. The package comments (`doc.go`, `tripwire.go`) now state the default of OD-P-153 (A1705, A1721).
- Why: A1705 and A1721 (`DEC-2026-12-22-rulings-a1689-a1716` §6, `DEC-2026-12-22-rulings-a1717-a1723` §5); the Founder's assignment of the EXE-13 chain to EL with C1.
- Checked before the renumber: nothing on main engages a scope as the execution login (main's only scope function is `kill_switch_scope_apply_t` of 0055, the admin login's); no migration from 0058 to 0071 touches `kill_switch_scope`; `migrations/embed.go` embeds `*.sql` in name order and no test pins a migration number.
- Risks, and how they are contained: a renumber of a migration not on main is not an edit of a merged one (A34). SR's earlier read, if any, holds for a renumber (A1226); the independent migration read is still owed once (A685).
- Tests added: none (no behaviour change in this session). Regression cases: none. Debt entries: none. Conflicts raised: none new.

## The default (A1721) against this PR
| Part of the default | Where it stands on #1168 |
|---|---|
| Absent rules mean no auto-engage (the only silent outcome) | `New` builds a Set only from present rules; absence is no Set. The loader that decides absence is noema#1555. |
| A present rule that cannot be loaded, parsed or evaluated, or read from a verified session, refuses to load and records an error event | `New` refuses an empty or malformed set (`ErrNoRules`, `ErrRule`). The loader and the refusal event are noema#1555. |
| The brake stays engaged until an operator clears it (A799) | `kill_switch_scope_engage_t` has no off argument (`TestTheEngagePathNeverClearsAScope`); `Act` has no clear (`act_test.go`). |
| Chain-verification failure needs no threshold | It needs no rule: the Record verifier's tenant halt is unconditional (A1529, D5), untouched here. |
| Verified-session signals only; narrowest scope; never tenant-wide | `PGEngager` (noema#1555) refuses a tenant scope; the function engages only CAPABILITY or PRINCIPAL of the login's own tenant. |

## Adversarial QA
- Hand mutants: none needed (no behaviour change: a file rename, comments, a README entry).
- Boundary and fault cases run locally against Postgres 16 with pgsodium: `go test -run 'TestEveryTenantTable|Engage|TheEngagePath|TheExecutionLogin' ./platform/db` passes at 0074 (the five engage and scope tests and the tenant-table guard).
- `git diff --stat origin/main...HEAD`: `execution/tripwire/**`, `migrations/0074_kill_switch_scope_engage.sql`, `migrations/README.md`, `platform/db/kill_switch_scope_engage_test.go`, `status/EXE-13.md`.
- gitleaks over `origin/main..HEAD`: run before the push. CI: read at the pushed head (PR comment by EL).

## Open
- `last_engaged_at` (noema#1541, 0072): whichever of noema#1541 and this PR merges second makes the engage path set it on a false-to-true change (C1's open question 4, kept).
- The engage function writes `changed_by` and `changed_at` on a repeat engage, unlike `kill_switch_scope_apply_t` after noema#1177 (A866). A repeat tripwire engage of a scope an operator engaged would rename the row's last changer. Not changed here: it is a SQL change that needs its own red and the independent read. Owner: EL with C1.

## Pre-work for the next agent
- Exact next step: merge this branch into `feat/EXE-13-pack-rules` (noema#1555), then the observer (noema#1571) and the audit (noema#1554).
- Do not touch: migration 0055 (on main), the verifier's halt.

# Session 2026-12-23 06:35 WAT · EXE-13 (noema#1168, renumber)

## Session summary
- What changed (PR links): noema#1168 merged `origin/main` at `ef305b191` (no rebase; the migrations README conflict keeps both entries, main's `0072_record_event_v6_signing_label.sql` first), then renamed `0074_kill_switch_scope_engage.sql` to `0075_kill_switch_scope_engage.sql`.
- Why: noema#1580 merged with 0072; noema#1541 now claims 0073 and noema#1177 claims 0074 (A1733). A renumber needs no re-read (A1226).
- Risks, and how they are contained: the number changes only in comments: the file's first line, its "The number is a claim" comment and its README entry. The non-comment lines of the old and new file are identical (`diff` empty). The earlier section's note on `last_engaged_at` now reads as noema#1541's 0073 (A1769: 0075 here is to carry both 0073 and 0074 and set `last_engaged_at` in `engage_t`, after those merge; not done in this session).
- Ordering: the runner accepts a gap (main already lacks 0002, 0009, 0022, 0051, 0057); on main alone 0075 runs after 0072.
- Tests added: none (rename only). Regression cases added: none. Debt entries: none. Conflicts raised: none.
- QA: `go vet ./...` clean; `go test -count=1 ./platform/db/... ./execution/tripwire/...` passed against a local Postgres 16 with pgsodium (TestEveryTenantTable included); the hard_code packcheck passed; gitleaks over `origin/main..HEAD` found no leaks.

## Pre-work for the next agent
- Exact next step: A1769 after noema#1541 and noema#1177 merge: merge main, make 0075 carry 0073 and 0074 and set `last_engaged_at` in `engage_t`, and add the one test asserting all three (SQL change: one more independent read).
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0075_kill_switch_scope_engage.sql`.
- Do not touch: migration 0055.

# Session 2026-12-23 12:30 WAT · EXE-13 (noema#1168: 0075 carries 0073's stamping and 0074's repeat guard; A1769, A1826)

## Session summary
- What changed (PR noema#1168): main merged after noema#1541 (merge `c2e8045a4`, no rebase; the migrations README conflict keeps both entries, main's 0073 first). Red `38a8a8311`: new `platform/db/kill_switch_scope_engage_chain_test.go`, `TestAfterTheWholeChainBothPathsStampTheEpochAndARepeatKeepsTheAttribution`; it fails at the red (an engage through `kill_switch_scope_engage_t` leaves `last_engaged_at` at the epoch). Green: 0075's `engage_t` updates only when the scope was not engaged (`IF v_prev IS DISTINCT FROM true`) and then sets `last_engaged_at = clock_timestamp()` with `engaged`, `changed_by` and `changed_at`. Header and README entry updated.
- Decision on the base (kept `main`, not stacked on noema#1177): 0075 creates a new function, `engage_t`, and does not touch `apply_t`; it needs only 0055's table and 0073's column and grant, both on main. The repeat-keeps-attribution property of `apply_t` is already on main in 0073's body (0074 after the noema#1177 green has the same body). So the one test after the chain runs today over 0055, 0073, 0075 and, after noema#1177 merges, over 0055, 0073, 0074, 0075; it asserts the same three properties in both cases. I ran it locally over the full chain (0074 from noema#1177's green copied in temporarily, not committed): `platform/db/...` and `execution/...` all pass, both chain tests included. Either merge order is safe.
- Semantics: a tripwire's repeat engage of an engaged scope now leaves the row's attribution as the last real change set it; the tripwire still records INCIDENT_OPENED with `alreadyEngaged = true` from the returned previous state (`execution/tripwire/act.go`, unchanged), so nothing is lost from the Record.
- Why: A1769, A1826 (interim rulings, relayed): "#1168 carries both in 0075 and sets last_engaged_at, one test after the chain".
- Risks, and how they are contained: Tier 1 migration SQL change; C1 reads 0075 (A1769) and SR reads again. 0055, 0073 and 0074 are not touched.
- Tests added: `TestAfterTheWholeChainBothPathsStampTheEpochAndARepeatKeepsTheAttribution` (REQ-EXE-008, INV-03, INV-12). Regression cases: the same. Debt entries: none. Conflicts raised: none.
- Adversarial QA (local Postgres 16 with pgsodium through testpg): hand mutants of 0075, each caught by the chain test: (1) guard to `IF true` (a repeat moves the row); (2) the `last_engaged_at` stamping removed; (3) stamping with a time an hour back. Boundary cases in the test: a never-seen scope, a repeat engage through each path, a clear, a repeat clear, an engage after a clear through each path; wrong login, other tenant and no-clear-path stay covered by `kill_switch_scope_engage_test.go`, green. `go vet ./...` clean; `go test -count=1 ./platform/db/... ./execution/... ./trust/... ./cmd/ops/...` pass (TestEveryTenantTable included); hard_code packcheck OK; gitleaks over `origin/main..HEAD`: no leaks.
- CI fix: the first green head `c03f5a0d5` failed `checks` (neutrality guard, INV-14: the header comment named a source path with a banned term); the comment now says "the spend in execution", as 0073 does. Comment only; no SQL statement changed. `tools/ci/neutrality_guard.py` passes locally.
- Stacked pull requests noema#1555, noema#1571, noema#1554: none touches `migrations/` or `platform/db/`; each already conflicts with this branch in `status/EXE-13.md` only (the same before this session, at `dcbd444f4`). Not touched.

## Pre-work for the next agent
- Exact next step (EL): C1's independent read of 0075 and SR's re-read (migration SQL change).
- Open questions (owner): none.
- Files to read first: `migrations/0073_kill_switch_scope_epoch.sql`, `migrations/0075_kill_switch_scope_engage.sql`.
- Do not touch: migrations 0055 and 0073; noema#1177's 0074.

# Session 2026-12-24 · EXE-13 · G2 (noema#1168: the end-to-end probe as a committed test)

## Session summary
- What changed (PR noema#1168): `main` merged in (no rebase). New test at the end of `execution/ledger/scope_spend_test.go`: the probe the reviewer ran on this pull request and did not commit (condition 6 of the read of 23 Dec). `newWorld` of the ledger tests gains `newWorldDSN`, so that a test can open the tenant's admin login; no assertion changed.
- Why: REQ-EXE-008, INV-03, INV-17. The property was proven in two halves (the SQL stamps the epoch; the spend reads it). One test now carries one grant through both.
- What it proves, for a capability scope and for a principal scope, with the product's own logins: a firing engages through `tripwire.Act` and `kill_switch_scope_engage_t` as the execution login; the open grant and a new one are refused while the scope is engaged; the execution login cannot clear; the tenant's admin login clears; the grant issued before the engage is still refused and no spend row exists; a grant issued after the clear is spent.
- Red: this is a test of behaviour that 0075 already has, so it has no red on this head. Against 0075 without the `last_engaged_at` stamp (the state the review found) it fails: "the grant issued before the engage, after the clear: result {Spent:true ...}; want spent false".
- Risks: none to the product; no non-test file changed.
- Tests added: `TestAGrantIssuedBeforeATripwireFiredStaysDeadAfterAnOperatorClearsAndANewOneIsSpent`. Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the independent read of 0075, then the merge order noema#1177, noema#1168, noema#1555, noema#1571.
- Files to read first: `migrations/0075_kill_switch_scope_engage.sql`, the last test of `execution/ledger/scope_spend_test.go`.
- Do not touch: migrations 0055 and 0073; noema#1177's 0074.

# Session 2026-12-24 17:10 WAT · EXE-13 (noema#1168: comments follow the withdrawal of 0074)

## Session summary
- noema#1177 withdrew migration 0074, because 0073 already does all of it. Only comments that named 0074 changed here: in 0075, its README entry and one test. No statement of 0075 changed, so its independent read is not affected. The merge order no longer needs noema#1177 before noema#1168.

# Session 2026-12-24 19:10 WAT · EXE-13 (SR2's condition 5)

## Session summary
- What changed (PR noema#1168): `tripwire.New` refuses a rule on the whole tenant when the set is loaded (A1529). Before, such a rule loaded and nothing could engage it. Red `f2da0ed0a`.
- Tests changed: the synthetic rules of `tripwire_test.go` name a capability instead of the tenant; no assertion is weaker.
- Regression cases added: the line "the whole tenant" of `TestARuleThatIsNotWholeIsRefused`. Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 05:00 WAT · EXE-13 · G2 (the migration takes number 0074, A1983)

## Session summary
- What changed (PR noema#1168): `0075_kill_switch_scope_engage.sql` is now `0074_kill_switch_scope_engage.sql`, and the comments that name it follow. noema#1177 withdrew its own 0074, so the number is free. No SQL statement changed: a renumber needs no second read (A1226).
- Why: ruling A1983. The older sections of this file keep the number the file had then.
- Tests: `platform/db`, `execution/tripwire` and `execution/ledger` pass. Regression cases added: none, because no behaviour changed.

## Pre-work for the next agent
- Exact next step: the independent read of 0074, then the release pull request noema#1830.
