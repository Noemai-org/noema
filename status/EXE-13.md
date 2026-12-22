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

# Session 2026-12-22 WAT · EXE-13 · the audit, refreshed for the OD-P-153 default (EL worker; A1705, A1721; noema#1554)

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
