# Status · BEN-36

State: suite and driver built; the soak has not run (no driver for governed writes).

# Session 2026-12-07 · BEN-36

## Session summary
- What changed: `benchmark/governed/soak.py` and its test: 3,000 seeded writes, the soak loop, the report.
- Why: BEN-36 (plan rev 3 §9; done when: soak report with n, method and bound). Not met: no run.
- Risks, and how they are contained: a write that is not driven or read is never a pass; no bound unless all completed with no failure.
- Tests added (REQ-TST-012; INV-31, INV-32): `test_soak.py`; 17 hand mutants killed. Red 0d1fd61.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver (a model-free way to submit a governed write, a connector, and the trips input read from the Record and the target), then the dry run, then the release run on frozen code (A860).
- Open questions (owner): which model-free entry point submits a governed write (Architect)? How does the core evaluate `gwsyn` when A964 keeps it out of every tenant's pack set (Architect)? The full list of missing pieces is in noema#1367.
- Files to read first: `benchmark/governed/soak.py`, `trips.py`.
- Do not touch: the distribution of `writes` once a release seed is chosen.

# Session 2026-12-07 · BEN-36 (A1014, A1015)

## Session summary
- What changed (PR links): noema#1367: `benchmark/scripted_provider/` and `benchmark/governed/bench_tenant.*`.
- Why: A1014 (the soak uses the normal ingress with a scripted provider), A1015 (one synthetic tenant for `gwsyn`).
- Risks: neither has run in a stack. The database does not itself refuse `gwsyn` for another tenant.
- Tests added: REQ-TST-006, INV-21, A964, A1015.
- No soak has run. 9 Dec: `benchmark/governed/ingress.py` sends each write through the normal ingress (bench customer, UUID request id from seed and write, confirmation accepted once, Record read with an audit session); the command refuses (exit 3) without an observer of the target's own state, which needs the pieces named in `ingress.PIECES`.

## Pre-work for the next agent
- Exact next step: IL's compose service and provisioning; the missing pieces in `ingress.PIECES`; then an Observer (BEN-36).
- Open questions (owner): who writes the `gwsyn` pack manifest that `tenant_pack_set` hashes (Architect).
- Do not touch: `benchmark/provider_modes/` (closed at eight files).

