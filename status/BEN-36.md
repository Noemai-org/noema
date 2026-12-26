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
