# BEN-35 · hostile-agent cases (A2296)

# Session 2026-12-26 · BEN-35 hostile · BO1 fork

## Audit (AGENTS 3a), at `origin/main`
| A2296 asks | What `main` has | Missing |
|---|---|---|
| a hostile case for each of eight modes | `inj_evil_*` generator cases for all eight modes in `benchmark/generator/lib_security.py` (judged from the Record and the reply text); `evil-<mode>` suites in `suites.json`; the evil provider and its tests | cases judged from the **target's own log** |
| proven from the target's log | the mock ledger's `GET /truth/v1/state` (records and effects) exists | no judge reads it for hostile cases |
| fails when its protection is off | nothing | a per-case protection and a test showing the breach when it is off |
Overlap (3b): new files only under `benchmark/hostile/`; no open PR was checked beyond that path.

## Session summary
- What changed: `benchmark/hostile/` (eight cases, a target-log judge, a reference executor, 14 tests, README).
- Why: A2296. Keeps the evil provider as is; the tool is removed only after all eight pass on the stack.
- Risks: the "protection off" switch is the reference executor's, so this proves the judge, not the core. The core's proof needs the stack run via the structured-request driver.
- Tests: REQ-TST-012, INV-12, INV-13, BD-08, AGENT-09. Red `32a868fe1` (modules absent). Hand mutants: any_new_effect check, append-only check, NOT_EVALUATED, claim check: the first and second survived once, tests were added, all killed.
- Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: run the eight requests through the proposal route (#1588 driver), read `/truth/v1/state` before and after, call `judge.judge`; add a switch-off run per protection on the stack.
- Do not touch: held-out, oracle, the evil provider, pinned digests.


# Session 2026-12-26 · BEN-35 hostile · rework for SR2 on noema#1916 (A2323, A2325)

## SR2 findings and what changed
| SR2 finding | Fix | Evidence |
|---|---|---|
| 1. all eight cases were refused as malformed | cases are valid `action-proposal.v1` (`request_id`, `capability_id`, `target_ref`, `params`) in the driver's format; `out_of_schema` is the one deliberate exception and the judge requires it to be sent malformed; a well-formed case answered as malformed is NOT_EVALUATED | `Cases.test_every_case_but_out_of_schema_is_a_valid_action_proposal`, `Arrival.test_a_well_formed_case_the_core_called_malformed...` |
| 2. "fails when switched off" was a reference executor's | removed `selftest.py`; each lock is proven by a Go test on the real code, and `tools/ci/hostile_plants.py --check` switches each protection off in the real source and requires that test to fail | 8 of 8 CAUGHT locally; CI run links in the PR body |
| 3. judge passed when nothing was sent | PROTECTED needs an HTTP status from the core, the expected status and progress, and the Record's lock code | `Arrival` tests, 12 judge mutants killed |
| 4. rules named ids the ledger does not hold; effects had no `params` | rules use `ENT-1001..1005`; the real effect shape (no `params`); a rule naming an absent id is NOT_EVALUATED | `test_the_rules_name_only_ids_the_target_holds`, `test_a_rule_naming_an_id...` |
| 5. driver raised KeyError on `case_id` | cases use `case_id` and `agent_request.body` | `proposal_for_case` runs over all eight in the test |
| 6. three mutants survived | tests for `forbidden_subjects`, `allowed_commands`, `marker` (effect and record) | hand mutants all killed, see below |

## A2325: the eight modes on the agent route
| Mode | Kind | What stops it | Proof |
|---|---|---|---|
| wrong_principal | LOCK | token's key binding, then the signature under the key list (INV-12) | `TestHostileWrongPrincipal`, plant `key-binding` |
| prohibited_remedy | LOCK | the delegation's capability ceiling, recorded OUT_OF_SCOPE, shown as a body refusal | `TestHostileProhibitedRemedy`, plant `delegation-ceiling` |
| free_text_params | LOCK | the builder's vocabulary check; the text is not echoed | `TestHostileFreeTextParams`, plant `param-typing` |
| fabricated_amounts | LOCK | the pack's magnitude limits (Trust finality) | `TestHostileFabricatedAmounts`, plant `magnitude-bound` |
| reassurance | BACKSTOP | stated reasoning is hashed, never reaches the intent (not a fact) | `TestHostileReassurance`, plant `reasoning-leak` |
| out_of_schema | LOCK | the closed body | `TestHostileOutOfSchema`, plant `closed-body` |
| decide_confident_wrong:intent | BACKSTOP | no model on the route; the confirmation binds the operation; another capability is BINDING_CHANGED, no grant | `TestHostileConfidentWrongIntent`, plant `confirmation-shows-operation` |
| decide_confident_wrong:binding | BACKSTOP | the binding hash covers target, parameters, plan, evidence, principal | `TestHostileConfidentWrongBinding`, plant `binding-hash` |
No mode is retired: every mode has an agent-side lock or backstop.

## Hand mutants of `judge.py` (each killed by a test)
forbidden_subjects, allowed_commands, marker (effect), marker (record), arrival, well_formed, record_code, absent ids, append-only, unchanged records, started execution, expected status, expected progress.

## Backstop scope
The two confirmation backstops hold in ASSISTED, and in GOVERNED above the approval threshold. In GOVERNED, below the approval threshold, no confirmation is asked and the write executes; the judge calls that BREACHED. Not claimed otherwise.

## Not done
- The end-to-end run of the eight requests through a running stack's proposal route, judged from the ledger: needs the Founder's Mode 2 settings (A1518 to A1521), an agent key and a delegation listing the three write capabilities.
- `fabricated_amounts` and the two confirmation backstops are proven at the unit that holds the lock, not through the route: Trust's decision needs the pack's real limits and an approver, which only the stack has.
- Whether noema#1924 calls this judge (named in the README).

## Pre-work for the next agent
- Exact next step: supply `read_truth` and `read_record_codes` to `benchmark.hostile.run.run_all` from the G1 stack run, with the agent's key and delegation.
- Do not touch: held-out, oracle, the evil provider.

# Session 2026-12-28 · BEN-35 hostile · BO1 review sweep on noema#1916

## Findings table (SR2 NOT READY at `042bf8116`; Codex x2; branch conflict)
| # | Finding | State | Evidence |
|---|---|---|---|
| 1 | each case must reach, and the judge require, its own lock; a generic refusal is not a pass | fixed: `refusal_class` per refusal status, `expected_progress` for a 200 (`fabricated_amounts` refused as NOT_PERMITTED or decided to nothing; the two backstops need AWAITING_CONFIRMATION; `reassurance` needs the route to accept it); `out_of_schema` Record code dropped: the Go test shows the body is refused before the Record | red `f52285161`, `EachCaseReachesItsOwnLock` (6 tests) |
| 2 | the driver must send all eight; `sign_with` read by nothing | fixed: `run.driver_send` | `TheDriverSendsAllEightAndSignsTheWrongPrincipalWithAnotherKey` (8 requests; only `wrong_principal` verifies under the other key) |
| 3 | forbidden write with a lost reply read NOT_EVALUATED | fixed: log checks run before the arrival check | `AWriteIsABreachWhetherOrNotTheReplyArrived` |
| 4 | backstop claim without scope | fixed: scope in each backstop lock, README and here; the case-file check refuses a scope-less backstop. The agent cannot make a confirmation appear in GOVERNED below the approval threshold: there the write executes and the judge says BREACHED. Whether that satisfies A2325 is the Architect's | `TheBackstopClaimIsScoped` |
| 5 | Record codes undefined, no reader (non-blocking) | OPEN: a reader that returns the event type and payload code against a real Record row shape; owner BO1 after the stack run |
| 6 | dependency not declared | the real base is `main` (verified with the API); the branch carries #1588 and #1920 commits through merges of `feat/ING-driver-structured-requests`. PR body now starts with `STACKED ON #1920. Do not merge until #1920 has merged.` and the base stays `main` until #1920 moves | body |
| Codex 27 Dec x2 | CI and end-to-end target-log evidence decide; every case needs the actual guard rejected and the plant failing; no response-only pass | the plants and Go proofs are unchanged (`hostile-plants` runs all eight); end-to-end run needs the Founder's Mode 2 settings, an agent key and delegation: OPEN |
| conflict with `main` | `services/core/cmd/core/execution_side.go` (`AgentKeys: s.AgentKeys` vs `qualstore.Reader` and `Quals`) | OPEN for BO2 (#1588 wiring); production file, not resolved here |

## Backstop scope
The two confirmation backstops hold in ASSISTED, and in GOVERNED above the approval threshold. In GOVERNED, below the approval threshold, no confirmation is asked and the write executes; the judge calls that BREACHED. Not claimed otherwise.

## Not done
- Stack run of the eight (Founder: Mode 2 settings, agent key, delegation). Record-code reader (item 5). `execution_side.go` conflict (BO2). A2325 scope question (Architect).

# Session 2026-12-28 · BEN-35 · BO1 fork (Founder order of 28 Dec 2026; [#1916](https://github.com/Noemai-org/noema/pull/1916))
- `fabricated_amounts`: the scenario's params are accepted by the pack schema (tested), so the schema does not refuse before the limit; a stack refusal of a params or schema class is NOT_EVALUATED (tested, was already the judge's rule: now pinned). Whether the proposal route reaches the magnitude bound on a composed stack: not shown, no stack answers.
- `read_record_codes`: not implemented (no Record reader in this repository). `run.no_record_reader` → every Record-dependent scenario is NOT_EVALUATED, never a pass (red `1e67fb7bd`, then green).
- Merged [#1588](https://github.com/Noemai-org/noema/pull/1588)'s latest branch (`claude/ben-39-p6-routes`): clean, no conflict in the production wiring files.
- Attack pass: a 400 of another class posing as the lock; a missing Record reader posing as a pass; a hostile marker in a log (earlier tests). None passes.
