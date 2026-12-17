# NEU-07 · universal tests no longer need fin ids or the NGN unit where the code under test is domain-blind

Date: 2026-12-17 · Owner: C2 (rulings A1385, A1398) · Status: part done: the opaque ids and units are neutral where a test proves it; the tests that need the real fintech pack's ids or unit are listed and wait for a decision on where a fin suite lives (Q20)

This file records what was done and what was not. It defines no requirement, contract or decision. The inventory it builds on is `status/NEU-01.md` (noema#1518).

## Method

199 test files were classified NEU-07 and not held (NEU-01 section 8; none is in noema#1516's diff as of its head `192a9202`, 642 files; none is a model pipeline file). In each, the term `fin.` (a pack id prefix) and the unit `NGN` were replaced by `sim.` and `XTA` (the synthetic prefix and unit the neutral tests already use). Then the core suite (`go test ./...` of the core module, with the local pgsodium shim, not committed) and the model suite (`pytest tests`, 3,797 passed, 18 errors on main, the same after) were run. A file whose package failed was restored whole, because a failure shows the test reads the real fintech pack's ids or unit and so is a fin test, not a universal one. Nothing was edited to make a test pass.

## Done

- 86 files changed (80 Go test files, 6 model test files). 47 of the 199 files are now clear of every term; 39 more lost their `fin` and `NGN` findings and keep other terms (payment, ledger, customer and so on: NEU-04 and NEU-05 class words, left for their tasks).
- The baseline: 4,249 findings in 559 files → 3,604 findings in 512 files.
- Both suites run as before: the core suite passes except the three `platform/db` pgsodium-shim tests that fail on main too and `cmd/core`'s `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap`, which failed in the one loaded `./...` run on this branch (and in a loaded run on noema#1520's branch) and passes alone and in a package run, on this branch and on main. I did not run `./...` on main, so I cannot say it fails there; no file of `cmd/core` is changed here.

## Not done, and why

| What | Files | Why |
|---|---|---|
| Tests that read the real fintech pack's ids (`fin.cap.*`, `fin.pol.*`, `fin.src.*`, `fin.transaction:`) or its unit | 113 test files; 865 `fin` and 76 `NGN` findings (directories below) | They fail when the ids are renamed: they are fin tests. They stay as they are. **Decision needed (Q20):** where does a fin suite live? Both scanned roots (`services/core`, `services/model`) hold the tests that import core internals, and a Go test outside `services/core` cannot import them. Options: a build-tagged or separately named fin suite under an allowed root; a fixture pack the tests load by path; or an exemption list the Founder approves. No exemption was added. |
| Files in noema#1516's diff | 31 files | Held until GW1 merges. |
| Two files that assert prompt text of the held model pipeline (A1386) | `services/model/tests/test_remedy_gate.py`, `services/model/tests/test_compile_run6.py` | Held until the fin and acct recordings are committed. |
| The shared model helpers `tests/support_pipeline.py` and `support_swap.py` | 2 files | Their fin ids feed 10 model tests that load the real pack; restored. |
| Files whose only findings are other terms | 34 files | NEU-04, NEU-05 or a later pass; not fin or NGN. |

## Question

- **Q20.** Where does the fin suite live, so that a universal test no longer names fin and a fin test still runs on every PR?

## Pre-work for the next agent

- Exact next step: Q20 decided; then move or tag the 113 files, one directory per commit, running its package after each.
- Files to read first: `status/NEU-01.md` section 8 and the NEU-07 rows; this file's directory list.
- Do not touch: the files in noema#1516's diff and the model pipeline files of A1386.

## The 113 files that stay, by directory (count, directory)

```
  11 services/core/cmd/core
  2 services/core/cmd/policypublish
  3 services/core/evidence/injection
  1 services/core/execution/e2e
  1 services/core/execution/planner
  1 services/core/execution/registry
  3 services/core/explanation
  1 services/core/explanation/factsource
  1 services/core/orchestrator/portadapters/interpreter
  21 services/core/orchestrator/portadapters/trust
  5 services/core/orchestrator/portadapters/trust/intakesources
  1 services/core/outcome/predicate
  4 services/core/outcome/store
  2 services/core/outcome/verifier
  1 services/core/platform/db
  1 services/core/platform/resourceref
  4 services/core/record/replay
  3 services/core/trust/decide
  13 services/core/trust/intake
  5 services/core/trust/intakeadapters
  1 services/core/trust/policy
  1 services/core/trust/policystore
  1 services/core/trust/reconcile/mapping
  9 services/core/trust/recorder
  4 services/core/understanding
  2 services/core/understanding/interpreter
  11 services/model/tests
```
