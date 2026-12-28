# ENV-16 · the fixture-loader workflow (IL)

State: the "two identical loads" proof runs on the simulator in CI (A1977, session of 24 Dec 2026). The Tushe load itself stays unbuilt; Tushe is optional. Task row: plan v1.11 (DEC-2026-11-04 R12 and R17). Needs ENV-05 (merged).

## Session 2026-11-26 · ENV-16

### Built (from what the documents state)
- `.github/workflows/tushe-fixture-load.yml` (R17 approves this one workflow, a new file under `.github/workflows`): `workflow_dispatch` only; the job runs only on `refs/heads/main`; it sits in the `tushe-fixture` Environment, so it waits for the Founder's review (R12 (l): main-only, Founder as required reviewer); read-only token; the checkout keeps no credential; the inputs (scenario key, seed) are checked on the whole string; each run is recorded in the step summary (commit, run, scenario key, seed, who dispatched it, never a credential).
- `tools/ci/test_tushe_fixture_workflow.py` (red first: the workflow did not exist), run by `safeguards`: by hand from main only, the Environment, no `secrets` or `vars` reference in the file, read-only permissions, validation and the record, the load step exits 3, and no runtime Compose file names the Environment or a fixture setting.

### Not built, and why (what the documents do not state)
1. **The endpoint that loads fixtures.** Specification v1.0 lists seed/reset/scenario as control-plane capabilities (section 7 and the deliverables table) without a route; delta v1.2 defines "the same run" (scenario key, version, definition checksum, seed) without one; delta v1.3 lists the partner routes (API keys, webhooks, events, audit events, transitions) and none loads data. The load step says NOT RUN and exits 3, so the workflow never reports a pass.
2. **The credential and its scope.** Delta v1.3 mentions "the runtime and fixture keys" as separate from rotation, but gives no name, scope list or how a fixture key is obtained. The secret names for this Environment are not chosen here and are not in `.env.example`; the guard test refuses any `secrets` reference until they are.
3. **The request and response bodies**: how a scenario definition is sent, what the checksum is computed over, what an accepted load returns, and what makes a repeated load idempotent.
4. **The acceptance** ("two runs of the same seeded fixture set give identical Tushe state"): it needs 1 to 3 and a Tushe environment to run against.
5. **Whether the Environment exists** and its branch rule and reviewer: a GitHub setting the Founders own; nothing in the repository shows it.
- Questions for Tushe, to be sent by the Founders with the other eight (noema#690): the route and body that load a scenario and its seed; the fixture key's name, scope and lifetime; the response of a load; idempotency of a repeated load.

## Pre-work for the next agent
- Exact next step: when a Tushe document states the load endpoint and the fixture key, replace the NOT RUN step with the call (the guard test and `.env.example` change in the same PR; SR reads, the Founder approves).
- Do not touch: the frozen Tushe specification.

# Session 2026-12-24 · ENV-16 · G2

## Audit (what `main` satisfies, what this adds, what is missing)
| done_when item | On `main` | This adds | Missing |
|---|---|---|---|
| Two runs of the same seeded fixture set give identical state | The generator is reproducible (`make bench-reproduce`); nothing compared the state after a load | `benchmark/fixtures/test_identical_loads.py`: the whole generated set (327 worlds) loaded twice through the benchmark's own loader into the real stand-in, two processes, opposite orders, every answer compared (A1977: the proof runs on the simulator) | The same proof on Tushe, which is optional and has no load route |
| The workflow runs from main only and waits for the Founder's review | `tushe-fixture-load.yml`, `tools/ci/test_tushe_fixture_workflow.py` | - | Whether the Environment exists on GitHub: a setting the Founders own |
| No credential outside `tushe-fixture` is read, by the workflow's own test | the same test | - | - |

Overlap: `benchmark/fixtures/test_reversal.py` of noema#1675 starts the same service with its own few lines; after both merge, that test can use `StandInProcess`. No path is shared.

## Session summary
- What changed (PR links): `benchmark/fixtures/identical_loads.py`, its test, the folder's README. No workflow, contract, pack or core change.
- Why: A1977. Tushe is optional, so the proof runs on the simulator.
- Risks, and how they are contained: a comparison that cannot fail would prove nothing, so one test requires it to see another seed, another start and one changed answer.
- Tests added (REQ, INV, US or EC IDs): REQ-ENV-002, REQ-BEN-001, three tests.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Red seen first: `ModuleNotFoundError: No module named 'benchmark.fixtures.identical_loads'`, before the module existed.
- Hand mutants, 5 of 5 killed. By `test_two_loads_of_the_same_seeded_set_leave_the_same_state`: a load that keeps an earlier world's names; a payload that counts its calls; a loader that loads only once. By `test_the_comparison_sees_another_seed_another_start_and_one_changed_answer`: a comparison that ignores the content; one that ignores a missing world.
- Boundary cases: a world with an open case (its seeding request is compared too), a world with several transactions, another principal's transaction (which must look absent both times), a service that still holds an earlier world.
- What it does not show: the real mock-case's own identity from a seed is `TestReplayFromTheSameSeedIsIdentical` (synthetic/mock_case); this test compares what mock-case is asked to hold.

## Pre-work for the next agent
- Exact next step: none for the simulator. If Tushe is used, the load step of the workflow still needs the route and the key (above).
- Open questions (owner): none new.
- Files to read first: `benchmark/fixtures/identical_loads.py`.
- Do not touch: the frozen Tushe specification.