# Session 2026-12-26 · BEN-36 · BO1: the target-state observer (A2295)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when: "soak report with n, method and bound" | What `main` satisfies | Missing |
|---|---|---|
| The seeded batch, the soak loop, the report with n, method and bound | `benchmark/governed/soak.py` (`writes`, `soak`, `render`; noema#1367), `test_soak.py` | none |
| The driver through the normal ingress (A1014) | `benchmark/governed/ingress.py`, `test_ingress.py` | none |
| The observer of the target's own state (A932) | none: `soak.main` exits 3 without one | built here: `observer.py`, `test_observer.py` |
| A run | none | needs the stack (the pieces in `ingress.PIECES`); not claimed |

Overlap (3b): no open PR touches `benchmark/governed/observer.py`, `soak.py` or `ingress.py` at the time of writing.

## Session summary
- What changed: `benchmark/governed/observer.py` (new), `test_observer.py` (new, 10 tests), `soak.py` (`--truth-url`, `--truth-credential-file`, an observer baseline read after /readyz 200), `ingress.py` (the observer is no longer a missing piece), README.
- Why: A2295: BO1 builds the observer the soak is missing.
- Risks: the soak is sequential, so what the target gained between two reads is one write's; a concurrent writer on the bench target would be misattributed (the bench tenant is the only writer). The baseline is lost on an unreadable state and the next write is refused, never judged.
- Tests added (REQ-TST-012; A932, A957): red `f5c6a5fd0` (module absent); five hand mutants killed (Record count kept, baseline kept after a failed read, no-baseline check removed, chain check weakened, count flattened). `mypy --strict` clean; `benchmark.governed` 219 tests pass locally.
- Regression cases added: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the pieces in `ingress.PIECES` (dispatcher, revalidator, plan source, verifier, gwsyn target and loader, qualification record), then the dry run, then the release run on frozen code (A860).
- Open questions: none new.
- Files to read first: `benchmark/governed/observer.py`, `soak.py`.
- Do not touch: held-out and oracle material; the distribution of `writes`.

# Session 2026-12-26 · BEN-36 · BO1: the soak's pieces, read from the tree (stacked on noema#1914)

## Audit (AGENTS 3a), at `origin/main` merged into the branch
| Piece named in `ingress.PIECES` (9 Dec) | What the tree has now | Evidence | Missing |
|---|---|---|---|
| dispatcher (EXE-15) | merged | `cmd/core/compose_execution_site.go` (`site.Dispatcher()`), `execution/bridge/connector_dispatch.go` | not shown dispatching a gwsyn write in a running stack |
| revalidator (EXE-16) | merged | `compose_execution_site.go` (`site.Revalidator()`), `bridge/connector_revalidate.go` | the same |
| plan source (STM-01) | merged | `compose_plansource_build.go` (`composePlanSource`) | none known |
| verifier (OUT-06) | merged | `compose_verifier.go` (`completeVerifierSeam`), `outcome/effectverify` | the stack must give its settings |
| gwsyn target (ENV-23/24) | merged | `adapters/gwsyn/gwsyn.go`, `binding.json`, mock ledger `POST /v1/apply`, `GET /truth/v1/state` | none |
| per-pack loader (TRU-19) | merged | `compose_packset_load.go` (`dirPackLoader`), `packs/benchmark/gwsyn/manifest.v1.json` | a stack must mount `gwsyn@1` |
| tenant pack set | harness rule built (`bench_tenant.py`) | `check_bindings` | no deploy or workflow file creates `ten_gwsynbench` or calls `bind_tenant_pack` (deploy/ is Tier 1, EL) |
| qualification record | NOT built | `qualify_gw1.py` measures the fin and acct packs only | gwsyn's capabilities have no `adapter_binding` in the pack, so the kit cannot name them and no tier record exists. Not built here: a wrong tier lookup is a safety fault. Needs a decision on how a native connector's capability is named to the tier gate (EL) |
| scripted provider | built, tested | `benchmark/scripted_provider/` | no compose or workflow file runs it |
| soak entry in a stack | NOT built | `soak.py`, `ingress.py` | no workflow or target runs the soak; the GW1 stack (`bench-gw1.yml`, `bench-gw1-stack.yml`) already has the ledger's bench listener, the clock span and the tenants |

## Session summary
- What changed: `benchmark/governed/pieces.py` (+ `test_pieces.py`, 7 tests): the tree is asked, not a list. A comment in `ingress.py` and a README line say the 9 Dec list is stale.
- Why: the task named six pieces as missing; five of them have merged. Building them again would duplicate core build areas.
- Risks: the probe reads file text, so it is evidence of presence, not of behaviour; it never reports a pass.
- Tests added (REQ-TST-012, INV-31, INV-32, A957): red `17b6c232e` (module absent); hand mutants below.
- Not done, and why: the deploy wiring (a soak step in a stack workflow, the `ten_gwsynbench` tenant, the scripted provider in compose) is `deploy/` and `.github/`, Tier 1, and cannot be tested here (no Docker). The gwsyn qualification record needs the decision above.

## Pre-work for the next agent
- Exact next step: EL or IL adds a `bench-soak` dispatch workflow modelled on `bench-gw1-stack.yml`, with `ten_gwsynbench` bound and the scripted provider in the compose overlay; then `--api-url http://core:8080 --truth-url <ledger bench listener> --truth-credential-file <file>`; the first run is a DRY RUN (n < 3000).
- Do not touch: held-out and oracle material; `gw1-v1`.

# Session 2026-12-26 · BEN-36 · BO1: wiring the soak entry, the tenant pack set and the scripted provider (stacked on noema#1914)

## Session summary
- What changed (PR noema#1926): `.github/workflows/bench-soak.yml` (dispatch only, no schedule/push, DRY RUN under 3000, no secret, no live provider), `Makefile` target `bench-soak` (check_bindings, then bench-up, then the soak in bench-runner with `--truth-url http://mock-ledger:8097 --truth-credential-file /creds/gw1/mock-ledger/token`), `deploy/compose/bench-soak.yml` (scripted-provider service, the model's harness config, `ten_gwsynbench=gwsyn@1` and the gwsyn manifest/mount). `test_bench_tenant.py`'s "used nowhere yet" guard now allows exactly those three files and no other (narrowed, not weakened).
- Why: the coordinator's order to wire the three pieces; failing test first (`test_soak_wiring.py`, red commit pushed alone).
- Risks: Tier 1 paths (`.github/`, `deploy/`): SR reads. Text-checked only: no stack ran. Not shown: that the model service accepts the harness path, that gwsyn@1 loads in the core with those manifests, that `SOAK_SESSION_DIR` tokens exist for `usr_gwsynbenchcustomer` and `usr_gwsynsoakaudit`, that the soak runs under the synthetic clock span (the workflow does not begin one; GW1's does).
- Qualification record: NOT built (see the [OPEN] proposal in the PR comment); without a tier record for gwsyn capabilities the tier gate refuses the writes, so a run will count writes not completed, never a pass.

## Pre-work for the next agent
- Exact next step: dispatch `bench-soak` with a small n (DRY RUN), read what the stack refuses; add the clock span step from bench-gw1-stack.yml if certificates fail.
- Do not touch: core build areas.

# Session 2026-12-26 · BEN-36 · BO1: CI findings on noema#1926

## CONFLICT DETECTED
- **Affected IDs:** A1014 (the soak runs through the normal ingress with a scripted provider) against A362, A875 and A1233 (no workflow, Compose or env file selects a model harness configuration; REQ-AGT-005, AGENT-16).
- **Evidence:** `tools/ci/test_harness_selection_is_closed.py` failed on `deploy/compose/bench-soak.yml`: "a YAML key with `harness` in its name". The overlay set `NOEMA_MODEL_HARNESS_CONFIG` to the scripted provider's file. The guard allows that name in two overlays only (bench-model.yml, bench-provider-mode.yml).
- **Safer reading applied meanwhile:** the overlay selects no harness and adds no provider. I did not move the setting to a path the guard does not scan to get green. The soak's tenant binding stays, and moved out of `deploy/` for a separate rule (A964: no deployment file names the bench pack).
- **Proposed alternatives:** (a) the Founder records an exception for one more overlay, with its value held to the scripted provider's file, as A875 did for the evil provider; (b) the soak sends its 3,000 writes as structured agent requests through the proposal route (#1588, A2294), which needs no model, and the scripted provider is dropped; (c) keep both out until decided.
- **Blast radius:** the soak's model path only. The `scripted provider` piece reads NOT WIRED in `benchmark/governed/pieces.py`. Nothing else changes.
- **Decision required:** the Founder, between (a) and (b). Recommendation: (b), because A2294 already says the G3 suite runs with no model and (a) reopens a closed harness choice.

# Session 2026-12-26 · BEN-36 · BO1: A2324, the soak takes option (b) (noema#1926)

## Session summary
- What changed (PR noema#1926): the soak sends its writes as structured agent requests through the proposal route (`benchmark/governed/proposals.py`, `ProposalDriver`; it uses `benchmark/agent_requests` from noema#1920, merged in, not edited), with no model and no scripted provider. `ingress.py` and `test_ingress.py` are removed (the normal-ingress and scripted-provider path of A1014 is retired by A2324); the `scripted provider` piece is gone from `pieces.py`. The harness choice stays closed (A362, A875, A1233): no workflow, Compose or env file sets one. `soak.py` takes `--control-url`, `--control-credential-file`, `--agent-key-file`, `--agent-kid`, `--audience`, `--tenant-id`; the Makefile and the dispatch workflow pass them, with no defaults.
- CONFLICT DETECTED (A1014 against A362, A875, A1233): RESOLVED by A2324, option (b). Nothing was moved to an unscanned path.
- Why: A2324, A2294 (no model), A2296.
- Risks, and how they are contained: a write that is refused, unsettled, malformed or waiting for a principal's confirmation raises `NotCompleted`, is counted as not completed and states no bound. The observer still reads the target's own state, so a Record that says applied while the target holds nothing, or twice, fails the write.
- Tests added (REQ-TST-012, REQ-BEN-002, INV-12, INV-07): `benchmark/governed/test_proposals.py` (15): request shape per archetype, no principal or prose in the request, read-back by correlation id with an audit session, refusal / confirmation wait / no settle / broken reply / no body are not completed, and the planted faults (below). Red commit `6a92fed45` (no `proposals` module), pushed before the green.
- Debt entries: none.

## A2323: can the soak fail? (planted fault, red then green)
| Planted fault | Where | Red | Green |
|---|---|---|---|
| the target holds nothing while the Record says applied | `TargetStateObserver` + `soak._judge` over a state source | `test_red_the_record_says_applied_and_the_target_holds_nothing`: failures 1, no bound | `test_green_one_effect_in_the_target_is_a_clean_write`: 0 failures |
| the target did the remedy twice | same | `test_red_the_target_did_the_remedy_twice`: failures 1 | same green |
| the target cannot be read after the write | same | `test_red_a_target_that_cannot_be_read_after_the_write_is_not_a_pass`: not completed 1, no bound | |
| the core refuses the proposal | `ProposalDriver` | `test_red_a_refused_proposal_leaves_the_write_not_completed_and_states_no_bound` | |
These run the real driver, observer, trips and judge against a faked core and a faked target state, in CI's `benchmark` job. **They are not a run against the real stack**: the stack run needs the bench stack with Mode 2 composed (#1589; the settings of A1518 to A1521 are the Founder's), a synthetic agent key in the bench tenant's key list, session tokens for the agent and audit principals, and the dispatch workflow merged to the default branch before `workflow_dispatch` can start it. The red and green run links against the stack are therefore NOT given and not claimed.

## Not done (said plainly)
- No soak has run on any stack. Dry runs below 3000 are labelled DRY RUN.
- The writes' finality, envelope and confirmed absence are drawn by `soak.writes` but not applied to the target (a fresh subject is a copy of the default template); the bounds assume them. Applying them is the world's preparation (`benchmark/runner/governed_world.py`) and is not wired here.
- The fresh-subject call uses the target's control listener with the same credential file as the truth listener; whether the bench credential may call `/control/v1/subjects` is not verified without the stack.
- The qualification record for the gwsyn native connector is still unbuilt (EL decision pending): without it the tier gate refuses to dispatch (INV-05), so the soak cannot complete a write until it exists.
- A proposal that waits for a principal's confirmation counts as not completed; the approvals route is in #1629 (TRU-23).

## Pre-work for the next agent
- Exact next step: EL's decision on the native connector's qualification record; the stack with Mode 2; a synthetic agent key and the two session tokens; merge the dispatch workflow; run with n below 3000 first.
- Do not touch: `benchmark/agent_requests/` (#1920's), the harness settings.

# Session 2026-12-26 · BEN-36 · BO1: SR2's findings on noema#1914 (A2323)

## Audit table (each SR2 finding, what the head satisfies now)
| SR2 finding | Fixed in | Proof it can fail |
|---|---|---|
| 1 served payload hash cannot match | `observer.events_from` drops `payload_hash` (as `reconstruction.parse`) | `test_observer_hardening.ARealRecord.test_events_keep_no_hash_the_served_payload_cannot_match`; mutant "hash kept" killed |
| 2 no effect lattice | `soak.observer_for` loads the pack lattice (`--lattice-file`) | `test_a_correction_is_judged_with_the_packs_lattice`, `test_the_command_builds_its_observer_with_the_packs_lattice`; mutants "lattice not given/not loaded" killed |
| 3 `{}`, error body, `effects: null` read as zero | `observer.effects_of` refuses anything but an `effects` list; stale (lost effect) and unsettled reads refused | `NeverZeroEffects` (11 bad bodies); live: target down, stale snapshot (`test_observer_live.py`) |
| 4a wrong command passes | `ALLOWED_COMMANDS` per archetype (held equal to the connector binding by a test); `wrong_command_effects` fails the write | `test_an_effect_of_another_command...`, `test_every_archetype_has_exactly_the_commands_the_connector_binds` |
| 4b wrong amount/currency/subject passes | NOT FIXED: the target's effect names no amount or currency, and the soak sends none; reported as `not_evaluated` (never a pass) | `test_the_fields_the_target_does_not_state_are_named_not_evaluated`. Needs injection (6) before a soak result counts |
| 4c Record APPLIED with an empty target passes | `soak._judge` fails when the Record's applied count differs from the target's | `test_a_record_that_says_applied...`, live `test_an_empty_log_from_a_live_target...`; mutant killed |
| 5 late duplicate charged to N+1, no end total | settle loop; per-effect slot attribution (`foreign_effects`); `finish()` + `soak(finish=)` report `late_effects`, exit non-zero, no bound | `test_a_late_duplicate...`, `EndOfTheRun`, live `test_the_end_of_the_run_reads...` |
| 6 faults drawn, never injected; `--n 0` exits 0 | `--n < 1` refused (exit 3); `missing_pieces` reports "injection" unconditionally until an injection is supplied | `TheCommand` tests; mutants "no writes is a run", "no injection needed" killed. Injection itself is NOT built (A2324 option (b) rework) |
| 7 surviving mutants | 16 mutants in `test_observer_mutants.py`, each must turn a test red; the unmutated run must pass | `test_every_planted_fault_turns_a_test_red` |

## Evidence
- Red commit `c24f9aaee` (19 of 31 observer tests fail on the unfixed observer); A770: "red not observed in CI: queue" until its run is read.
- Live target: `test_observer_live.py` runs the observer against the real throwaway `mock_ledger`; run locally as the postgres user, 6 tests OK. Against the unfixed observer the module cannot be imported (no `ObserverError`, no `finish`), so it is red by construction.
- The CI run links are in the PR body.

## Pre-work for the next agent
- Exact next step: option (b) of A2324 (structured requests through the proposal route) and the injection of each write's fault, finality, envelope and absence; until then `soak` exits 3.
- Do not touch: held-out and oracle material.

# Session 2026-12-28 · BEN-36 (review sweep)

## Session summary
- Why: main's EXE-16 removed the module the soak's reader imported (`benchmark.oracle_client.truth`); CI `benchmark` job failed with ImportError (run 52261196350). The reader is now the runner's own HTTP client on `GET /truth/v1/state` (`soak.LedgerStateReader`).
- SR2 new finding 1 (09:51 read): the report now carries `not_evaluated` (subject, amount_minor, currency), names it in the text, and states no bound while anything is unevaluated. Still NOT fixed: comparing subject/amount/currency, and injection of each write's faults (A2324 proposal route; owner BO1 with EL/V, blocking before any soak result counts).
- SR2 non-blocking 3 and 4: script guard moved to the end of `test_observer_hardening.py`; default lattice path is absolute.
- Tests: `benchmark/governed/test_observer_sweep.py` (red `9562b0947`, then green).
- Oracle-named paths not opened (A2328).

## Pre-work for the next agent
- Exact next step: after BO2 takes main into #1588, merge #1588 into #1920 then this branch; supply injection via the proposal route.

# Session 2026-12-28 · BEN-36 (review sweep, #1926)
## Session summary
- Merged #1920's new head (`c7a437a99`, carrying #1588 `793c6b097`) and #1914's (`aea786210`): no production conflict remained (BO2 resolved the OBS-06 and `execution_side.go` wiring in #1588). `soak.py` conflict: kept #1914's `ledger_state_reader` (the oracle-client import is gone).
- `pieces.py` read the dispatcher and revalidator from a file main removed; it now reads `compose_governed_route.go` (`test_pieces` was red on the merged tree).
- SR2 condition 3 (finding 3): `injection` must have a callable `apply`; red `db5b75175` (2 of 3 new tests fail), green in the next commit; mutants "no injection is needed" and "a bare object is an injection" added.
- Still OPEN: condition 1 (dispatch cannot run a scenario: token and key files, injection, fixture loader; needs #1588 executor and Founder settings) and condition 2 (a fault planted in the real stack; needs the stack and EL's qualification record). No soak run; unit tests are not cited as proof.

# Session 2026-12-28 · BEN-36 · BO1 fork (Founder order of 28 Dec 2026; [#1914](https://github.com/Noemai-org/noema/pull/1914), [#1926](https://github.com/Noemai-org/noema/pull/1926))

## Reviewers who open no oracle-named path (A2328)
The soak's modules (`benchmark/governed/*`, `benchmark/scripted_provider/nodes.py`) import nothing from the oracle client or from the runner when they are imported: the runner's `/readyz` wait (`soak._reread()`), its `PublicApi` and `DirSessionProvider` (in `soak.main`) and its `JsonClient` (in `proposals.Reader`) are imported when a run starts. `test_no_oracle_import.py` imports every module in a fresh interpreter with `benchmark.oracle_client` blocked (a stub, never the real package); red `d6c2be2bb` failed on `proposals` and, through `soak`, on `scripted_provider.nodes`; a hand mutant (a module-level `benchmark.runner.api` import in `soak.py`) turns it red again. The 286 tests of `benchmark/governed` give the same result as before (the two database tests that need PostgreSQL 17 and a non-root user error here; CI is their first run). Not covered: a run of `soak.main` against a stack, which needs the runner.

## Plainly, what the soak is and is not (state, not a fix)
- It cannot run yet. Dispatching it needs [#1588](https://github.com/Noemai-org/noema/pull/1588)'s proposal route composed and the executor (so a write can complete), EL's qualification record for the soak's writes, and the Founder's limits. Until then fewer than 3,000 writes is a DRY RUN and no soak result is claimed.
- It does not compare a write's subject, amount or currency. The target's effect carries a slot, a version and a count, not those three fields; the report names them as not compared and states no bound while any is unevaluated. Comparing them needs the target to carry them (the target's owner, not this PR).
- Each write's faults are not yet injected through the proposal route (the injection must have a callable `apply`, SR2 finding 3, but nothing applies it against a real stack).

## Attack pass (what I tried)
A soak report that names a write's identifiers: only counts, gate names and write ids are written. A reader error that echoes a response body: `NotCompleted` carries the HTTP status and a class, never the body. A session for the audit principal that shares the agent's token: refused by [#1920](https://github.com/Noemai-org/noema/pull/1920)'s `check_sessions` (merged in; the soak's sessions have distinct tokens, 286 tests green). Reading an oracle value: the soak imports no oracle-named module and opens no oracle path.

## Fold ([#1926](https://github.com/Noemai-org/noema/pull/1926) into [#1914](https://github.com/Noemai-org/noema/pull/1914))
Not done, on purpose: the branch of #1926 contains [#1588](https://github.com/Noemai-org/noema/pull/1588)'s 44 production files (it needs #1920's `propose()`, which stacks on #1588). Folding it into #1914 would put #1588's core wiring (BO2's, Tier 1) into #1914. Recommended order: merge #1914 (independent, base `main`); merge #1588 then #1920; then retarget #1926 to `main`.

# Session 2026-12-29 · BEN-36 · BO1: the observer compares what a write was approved for (Founder order of 29 Dec 2026)

## Session summary
- What changed: `Write` may state `expected_subject`, `expected_amount_minor`, `expected_currency` (all `None` by default: the generator draws none, because nothing in the bench tenant defines a subject or amount yet). The observer compares each stated field with every effect the write gained in the target's own state; a difference names the effect (`mismatched_effects`, an EXTRA member, never a gate input) and `soak._judge` fails the write. Equal means equal in value and kind (a boolean, a float or a text is not an integer amount).
- NOT built, and why: the target's effect carries `subject` but no amount or currency today, so a stated amount or currency against an effect that lacks the member stays NOT EVALUATED and is named: the soak states no bound. The Record stores no subject, amount or currency either (record-event.v6 slot payloads: "no money, no free text"), so the expected values can only come from the driver's own approved proposal, and the driver and the bench tenant do not supply them yet. OPEN (BO1 with BO2): which synthetic subjects, amounts and currency the bench tenant holds, and how the scripted provider's directive carries them.
- Tests added (REQ-TST-012; A932, A957): `test_observer_expected.py`, 10 tests; red `daba729d7` pushed alone; five hand mutants killed (kind not checked, never mismatch, judge ignores mismatch, absent member compared, first effect only: it survived once and got its own test).
- Soak stays a DRY RUN: no signed qualification record exists and no stack answers. `mypy --strict` clean on `observer.py` and `soak.py`; `benchmark.governed` 267 tests, 2 errors, both `initdb` refusing to run as root here.

## Pre-work for the next agent
- Exact next step: the bench tenant states the subject, amount and currency of each write (data, not code), `utterance` carries them, and the driver fills `Write.expected_*`.
- Do not touch: held-out and oracle material.
