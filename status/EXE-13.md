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

# Session 2026-12-22 18:00 WAT · EXE-13 (TRIPWIRE_FIRED contract, A1768)

## Session summary
- What changed (PR links): noema#1607 (new, Draft): record-event.v4 minor 4.9 adds the event type TRIPWIRE_FIRED and its payload `TripwireFiredPayload`, written by Execution; v5 byte for byte (A1062); the version table, the writer's v4 set (`record/chain/types.go`), the reconstruction allow-list and goldens, the regenerated Go and Python types.
- Why: A1768 (the Architect, 22 Dec 2026, Interim, relayed by the Founder; answers CONFLICT 4 of noema#1554): a tripwire firing gets its own type, INCIDENT_OPENED is not stretched. Members as ruled: rule id, signal, scope kind and reference, the verified principal where the scope is a principal, the rules hash; the time is the event's own `at` (AGENT-20 reading, for the Architect to confirm). No threshold.
- Risks, and how they are contained: the minor number (4.7 and 4.8 are held by noema#1570 and noema#1568/#1548; 4.9 renumbers if they have not merged first, A1226). The docs normative home of the new type (PERD §32.2 or the registry) is not written yet: `drift.py` names the type in `MINOR_EVENT_TYPES` with the ruling, and the section 11 check stays exact for the sixteen.
- Tests added (REQ, INV, US or EC IDs): `tools/contracts/test_exe13_record_event_v49.py` (REQ-EXE-008, REQ-OPS-002, INV-12; A1768, A1529, A1721); `record/chain/tripwire_fired_test.go` (A1528: the red that shows the append refused).
- Regression cases added: the red commit 10857d6c9 (the append of TRIPWIRE_FIRED refused on `event_type`).
- Debt entries: none.
- Conflicts raised: none new. Open: OPS_ALERT_RAISED as the error event of a refused rule set has no contract-defined payload (see the PR's hand-off).

## Adversarial QA (this session)
- Hand mutants, each caught: the payload's conditional removed (3 failures); a `threshold` member allowed (3); TENANT added to the scope kinds (2); the object opened (16); INJECTION_SURGE added to the signals (2); `rules_hash` made optional (3); `MINOR_EVENT_TYPES` emptied in `drift.py` (the drift test fails); TRIPWIRE_FIRED absent from the writer's v4 set (the red commit's own failure).
- Boundary and fault cases: a principal scope without `principal_ref`, a capability scope with one, a session reference as the principal, an empty scope reference, a malformed rules hash, the tenant or the time repeated in the payload, free text and money members: all refused (fixtures and unit tests). Replay: the payload is outside the hashed body and the type is v4-only, so no stored event changes.
- Try to break: a hostile caller cannot widen a firing to the tenant (no TENANT in the enum), cannot name an unverified signal (enum of one), and cannot smuggle a threshold or a count (closed object).
- `git diff --stat origin/main...HEAD`: contracts, generated types, `record/chain`, `record/reconstruct`, `tools/contracts`, `tools/codegen/shape_refusals.json`, this file. gitleaks over origin/main..HEAD: no leaks. CI: read at the head (PR body).

## Pre-work for the next agent
- Exact next step: EL marks noema#1607 Ready when CI is green and asks SR once (Tier 1: `contracts/`, `record/`); one Founder approves (A111). The Steward records A1768 (and the type's docs home).
- Open questions (owner): (Architect) the time as the event's own `at`; (Architect, SR) OPS_ALERT_RAISED has no payload to carry the refusal (CONFLICT, hand-off of noema#1607); (Steward) the docs home of TRIPWIRE_FIRED.
- Files to read first: `contracts/README.md` (minor 4.9), `tools/contracts/test_exe13_record_event_v49.py`.
- Do not touch: `IncidentOpenedPayload` (A1768), migration 0055.

# Session 2026-12-23 WAT · EXE-13 (EL worker w1828, noema#1607: A1828 carry of minor 4.9 into record-event.v6)

## Session summary
- What changed (PR links): noema#1607 (`feat/EXE-13-tripwire-fired-event`). `main` merged in (`a874e6698`, no rebase): `record-event-versions.json` (main's v2 document and the three 6.0 rows, beside TRIPWIRE_FIRED at 4.9), `drift.py` (main's v6-aware checks, "4.1 to 4.9"), `record/chain/types.go` (TRIPWIRE_FIRED in `eventTypesV4`, main's `eventTypesV6`/`securityKindsV6`), `test_rec18` (main's v4 + v6-only check at `74 + 3`), `INVENTORY.md` (both sides' rows). A1828 (Architect, 23 Dec 2026, interim until the Steward commits): v6 gains TRIPWIRE_FIRED after the v5 types and `TripwireFiredPayload` (v5's definition, references read from `common.v3`), six v6 fixtures, regenerated models and shape-refusal list (`ca8896086`). Test-shape changes (`f01a95e6a`): `test_v5_is_not_edited` strips the reviewed list `V5_ADDITIVE_MINORS` and compares with the SAME `V5_SHA256`; PCK-07's pinned count becomes v4's own count. The strip helper is the same code as noema#1570's.
- Why: on the merge both `test_v5_is_not_edited` and `test_v6_carries_every_v5_definition_unchanged` fail, and so does `TestWriterSetsEqualTheV6SchemaEnums` (Go, `record/chain`), seen on `a874e6698`. A1828 rules how they are kept.
- The reviewed list (all minor 4.9, A1768, A1828): the item `TRIPWIRE_FIRED` in `/$defs/RecordEventType/enum`; the member `/$defs/TripwireFiredPayload` with its exact value; the text 4.9 appended to `/description`.
- Risks, and how they are contained: each entry pins the exact addition and a different, absent or repeated one fails (`test_the_strip_refuses_an_addition_that_is_not_as_reviewed`); `test_v5_is_written_in_the_format_the_strip_re_serialises` proves the compare is a compare of bytes. The writer of TRIPWIRE_FIRED still writes 4.9 (A1768), not 6.0: the type is not one only v6 has, so the drift guard's v6-only rule does not apply to it.
- Tests added: the two strip tests (A1828, AGENT-15). Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Adversarial QA (AGENTS §12)
- Red: on `a874e6698` the two Python tests and the Go v6 enum test fail; after `f01a95e6a` all pass.
- Hand mutants (each caught, then reverted): the enum item entry dropped from the list; one value of the pinned member changed (`maxLength` 80 to 81); TRIPWIRE_FIRED removed from v6's enum.
- Local runs: `python3 -m unittest discover -s tools/contracts` (876 OK); `validate.py` (153 schemas); `tools/codegen/generate.py --check` OK; `tools/codegen/shape_refusals.py --check` OK; `go vet ./...`; `go test ./internal/... ./record/... ./execution/...` ok; neutrality guard exit 0; packcheck `hard_code` OK; gitleaks over `origin/main..HEAD`.
- `git diff --stat a874e6698..HEAD`: `contracts/` (v6 schema, fixtures, expectations, README, INVENTORY), generated v6 models and registries, `tools/codegen/shape_refusals.json`, two tests in `tools/contracts/`, and this file.

## Pre-work for the next agent
- Exact next step: SR re-reads (a code push: merge + contract change in v6 + two test-shape changes, A1828). When noema#1570 (4.7) merges first, merging `main` here joins the two `V5_ADDITIVE_MINORS` lists (the helper is the same code).
- Open questions (owner): EL files the [OPEN] on closing v4 and v5 to new types once v6 is the writer's version (A1828).
- Files to read first: `tools/contracts/test_ben39_p1d.py`.
- Do not touch: `V5_SHA256`.

# Session 2026-12-24 WAT · EXE-13 (EL worker, noema#1607: merge main after noema#1570, minors 4.7 and 4.9 both kept, A1828)

## Session summary
- What changed (PR links): noema#1607 (`feat/EXE-13-tripwire-fired-event`). `main` merged in at `b46cbf030` (noema#1570, minor 4.7, `principal_ref` on GRANT_VOIDED), no rebase. Merge only: 14 conflicted files, each resolved keeping both sides. Schema descriptions of `record-event.v{4,5,6}.json`: main's Minor 4.7 sentence, then this branch's Minor 4.9 sentence. `record-event-versions.json`, `drift.py`: GRANT_VOIDED 4.7 and TRIPWIRE_FIRED 4.9, "4.1 to 4.9". `contracts/README.md`: the 4.7 section, then the 4.9 section. The two invalid `expectations.json`: both fixture sets. `test_ben39_p1d.py`: `V5_ADDITIVE_MINORS` is the union (4.7 entries, then 4.9 entries); `V5_SHA256` unchanged. `test_rec18_record_event_versions.py`, `record_event_versions_test.go`: both rows. `test_pck07_neutral_versions.py`: v4's own count (the same assertion on both sides). This file: both sides' sections.
- Regenerated, not hand-merged: `record/reconstruct/testdata/governed_body.v4.json` (`go test ./record/reconstruct/ -run TestTheBodyOfAGovernedRunMatchesTheGoldenFile -update`; checked by script: it equals this branch's golden except GRANT_VOIDED's `schema_version` 4.5 to 4.7 and the chain hashes, and equals main's except the one TRIPWIRE_FIRED event). `tools/codegen/generate.py --write` produced no change from the auto-merged generated files (`--check` OK).
- Why: noema#1570 merged first and took 4.7; 4.9 stays this PR's minor. No assertion's meaning is changed.
- Risks, and how they are contained: none new; no non-test logic beyond the merge itself.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Adversarial QA (AGENTS §12)
- Merge only, no behaviour change, so no red and no hand mutants. Local runs are listed in the PR's status line and the report to EL.

## Pre-work for the next agent
- Exact next step: SR re-reads only if EL judges the merge a logic change in `contracts/` (it joins two reviewed minors; no new content).
- Do not touch: `V5_SHA256`.
