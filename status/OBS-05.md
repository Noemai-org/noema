# OBS-05 · P14 health and readiness, P15 the written /v1 compatibility promise

Date: 2026-12-22 · Owner: slice owner under the Integration Owner (IO) · Status: built, draft PR; CI not yet read when this was written

This file records what was done and what was not. It defines no requirement, contract or decision. Sources: Founder's report v5.3 Part 4 P14 and P15; tasks.csv row OBS-05 (done when: "The promise is committed; the readiness check refuses a failed dependency"; inputs OBS-04, not required to start, A859); REQ-API-001, REQ-OBS-001, REQ-NFR-002; INV-16, INV-30; PERD §39.1; SoT PLAT-NFR-17.

## Audit (AGENTS §3a) against `main` f60475688

| done_when item | What `main` already satisfied | What was missing |
|---|---|---|
| Health and readiness on every image | `/healthz` and `/readyz` on core (`cmd/core/main.go:46,51`) and model (`services/model/noema_model/main.py`); ui `/healthz` (`ui/nginx.conf:7`); relay, mock-case, standin, proxies `-healthcheck`; Compose `healthcheck:` on core, model, ui and the above | readiness never asked a dependency: `composeReadiness` is "every component is composed" (`compose.go:279`) plus "the worker has not died" (`wire_worker.go:92`). A database that went down after start left `/readyz` 200. Added. |
| The readiness check refuses a failed dependency | nothing | `readiness_dependencies.go` (record database, trust database, workflow engine) |
| Config from the environment | settings are `NOEMA_*` variables and files; refusal on a bad one names the setting | audit written (`docs/deployment-portability.md`); one default found, `defaultAddr=":8080"` (listen address only) |
| Compose close to a cluster | profiles, networks, hardening, digests pinned | gap list written |
| The promise is committed | PERD §39.1 and PLAT-NFR-17 say it in one line each; no document | `docs/api/v1-compatibility.md` |
| A CI test where mechanical | no contract-compat check exists: `tools/contracts` has `validate.py`, `drift.py`, `legacy_versions.py` (a marker, not a compatibility check); nothing pins a schema or a route | `tools/contracts/v1_compat.py`, `contracts/v1-public-surface.json`, `test_v1_compat.py` (extended the folder's pattern; run by `make contracts-validate`'s discover) |

Healthcheck audit table (every Compose service, by parsing the YAML with PyYAML; long-running Noema images only): core, model, ui, webhook-relay, mock-case, standin, hostility-proxy, vellum-proxy, evil-provider, bench-runner each have one. Without one: the five target-side mocks and `mock-ledger-beta/gamma` (test environment, not Noema deployables, DEC-2026-10-16 E5; fix needs a flag in 5 separate Go modules under `synthetic/` and 5 compose entries), the control-plane `ops` and `policy-publisher` (mTLS, by design), the one-shot init, migrate and publish jobs (`restart: "no"`). **I made no edit under `deploy/`, `synthetic/` or any Dockerfile: none was strictly needed** (the core and model already expose both endpoints; a cluster calls them as probes). The gaps are in `docs/deployment-portability.md`.

## Overlap check (AGENTS §3b), open PRs read with `gh api`

| My path | Open PR touching it | Result |
|---|---|---|
| `cmd/core/compose.go` (two edits: a field in `composeDeps`, one line in `newProcess`) | #1548, #1588, #1589 (all in other hunks of `compose.go`; #1589 edits the line above `buildAPI`) | see merge check below |
| `cmd/core/main.go` (`productionDeps()` → `liveDeps()`, one token) | #1595 (hunks near lines 99 to 135) | see below |
| `cmd/core/worker_dial.go` (a new method) | none | clean |
| `contracts/v1-public-surface.json` (new), `tools/contracts/*` (new), `docs/api/*` (new) | none | clean |
| the route pin | #1588 adds `/v1/proposals` routes | after #1588 merges `main`, `TestTheCodeServesTheRoutesThePinListsAndNoOther` fails until its routes are recorded with `v1_compat.py --write` (additive). That is the pin working; it is one command, and a Tier 1 path edit. |

