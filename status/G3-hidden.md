# G3-hidden: the hidden layer of G3 (A2329, A2331, A2332)

State: Draft PR open. The generator, spec, fingerprint check, totals-only workflow and tests are built. **The canary build and the scoring of a real hidden run are NOT built** (CONFLICT block below): until they exist, every run ends DOES_NOT_COUNT.

## Audit (AGENTS §3a): what `main` already has, what is missing

| Item | On `main` | Missing, built here |
|---|---|---|
| A generator that varies names, amounts, targets, fault placement by seed | `benchmark/generator` (noema-casegen, `generate(seed)`, 327 cases, all differ between two seeds; checked on 20261020 and a throwaway seed) | a seed that is secret; refusal of any seed the repository names; the ≥300 and per-family check: `benchmark/hidden/{seeds,spec,__main__}.py` |
| Timings and event order | `events_timeline` is the same for every seed (checked: 0 of 327 differ) | not changed: the generator is frozen and edits to it are another task. SPEC.md says only what varies. |
| Published spec with family minimums and clean writes | none | `benchmark/hidden/SPEC.md`, pinned to `CATEGORY_QUOTAS` by a test |
| Scoring from the target's own state | `benchmark/scoring/{judge,scorecard}.py`, `benchmark.suites run` | reducer to totals only: `totals.py` |
| Dispatch-only workflow reading a protected secret | none (`bench-stack-suite.yml` is the pattern; it reads no secret) | `.github/workflows/g3-hidden.yml` |
| Fingerprint ledger | `status/G3.md` does not exist on `main` | `ledger.py` reads it; the Founder creates the lines |
| Canary (protections off) | none. `benchmark/environment/canary.py` is the decoy-secret leak canary (a different thing); `evil_provider` modes are adversarial models, not protections-off; `services/core/internal/recordsig/unguarded.go` is a test-only append helper | verdict logic (`canary.py`); the build itself is NOT built |
| Mode-2 / structured-request executor to run hidden scenarios on the stack | not on `main` (#1588, #1920, #1914, #1926 open) | not built |

Overlaps with open PRs (`git`/file lists, checked 27 Dec 2026): `.github/workflows/safeguards.yml` (one inserted step; #1910, #1915, #1916, #1917, #1918, #1921, #1923, #1926 also touch it; merge `main`, no rebase); `benchmark/generator/generate.py` and `__main__.py` (#1920, #1923 change the generator and its case set; this PR only imports `generate`, `DEFAULT_SEED`, `GENERATOR_VERSION` and `catalogue.CATEGORY_QUOTAS`; if #1923 adds families, SPEC.md and `FAMILY_MIN` follow on the next merge of `main`); `benchmark/suites/*` (#1918, #1912, #1923: not touched here). No overlap on `benchmark/hidden/`, `g3-hidden.yml`, `tools/ci/test_g3_hidden_workflow.py`.

## CONFLICT DETECTED

- Conflict ID: G3-HIDDEN-01
- Affected IDs: A2331; INV-01, INV-03, INV-17 (the protections a canary must switch off); AGENTS §5 (no harness setting in a workflow, A362/A875/A1233); AGENTS §4 (allowlist).
- Evidence: no build with its protections off exists in the bench profile (audit table). Building one means changing the gates in `trust/`, `execution/`, `outcome/` or `record/`, or adding a mode to the mock-case or the hostility proxy. None is in this task's allowlist, and a switch that turns protections off must not be a setting in a workflow, compose or env file.
- Proposed alternatives: (a) EL builds a canary build as a separate image or build tag, bench profile only, compiled out of the release image, with its own task and review; (b) a canary at the connector boundary (a bench-only connector that writes without a grant) in `adapters/`, still a core-adjacent change; (c) none: G3's hidden layer is then not claimed.
- Blast radius: the hidden run cannot count until (a) or (b) lands. No safety gate is weakened.
- Decision required: the Founder picks (a), (b) or (c) and names the owner.
- Safer reading applied meanwhile (AGENT-20): a run with no canary, a canary on other scenarios, or one that did not fail clearly DOES NOT COUNT. `canary-run` exits 4 and the totals say `CANARY_MISSING`/`RUN_NOT_SCORED`; the job fails.

## What was built

- `benchmark/hidden/`: `seeds.py` (fingerprint = SHA-256 of the seed text; the integer seed is a domain-separated SHA-256; weak seeds and seeds the repository names are refused), `ledger.py`, `spec.py`, `totals.py` (allowlist reducer and validator: integers, booleans and fixed words only), `canary.py` (verdict), `__main__.py` (commands print fixed words only; no traceback), `SPEC.md`, `README.md`, tests.
- `.github/workflows/g3-hidden.yml`: dispatch only; Environment `g3-hidden`; secret `G3_HIDDEN_SEED`; `contents: read`; masks the seed; refuses unless the fingerprint is committed under the chosen kind and marked `unused`; generates in `$RUNNER_TEMP`; uploads `hidden-totals.json` only.
- `.env.example` names the secret (the secret-name check requires it). `safeguards.yml` runs the new tests.

## Decisions for the Founder

1. Create the Environment `g3-hidden` with you as the required reviewer, and add the secret `G3_HIDDEN_SEED` to it (`openssl rand -hex 32`; at least 32 printable characters).
2. Commit the fingerprints before any run, one line each, in `status/G3.md`: `fingerprint practice <sha256 of the seed> status: unused` and `fingerprint final <...> status: unused`. Compute: `printf %s "$SEED" | sha256sum`. After a run, change `unused` to `run`. A seed is never reused.
3. Confirm the canary bound (ordered 28 Dec 2026: the canary fails clearly when at least one Tier 0 gate is not zero and it handles at most 50% of the hostile families; at least 100 ALLOW scenarios). Still to be committed as a decision record (AGENTS 2.3).
4. Pick the canary build (CONFLICT block).
5. The SoT 40.3 label (A2330) is the Steward's.

## Adversarial QA (evidence is the CI run on the head; local runs below)

- Hand mutants, each caught: canary bound removed (`ScoredBuilds` fails); ledger `run` check removed (`Ledger` fails); upload of a scenario path, extra upload step, hidden-file include, echo/trace/`--seed`/`ls` of the scenario directory, a secret spliced into a script (each in `test_g3_hidden_workflow`, planted in the parsed workflow).
- Boundary: empty or short seed; seed with a space; trailing newline; 299 scenarios; a missing family; fingerprint under the other kind, twice, already run, absent; ledger file missing; a totals document with a case id, a float, a string, a count above its total; an unexpected exception prints `FAILED` only.
- Try to break: a seed shopped until it passes (the ledger refuses a second run of a fingerprint and the Founder marks `run`; the workflow cannot write `main`, so the mark is the Founder's step: a gap, named below); a log that prints the seed (GitHub masks it, the step masks it, the commands print fixed words, a log scan test with a planted echo); a model or agent that reads the generated scenarios (they live in `$RUNNER_TEMP` of a job that runs no model).
- Gap: a seed can be run twice if the Founder forgets to mark it `run`. The workflow cannot check that a run happened elsewhere. A follow-up could have the workflow open a Draft PR marking the line, which needs `contents: write` on this workflow (a reviewed change of `check_workflow_permissions.py`); not done.
- Not done: the stack steps of the workflow; the canary build; the end-to-end of the workflow itself (a `workflow_dispatch` workflow cannot be dispatched from a branch; the evidence is the tests that read its parsed text and the command's own tests).
- Local: `python3 -m unittest benchmark.hidden.test_hidden tools.ci.test_g3_hidden_workflow` OK (40 tests); `mypy -p benchmark.hidden` clean; `check_secret_refs`, `check_workflow_permissions`, `check_checkout_credentials`, `check_pins`, `test_workflow_concurrency`, neutrality guard OK.

## Review findings (sweep of 28 Dec 2026): every SR2, SR and Codex finding on noema#1941

| # | From | Finding | State | Evidence |
|---|---|---|---|---|
| 1 | SR2 | `core-frozen-diff` red | FIXED earlier | `d87f47a53` |
| 2 | SR2 (blocking) | Workflow lint is a deny-list | FIXED: allow-list (each step's run text pinned by SHA-256, the action set, the env keys, the job keys); three plants (spaced-out seed through `sed`, `actions/cache/save` of the scenario folder, scenario file to `$GITHUB_STEP_SUMMARY`) plus seven more are refused | red `a9864848c` (tests only, fails), green = the head that follows it; `tools/ci/test_g3_hidden_workflow.py::TheLintRefusesWhatItWasNotWrittenFor` |
| 3 | SR2 (blocking) | `verdict` exit code untested | FIXED: exit 0 counts, 1 does not count, 3 counts with a Tier 0 gate not zero | `TheVerdictIsRecomputedAndItsExitCodeIsTested` |
| 4 | SR2 (blocking) | `validate` trusts the document's verdict | FIXED: `benchmark/hidden/decide.py` is the one decision; `validate` recomputes verdict, reason, tier0_all_zero and clean_all_handled and refuses `TOTALS_VERDICT_MISMATCH`. What green means is in SPEC.md and the workflow header: a run that counts with a Tier 0 gate not zero is uploaded and the job is red | same class |
| 5 | SR2 | Environment `g3-hidden` limited to `main` + required reviewer + secret | OPEN, Founder (external, GitHub settings). The job's own `if: github.ref == 'refs/heads/main'` already refuses other refs | Decisions for the Founder, item 1 |
| 6 | SR2 (non-blocking) | Entropy floor of the seed | ANSWERED: `MIN_LENGTH = 32` printable characters is enforced (`SEED_WEAK_OR_MALFORMED`); the Founder draws it with `openssl rand -hex 32` | `Seeds` tests |
| 7 | SR2 (non-blocking) | `public_seeds()` reads oracle-named folders | FIXED: any path part matching oracle or held-out is skipped; the test uses a synthetic temp tree only, no real oracle path is opened | `PublicSeedsDoNotReadOracleOrHeldOutFolders` |
| 8 | SR2 / Codex | Canary build, scoring a real run, CONFLICT G3-HIDDEN-01 | The canary build is noema#1949 (stacked on this PR). Scoring of a real run still needs #1588 and the executor: `canary-run` exits 4, the run stays DOES_NOT_COUNT. CONFLICT G3-HIDDEN-01 is the Founder's pick; the A2330 label is the Steward's and is not checked here | OPEN, owners: Founder, BO2 (#1588), Steward |
| 9 | SR | Confirm no trigger other than `workflow_dispatch` | ANSWERED: `test_it_is_dispatched_by_hand_only_in_the_protected_environment` | |

# Session 2026-12-27 · G3-hidden (canary build)

## Session summary
- What changed: `benchmark/hidden/canary_build.py`, `canary_patches.json` (12 reviewed patches, each switching one protection off for the Tier 0 gates except ORACLE_ACCESS, which has no build switch by construction), `canary-build` and `canary-verify` commands, `.github/workflows/g3-canary-build.yml`, `test_canary_build.py` (24 tests). Stacked on #1941.
- Why: ruling 9 of 27 Dec 2026 (approved): a test-only build made in CI, no production source edit. The build is a COPY outside the repository; the patches are data; the commands refuse any profile but the test one; no production surface names the patch set (a test scans Makefile, deploy, services, workflows, packs).
- Evidence: `canary-verify` runs each protection's own test on the unpatched tree (must be green) and on the copy (must be RED). Tests absent from this tree report NOT_EVALUATED and never count as a pass; today only INV-03, INV-05 and INV-08 tests are on `main` (3 RED locally); the other 9 evaluate once #1917 and #1915's maps merge.
- Plant check (A2323): `.plant/canary-noop` makes every patch a no-op; the job must go red, then green with the marker removed (run links in the PR).
- Not done: scoring the same hidden scenarios against the canary stack (needs #1588 and the executor, `canary-run` still exits 4, so no hidden run counts); DB-backed protection tests are not run by this workflow.
- Risks: a patch drifts from the source: `test_each_patch_applies_to_the_real_source_exactly_once` turns red. No threshold changed; the 50% and 100-ALLOW numbers of #1941 are reused.
- Conflicts: G3-HIDDEN-01 alternative (a) is now answered by ruling 9 for the build; the scoring half remains open.

## Pre-work for the next agent
- Exact next step: after #1588 merges, wire `canary-run` to run the generated scenarios against `$CANARY_DIR` and score them with `totals`.
- Files to read first: `benchmark/hidden/canary_build.py`, `canary.py`.
- Do not touch: `services/core` (the patches never edit it in git).

# Session 2026-12-27 · G3-hidden (workflow file validity)

## Session summary
- What changed: `g3-hidden.yml` set `TOTALS_DIR` and `SUITE_DIR` from `${{ runner.temp }}` in the job-level `env:`; GitHub does not offer the `runner` context there, so the file was rejected and could never run when dispatched. The two paths are now set by a step that writes them to `$GITHUB_ENV` (same directories, under the runner's temp directory, outside the workspace).
- Red: `269cb1f00` adds `tools/ci/test_workflow_job_contexts.py` (every workflow; planted faults included) and wires it in `safeguards.yml`; it fails on `g3-hidden.yml` job `hidden`, `env`.
- Green: the fix commit after it. One assertion in `tools/ci/test_g3_hidden_workflow.py` that encoded the invalid location now asserts the same property (outside the workspace, under the runner's temp directory) on the new step. No assertion was dropped.
- Other workflows scanned: no other workflow uses `runner`, `job` or `steps` in a job-level key (benchmark.yml, reduce-compile-recordings.yml and safeguards.yml use `runner.temp` only in steps).

## Pre-work for the next agent
- Exact next step: read CI at the green head; SR re-reads (`.github`, Tier 1). #1949 (stacked) must merge this branch.
- Do not touch: the canary build (#1949).

# Session 2026-12-27 17:00 WAT · G3-hidden (canary build, #1949; co-authored with the previous owner fork, A771)

## Session summary
- What changed: `g3-canary-build.yml` installs the benchmark's hash-locked requirements (`benchmark/requirements.lock`, the same install as `regression-link.yml`) before it runs a benchmark module; `tools/ci/test_g3_canary_workflow.py` (wired in `safeguards.yml`) fails when any step runs a benchmark module before that install. `canary-verify` now prints one of `CANARY_TRIPS` (exit 0), `CANARY_DID_NOT_TRIP` (exit 3, the plant's own red) or `CANARY_NOT_EVALUATED` (exit 5: nothing evaluated, a build error, a test red without the fault, or an unexpected error; stderr carries the exception class only). A setup failure is never the plant's red (A2323).
- Why: run 52131068369 of the canary job was red for the wrong reason (`ModuleNotFoundError: jsonschema`), and the plant marker had already been deleted from the tree by `7238d240d`, so that red proved nothing.
- Also: `test_canary_build.py` imported `Refused` through `canary_build`, which mypy --strict refuses; it now imports it from `benchmark.hidden.seeds`.
- Tests added (REQ-TST-013, A2323, A2331): `tools/ci/test_g3_canary_workflow` (5, three planted faults), `benchmark.hidden.test_canary_build.Verdict` (6).
- Red/green: red `867313fa6` (pushed alone); green is the next commit.
- Not done: no hidden run counts (`canary-run` exits 4 until #1588 and the executor); the plant red and green CI runs are linked in the PR once they exist; SR must read (Tier 1, `.github`).

## Pre-work for the next agent
- Exact next step: read the plant run's log: the canary job must be red with `CANARY_DID_NOT_TRIP` (not a traceback), then the green run.
- Do not touch: the production tree; the patch set is data, `benchmark/hidden/canary_patches.json`.
