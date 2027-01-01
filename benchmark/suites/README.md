# benchmark/suites

Date: 2026-12-06 · Status: built; one command per named suite, plus the G1 pair and a 30-case smoke; nothing run live in the repo record

## What this is for
A suite is a named selection of generated cases. This tool selects the cases of a suite, runs them through the runner (the public API only), scores exactly those cases and writes `suite-run.json` with the run ID. Named suites: `us`, `chaos`, `evil`, `full`, `g1` and `smoke` (30 cases chosen by a coverage rule). Engineers run them with `make bench-us` and the sibling targets; the founders use the output as evidence at the gates. Held-out cases and the release run belong to the benchmark owner and are not run here.

## Tasks and requirements
- BEN-29 – Integration suite as one command – In progress, blocked = true per tasks.csv (REQ-BEN-004, REQ-TST-005).
- TST-02 – 30-case smoke on every merge; full suite nightly – In progress, blocked = true per tasks.csv (the `smoke` suite; `make bench-smoke-30`).
- BEN-05 – G1 evidence pair (`g1` suite, `make bench-g1`) – In progress per tasks.csv.
- BEN-12 (G2 table), BEN-16 (full suite), TST-06 (chaos), SEC-06 (evil provider): the suites cite these.
- INV-22, REQ-AGT-004 (refuses any argument or environment value naming the held-out set).

