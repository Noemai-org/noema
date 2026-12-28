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

# Session 2026-12-25 05:00 WAT · EXE-13 · G2 (the migration takes number 0074, A1983)

## Session summary
- What changed (PR noema#1168): `0075_kill_switch_scope_engage.sql` is now `0074_kill_switch_scope_engage.sql`, and the comments that name it follow. noema#1177 withdrew its own 0074, so the number is free. No SQL statement changed: a renumber needs no second read (A1226).
- Why: ruling A1983. The older sections of this file keep the number the file had then.
- Tests: `platform/db`, `execution/tripwire` and `execution/ledger` pass. Regression cases added: none, because no behaviour changed.

## Pre-work for the next agent
- Exact next step: the independent read of 0074, then the release pull request noema#1830.

# Session 2026-12-28 · EXE-13 · IO (noema#1555: EL's findings 1 and 2)

## Session summary
- What changed (PR noema#1555): `origin/feat/EXE-13-tripwires` merged in (no rebase); the one conflict, in this file, keeps both sides' sections. The comments in `execution/tripwire/dbengage.go` and `dbengage_test.go` now name migration 0074 (EL's finding 2; comments only, no behaviour change).
- EL finding 3 (no test proves that an unpinned file is never offered to `LoadAtStart`): the package takes only the verified, manifest-pinned bytes as its input and refuses a path the map does not hold (`TestAPackFileMustBeNamedAndPinned`); that the composition feeds it only those bytes is a property of the composition PR, and is to be tested there. Not fixable in this PR's allowlist.
- EL finding 4 (`RefusalRecorder` writes OPS_ALERT_RAISED at 3.0, open question 2 of the audit, noema#1554): not ruled; nothing in this PR writes it. It needs a ruling before the composition.
- Conflicts raised: none new. CONFLICT blocks 1 and 2 of the body were answered (A1528, A1529, A2155); the Architect has still to close them in the body.

## Pre-work for the next agent
- Exact next step: noema#1168 first, then retarget to `main` (A941).

# Session 2026-12-28 · EXE-13 · IO (noema#1571: EL's findings 1, 3, 4 and 5)

## Session summary
- What changed (PR noema#1571): `origin/feat/EXE-13-pack-rules` merged in (no rebase; one conflict, in this file, both sides kept). Red `3d9b7f1c1`: `TestAnEventStampedInTheFutureIsNotCountedOrHeldPastItsWindow` (first failing assertion: `observer_future_test.go:23: two windows later a future-stamped event still fires [r]`; red not observed in CI: queue, A770). Green: `Observe` takes an event stamped later than the observer's clock as of now (`execution/tripwire/observer.go`), so it is counted and held for one window only (INV-21).
- EL finding 4 (held events bounded only by the longest window): the bound is now stated at `Held`: the longest window (pack data) and the void rate. A cap is a limit value; it needs the Founders' value (AGENT-16). Not set by IO.
- EL finding 5 (a stale-version void names no capability): answered at this head. The live path (`ledger.noteStaleVersion`) reads the capability from the grant's own row and passes it in `controller.StaleVersion.CapabilityID`; only `FromGrantVoided` (no caller yet) reads the payload's optional `capability_id`. No change.
- Tests added: `TestAnEventStampedInTheFutureIsNotCountedOrHeldPastItsWindow` (REQ-EXE-008; INV-21). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: #1168, then #1555, then this PR retargets to `main` (A941). The composition PR builds one observer, engager and recorder per tenant.
