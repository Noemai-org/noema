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

## CONFLICT DETECTED 2 (a tenant-wide pack rule has no engage path)
- Affected: A828.5, A835, A1002; INV-03.
- Evidence: `kill_switch_scope.scope_kind` is `CAPABILITY` or `PRINCIPAL` only (migration 0055 line 20); `kill_switch_scope_engage_t` is granted to `execution_rw` for those two; the tenant switch is set only by `record_verify` and the admin login (`kill_switch_apply_t`, 0042; `record/verify/verify.go:271-282`, unconditional, Founder decision D5).
- Safer reading applied: the pack accepts a TENANT rule for the chain-verification signal only (A828.5), `PGEngager` refuses it (`ErrTenantScope`), and the verifier's unconditional halt is untouched. A pack rule can therefore never weaken D5. Until the Architect rules, the TENANT rule is data with no executor.
- Alternative: drop the TENANT form from the schema until an engage path exists. Decision required: the Architect.

## Open questions (owner)
1. (Architect) CONFLICT 1 and 2 above.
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
