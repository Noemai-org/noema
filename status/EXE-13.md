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

# Session 2026-12-18 WAT · EXE-13 (C1, pack rules and engager; PR noema#1555, stacked on #1168)

## Session summary
- What changed (PR links): noema#1555 (draft, stacked on EL's #1168, `feat/EXE-13-pack-rules`). Four red-then-green pairs:
  1. `execution/tripwire/packrules.go` (+ `Rule.WindowMS`, `Rule.DistinctPrincipals`, `Observation.Principals`, `Set.Rules`): the loader of the pack member. A closed list of three signals (CHAIN_VERIFICATION_FAILURE, INJECTION_SURGE, STALE_VERSION_REJECTIONS, the three faults the plan row names), no default, no number in code, unknown fields refused, one pack only, trailing content refused, duplicate ids refused. A tenant-wide scope only for the chain-verification signal (A828.5). A capability scope needs `distinct_principals` of one or more (A833), and a rule with it does not fire on one principal alone. A principal scope is refused (see Open question 3).
  2. `packs/schemas/tripwires.v1.json` and `check_tripwires` in `tools/packcheck/checks.py`: the same rules as a schema, so a bad file fails packcheck before the core sees it. The file `limits/tripwires.json` is **optional** and **not shipped**: the shipped pack carries no rule until the Founders supply values (AGENT-16). A file that is present must be exactly the schema.
  3. `execution/tripwire/dbengage.go`: `PGEngager`, the `Engager` over `kill_switch_scope_engage_t` (EL's migration 0057). A capability or principal scope of the tenant of the execution login it holds; no clear; a tenant scope returns `ErrTenantScope` before any database call; a timeout is required.
- Why: A1477 (EXE-13) and the Founder's "Build with synthetic": synthetic values live in tests only; no Founder value is in code or in the shipped pack.
- Risks, and how they are contained: nothing is composed into `cmd/core` (no start-up path reads the pack member or runs the engager), so the product behaviour does not change until the Founders supply values and the open questions below are ruled. The engager can only engage.
- Tests added (REQ-EXE-008, REQ-OPS-002; INV-03, INV-14; A828.5, A833): `execution/tripwire/packrules_test.go` (8 tests, 14 refusal cases), `tools/packcheck/test_tripwires.py` (15 tests), `execution/tripwire/dbengage_test.go` (4 DB-backed tests).
- Regression cases added: none (no defect).
- Debt entries: none yet. Conflicts raised: see below.

## Not done (and why)
| done_when item | Status |
|---|---|
| A signal observer (counts per window, distinct principals) | Not built: the Record does not carry the end principal on SECURITY_EVENT or GRANT_VOIDED, so "distinct principals" cannot be counted from `record_event` alone (Open question 2). |
| `INCIDENT_OPENED` written by core-execution | Not built: CONFLICT 1. |
| A pack rule that engages the whole tenant | Not engageable by the execution login: CONFLICT 2. |
| The `cmd/core` composition (load the member, observe, act) | Not built (it needs the two above). |
| The BEN-33 case "the agent keeps acting after the brake" in a tripwire-engaged arm | Not built; needs BO's final id (A835) and the observer. |

## CONFLICT DETECTED 1 (INCIDENT_OPENED has no writer)
- Affected: REQ-EXE-008, REQ-OPS-002; A1002 (core-execution writes INCIDENT_OPENED), A879; INV-03.
- Evidence: `contracts/schemas/record-event.v4.json` lists INCIDENT_OPENED, but the Record writer's closed event set at `services/core/record/chain/types.go:55-67` is the v3 set and has no v4 type; `grep` finds no v4 writer in `record/`, `execution/` or `cmd/`.
- Safer reading applied: nothing writes INCIDENT_OPENED. `Act` engages first and then records, so a brake that cannot be recorded stays engaged (EL's design, `act.go`).
- Alternatives: (a) extend the Record writer to the v4 set (Tier 1, `record/`, `contracts/`: a schema_version question for both Founders); (b) record the firing as an existing v3 type (`KILL_SWITCH_CHANGED` with the rule in its payload, as `controlplane.Engage` already does, or `OPS_ALERT_RAISED`).
- Blast radius: the Record writer and every verifier of it. Decision required: the Architect, which of (a) and (b).

## CONFLICT DETECTED 2 (a tenant-wide pack rule has no engage path): ANSWERED by A2155 (25 Dec 2026): the pack load refuses a tripwire rule scoped to a whole tenant
- Affected: A828.5, A835, A1002; INV-03.
- Evidence: `kill_switch_scope.scope_kind` is `CAPABILITY` or `PRINCIPAL` only (migration 0055 line 20); `kill_switch_scope_engage_t` is granted to `execution_rw` for those two; the tenant switch is set only by `record_verify` and the admin login (`kill_switch_apply_t`, 0042; `record/verify/verify.go:271-282`, unconditional, Founder decision D5).
- Safer reading applied: the pack accepts a TENANT rule for the chain-verification signal only (A828.5), `PGEngager` refuses it (`ErrTenantScope`), and the verifier's unconditional halt is untouched. A pack rule can therefore never weaken D5. Until the Architect rules, the TENANT rule is data with no executor.
- Answer (A2155): the alternative below. The TENANT form left the schema and the loader at A1529 (`3bc072cbb`); since A2155 the refusal says that the scope is why. Stopping a whole tenant stays with the Record verifier (D5).
- Alternative: drop the TENANT form from the schema until an engage path exists. Decision required: the Architect.

## Open questions (owner)
1. (Architect) CONFLICT 1 above. CONFLICT 2 is answered (A2155).
2. (Architect) Distinct principals: which Record field names the end principal of an injection or a stale-version rejection? If none, the observer needs a contract member (AGENT-15), or A833 must be read as "distinct sessions".
3. (Architect) A principal-scoped pack rule needs the observation to carry the principal to engage; refused for now.
4. (EL / C1) `kill_switch_scope_engage_t` (0057) must set `last_engaged_at` on a false-to-true change and leave it on a repeat once noema#1541 (EXE-12, 0072) lands; the comment is on #1168. Whoever merges second adds the line.
5. (Steward) [OPEN] entry for the pack member `limits/tripwires.json` and its Founder values (sent as a comment on docs#314).

## Adversarial QA (A1477 item 4)
- (a) Hand mutants, each killed by a test: loader (9): tenant scope on any signal, distinct principals not required, distinct principals ignored in `Evaluate`, open signal list, unknown fields allowed, pack id unchecked, duplicate id allowed, trailing content allowed, zero window allowed. Schema (5): tenant `then` removed, capability `then` removed, `minItems` 0, open signal type, duplicate-id check removed. Engager (5): tenant guard removed, timeout unchecked, nil querier unchecked, scope not parsed, argument order swapped. All 19 killed.
- (b) Boundary and fault cases: empty rules, one principal at 500 events, below the count at 9 principals, zero and negative and float and string and boolean thresholds, a principal scope, a tenant scope with a key, a capability scope without a key or with a bad key, a missing member for each header field, a refusal that must not quote the document, an unpinned and an empty path, no querier, no timeout, an engage that leaves another scope without a row.
- (c) Try-to-break pass: a pack file for another pack, an owner that is not the Founder, a label outside the two, trailing JSON, a duplicate rule id, a rule asking for the whole tenant on an injection signal, a capability rule for one principal's noise: all refused.
- (d) `git diff --stat` against #1168's branch: `execution/tripwire/**`, `packs/schemas/tripwires.v1.json`, `tools/packcheck/{checks.py,test_tripwires.py}`, `status/EXE-13.md`.
- (e) gitleaks clean on the range from `origin/feat/EXE-13-tripwires`.
- (f) Full CI at the head: pending (queued behind many runs at the last check).
- (g) `check_pr_trace.py` passes on the PR body.

## Pre-work for the next agent
- Exact next step: after the Architect rules CONFLICT 1, 2 and Open question 2, build the observer and the incident Recorder, then one small `cmd/core` composition commit.
- Files to read first: `execution/tripwire/{packrules.go,dbengage.go,act.go}`, `packs/schemas/tripwires.v1.json`, `record/chain/types.go`.
- Do not touch: `record/verify/verify.go` (the unconditional halt, D5), the Founder's values.

# Session 2026-12-19 WAT · EXE-13 (C1, the observer; stacked on noema#1555; draft)

## Session summary
- What changed: `execution/tripwire/observer.go` (the observer) and `observer_test.go`. The observer holds the events of the signals the pack rules watch, counts each rule's signal over the rule's OWN window on the injected clock, counts the distinct VERIFIED principals behind it, and hands the rules that fired to `Act`. `FromGrantVoided` reads a GRANT_VOIDED payload: a void whose reason is `REJECTED_STALE_VERSION` is one STALE_VERSION_REJECTIONS event, and its principal is the payload's `principal_ref` (record-event.v4 minor 4.6, noema#1570), never the event's actor, which is a service. A missing or malformed `principal_ref` gives an event with no principal; with no principal, a rule that needs one does not fire (A1530, A1586).
- Why: A1586 (observer against the principal_ref contract), A1530 (distinct verified principals, never sessions).
- Behaviour fixed by tests: the window is (now − window, now]; each rule keeps its own window on one signal; an event for a signal no rule watches is dropped; memory is bounded by the longest window; a rule that fired and was acted on fires again only on an event observed after it; a failed engage is retried on the next sweep (INV-03); `-race` clean.
- Tests added (REQ-EXE-008, REQ-OPS-002; INV-12, INV-21; A833, A1530): 16 in `observer_test.go`. Red commit `a8004bc5b` (did not compile: `undefined: tripwire.Observer`). Red not observed in CI: queue (A770).
- Debt entries: none. Conflicts raised: CONFLICT 3 below.

## Not done (and why)
| Item | State |
|---|---|
| `cmd/core` composition (one small commit) | Not done: CONFLICT 3 and the A1528 recorder. There is nothing honest to compose yet: no source feeds `Observe`, and no `Recorder` exists. |
| The A1528 recorder (INCIDENT_OPENED as v4) | Waits for EL's merge of main into `feat/EXE-13-tripwires` (asked on #1555). |
| INJECTION_SURGE and CHAIN_VERIFICATION_FAILURE principals | No principal source: the injection event has no payload definition and no principal on its subject; the chain verifier has none. Rules on them do not fire (A1530). Each needs its own contract change if the Founders want it to fire. |
| A drift test between the parser and `GrantVoidedPayload` | Waits for noema#1570 to merge: this branch's base predates `principal_ref`. |

## CONFLICT DETECTED 3 (what feeds the observer) — RULED A1590: option (a); option (b) refused. Built in noema#1573
- Affected: REQ-EXE-008, REQ-OPS-002; INV-03 (the four powers), A1530.
- Evidence: the observer needs GRANT_VOIDED events. The execution login holds INSERT on `record_event` (migration 0010, `record_append`) and no SELECT; SELECT is held by `record_verify` (0006). Execution reading the Record would give a power a read it does not have today.
- Alternatives: (a) the ledger calls `Observer.Observe` with the event it has just appended (`execution/ledger/complete.go`, the REJECTED_STALE_VERSION void; the writer already holds the grant's principal): no new database privilege, but a change to a Tier 1 hot path outside this card's allowlist; (b) a read-only role that selects only GRANT_VOIDED and its payload for the tenant: a migration and a new privilege. 
- Blast radius: (a) the ledger's void path; (b) migrations and roles.
- Safer reading applied meanwhile: nothing feeds the observer, so no rule fires and no scope is engaged. The observer is inert, never wrong.
- Decision required (Architect): (a) or (b), and the task that owns it.

## Adversarial QA (A1477 item 4)
- Hand mutants, each killed: window edge inclusive (1 test), any principal text accepted (1), no re-fire gate (1), the fired mark never kept (1), an event with no principal counted as one (2), every void read as stale (1), never prune (1), the count never counted (6).
- Boundaries: window edge to the millisecond for the longest and for a shorter rule; a service, a session, a prefix only, upper case, trailing space and a bare id are not principals; payloads that are not objects, a non-string reason and a non-string `principal_ref` are errors; null is an error.
- Faults: a failed engage is returned and retried on the next sweep. No mocked failure modes beyond the engager's own error (it is the port's fault, `Act` already tests the rest).
- `go test -race -count=3 ./execution/tripwire/` OK; `go vet`, `gofmt`, lint, hard_code and the neutrality guard clean.

## Pre-work for the next agent
- Exact next step: when the Architect rules CONFLICT 3 and EL has merged main into `feat/EXE-13-tripwires`: build the recorder (A1528), then the source (a or b), then one small `cmd/core` commit that builds the set with `LoadRules`, the observer, the `PGEngager`, the recorder, and calls `Sweep` on a tick.
- Files to read first: `execution/tripwire/observer.go`, `packrules.go`, `act.go`, `dbengage.go`.
- Do not touch: `kill_switch_scope_engage_t` (EL's 0057), the five frozen model-pipeline files.

## Update 2026-12-19 (A1590, A1591)
- CONFLICT 3 is ruled: the writer (`execution/ledger`) calls the observer after the receipt's transaction commits, with a bounded context, and its failure or panic never changes the result. Built as a draft in noema#1573 (base main): `VoidObserver.ObserveStaleVersion(principal, at)`, optional fields `Observe`, `ObserveTimeout`, `OnObserveFailure` on the writer.
- The first version fires only on the stale-version signal (A1591). INJECTION_SURGE and CHAIN_VERIFICATION_FAILURE have no payload definition, so a rule on them cannot fire; the Steward files the debt entry.
- Next, after EL's merge of main into `feat/EXE-13-tripwires`: the A1528 recorder, then one `cmd/core` commit that builds the set (`LoadRules`), the observer, the `PGEngager` and the recorder, adapts `Observer` to `VoidObserver` (`Observe(Event{Signal: SignalStaleVersionRejections, Principal, At})`), sets `Observe`, `ObserveTimeout` and `OnObserveFailure` on the writer, and calls `Sweep` on a tick.

---

# Session 2026-12-18 · EXE-13 · audit of this branch (C1; A1477 rule 1; EL's draft noema#1168)

## Audit table

Task row: REQ-EXE-008, REQ-OPS-002; needs EXE-12; done when "Rules are pack data with no code default; the chain-verification trigger engages the switch in a test; only an operator clears; each firing is a Record event naming the rule; no threshold is in code". Rulings: A828.5 (a velocity tripwire never engages a tenant-wide scope by default; only a chain-verification failure may; Founders can widen), A833 (an optional `distinct_principals` member of a rule: at least N distinct verified principals in a window; any rule that engages a scope wider than a principal must use it; thresholds are Founder data), A1002 (the tripwire acts as core-execution). Read at this branch (`653c6fee1`, EL's, merged with EXE-12) and `origin/main` `ae9161e2a`. DB-backed tests run in CI only here.

| done_when item | What this branch (noema#1168) satisfies | Missing |
|---|---|---|
| Rules, no code default, no threshold in code | `execution/tripwire/tripwire.go`: `Rule`, `Set`, `New` refuses an empty set (`ErrNoRules`) and a rule that is not whole (`ErrRule`); tests `tripwire_test.go:19` (no default set), `:25`, `:39` (fires at its threshold and not before), `:54` (a signal no rule names fires nothing). | **Pack data:** no `tripwires` member in any pack, no schema in `packs/schemas`, no loader, no packcheck; nothing yet reads a rule from a pack. The signals (chain-verification failure, UNKNOWN spike, injection surge, repeated stale-version rejections, tenant-wide velocity), their window and `distinct_principals` (A833) are not in `Rule`. **Founder values:** every threshold and window (OD-P-153). I cannot set them (AGENT-16). |
| The chain-verification trigger engages the switch in a test | The engage-only path for a scope: migration `0057_kill_switch_scope_engage.sql` (`kill_switch_scope_engage_t`, execution login, no clear), `platform/db/kill_switch_scope_engage_test.go:23,44,70,88`; `tripwire/act.go` `Act`: engages each firing's scope, then records an incident; `act_test.go:51,63,74,88,97`. | The trigger itself: nothing measures a signal. There is no observation source (a chain-verification result from `record/chain` or the `record-verify` job; counts of UNKNOWN verdicts and rejections from Postgres), no engage of the **tenant** switch (the verifier role may set it and not clear it, `platform/db/kill_switch_test.go:19`; 0017, 0042), no database `Engager` over `kill_switch_scope_engage_t` and no `Recorder` that appends `INCIDENT_OPENED` as core-execution. |
| Only an operator clears | The engage function has no "off" argument and the clear is the admin login's (`kill_switch_scope_apply_t`, 0055; `kill_switch_clear` of 0042); `platform/db/kill_switch_scope_engage_test.go:44` (`TestTheEngagePathNeverClearsAScope`); `act_test.go:97` (an engager has no way to clear). | none |
| Each firing is a Record event naming the rule | `Recorder` interface and `Firing{RuleID, Scope}` exist (`act.go`); `INCIDENT_OPENED` is in `contracts/record-event-versions.json:234`. | The implementation that appends it (core-execution, with the rule id, the scope and whether it was already engaged) and its test against the real chain. |

## Interplay with noema#1541 (my EXE-12 residuals; I commented on this PR)

0057's `kill_switch_scope_engage_t` does not set `last_engaged_at` (0072 of noema#1541), so an engage by a tripwire would not void the open grants once the scope is cleared. One line in the function, or a replacement in the later migration, closes it; I will carry it in my EXE-13 build.

## Why I have built nothing on this branch yet

1. The rules' values and the pack member are the Founders' (OD-P-153; A833: "thresholds are Founder data"). Without a shipped rule set the pack carries no tripwire: the product has no automatic brake, and `New` refuses an empty set, so nothing fires by accident. The Architect should know that G2's "tripwire engages" evidence will be against SYNTHETIC rules in a test pack only until the Founders give values.
2. The new pack member (schema, loader, packcheck) is a pack-format change on a Tier 1 path (`packs/`); GW1 added `sealed_facts.json` the same way as a `limits` member (accepted, A1403). I propose `limits/tripwires.json` (rules with `id`, `signal` from a closed list, `window_seconds`, `threshold`, `scope` (a capability or principal key, or `TENANT` for the chain-verification signal only, A828.5) and the optional `distinct_principals`).
3. EL owns this branch (A771), so my build is a separate PR stacked on it.

## Not done
The pack member and loader, the five signals, the observation source, the tenant-switch engage, the database `Engager`, the incident `Recorder` and the tests of the done_when.

## Pre-work for the next agent
- Exact next step: the Steward posts the [OPEN] text for `limits/tripwires.json` and the Founders' values; then C1 builds the loader and the chain-verification signal first (red: a break in a test chain engages the tenant switch and records `INCIDENT_OPENED` naming the rule), stacked on this branch and on noema#1541 for `last_engaged_at`.
- Do not touch: the engage-only function's lack of an "off" argument; the clear path.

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

# Session 2026-12-22 WAT · EXE-13 (EL worker with C1, noema#1555: the OD-P-153 default in the loader)

## Session summary
- What changed (PR links): noema#1555 (`feat/EXE-13-pack-rules`, stacked on noema#1168). Merged `feat/EXE-13-tripwires` (main and the migration renumbered to 0074; no rebase). One red-then-green pair for A1721:
  - red `fab5517cb` (seen failing in CI: `core-frozen-diff`, `test_a_signal_no_verified_session_carries_fails`, "AssertionError: [] is not true : INJECTION_SURGE"; the Go tests did not compile: `undefined: tripwire.LoadAtStart`);
  - green `dfbf9cd30`: a rule on INJECTION_SURGE or CHAIN_VERIFICATION_FAILURE refuses to load (no verified principal, A1569, A1591; the chain halt needs no rule, A1529); `LoadAtStart` starts nothing on absent rules and, on a refusal, returns no Set and records one error event through `RefusalRecorder`; the schema's signal enum is the verified-session list (`STALE_VERSION_REJECTIONS`), so packcheck refuses what the core refuses; `dbengage.go` names migration 0074.
- The fixtures' capability rule moved from INJECTION_SURGE to STALE_VERSION_REJECTIONS in `packrules_test.go` and `test_tripwires.py`; no assertion was edited or removed.
- Why: A1705, A1721.
- Risks, and how they are contained: nothing is composed into `cmd/core`, so product behaviour does not change. The error event names OPS_ALERT_RAISED, an existing type (no new event type); its writer is the composition's and SR or the Architect confirms the choice before it is written.
- Tests added (REQ-EXE-008, REQ-OPS-002; AGENT-16; A1721): `TestARuleOnASignalNoVerifiedSessionCarriesRefusesToLoad`, `TestAbsentRulesStartNoTripwireAndRecordNothing`, `TestPresentRulesThatCannotLoadRefuseAndRecordAnErrorEvent` (7 cases and an unnamed file), `TestARefusalWhoseEventFailsIsStillARefusal`, `TestPresentGoodRulesLoadAndRecordNoError`; packcheck `test_a_signal_no_verified_session_carries_fails`.
- Regression cases: none (no defect). Debt entries: none. Conflicts raised: CONFLICT 4 in the audit (noema#1554).

## Adversarial QA
- Hand mutants, each killed: the verified-signal check removed (3 tests fail); absent read as a refusal (1); an empty path read as absent (1); the refusal not recorded (9); the record failure swallowed (1); the reason quoting the cause (2); good rules dropped (1). The schema enum widened back is the red itself.
- Boundary and fault cases: not JSON, no rule, a signal with no session, a tenant-wide rule, a capability rule with no `distinct_principals`, another pack's document, a value shaped like a secret (never quoted in the reason), an unnamed file, a recorder that fails, no recorder.
- Local runs: `go test -race ./execution/tripwire` (with the DB-backed `PGEngager` tests on Postgres 16 and pgsodium), `python3 -m unittest discover -s tools/packcheck -p 'test_*.py'` (443 tests), `packcheck validate packs/fintech_v1.json` and `manifest packs/fintech/manifest.v3.json`, the hard_code guard: all pass.
- `git diff --stat` against `feat/EXE-13-tripwires`: `execution/tripwire/**`, `packs/schemas/tripwires.v1.json`, `tools/packcheck/{checks.py,test_tripwires.py}`, `status/EXE-13.md`. gitleaks over `origin/main..HEAD`: no leaks.

## Pre-work for the next agent
- Exact next step: the composition commit (C1) calls `LoadAtStart` with a writer of the error event; the A1528 recorder waits on CONFLICT 4.
- Do not touch: the Founders' values; migration 0055; the verifier's halt.

# Session 2026-12-22 WAT · EXE-13 (EL worker with C1, noema#1571: the observer counts only verified principals)

## Session summary
- What changed (PR links): noema#1571 (`feat/EXE-13-observer`, stacked on noema#1555). Merged `feat/EXE-13-pack-rules` (no rebase). One red-then-green pair for A1721 ("a rule counts only signals from verified sessions"):
  - red `32e61b2b2`: `TestAnEventWithNoVerifiedPrincipalIsNotCountedTowardTheThreshold` (two verified and three unverified events fired a threshold of three);
  - green `8e3383b2c`: `Observe` neither holds nor counts an event whose principal is not a PrincipalId. Before, such an event counted toward the threshold and toward no principal, so it could top up a count that verified principals alone had not reached.
- Why: A1705, A1721; A1530 (verified principals, never sessions).
- Risks, and how they are contained: nothing is composed; the observer is fed only by noema#1573 once composed.
- Tests added: the one above (REQ-EXE-008, REQ-OPS-002; INV-12; A1530, A1721). No existing assertion changed.
- Debt entries: none. Conflicts raised: none new (CONFLICT 4 is in the audit, noema#1554).

## Dependency (not duplicated here)
- noema#1570 (`principal_ref` on GRANT_VOIDED, record-event.v4 minor): another worker is moving it to the next minor. `FromGrantVoided` reads `principal_ref` by name and builds against the contract as the plan specifies it; the drift test against the generated `GrantVoidedPayload` waits for noema#1570 to merge. This branch changes no contract.

## Adversarial QA
- Hand mutant: `Observe` keeping an unverified event (the old behaviour) is the red itself and is killed by the new test. The principal check left in the counting loop is a second guard; removing it alone is not caught, because no unverified event is held any more.
- Boundaries: the empty principal, a service name and a session id beside two verified principals; the threshold reached only after one more verified event.
- Local runs: `go test -race ./execution/tripwire` passes; `go vet`, `gofmt` clean. gitleaks over `origin/main..HEAD`: no leaks.
- `git diff --stat` against `feat/EXE-13-pack-rules`: `execution/tripwire/observer.go`, `observer_test.go`, `status/EXE-13.md`.

## Pre-work for the next agent
- Exact next step: after noema#1570 and noema#1573 merge, C1's composition commit.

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
# Session 2026-12-24 · EXE-13 · G2 (noema#1555: a hostile rule file, and a decision on every named signal)

## Session summary
- What changed (PR noema#1555): `main` and noema#1168 merged in (0074 is gone in favour of 0075, also in the engager's comment). New `execution/tripwire/bounds.go` (what a document may say) and `signals.go` (a decision on each of the five signals the task names); `packrules.go` and `tripwire.go` use them; new `hostile_rules_test.go`.
- Why: REQ-EXE-008, REQ-OPS-002, INV-16, AGENT-15, AGENT-16. Defects the tests found in the loader: a member named twice, or in another case, silently replaced the first (`"threshold":5,"THRESHOLD":900000` loaded as 900000); a window of 9223372036854775807 ms wrapped; an id outside the grammar loaded; a closing bracket after the object was accepted. In `Evaluate`, a negative count lowered a real one, and two huge counts wrapped below the threshold.
- `Set.Evaluate` now returns an error too: an observation that cannot be a count (a negative number, more principals than events) is refused with `ErrObservation` and moves no count; the rules the other observations meet still fire. This is the review's condition 3 (`Principals` was trusted).
- Red: `bce71bf92` (tests and a compile stub), seen failing locally: "a repeated threshold in capitals: accepted" and 24 more lines.

## The five signals (done_when "the chain-verification trigger", and the row's list)
| Signal | Decision today | Why | What would change it |
|---|---|---|---|
| chain-verification failure | engages the switch with no rule | the Record verifier sets the tenant's switch on every break (A1529); a rule is refused at load, since it could only weaken that | nothing: it is the wanted end state |
| repeated stale-version rejections | can fire a pack rule | the void's event names the grant's verified principal (A1530, minor 4.7) | values in the pack |
| spike in UNKNOWN verdicts | a rule refuses to load | the verdict's event names no verified principal (A1721) | a contract minor that adds `principal_ref` to the verdict's event, and the signal in TRIPWIRE_FIRED's list and in the pack schema |
| injection surge | a rule refuses to load | the injection event names no verified principal (DEBT-101) | the same, on the SECURITY_EVENT of an injection |
| tenant-wide velocity | a rule refuses to load | it is a count over the whole tenant, and a rule never engages the whole tenant (A1529) | a ruling: which scope a tenant's pace may engage |

## Adversarial QA
- Hand mutants, 18, each killed by a named test of `hostile_rules_test.go` or `packrules_test.go`: the repeat check, the case check, the UTF-8 check, the trailing-content check, the id grammar, both halves of the window check, the overflow guard, the saturation, each part of the observation check, two signal decisions flipped. Two checks that no test could tell apart from an existing one were removed.
- Boundary and fault cases: a million open brackets, text that is not UTF-8, an empty source, `int64` limits, a number past an integer.
- The largest threshold, window, id length and number of rules stay the pack schema's, which packcheck holds before a file is pinned: the repository's own lint (`threshold-literal`) refuses any number in this package, and repeating them here would be a second source. So a pinned file that skipped packcheck could still carry a threshold nothing reaches.
- The id grammar and the signals that can fire are held equal to `packs/schemas/tripwires.v1.json` by a test, so neither moves alone. No pack file changed.
- Not covered: the memory an observer holds is bounded by the rule's own window, not by a number.
- Regression cases added: the cases above. Debt entries: none. Conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: noema#1571 follows this branch. A signal gains "can fire" only with its contract minor, the pack schema and `signals.go` together.
- Files to read first: `execution/tripwire/signals.go`, `bounds.go`.
- Do not touch: the pack schema in a core pull request (A1053).

# Session 2026-12-24 · EXE-13 · G2 (noema#1571: a partial sweep never records a rule twice)

## Session summary
- What changed (PR noema#1571): noema#1555 merged in. New `execution/tripwire/sweep.go` (the sweep, moved out of `observer.go`) and `sweep_test.go`; `act.go`'s comments name TRIPWIRE_FIRED, not INCIDENT_OPENED (A1768).
- Why: the review's condition 3 (A1586). A firing is now owed two acts, the engage and then the record, and each is done once. Three defects the tests found: a rule that had already fired was engaged and recorded again when another rule failed; a record that failed made the next sweep engage the scope again, over an operator's clear; a firing that could not engage was lost when its window passed.
- Risks: the owed list lives in the process, like the counts (A1590: an Execution login has no read of the Record). A restart loses an owed record; the brake it engaged stays engaged.
- Red: `3a4edac75`: "engaged [syn.cap.alpha syn.cap.gamma syn.cap.alpha syn.cap.beta syn.cap.gamma], recorded [x.a x.c x.a x.b x.c]; want each rule once".
- Tests added: the six of `sweep_test.go`. Regression cases added: the same. Debt entries: none. Conflicts raised: none.
- QA: hand mutants, 8, each killed by a named test of `sweep_test.go` (the sweep lock, the kept act, the remembered events, the double add, both halves of the engaged mark). 16 sweeps at once under `-race` act once.
- Condition 1 of the review (one observer, engager and recorder for each tenant, with a test) and condition 2 (no other feeder) are met in the composition's pull request, which stacks on this one.

## Pre-work for the next agent
- Exact next step: the composition in `cmd/core`.
- Files to read first: `execution/tripwire/sweep.go`.
- Do not touch: nothing may feed `Observe` but the core's own stale-version void (A1530).

# Session 2026-12-24 · EXE-13 · G2 (the composition and the refused rule set; stacked on noema#1571, noema#1745 merged in)

## Audit (done_when against `main`, for this card)
| done_when | What `main` satisfied | What this adds | Missing |
|---|---|---|---|
| rules are pack data with no code default | nothing (noema#1555 loads them) | each tenant's rules come from its own packs' pinned `limits/tripwires.json`; none pinned: no tripwire; refused: that tenant's writes are blocked (A1960) | the shipped packs carry no document: the Founders give the values |
| the chain-verification trigger engages the switch in a test | the Record verifier's own tests | `TestATamperedChainStopsTheTenantsWritesWithNoRule`: a tampered chain, the verifier's login, then the composed Execution side refuses the tenant's open grant and the other tenant writes on | nothing |
| only an operator clears | 0055 and 0073 | `TestOnlyTheOperatorClearsWhatTheTripwireEngaged`: the Execution and Trust logins are denied the clear, the operator's login clears, and the grant of before stays dead | the operator's route is `feat/EXE-12-scope-clear` |
| each firing is a Record event naming the rule | the contract (noema#1607) | `TRIPWIRE_FIRED` at 4.9, written by `core-execution`, read back from PostgreSQL with the rule, signal, scope and document hash (`TestAFiringEngagesTheTenantsOwnScopeAndIsRecordedByTheTenantsOwnRule`) | nothing |
| no threshold is in code | noema#1555 | nothing; the lint rule `threshold-literal` covers the package | nothing |

## Session summary
- What changed (branch `feat/EXE-13-composition`): `cmd/core/compose_tripwire.go` (one rule set, observer, engager, recorder and goroutine for each tenant; the blocked binder), one field and one block in `execution_side.go`, three lines in `compose_writepath.go`, two in `compose.go`, `execution/tripwire/dbrecord.go`, `Join`, the signal and document hash on a firing, the export's list of system events, `execution/tripwire/README.md`.
- Why: SR's conditions on noema#1571; A1960; REQ-EXE-008, REQ-OPS-002, REQ-AUD-001, REQ-SEC-004; INV-03, INV-12, INV-14.
- Risks, and how they are contained: a tripwire that fails must not fail a write that is done, so the grant store only leaves the event and a goroutine acts; a refused document must not stop the core, so it blocks at E6 and is recorded by the same goroutine, again until the Record takes it. The bound and the retry wait are the existing `NOEMA_EXECUTION_EXECUTE_TIMEOUT_MS`; no setting is added.
- Regression cases added: none, no defect was found on `main`. Debt entries: none new; DEBT-101 (other signals) stays. Conflicts raised: none.

## Adversarial QA
- Wrong tenant: a stale version of another tenant's principal is not this tenant's second principal; each firing, scope and event stays in its tenant. Wrong identity: the Execution and Trust logins cannot clear; an event with no verified principal is not counted. Replay: the old voids do not fire a cleared rule again. A failing Record: engaged at once, recorded later, once. A stop: what is owed is swept before the logins close. Hostile documents: empty, malformed, no rule, another pack's, two pinned, one rule id in two packs.
- A crash between the engage and its event leaves the scope engaged with no `TRIPWIRE_FIRED`: the safe side, and the row names `core-execution`.
- Hand mutants, 11, each killed by a named test: the block lifted, two documents accepted, a refusal skipped, the bound set ignored, no retry, the refusal recorded twice, the goroutines not started, no operator alert, the principal left out, one rule id in two packs, the event unknown to the export. The principal left out survived first; `TestAFiringOnAPrincipalsScopeNamesThePrincipal` was added for it.
- `-race` on the composed tests: ok.

## Overlap
`cmd/core/compose.go` and `execution_side.go` are edited by many open pull requests (among them noema#1548, noema#1584 to noema#1597, noema#1625, noema#1628, noema#1630 and noema#1637). The edits here are one block in each; no other open pull request edits `execution/tripwire`.

## Pre-work for the next agent
- Exact next step: SR reads this after noema#1168, noema#1555, noema#1571 and noema#1745 merge. The values of the rules are a separate pull request on `packs/` (A1053).
- Open questions (owner): whether Trust also refuses a decision for a tenant whose rules were refused (EL). Today Trust may issue a grant, and Execution voids it at E6 with nothing sent.
- Files to read first: `cmd/core/compose_tripwire.go`, `execution/tripwire/README.md`.
- Do not touch: migrations 0055, 0073, 0075.
# Session 2026-12-24 19:10 WAT · EXE-13 (SR2's condition 5)

## Session summary
- What changed (PR noema#1168): `tripwire.New` refuses a rule on the whole tenant when the set is loaded (A1529). Before, such a rule loaded and nothing could engage it. Red `f2da0ed0a`.
- Tests changed: the synthetic rules of `tripwire_test.go` name a capability instead of the tenant; no assertion is weaker.
- Regression cases added: the line "the whole tenant" of `TestARuleThatIsNotWholeIsRefused`. Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 · EXE-13 · G2 (noema#1555: SR2's conditions 5, 6 and 7)

## Session summary
- What changed (PR noema#1555): a rule on a capability the pack does not register, or registers as prohibited, is refused by packcheck (`check_tripwires` gets the pack's own list) and by the core's loader (`LoadRules`, `LoadPackFile` and `LoadAtStart` take the pack's registry from the composition; with none they refuse). Red `e465632a9`.
- Why: SR2's condition 5; REQ-EXE-008, AGENT-16. A typing error in `scope.key` gave a rule that could never act, with nothing said. The refusal names the rule by its position and never quotes the document. A refused document blocks that tenant's writes (A1960), so a typing error is now loud.
- Already done before this session: condition 6 (the loader reads to `io.EOF` in `bounds.go`, `strictDocument`; two lines, a lone `}` and one after a newline, are added to its test) and condition 7 (`dbengage.go` names 0075 since `c3f1d8d48`).
- Tests added (REQ-EXE-008, AGENT-16): `TestARuleOnACapabilityThePackDoesNotRegisterIsRefused`; packcheck `test_a_rule_on_a_capability_the_pack_does_not_register_fails` and `test_the_run_reads_the_packs_own_registry` (the shipped pack's copy). Regression cases added: the same.
- QA: 9 hand mutants (5 Go, 4 Python), each killed. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the composition (noema#1771) passes each pack's own registry.
- Files to read first: `execution/tripwire/packrules.go`.
- Do not touch: the pack schema in a core pull request (A1053).

# Session 2026-12-25 · EXE-13 · G2 (noema#1571: a rule counts its own capability's voids; an observer is of one tenant)

## Session summary
- What changed (PR noema#1571): noema#1555 merged in. An event carries its tenant and the capability of the voided grant. A rule on a capability counts only the events of that capability, a rule on a principal only that principal's; an event that names no capability counts for no rule on a capability. The grant store reads the capability from the grant's own row, in the read that already gave the principal (`execution/ledger/complete.go`, `grantSubject`). Red `36e4056ac`.
- Why: SR2's condition 1; `DEC-2026-12-22-rulings-a1717-a1723` (a rule "engages only the scope its signal justifies, per capability or per principal"); REQ-EXE-008, REQ-OPS-002, INV-03. Before, voids of one capability's grants also engaged the brake of another capability that a rule named.
- Condition 4: `NewObserver` takes the tenant; an event of another tenant or of none is refused (`ErrTenant`) and never held; a firing names its tenant; the engage statement does nothing unless the login is that tenant's own (`WHERE decision_login_tenant() = $3`), so an engager composed over another tenant's login engages nothing. No migration changed.
- Condition 5 (a sweep that fails halfway): already done before this session, in `sweep.go` (`ca517be30`, tests of `3a4edac75`); read again and confirmed.
- The Record: no contract change. `TRIPWIRE_FIRED` already names the capability as its `scope_ref`. `GRANT_VOIDED` has an optional `capability_id`; `FromGrantVoided` reads it when it is there. A stale-version void does not write it, so its event read back from the Record counts for no rule on a capability. Nothing in production reads the signal from the Record.
- The two comments that said minor 4.6 for `principal_ref` say 4.7.
- Tests changed, none weaker: the helper `stale` names a capability; the partial sweep's test sends one void for each of its three capabilities, where one void used to fire all three rules (the defect itself).
- Tests added (REQ-EXE-008, REQ-SEC-004; INV-03, INV-11): the seven of `attribution_test.go`, `TestAnEngageThroughAnotherTenantsLoginIsRefusedAndEngagesNothing`, and the tenant and the capability in the grant store's tests. Regression cases added: the same. Debt entries: none. Conflicts raised: none new.

## CONFLICT 3 of the pull request (what feeds the observer)
Closed by the composition (noema#1771): `buildExecutionSide` sets the tenant's own tripwire as the grant store's `Observe`. The event is the core's own stale-version void, after its commit. Nothing else calls `Observe` (A1530).

## Adversarial QA
- Hand mutants, 18, each killed by a named test. Two survived first (the tenant not handed to the engager, from the sweep and from `Act`): `TestTheEngagerIsToldWhoseFiringItIs` was added.
- Fault cases: the grant cannot be read, no timeout, a read cut at its bound: the event has no capability and no principal and moves no count, and the failure is counted.

## Pre-work for the next agent
- Exact next step: noema#1771 follows this branch.
- Files to read first: `execution/tripwire/observer.go` (`justifies`), `attribution_test.go`.
- Do not touch: nothing may feed `Observe` but the core's own stale-version void (A1530).

# Session 2026-12-25 · EXE-13 · G2 (the composition, noema#1771: the capability, the registry and the tenant)

## Session summary
- What changed (branch `feat/EXE-13-composition`): noema#1571 merged in. The grant store's void reaches the observer with its tenant and its capability. Each pack's own registry is given to the loader: a rule on a capability the pack does not register, or prohibits, refuses the document, and that tenant's writes are blocked (A1960). The recorder refuses a firing of another tenant. An event of another tenant is refused with an error line. Red `09da2c101`.
- Why: SR2's conditions 1 and 4 on noema#1571 and 5 on noema#1555; REQ-EXE-008, REQ-SEC-004; INV-03, INV-11.
- CONFLICT 3 of noema#1571 (what feeds the observer) is closed here: `buildExecutionSide` sets the tenant's tripwire as that tenant's grant store's `Observe`, and nothing else feeds it.
- Test changed: `TestAFiringTheRecordCouldNotTakeIsRecordedLaterAndOnce` ended by letting a void of another capability fire the rule a second time, which was the defect. It now asserts that such a void does not. The tests' two capabilities are now ones their pack registers.
- Tests added: `TestTheVoidsOfOneCapabilityNeverEngageAnothers` (PostgreSQL, two rules), `TestATripwireComposedOverAnotherTenantsPartsEngagesAndRecordsNothing` (the wrong void, login and recorder), `TestARegistryThatCannotBeReadRegistersNothing`, two rows of `TestThePinnedDocumentIsTheOnlySourceOfATenantsRules`, and the other tenant's firing in `dbrecord_test.go`. Regression cases added: the same. Debt entries: none. Conflicts raised: none.
- QA: 7 hand mutants, each killed by a named test. One survived first (a registry that cannot be read): the third test above was added.

## Pre-work for the next agent
- Exact next step: SR reads this after noema#1168, noema#1555, noema#1571 and noema#1745 merge.
- Files to read first: `cmd/core/compose_tripwire.go`.
- Do not touch: migrations 0055, 0073, 0075.

# Session 2026-12-25 05:00 WAT · EXE-13 · G2 (the migration takes number 0074, A1983)

## Session summary
- What changed (PR noema#1168): `0075_kill_switch_scope_engage.sql` is now `0074_kill_switch_scope_engage.sql`, and the comments that name it follow. noema#1177 withdrew its own 0074, so the number is free. No SQL statement changed: a renumber needs no second read (A1226).
- Why: ruling A1983. The older sections of this file keep the number the file had then.
- Tests: `platform/db`, `execution/tripwire` and `execution/ledger` pass. Regression cases added: none, because no behaviour changed.

## Pre-work for the next agent
- Exact next step: the independent read of 0074, then the release pull request noema#1830.
# Session 2026-12-22 WAT · EXE-13 · the audit, refreshed for the OD-P-153 default (EL worker; A1705, A1721; noema#1554)

Note of 25 Dec 2026 (G2): this section describes the branch as it was on 22 Dec. The loader (noema#1555), the observer (noema#1571), the recorder and the composition (noema#1771) are built since, and CONFLICT 4 is answered by the firing event of record-event.v4 (A1768, noema#1570).

## Session summary
- What changed (PR links): this audit only (noema#1554, stacked on noema#1168). It reads the chain at the heads pushed on 22 Dec 2026: noema#1168 (merge main, migration renumbered 0057 to 0074), noema#1555 (the default in the loader), noema#1571 (the observer counts only verified principals).
- Why: A1705 (the EXE-13 stack takes the smallest safe default of OD-P-153) and A1721 (`DEC-2026-12-22-rulings-a1717-a1723` §5, OD-P-153 DECIDED for that default; no threshold is set).
- Tests added, regression cases, debt entries: none in this PR (document only). Conflicts raised: one, below (the tripwire incident payload).

## Audit table (done_when against the chain and the default)
| done_when item, or part of the A1721 default | Where the chain satisfies it | Missing |
|---|---|---|
| Rules are pack data with no code default; no threshold in code | `tripwire.go` (`New`), `packrules.go` (`LoadRules`, `LoadPackFile`), `packs/schemas/tripwires.v1.json`, `tools/packcheck` `check_tripwires` (noema#1555). Thresholds come from the document only (`TestARulesDocumentWithTheRulesLoadsAndTheThresholdComesFromTheDocument`). | Founder values: none are set and none are needed to merge (A1705, A1721). |
| Absent rules mean no auto-engage (the only silent outcome) | `LoadAtStart`: a file the manifest does not pin returns no Set, no error, nothing recorded (`TestAbsentRulesStartNoTripwireAndRecordNothing`, noema#1555). The shipped pack carries no file (`test_the_shipped_pack_passes_without_the_file`). | The `cmd/core` composition that calls `LoadAtStart` (C1's one composition commit). |
| A present rule that cannot be loaded, parsed or evaluated, or read from a verified session, refuses to load and records an error event | `LoadAtStart` returns no Set and calls `RefusalRecorder` once with a reason that never quotes the document; a failed record returns both errors (`TestPresentRulesThatCannotLoadRefuseAndRecordAnErrorEvent`, `TestARefusalWhoseEventFailsIsStillARefusal`). A rule on INJECTION_SURGE or CHAIN_VERIFICATION_FAILURE refuses (no verified principal, A1569, A1591): `TestARuleOnASignalNoVerifiedSessionCarriesRefusesToLoad`, and packcheck `test_a_signal_no_verified_session_carries_fails`. | The writer behind `RefusalRecorder`. It names OPS_ALERT_RAISED (an existing record-event.v3 type, written as 3.0; no new type). SR or the Architect confirms that choice before the composition writes it. |
| An engaged brake stays engaged until an operator clears it (A799) | `kill_switch_scope_engage_t` (0074) has no off argument (`TestTheEngagePathNeverClearsAScope`); `Act` and `PGEngager` cannot clear; the clear stays the admin login's (0055). | none |
| Chain-verification failure needs no threshold | The Record verifier's tenant halt is unconditional (A1529, D5) and untouched; a pack rule on that signal now refuses to load. | none for this chain. |
| Verified-session signals only; the scope the signal justifies; never tenant-wide (A828, A1529) | The observer holds and counts only events with a verified PrincipalId (`TestAnEventWithNoVerifiedPrincipalIsNotCountedTowardTheThreshold`, noema#1571); a capability rule needs `distinct_principals` (A833); a tenant scope is refused by the schema, the loader and `PGEngager`. | A principal-scoped rule is refused at load (open question 3 below). |
| Each firing is a Record event naming the rule | `Act` engages first, then calls `Recorder.Incident` (`act.go`). | The recorder: see CONFLICT 4. |
| The `cmd/core` composition and the source of signals | The source is ruled (A1590: the ledger calls the observer after the receipt commits; built as noema#1573). | The composition commit, after noema#1570 (`principal_ref`, record-event.v4 minor) and noema#1573 merge. |

## The PR bodies' CONFLICT blocks against the default
- CONFLICT 1 (INCIDENT_OPENED has no writer): answered by A1528, not by the default: the writer knows the type in its v4 set. What remains is CONFLICT 4 below.
- CONFLICT 2 (a whole-tenant pack rule has no engage path): answered by A1529 (the whole-tenant form left the schema, the loader and packcheck) and restated by A1721 (tenant-wide is never the default).
- CONFLICT 3 (what feeds the observer): answered by A1590 (noema#1573).
- Distinct principals (open question 2): answered by A1530 and A1569 (the payload's `principal_ref`, noema#1570); the default adds that an event with no verified principal counts toward nothing.

## CONFLICT DETECTED 4 (the tripwire incident has no payload of its own)
- Affected: REQ-EXE-008, REQ-OPS-002; A1528, A1002, A1721; AGENT-15.
- Evidence: `contracts/schemas/record-event.v4.json` `IncidentOpenedPayload` (minor 4.4): `required` is `incident_id`, `decision_id`, `slot_key`, `unit`, `magnitude`, `opened_at`, `kind`; `kind` is the enum `["LATE_SUCCESS"]`; `additionalProperties` is false; its description says "Written by Outcome (A1113)". `contracts/record-event-versions.json` maps INCIDENT_OPENED to 4.4 with that payload. A tripwire firing has no decision, slot, unit or magnitude, and no kind for it exists.
- Safer reading applied: nothing writes a tripwire INCIDENT_OPENED; `Act` engages first, so a firing that cannot be recorded leaves the brake on. No contract is changed here.
- Alternatives: (a) a new minor of record-event.v4 that adds a tripwire kind to `IncidentOpenedPayload` (or a sibling payload) with the rule id and the scope (AGENT-15, both Founders); (b) another existing type, which A1528 refuses for KILL_SWITCH_CHANGED.
- Blast radius: the Record contract, its generated models, the version table and every verifier of INCIDENT_OPENED.
- Decision required: the Architect, then both Founders for the contract minor. Until then A1528's instruction applies: the failing test that shows the append refused, and stop.

## Open questions (owner)
1. (Architect) CONFLICT 4.
2. (SR or the Architect) OPS_ALERT_RAISED as the error event of a refused rule set.
3. (Architect) A principal-scoped rule: the stale-version event names its principal, so a rule could engage that principal's scope; it is refused at load until someone rules that it is wanted (the narrowest scope, A1721).
4. (EL, C1) `last_engaged_at` (noema#1541, 0072) in the engage function, whichever merges second; and the repeat-engage write of `changed_by` (A866) in 0074.

## Pre-work for the next agent
- Exact next step: when noema#1168 merges, retarget noema#1555 and noema#1554 to `main`; when noema#1555 merges, retarget noema#1571.
- Do not touch: migration 0055, the verifier's halt, the Founders' values.

# Session 2026-12-25 WAT · EXE-13 (builder for G2, noema#1555: ruling A2155)

## Audit (AGENTS 3a) against A2155
| Part of the ruling | Already on this branch | Missing, built here |
|---|---|---|
| The core loader refuses a rule with the TENANT scope | yes, since A1529: `packRuleToRule` takes a capability scope only, `New` refuses the whole tenant | the refusal said "not well formed" and no test showed that the scope is the cause: other faults of the test's rule (no `distinct_principals`, no key) hid it |
| packcheck refuses it | yes: the schema's `scope.kind` is the constant `CAPABILITY` | the same: a message of its own, and a test on a rule that is whole in every other way |
| Stopping a whole tenant stays with the Record verifier (D5) | yes, `record/verify` is untouched | nothing |

## Session summary
- What changed (PR link): noema#1555. `packrules.go`: a rule with the TENANT scope is refused first, with `ErrTenantScope` and the reason "rule N is on the whole tenant, which no pack rule may stop"; `LoadAtStart` records that reason. `checks.py`: "rules/N/scope/kind: a rule never stops the whole tenant", beside the schema's own refusal. No pack data and no schema changed.
- Why: A2155. A rule with nothing to carry it out is a false promise; the person who reads the refusal must see that this is the cause.
- Risks, and how they are contained: nothing that loaded before is refused now, and nothing refused before loads; only the reason differs. One bad rule still refuses the whole document.
- Tests added (REQ-EXE-008; A2155): `TestThePackLoadRefusesATenantScopedRuleBecauseOfItsScope` (three keys, two signals, three positions), packcheck `test_a_tenant_scoped_rule_is_refused_because_of_its_scope`.
- Regression cases added: none (no defect let such a rule in). Debt entries: none. Conflicts raised: none; CONFLICT 2 is answered.

## QA
- Red: the commit "EXE-13: red, the pack load refuses a rule on the whole tenant ...", seen failing locally on assertions in both languages (`recorded ["rule 0 is not well formed"]`). CI: not observed, the branch is not pushed.
- Hand mutants, 7 of 7 killed: the loader's tenant check removed; that and the capability-only check removed; the reason not told apart; the bad rule skipped and the others loaded; `New` accepting the whole tenant; packcheck's message removed; the schema admitting TENANT with no key (it survived the first form of the packcheck test, which now also asks for the schema's own refusal).
- Boundary cases: the scope with no key, an empty key and a capability's key; on a signal that can fire and on one that cannot; alone, before and after a good rule. Not exercised: a stored pack that carries such a rule (the shipped pack has no tripwire file).

## Pre-work for the next agent
- Exact next step: merge this branch into `release/G2-core` (noema#1830).
- Open questions (owner): CONFLICT 1 as before.
- Files to read first: `execution/tripwire/packrules.go`.
- Do not touch: `record/verify/verify.go` (D5).

# Session 2026-12-25 15:02 WAT · EXE-13 · G2 · EL's findings on noema#1168, noema#1571

## Session summary
- What changed (noema#1830): two rules with one id are refused (`731d6942a`, `b9ec9516a`); an event dated in the future counts for its window and no longer (`c0c18d056`, `1828c8566`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commits above.

# Session 2026-12-25 15:54 WAT · EXE-13 (A2209, EL's second finding on noema#1771)

## Session summary
- What changed: a refused rule set always has a reason. With an empty one the tenant got no tripwire and no block, so its writes went on.
- Why: a refused rule set stops that tenant's writes (A1960). No loader error has an empty reason today; the gap was one edit away.
- Risks, and how they are contained: none known; the change only refuses more.
- Tests added: `TestARefusalWithNoReasonStillBlocksTheTenantsWrites` (INV-03). Before the fix the write reached the target.
- Regression cases added: the same test.
- Debt entries: none.
- Conflicts raised: none.
- Red: `83ee3c717`, seen failing locally only; green: `3195230d0`.

## Pre-work for the next agent
- Exact next step: SR reads `cmd/core/compose_tripwire.go` again.
- Open questions (owner): none.
- Files to read first: `cmd/core/compose_tripwire.go`.
- Do not touch: the fixed reasons; the Record holds them.