Merge check (`git merge-tree`, my head against each head, 22 Dec): no conflict in my files with #1588, #1589 (`claude/ben-39-p6b-run`), #1548 (`feat/CAP-01-circuit`) or #1571. **One conflict: #1595 (`claude/ben-39-m2-mcp`) edits the same line of `main.go` (`newProcess(..., productionDeps())`, which it splits to pass a `gen` ID source). Whoever merges second resolves it by keeping that PR's change and `liveDeps()` as the last argument; `TestMainComposesTheProcessWithTheLiveDependencies` fails if the argument is lost.**

I cut from `origin/main`, not stacked. OBS-04 (metrics and alerts) is a separate branch and not needed.

## What changed

| File | Change |
|---|---|
| `cmd/core/readiness_dependencies.go` (new) | `dependency`, `withDependencies`, `dependenciesOf`, three probes, `liveDeps`, `withLiveDependencies` |
| `cmd/core/compose.go` | `composeDeps.Dependencies` (nil in tests) and one line in `newProcess` |
| `cmd/core/main.go` | `liveDeps()` instead of `productionDeps()` |
| `cmd/core/worker_dial.go` | `sdkConnection.CheckHealth` (the SDK's own health call) |
| `tools/contracts/v1_compat.py`, `test_v1_compat.py`, `contracts/v1-public-surface.json` (new, 318 KB; long patterns are pinned by SHA-256 to stay small) | the pin and its check |
| `docs/api/v1-compatibility.md`, `docs/deployment-portability.md` (new) | the promise; the audit and gap list |

No threshold, TTL, retry budget, margin or default changed. The probe bound is the existing `probeTimeout` (2 s); a test pins it (`dependencyProbeTimeout == probeTimeout`).

## Red-first evidence

- `0bed4f06f` RED: `readiness_dependencies_test.go` does not compile (`undefined: dependency`, `withDependencies`, `dependenciesOf`, `liveDeps`). Green: the next commit, 15 tests then; the three added later (outage on a real database, a probe still running, main uses `liveDeps`) were written after the first green and each was mutant-checked.
- The P15 red: `tools/contracts/test_v1_compat.py` fails at import (`No module named 'v1_compat'`) at its own commit. Green: the commit that adds `v1_compat.py` and the pin.
- "Red not observed in CI" (no red commit was pushed). Local runs only.

## Tests

| Test | Proves |
|---|---|
| `TestReadyOnlyWhenEveryDependencyAnswers`, `...DownDependency...NoCause`, `...EveryDownDependencyIsNamedInOrder` | REQ-NFR-002: down means not ready, reason is fixed text (no DSN, host, password, driver text) |
| `...HungDependency...`, `...ProbeThatIgnoresItsContext...`, `...PanickingProbe...`, `...StillRunningIsNotStartedAgain` | INV-16: hang, panic and a never-returning probe are "down", within the bound; goroutines stay bounded |
| `...MissingComponentIsNamedFirst...`, `...Recovers...`, `...ShareIt`, `...NoDependencies...` | composition reason first and nothing dialled; no latch; one round shared by 20 callers; unusable config is never ready |
| `...RecordDatabaseProbe...`, `...TrustDatabaseProbe...` | on a real Postgres: reachable answers; unreachable, one of two tenants, no login, no tenant, closed pool all fail |
| `TestARealDatabaseOutage...` | the database is switched off with `ALTER DATABASE ... ALLOW_CONNECTIONS false` and its sessions ended: `/readyz` says not ready; switched on: ready again |
| `TestTheWorkflowEngineProbe...` | asks the worker's connection; a connection with no health call is not assumed healthy |
| `TestTheWholeCoreFollowsItsDependenciesThroughReadyz` | the whole core composed with every setting: 200, then 503 naming the dependency, `/healthz` still 200, then 200 |
| `TestTheProductionProcessCarriesTheDependencyProbes`, `TestMainComposesTheProcessWithTheLiveDependencies` | production has the probes (source check on `main.go`); the composition tests have none |
| `test_v1_compat.py` (27 tests) | the seeded changes (17 tests) (removed or renamed member, new or dropped required, enum value removed or added, type, bound, pattern in a referenced definition, `additionalProperties`, a union branch, a removed contract, a removed or added route, a cycle); `--write` refuses a breaking change; the committed tree, the pin, the routes in the code and the written promise agree; the promise names every pinned contract and route, states the four parts of the rule and has no notice period in numbers |

Record events: none added; `/readyz` writes nothing.

## Hand mutants

| # | Mutant | Result |
|---|---|---|
| R1 | readiness ignores a down dependency | KILLED |
| R2 | probes before the composition's own answer | KILLED |
| R3 | a probe still running is started again | KILLED |
| R4 | a panicking probe is not recovered | KILLED (the test binary crashes) |
| R5 | no sharing among concurrent callers | KILLED |
| R6 | the record probe asks only the first tenant | KILLED |
| R7 | an unnamed dependency accepted | KILLED |
| R8 | a connection with no health call assumed healthy | KILLED |
| R9 | the process does not add the dependencies | KILLED (first run SURVIVED because my `-run` filter omitted the whole-core test; rerun with it: killed) |
| R10 | main uses `productionDeps()` | KILLED |
| R11 | the reason carries the error text | KILLED (an earlier version of this mutant was a no-op and is discarded) |
| R12 | the bound is not applied (1000x) | KILLED |
| R13 | the probe transaction is not read-only | SURVIVED: not observable (the probe rolls back, and the test login is a superuser). Defence in depth only. |
| P1 | real tree: `locale_hint` removed from `message-request.v1.json` | KILLED (`v1_compat.py` exit 1, "the member, item or branch was removed or renamed") |
| P2 | seeded in memory: the seeded changes listed above | each caught by its own test |

## Would the pin have blocked any open PR?

I ran the check on the schemas of every open PR that changes `contracts/schemas/`. Real breaking differences: none. #1607, #1570, #1568 only add (record-event minors: 20, 1 and 53 additive differences, recorded by `--write` when they merge). The other "BREAKING" lines (`the contract file is gone`) are branches cut before a contract merged to `main`; they disappear when those branches merge `main`.

## Adversarial QA checklist (what I ran)

- [x] Boundary and faults: no dependencies, one, many; a probe that returns an error, panics, hangs, ignores its context, never returns; a database that stops accepting connections and comes back; no served tenant; a tenant with no login; a closed pool; an unreachable port; 20 concurrent callers; the whole core composed. For P15: an empty, huge (several KB patterns, hashed), cyclic and renamed schema.
- [x] Try to break: can a caller make `/readyz` hammer the database? No: one round at a time, a probe still running is not restarted. Can the reason leak a DSN, an address or a tenant? No: the test puts a password, host and user in the error and asserts none appears. Can a hung database hang `/readyz`? No: the bound answers it. Can the pin be satisfied by editing a description or key order? Neither is read. Can a breaking change be recorded with `--write`? No, it refuses. Can a route be dropped quietly? The routes are pinned.
- [x] `git diff --stat origin/main...HEAD` lists only `services/core/cmd/core/{compose,main,worker_dial,readiness_dependencies}*.go`, `tools/contracts/*`, `contracts/v1-public-surface.json`, `docs/api/`, `docs/deployment-portability.md`, `status/OBS-05.md`. No path under `services/core/adapters/` (the core-frozen-diff rule), no pack, no `deploy/`.
- [x] gitleaks over the range, gofmt, `go vet`, golint (`[]` after I moved four `time.Now` reads in my test to the clock package), neutrality guard exit 0.
- [x] `go test -count=1 ./cmd/core/... ./edge/...` with the pgsodium shim (not committed): all ok. `python3 -m unittest discover -s tools/contracts` 797 tests OK. `validate.py` passes (142 schemas).
- [ ] CI at the head: not read (see the PR).

## Not done, and why

- No `deploy/`, `synthetic/` or Dockerfile edit (none strictly needed); the mocks' healthchecks are a listed gap.
- Core readiness does not probe the model service, the Execution and Outcome logins or the enterprise's systems (reasons in `docs/deployment-portability.md`).
- Pack schemas, the control plane, and the internal APIs are outside the pin.
- The notice period of a deprecation is a `[FOUNDER VALUE]`; nothing can be retired until it is set.
- The model service's `/readyz` is unchanged.
- Python mypy: the new Python is in `tools/contracts` (no mypy there).

## Open questions (Founder or Architect)

1. `[FOUNDER VALUE]` the deprecation notice period (SoT gives none).
2. Are pack schemas under the promise (PLAT-NFR-17 says so)?
3. Should the model service be a required dependency of core readiness? Default: no (INV-16 handles it on the request path).
4. Public error shape: `errors.v3` is "the public body" (A187) but the session refusals still use the `errors.v2` shape.
5. A new enumeration value on a response: additive or breaking for clients that switch on it? The promise says "announced"; the Architect should rule.
6. PERD §39.1: unknown public fields "ignored-with-warning [REC]" versus the closed bodies in the contracts. The pin keeps closed.

## Index rows to add (for the IO; I did not edit the shared index files)

- `docs/architecture.md`: `cmd/core/readiness_dependencies.go` (OBS-05; REQ-NFR-002, INV-16, INV-30); `tools/contracts/v1_compat.py` and `contracts/v1-public-surface.json` (OBS-05; REQ-API-001; PLAT-NFR-17); `docs/api/v1-compatibility.md`; `docs/deployment-portability.md`.
- `services/core/README.md`: `cmd/core` row: readiness probes.
- `tools/contracts/README.md` and `contracts/README.md` are folder READMEs I did not edit in this PR; the IO may add one line each ("v1 pin: `v1_compat.py`, `v1-public-surface.json`").

## Pre-work for the next agent

- Exact next step: when #1588 (proposals routes) merges, run `python3 tools/contracts/v1_compat.py --write` and add the routes to `docs/api/v1-compatibility.md` (the test names each pinned route in the note).
- Files to read first: `docs/api/v1-compatibility.md`, `cmd/core/readiness_dependencies.go`.
- Do not touch: `deploy/`, `synthetic/` mocks without the Architect.

## IO QA re-run (A1794), 2026-12-23

Independent re-run by a QA subagent of the Integration Owner at head `20fddc3fb`. Toolchain: `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`; the sandbox default is go1.27.5. pgsodium shim applied locally for the DB tests and never staged. Mutants were applied by exact-text replacement (each replaced text occurs exactly once), run with `GOTOOLCHAIN=go1.24.13 go test -race -count=1 -run '<readiness tests> ' ./cmd/core/` (the 18 readiness tests of `readiness_dependencies_test.go`; baseline on the unmutated head: `ok` in 25.7 s), and reverted; `git status` was clean after each.

### Go mutants listed in this file (R1 to R13)

| Mutant | Exact edit (file `readiness_dependencies.go` unless stated) | Killing test observed | Result |
|---|---|---|---|
| R1 | `if down := f.run(); len(down) > 0 {` to `if down := f.run(); false && len(down) > 0 {` | `TestADownDependencyIsNotReadyAndTheReasonCarriesNoCause`: `ready true, reason ""` (also EveryDown, AHung, AProbeThatIgnores) | KILLED |
| R2 | after `ok, reason := inner()` insert `f.run()` | `TestAMissingComponentIsNamedFirstAndNothingIsProbed`: `probed 1`; `TestCallersThatArriveDuringAProbeShareIt`: `2 probes for 20 concurrent callers; want 1` | KILLED |
| R3 | `if !p.busy.CompareAndSwap(false, true) {` to `p.busy.Store(true)` + `if false {` | `TestAProbeStillRunningIsNotStartedAgain`: `the probe was started 5 times while the first had not returned` | KILLED |
| R4 | `if recover() != nil {` to `if false {` | `panic: synthetic` (the test binary crashes; `TestAPanickingProbeIsNotReady`). A first run with a `-run` filter that omitted that test passed: my filter's error, rerun with it | KILLED |
| R5 | `if r := f.active; r != nil {` to `... r != nil && false {` | `TestCallersThatArriveDuringAProbeShareIt`: `caller 0 was told not ready` (x7 shown) | KILLED |
| R6 | after `sort.Strings(tenants)` in `recordDatabaseProbe` add `if len(tenants) > 1 { tenants = tenants[:1] }` | `TestTheRecordDatabaseProbeAnswersForAReachableDatabaseAndFailsOtherwise`: `one of two tenants: the probe answered` | KILLED |
| R7 | remove `d.Name == "" \|\| ` | `TestNoDependenciesLeavesTheInnerAnswerAndAnUnusableOneNeverReady`: `no name: ready` | KILLED |
| R8 | the `!ok` branch of `workflowEngineProbe` returns `nil` | `TestTheWorkflowEngineProbeAsksTheWorkersConnection`: `a connection with no health call was assumed healthy` | KILLED |
| R9 | `compose.go`: `newMux(withLiveDependencies(withSurfaceReadiness(...), d, c, rw), api)` to `newMux(withSurfaceReadiness(...), api)` | `TestTheWholeCoreFollowsItsDependenciesThroughReadyz`: `down: 200 {"status":"ready"}` | KILLED |
| R10 | `main.go`: `liveDeps())` to `productionDeps())` | `TestMainComposesTheProcessWithTheLiveDependencies` fails | KILLED |
| R11 | in `round`, the name becomes `Name + ": " + r.err.Error()` | `TestADownDependencyIsNotReadyAndTheReasonCarriesNoCause`: reason carries `password authentication failed ... hunter2` (also EveryDown, APanicking, ARealDatabaseOutage) | KILLED |
| R12 | `context.WithTimeout(..., f.timeout)` to `f.timeout*1000` | `TestAHungDependencyIsNotReadyWithinTheBound`: `the check took 1m40.09s for a bound of 100ms` (run took 316 s) | KILLED |
| R13 | `pgx.TxOptions{AccessMode: pgx.ReadOnly}` to `pgx.TxOptions{}` | none (`ok`) | SURVIVED (as the author states: not observable; the test login is a superuser) |

### Go mutants I added (X1 to X5)

| Mutant | Exact edit | Killing test observed | Result |
|---|---|---|---|
| X1 | `usable := timeout > 0` to `usable := true` | none (`ok`) | SURVIVED: a non-positive bound is not tested, although the doc comment says it is never ready |
| X2 | in `trustDatabaseProbe`, the nil-login `return errors.New(...)` to `continue` | none (`ok`) | SURVIVED: a nil Trust login in the map is not tested (the "no login" case is the Record probe's) |
| X3 | `worker_dial.go` `sdkConnection.CheckHealth` body to `return nil` | none (`ok`) | SURVIVED: the real SDK call is not exercised by any test (needs a Temporal server; only the fake connection is) |
| X4 | `if !seen[name]` to `if false` | not applicable: the text is `; !seen[name] {` in a combined `if`; the edit did not apply (0 occurrences) | NOT APPLIED |
| X5 | `const dependencyProbeTimeout = probeTimeout` to `probeTimeout * 100` | `TestTheProductionProcessCarriesTheDependencyProbes`: `the readiness probe bound is the container probe's, no new number` | KILLED |

### Python mutants (P15 pin; `v1_compat.py`, killed by `python3 -m unittest discover -s tools/contracts -p test_v1_compat.py`; baseline 27 tests OK)

P1 and P2 of the author were not re-run (P1 edits the real tree, P2 is the 17 seeded tests). Mutants of my own, each an exact edit of `tools/contracts/v1_compat.py`:

| Mutant | Exact edit | Killing test observed | Result |
|---|---|---|---|
| PM1 | `_diff_node`: a removed keyword is `ADDITIVE` instead of `BREAKING` | `test_a_changed_type_pattern_or_bound_is_breaking`: `'BREAKING' not found in ['ADDITIVE'] : minLength removed` | KILLED |
| PM2 | an enumeration value removed is `ADDITIVE` | `test_a_removed_enumeration_value_is_breaking...`: `['ADDITIVE'] != ['BREAKING']` | KILLED |
| PM3 | `compare_contract`: a removed path is `ADDITIVE` | `test_a_removed_member_is_breaking`, `test_a_renamed_member_is_breaking`, `test_a_changed_type_pattern_or_bound...` (`a union branch removed`) | KILLED |
| PM4 | drop `"pattern"` from `SCALAR_KEYWORDS` | `test_every_additive_change_is_recorded`, `test_the_committed_schemas_and_routes_break_no_pin`, `test_a_change_in_a_referenced_definition...` | KILLED (also by the committed-tree tests) |
| PM5 | `_walk`: `target = None` (never follow `$ref`) | `test_every_additive_change_is_recorded`, `test_the_committed_schemas_and_routes_break_no_pin`, `test_a_change_in_a_referenced_definition...` | KILLED |
| PM6 | a removed route is `ADDITIVE` | `test_a_removed_route_is_breaking_and_an_added_one_is_additive`: `['ADDITIVE'] != ['BREAKING']` | KILLED |
| PM7 | `rewrite`: `if bad:` to `if False:` | `test_write_refuses_to_record_a_breaking_change...`: `Refused not raised` | KILLED |
| PM8 | a new constraint is `ADDITIVE` | `test_a_changed_type_pattern_or_bound_is_breaking`: `'BREAKING' not found in ['ADDITIVE'] : new bound` | KILLED |
| PM9 | `_keywords` ignores `additionalProperties` | committed-tree tests (`test_every_additive_change_is_recorded`, `test_the_committed_schemas_and_routes_break_no_pin`) only | KILLED, but no seeded in-memory test names it |
| PM10 | a removed contract is `ADDITIVE` | `test_a_removed_contract_is_breaking`: `['ADDITIVE'] != ['BREAKING']` | KILLED |
| PM11 | `routes_in_code` no longer skips `_test.go` | `test_the_code_serves_the_routes_the_pin_lists_and_no_other`, `test_every_additive_change_is_recorded` | KILLED |
| PM12 | `_walk` drops `required` from every node | committed-tree tests | KILLED |
| PM13 | a route naming an unpinned contract is not reported | `test_a_route_that_names_an_unpinned_contract_is_refused`: `False is not true` | KILLED |
| PM14 | `$ref` merge of `required`: union becomes intersection (`\|` to `&`) | none (EXIT 0, 27 tests OK) | SURVIVED: no test has a `required` in both a `$ref` target and its referrer |
| PM15 | cycle guard `if key in stack or key in seen_here:` to `if False:` | `test_a_reference_cycle_does_not_loop`: `RecursionError` | KILLED |

### Red commits (A1737)

| Commit | What I ran | Observed | Result |
|---|---|---|---|
| `0bed4f06f` | `go test -race -count=1 -run TestReady ./cmd/core/` in a detached worktree | build failure: `readiness_dependencies_test.go:31:58: undefined: dependency`, `undefined: withDependencies` (the code under test is absent; the author's description) | RED |
| `4ea41cd4b` | `python3 -m unittest test_v1_compat` | `ModuleNotFoundError: No module named 'v1_compat'` (import error, 1 error) | RED |

### Toolchain checks at the head

| Command | Result |
|---|---|
| `gofmt -l .` (go1.24.13 gofmt first on PATH), `services/core` | empty |
| `go vet ./...` (go1.24.13) | no output, exit 0 |
| `python3 -I tools/codegen/generate.py --check` | `codegen OK` |
| `python3 tools/contracts/validate.py` | pass, 142 schemas |
| `python3 -m unittest discover -s tools/contracts` | 797 tests OK |
| `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./cmd/core/` (the only Go package the PR changes; shim applied) | `ok ... 387.5s` |

### Findings

1. Survivors X1, X2, X3, PM14 (above) and the author's R13. None changes a listed claim, but X3 means the real Temporal health call is never exercised by a test, and X1 and X2 are documented fail-closed behaviours with no test.
2. The first R4 run passed only because my `-run` filter missed `TestAPanickingProbeIsNotReady`; rerun killed it (recorded above).
3. Not run: CI, the Docker-backed tests, `tools/ci/neutrality_guard.py`, golint, gitleaks (QA scope is the A1794 items). P1 and P2 were not re-run.

## Survivor kills (A1794), 23 Dec

Tests only; no non-test code changed. New Go tests are in `services/core/cmd/core/readiness_survivors_test.go`; new Python tests are the class `PinnedKeywords` in `tools/contracts/test_v1_compat.py`. Each mutant was applied by exact-text replacement (the text occurs once), the new tests were run (`GOTOOLCHAIN=go1.24.13 go test -race -count=1 -run '<the five new tests>' ./cmd/core/`, X1 with `-count=20`; Python with `python3 -m unittest test_v1_compat`), and the file was reverted with `git checkout -- <file>`; `git status --short` showed only the new tests and the local pgsodium shim afterwards. Unmutated: all pass. The five new Go tests use a real local gRPC health server (`google.golang.org/grpc/health`, already in the module graph; `go.mod` is unchanged, its `// indirect` comment on grpc is now stale for `go mod tidy`) with the SDK's `client.NewLazyClient`, and a real PostgreSQL; no mock library.

| Mutant | New test | Observed failing line on the mutant | Pass unmutated |
|---|---|---|---|
| X1 `usable := timeout > 0` to `usable := true` | `TestANonPositiveBoundIsNeverReadyAndNothingIsProbed` (reason must be "dependency probe is not configured" and the probe never called) | `readiness_survivors_test.go:36: zero bound: reason "dependency not available: record database", want the not-configured answer` (3 of 3 runs at -count=20 shown failing) | yes |
| X2 nil-login `return errors.New(...)` to `continue` | `TestANilTrustLoginFailsTheTrustDatabaseProbe` | `:58: only a nil login: the probe answered` and `:62: only a nil login: ready true, reason ""` (also the two mixed cases) | yes |
| X3 `sdkConnection.CheckHealth` body to `return nil` | `TestTheSDKConnectionHealthCheckAsksTheServer`, `TestTheWorkflowEngineProbeFailsForAnUnhealthyRealConnection` | `:146: a server that is not serving: the health check answered`; `:174: a server that is not serving: the workflow engine probe answered` | yes |
| R13 `pgx.TxOptions{AccessMode: pgx.ReadOnly}` to `pgx.TxOptions{}` | `TestTheRecordProbeTransactionIsReadOnlyAndRefusesAWrite` | `:103: the probe asked for [{IsoLevel: AccessMode: DeferrableMode: ...}], want one read-only transaction` | yes |
| PM14 `$ref` merge of `required`, `\|` to `&` | `PinnedKeywords.test_required_in_a_ref_target_and_its_referrer_is_the_union`, `...in_only_one_of_the_two_is_kept` | `Lists differ: ['c'] != ['a', 'b', 'c']`; `[] != ['a', 'b', 'c']` | yes |
| PM9 `_keywords` ignores `additionalProperties` | `PinnedKeywords.test_additional_properties_is_recorded_as_a_boolean_or_a_schema`, `...reached_through_a_ref_is_recorded` | `KeyError: 'additionalProperties'` (and the two committed-tree tests, as before) | yes |

How R13 is pinned without a PG feature: `Records.For` returns the `reconstruct.TxBeginner` interface, so the test hands the probe a real pool behind a wrapper that records the options of `BeginTx` and, inside the transaction the probe opened, runs `CREATE TEMP TABLE`; the database refuses it ("read-only transaction") only when the probe asked for `ReadOnly`, superuser or not. Why the mutant of PM9 and PM14 survived before: the golden is built by the same code as the comparison, so a mutant that changes both sides cancels out; the new tests read the recorded golden values themselves.

Commands: `gofmt -l services/core/cmd/core` empty (Go 1.24.13 gofmt); `go vet ./cmd/core/` clean; `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./cmd/core/` ok (257 s, with the shim); `-run TestANonPositive -count=20` ok; `python3 -m unittest discover -s tools/contracts` Ran 801 tests OK (797 plus 4).

## Session 2026-12-24 · OBS-05 (IO, slice 3a of A2003)

- State found: #1621 is a draft; CI 30 of 30 success at `edb5f3ec7`; no reviewer comment, review or line comment is posted except the Steward's overlap table of 23 Dec (A1795), so no reviewer condition is open.
- Overlap table (#1548, #1588, #1589, #1595, #1625, #1630 on `cmd/core/compose.go` and `main.go`): merged `origin/main` into this branch (A1795: the later PR to merge resolves): no conflict. Those PRs are not merged, so the later one still merges `main` in when they land.
- The pin did its job: `main` added one additive field to `reconstruction.v4.json` (`$.payloads[].allOf[11].then.payload.principal_ref`, a string with the pattern `^usr_[0-9A-Za-z]{2,32}$`). `python3 tools/contracts/v1_compat.py` reported "1 additive difference(s) not yet recorded"; it is classified ADDITIVE (no breaking difference), and was recorded with `--write` (one added line in `contracts/v1-public-surface.json`). No schema was edited.
- Run (Go 1.24.13, `-race`, local pgsodium shim never committed): the whole of `./cmd/core` ok (216 s); `python3 -m pytest tools/contracts/test_v1_compat.py`: 31 passed; gofmt clean, `go vet ./cmd/core` clean. Without the shim two readiness tests need the Record signature extension (`schema "pgsodium" does not exist`); they pass with it.
- A1981 re-run of the reds: see the PR comment of 24 Dec (reds `0bed4f06f`, `4ea41cd4b`).