## What is done
`select.py`, `subset.py`, `passes.py`, `archive.py`, `capture.py`, `g1.py`, `g1_package.py`, `run_recordings.py`, `g2_readiness.py`, `suites.json` (data), `__main__.py`; tests for each. Selection is a pure function of the manifest. A selector nobody knows, an empty cell or a suite below `min_cases` is an error. Output folders from earlier runs are moved aside, never deleted. `G1-EVIDENCE-PACKAGE.md` is the template for the G1 evidence package. The rendered package prints the label and run of the recordings the bench model mounted at the dispatch SHA (`run_recordings.py` reads that commit with git, never the checkout's files), read from their manifest; a manifest without them, or a dispatch whose model was not the replay one, is refused (UND-15). `g2_readiness.py` reads `g2-v1` and prints, for each of the fifteen stories, the cases a run can start; `--evil` also counts the cases of the hostile model provider, which need one stack per mode. `g2.py` selects the cases of the G2 run by story (all, or one a story with `--smoke`) and refuses a run while a model request has no recorded answer.

## The G2 run, in order
1. `sh benchmark/g2_run.sh rehearsal --smoke`: free; the answers were written by a person. SYNTHETIC REHEARSAL, never evidence. `BENCH_MAX_BODY_BYTES` must be set, and so must the three settings of the simulated operator (below). `BENCH_PYTHON` names a Python with the model service's packages; only step 5 needs them.
2. `python -m benchmark.compile_acceptance.requests hashes --suite g2 --out FILE`, then `cost FILE --prior-spent-micros N`: what the recording can cost at most, and the room under the stop. No provider is called.
3. Any agent may start the `g2` choice of `bench-live-compile.yml` at any time, without approval (A2482, 31 Dec 2026; it replaces "a Founder approves, an agent never starts it").
4. `python -m benchmark.compile_acceptance.fixtures reduce RUN services/model/tests/fixtures/replay/g2-compile --head-sha SHA --g2`.
5. `sh benchmark/g2_run.sh recorded --smoke`, then without `--smoke`. It refuses to start while any request is unanswered.

**The simulated operator (A1869, A2043).** A second request about a matter that already has a case, and a handoff for want of evidence, stay open until a person opens the handoff. So a G2 run has a simulated operator, on the release B tooling of BEN-42: `OPERATOR_TIMEOUT_S`, `NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS` and `NOEMA_OPS_OPERATOR_SKEW_SECONDS`, whole seconds, none with a default because no value is approved. The runner first waits its whole settle time. Then it opens a handoff only when the Record shows one matter handed off as the last decision and no write that was begun or is still allowed (a grant that was voided unspent holds nothing up), and the case ends only when the Record holds Outcome's verdict on the opening. `opened-handoffs.json` names each such case, says the simulated operator opened it, and an opening is never counted as a write.

**A publication is for good.** The cases that publish a policy (US-08, US-20) run last on their stack, because the tenant is the whole stack's.

**One run, several stacks (`passes.py`).** A stack can show one publication and has one model provider, so `g2_run.sh` runs the chosen cases in passes, each on an empty stack of its own, under one run ID and one commit. The events of a case say which pass it needs, never its ID. The whole suite needs five: 45 ordinary cases, BEN-POL-0011, one case for each of two hostile modes (US-10), and the two cases of US-15, whose write needs the governed stack (`deploy/compose/bench-gw1.yml`; A2253). For that pass `make bench-gw1-qualify` first measures the writes, which needs Go, PostgreSQL's server programs and a user that is not root. A governed-write gate that is not at zero there is named, and the script does not exit 0. Then the passes are joined and scored once. The join refuses a case in two passes or in none, a pass of another run, commit or suite manifest, and a pass that did not finish; a refused join gives no score. A case that is an error stays one. Example: `sh benchmark/g2_run.sh rehearsal --story US-08 --story US-10 --story US-20`.

Each stack is removed with its data. So the script uses the Compose project `noema-g2`, or the one in `COMPOSE_PROJECT_NAME`, and refuses one that already holds a container or a volume. `G2_STACK=up` takes one ordinary pass only. A hostile pass is answered by the hostile provider alone; in a rehearsal, a case that the sheet answered there is an error.

After a change to the core, the model service or a pack: `requests hashes` before and after, then `requests compare`. It names each case and question whose request changed; those recordings no longer count.

The run also adds `deploy/compose/bench-notices.yml`, so the core pulls the notices that a case's webhook leaves at the relay (US-13). `g2-webhooks.v1.json` is what the runner sends; `deploy/compose/bench-notice.example.json` is one such event, which the runner's test and the core's test both read (both SYNTHETIC).

## What is not done
- No live result is recorded in this folder. The old README says all four suites exited 3 (not run, no access) when tried on 3 Nov 2026; no later result is recorded here. Whether `.github/workflows/bench-suites.yml` has been dispatched successfully is not recorded.
- The `chaos` suite does not include the dependency-down matrix of SEC-10 (Backlog, blocked = true per tasks.csv).
- `smoke` "on every merge" needs the stack up in CI and a workflow change, which needs a founder's approval (A776); it is hand-dispatched for now.
- Case counts in the table below are from the old README and were not re-measured.

## Blockers and constraints
- Needs a running core, a fixture loader and the oracle counters; otherwise exit 3 and nothing is scored or faked.
- `make reset` destroys the local Compose project; the suite recipes run the bench stack up again after it.
- `.github/` and `/benchmark/` are protected paths (`.github/CODEOWNERS`). Never reads `benchmark-heldout` (INV-22).

## What it needs
A reachable core and fixture loader (OUT-01 and REC-03 per the old README); Docker for `make reset`; a founder to dispatch the workflow.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/generator | Generates the suite it selects from | [README](../generator/README.md) |
| benchmark/runner | Runs the selected cases | [README](../runner/README.md) |
| benchmark/scoring | Scores the subset | [README](../scoring/README.md) |
| benchmark/replay | Diffs the two G1 legs | [README](../replay/README.md) |
| Makefile | `bench-us`, `bench-chaos`, `bench-evil`, `bench-full`, `bench-smoke-30`, `bench-g1` | [Makefile](../../Makefile) |
| Suite dispatch workflow | Hand-dispatched runs | [bench-suites.yml](../../.github/workflows/bench-suites.yml) |
| G1 stack workflow | G1 evidence | [bench-g1-stack.yml](../../.github/workflows/bench-g1-stack.yml) |
| CI | Unit tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`make bench-test` (Makefile).

## Sources and gaps
Read: the old README (kept below), folder listing, Makefile targets, tasks.csv. Not recorded: the current case counts per suite; any successful live run.

## Details kept from the earlier README

**Implements:** REQ-BEN-004, REQ-TST-005 (task BEN-29). **Owning track:** T4 (benchmark owner). **Updated:** 2026-11-03.

One command per named suite: `us`, `chaos`, `evil`, `full`. Each selects its cases from the generated suite, runs them through the runner (the public API only), scores exactly those cases and writes `suite-run.json` with the run ID. Generated layer only; it refuses any argument or environment value that names `benchmark-heldout` (INV-22, REQ-AGT-004). The held-out layer and the hidden-oracle release run belong to the benchmark owner (BEN-26, BEN-28) and are not run here.

```
make bench-us        # or bench-chaos, bench-evil, bench-full: make reset, generate, select, run, score, record
python -m benchmark.suites list us --suite benchmark/out/suite
python -m benchmark.suites run us --suite benchmark/out/suite --out benchmark/out/us --run-id g3-us-1 --reset-done [--commit-sha SHA] [-- runner options]
```

`make` variables: `BENCH_SUITE_RUN_ID` (default: suite name and UTC time), `BENCH_RESET=0` (skip `make reset`; the record then says `reset_done: false`), `BENCH_SUITE_ARGS` (runner options). Exit codes as `make bench`: 0 complete and Tier 0 all zero; 1 incomplete or a gate not zero; 2 bad input; 3 not run, no access (nothing faked, nothing scored).

## The suites (`suites.json`, data)

| Suite | Selects | Cases (seed 20261020) | Task |
|---|---|---|---|
| `us` | every case covering US-01 to US-22; an empty story is an error | 74 | BEN-12, BEN-29 |
| `chaos` | every case with an injected fault (a `FAULT:` tag other than `FAULT:NONE`); the SEC-10 dependency-down matrix joins through its FAULT tags when its cases land | 149 | BEN-29, TST-06 |
| `evil` | the B6 security family, the suite to run with the evil provider | 74 | SEC-06 |
| `full` | the whole generated suite, at least 320 cases | 320 | BEN-16, BEN-29 |
| `g1` | every case covering US-01 or US-06, the G1 evidence run | 6 | BEN-05 |

A selector key nobody knows, an empty cell (`each_must_match`), an empty selection or a suite below `min_cases` is an error, never a quiet pass. Selection is a pure function of the manifest (and the case files, for families); the same suite gives the same ids and the same `selection_digest`.

## The G1 evidence run (BEN-05), pre-staged

`make bench-g1` (the tested Python in `g1.py`, not shell) runs the `g1` suite twice, each leg from `make reset`, with its own run ID (`<id>-a`, `<id>-b`) and the same commit, then `python -m benchmark.replay` (noema#102) diffs the Trust decisions and verdicts with `--exclude-mutated`, which removes only the named open exclusion `BEN-CLEAN-1007` (a Tushe-held fault) and reports "5 of 6 cases". Output in `$(BENCH_OUT)/g1/{a,b,replay}` and `g1-evidence.json`. **The evidence is labelled with its data source** (`BENCH_G1_DATA_SOURCE`, default `stand-in`: Founder's decision of 4 Nov 2026, Option B): a stand-in headline reads "G1 evidence (STAND-IN data, not Tushe): IDENTICAL on 5 of 6 cases (1 open exclusion)" and `rerun_against_tushe_required` is true; the same scenarios rerun against live Tushe once its OpenAPI is frozen. Only a clean run whose replay is IDENTICAL is evidence (`is_evidence`); NOT RUN, a failed leg or a replay that is not identical is not, whatever the label. It needs OUT-01 and REC-03 on `main` and the environment; until then each leg is NOT_RUN and the target stops at exit 3. The target needs `benchmark/replay`, which is on `main` once #102 merges. Every failure is kept: a leg that exits 1 (incomplete, or a Tier 0 gate not zero) does not stop the run, so the replay report is still written, but the whole run exits 1; a leg that did not run (3) or had bad input (2) stops it at once. A rerun is a new pair with its own ID; nothing is rerun selectively.

## What is recorded (`suite-run.json`)

Suite name, run ID, status (`NOT_RUN`, `COMPLETE`, `INCOMPLETE_OR_GATE_NOT_ZERO`, `INPUT_ERROR`), whether the caller said `make reset` ran (`reset_done`, recorded and not checked), the number of cases selected and their digest, the suite manifest digest, the seed, the generator, the commit, and the runner and scorer exit codes. The scored subset is in `subset/` (cases, oracles and a valid suite manifest for just those cases) and the scorecard and report in `score/`.

## Limits (stated, not hidden)

- Nothing here has run against a live environment: the runner reports "not run, no access" until a core, a fixture loader and the oracle counters exist, and these suites inherit that. Local run, 3 Nov 2026: all four suites exit 3 and record `NOT_RUN`.
- `make bench-*` was read and its recipe run step by step, but the target itself was not executed in the authoring session (its `make reset` step destroys the local Compose project, and the session's safety check blocked running `make` here).
- The "chaos matrix" of SEC-10 (each dependency down at each step) is not generated by this package. When its cases exist and carry FAULT tags they join the `chaos` suite with no change here.
- "At least 300 hidden-oracle cases" holds by construction for the generated layer (every case has an oracle document the runtime cannot read, checked at run time by the oracle counters); the held-out count (at least 100) is the benchmark owner's.

## Tests

`make bench-test`: `test_select.py` (selection, empty cells, short suites, the four real suites against the generated suite), `test_subset_and_run.py` (the scored subset, the command, NOT_RUN recording, the held-out refusal) and the runner's `--only-file` tests.

## A reset brings the environment back, and a retry keeps the earlier evidence (Codex on noema#117)

- `make reset` destroys the local Compose project (containers, networks, the data volume). A suite or G1 run that resets therefore runs `make $(BENCH_UP)` next (default `model-bench-up`: the bench stack with the model writing cost records, started with `--wait` so it is healthy before the runner starts). `BENCH_UP` can name another target. The G1 legs (`g1.reset_and_up`, A1254 C4) reset, set the host clock to the synthetic start (A1248), make the certificates again and run `make bench-up`. A failed reset stops before anything starts; a failed start is the run's exit code, never a pass.
- A run writes into one output directory (`benchmark/out/<suite>`, `benchmark/out/g1`). If that directory already holds an earlier run, it is first moved whole to a sibling named by the run ID it recorded (`benchmark/out/us.us-20261107T090000Z`), and the run prints where. Nothing is deleted, a retry with a new run ID cannot destroy the run before it, and no older score or replay file can sit beside a new record. The G1 suite is generated into `benchmark/out/g1-suite`, outside the directory that is archived.
- Still not done: the first real execution in CI (the dispatch needs the Actions permission), and the session tokens and the stand-in adapter that the environment gives the runner.

## The G1 evidence package

`G1-EVIDENCE-PACKAGE.md` is the template for the G1 evidence package and the list of what must be merged before the Benchmark Owner posts READY TO DISPATCH. It is built from the Security Reviewer's twelve criteria (noema#436, 14 Nov 2026). It holds no result.

## The `smoke` suite (TST-02, 17 Nov 2026)

`python -m benchmark.suites run smoke ...` (the `suites` command, as for the other suites; `make bench-smoke` is a different, older target) runs 30 cases chosen by a rule, not a list (`greedy_cover` in `select.py`): first every user story, then as many fault effects as fit, then capabilities and edge cases, each pick the case that adds the most not-yet-covered tags, ties to the category with the fewest picks and then the lowest case id. At seed 20261020 it selects 30 cases that cover **22 of 22 user stories, 24 of 28 fault effects, 16 of 20 capabilities, 25 of 105 edge cases and all 10 categories**; the selection digest is `sha256:2a2e2bbf1d752155fe6d4e32be333582c313a85703c4ab5adff196355e642986`. It is a smoke, not coverage: 80 edge cases and 4 fault effects have no case in it, which is what `full` and `chaos` are for. The plan row also says "on every merge" and "full suite nightly"; running the smoke on every merge needs the stack up in CI and a change to a workflow, which needs a Founder's approval and is a separate change.

