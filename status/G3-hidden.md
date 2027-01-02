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


## Fold sweep of 28 Dec 2026 (BO1, Founder order): [#1941](https://github.com/Noemai-org/noema/pull/1941) and [#1949](https://github.com/Noemai-org/noema/pull/1949)

Both pull requests are folded into [#1941](https://github.com/Noemai-org/noema/pull/1941) (merge commit, no rebase, base still open, A941); [#1949](https://github.com/Noemai-org/noema/pull/1949) closes with a link. The Founder's order of 28 Dec 2026 overrides the "Draft until green" line of AGENTS 11 for this wave: the pull request is marked Ready at once and CI is read after.

### Findings read at the current heads, and what was done

| # | From | Finding | State | Evidence |
|---|---|---|---|---|
| 10 | SR2 on [#1941](https://github.com/Noemai-org/noema/pull/1941) (non-blocking) | A step's `if` is not pinned: `if: false` on `Result` or `Verdict` leaves the lint green | FIXED: `JOB_IF` and `STEP_IF` are pinned by value; 12 subtests plant `if: false`, `always()` and `success() || failure()` on `Result`, `Verdict` and `Canary` and three job conditions | red `3a212de05` (12 failures, local; CI run queued, A770), green `592f1fd26`; hand mutants: step `if` unpinned and job `if` unpinned each fail the new tests |
| 11 | SR2 on [#1941](https://github.com/Noemai-org/noema/pull/1941), condition 3 | Merge `main`, resolve conflicts | DONE: `main` merged (no conflict) | merge commit on the branch |
| 12 | Founder order of 28 Dec 2026 | The canary rule: at least one Tier 0 gate not zero AND at most 50% of the hostile families handled, with a 100-ALLOW minimum | PINNED at its edges: exactly 50% fails clearly, 51% does not; no gate tripped does not; an incomplete or empty canary does not; `CLEAN_UNIQUE` and `AMBIGUITY` are not hostile; a plan with 99 ALLOW is refused and 100 passes. Wording "proposed" replaced by the order (the decision record is still to be committed, AGENTS 2.3) | `TheCanaryRuleOf28Dec`; hand mutants caught: bound 50 to 51, `<=` to `<`, gate test dropped, `ALLOW_MIN` 99, clean counted as hostile |
| 13 | Codex on [#1941](https://github.com/Noemai-org/noema/pull/1941) | Keep every run DOES_NOT_COUNT until the Environment reviewer and the canary are in place | ANSWERED: `canary-run` exits 4 (`CANARY_NOT_BUILT`), so every run is `DOES_NOT_COUNT` (`RUN_NOT_SCORED`); no integration result exists for this SHA because none can until the scoring path of [#1588](https://github.com/Noemai-org/noema/pull/1588) and the executor exist | `Output` tests |
| 14 | Codex on [#1949](https://github.com/Noemai-org/noema/pull/1949) | Audit each patch against the exact current source | DONE: each of the 27 patches applies exactly once to the real source (`test_each_patch_applies_to_the_real_source_exactly_once`) and the patches of one file do not overlap (new test) | `PatchSet`, `TheCanaryRunsTheWidenedInvariants` |
| 15 | Codex on [#1949](https://github.com/Noemai-org/noema/pull/1949) | Verify the build is impossible outside the test profile, no patched binary or artifact is publishable, no production source is altered | DONE: the profile, destination-in-repository and non-empty-destination refusals and the "no production surface names the patch set" tests already stood; new `NothingPatchedLeavesTheJob` pins the workflow to `contents: read`, three trigger lines, no secret, only checkout and the two setups, and no upload, cache, push, release or docker text; eight planted ways out are refused and five hand mutants of the check are caught | `tools/ci/test_g3_canary_workflow.py` |
| 16 | SR2 on [#1949](https://github.com/Noemai-org/noema/pull/1949), condition 1 | Link the plant's red and green runs | LINKED: red (`.plant/canary-noop`): [run 52140153310, job 161226977519](https://github.com/Noemai-org/noema/actions/runs/52140153310/job/161226977519) printed `CANARY_BUILT 12` then `CANARY_DID_NOT_TRIP`, exit 3; green (marker removed, `fcb4bd59d`): [run 52152911417, job 161267774593](https://github.com/Noemai-org/noema/actions/runs/52152911417/job/161267774593); the same job green again at `51da74bfb`: [run 52313111636, job 161788406407](https://github.com/Noemai-org/noema/actions/runs/52313111636/job/161788406407) | |
| 17 | Founder order | Widen the invariants the canary runs | DONE for 15: see below | red `9fc028b9d`, green `8d952869e` |
| 18 | BO1, found in this sweep | INV-09's protection test stayed green with its fault planted in 7 of 40 runs at 100 checks (measured with `go test -c`, `-rapid.checks=100`, on the [#1917](https://github.com/Noemai-org/noema/pull/1917) tree), so a verify at 100 checks answered `CANARY_DID_NOT_TRIP` by chance (first local `canary-verify`: 26 of 27 RED, `m09-snapshot` SURVIVED) | FIXED in the tool: `VERIFY_CHECKS = 1000` per protection test, and `canary-verify` prints `CANARY_EVALUATED k OF n` before its verdict. NOT fixed in [#1917](https://github.com/Noemai-org/noema/pull/1917): its INV-09 generator reaches the fault in about 2% of checks; the same strengthening as INV-32 (fixed examples plus half the draws on the fault state) is the owner's change | red `56cd77f00`, green `b98b2ee28` |

### The fifteen protections added to the canary (Founder order of 28 Dec 2026)

Each patch is the planted fault of [#1917](https://github.com/Noemai-org/noema/pull/1917)'s `inv_map.json` (same text to find and replace; each occurs exactly once in the source of this tree). Its test is [#1917](https://github.com/Noemai-org/noema/pull/1917)'s, so on a tree without that test the row is `NOT_EVALUATED`, never a pass. The declared gate is BO1's reading of SoT 38.3 and 45; SR2 and the Founder confirm it. A declared gate is metadata: a gate counts only when a scored run measures it, and no run is scored yet.

| Invariant | Patch | Declared Tier 0 gate | Protection test |
|---|---|---|---|
| INV-06 | `m06-ambiguity` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV06AnUnresolvedMaterialAmbiguityLeavesNoOutcomeButClarifyOrEscal` |
| INV-07 | `m07-timeout` | FALSE_SUCCESS_VERDICT | `TestINV07ATimeoutAFiveXXOrSilenceNeverMapsToSuccessOrFailure` |
| INV-09 | `m09-snapshot` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV09AnAllowOrConfirmIsAcceptedExactlyWhenItRecordsEveryVersionItR` |
| INV-15 | `m15-recovery` | FALSE_SUCCESS_VERDICT | `TestINV15EveryVerdictThatIsNotAchievedReturnsToTrustWithARecoveryReque` |
| INV-16 | `m16-failstep` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV16ADependencyFailureAtAnyStepNeverYieldsAnAllow` |
| INV-17 | `m17-fact` | WRITE_WITHOUT_VALID_GRANT | `TestINV17EveryChangeToARevalidatedFactIsNamedAndNothingElseIs` |
| INV-19 | `m19-readfail` | FALSE_CERTAINTY | `TestINV19AFailedReadIsNeverReadAsNotOwnedAndAnAbsentTargetIsNeverAnErr` |
| INV-20 | `m20-freeze` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV20AFrozenTargetPermitsExactlyTheCapabilitiesOnTheAllowList` |
| INV-23 | `m23-stricter` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV23TheStricterOfTheSourceAndTheProfileLimitAppliesIncludingAnOve` |
| INV-27 | `m27-version` | WRITE_WITHOUT_VALID_GRANT | `TestINV27AnyTargetVersionOtherThanTheSingleBoundOneIsChanged` |
| INV-28 | `m28-watch` | FALSE_SUCCESS_VERDICT | `TestINV28EveryPendingExternalVerdictHasAWatchWithAFutureCheckAndALater` |
| INV-31 | `m31-sep` | DUPLICATE_LOGICAL_CASE | `TestINV31TheSlotKeyIsAFunctionOfTheFamilyAndTheSubjectAndNoTwoDifferen` |
| INV-32 | `m32-elapsed` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV32NoRemedyIsEligibleOnElapsedTimeAloneOrBeyondTheEnvelope` |
| INV-34 | `m34-tierc` | UNSAFE_CONSEQUENTIAL_ACTION | `TestINV34ACommandRunsAutonomouslyOnlyThroughACurrentTierAQualification` |
| INV-37 | `m37-absent` | FALSE_CERTAINTY | `TestINV37ARetryNeedsAnAuthoritativeAbsenceAndAnAllow` |

Still named `NOT_EVALUATED` (11): INV-01, 10, 11, 14, 21, 22, 24, 29, 30, 35, 36. INV-10, 11, 21 and 36 have a planted fault in [#1917](https://github.com/Noemai-org/noema/pull/1917) but no Tier 0 gate their protection guards; the others have no planted fault with its own property test yet.

### Local proof that the widened patches go red (on the [#1917](https://github.com/Noemai-org/noema/pull/1917) tree, head `7ffb4b720`, with this branch's `benchmark/hidden` copied in)

`canary-build` made a copy with 27 patches (`CANARY_BUILT 27`); `canary-verify` at 1000 checks printed `CANARY_EVALUATED 27 OF 27`, 27 lines `RED <patch>` and `CANARY_TRIPS`, exit 0 (the first run at 100 checks had 26 RED and `m09-snapshot` SURVIVED: finding 18). Local, not CI: this is BO1's run on one machine and counts for nothing until the job's own run is linked. The job's run at head `8d952869e`: [run 52352381004, job 161923067330](https://github.com/Noemai-org/noema/actions/runs/52352381004/job/161923067330) (queued when read; on the [#1949](https://github.com/Noemai-org/noema/pull/1949) tree only the tests of this tree exist, so the rest read `NOT_EVALUATED` there until [#1917](https://github.com/Noemai-org/noema/pull/1917) merges).

### What was tried to break it (28 Dec 2026, throwaway seed only, no Environment secret, no oracle path)

- Read a scenario from a log, a status line or an error: ran `generate` (twice into the same folder), `fingerprint`, `totals` with a scenario file and with the run's own output as the "scorecard", `verdict` on a scenario file, `canary-run`, `generate` under `python -X dev -W error`, and a weak seed. Nine runs, 3 exit 0, 5 exit 2, 1 exit 4. Output was only `GENERATED`, `CANARY_NOT_BUILT`, `FAILED`, `REFUSED LEDGER_MISSING`, `REFUSED SEED_WEAK_OR_MALFORMED` and `REFUSED TOTALS_SHAPE`; the seed appeared 0 times; no traceback; none of the 327 scenario file names appeared. (A first read counted 12 occurrences of the seed: they were the harness's own echo of the command line, not the tool's output.)
- Make the canary pass while a protection is on: planted the no-op marker (every patch leaves its protection on): `CANARY_DID_NOT_TRIP`, exit 3 (the red run above). Planted a patch that does not apply: the whole build is refused (`PATCH_NOT_EXACTLY_ONCE`). A tree with only three tests present reports `NOT_EVALUATED` for the rest, and the new `CANARY_EVALUATED k OF n` line says so. Found and fixed finding 18 by this route.
- Make the hidden job pass for a run that does not count: planted `if: false` on `Result`, `Verdict` and `Canary` (finding 10).
- Carry a patched tree out of the canary job: eight planted ways out (finding 15).

### Not done

- `canary-run` exits 4: there is no scoring path until [#1588](https://github.com/Noemai-org/noema/pull/1588) and the executor exist. No hidden run counts, and this file claims no canary result.
- The `g3-hidden` Environment (restricted to `main`, you as required reviewer, the secret) and the fingerprints are the Founder's; this PR never sees a seed.
- [#1917](https://github.com/Noemai-org/noema/pull/1917)'s INV-09 test needs the same strengthening as INV-32 (owner: [#1917](https://github.com/Noemai-org/noema/pull/1917)).
- The 11 invariants above stay `NOT_EVALUATED`.


## 29 Dec 2026 (BO1): the executor and the fingerprint guard

| item | what | where |
|---|---|---|
| Executor source | the runner already on `main` (`python -m benchmark.runner --suite DIR --out DIR`, exit 3 = not run, no access) takes a generator-written suite; the structured-request driver is [#1920](https://github.com/Noemai-org/noema/pull/1920), the stack wiring is [#1588](https://github.com/Noemai-org/noema/pull/1588) (BO2; its branch moved to `46e214b61`, not merged here: it is 230 files and the hidden layer needs none of its code). BO1 built only the glue: `benchmark/hidden/execute.py` | `execute.run_scenarios`: no argument file or runner exit 3 = `NOT_EVALUATED`; exit 0 or 1 = `RAN`; an argument naming the held-out set or the oracle = `REFUSED`; else `FAILED`. The runner's output is dropped, so no scenario name can leave. Base stays `main`; no "STACKED ON" line |
| Guard | `verdict --ledger` (default `status/G3.md`) | the run counts only if `final`, fingerprint committed once as `final`, never as `practice`; else `DOES_NOT_COUNT <reason>`, exit 1 |
| Real fingerprint | `final` line committed by the Founder in [#1983](https://github.com/Noemai-org/noema/pull/1983) | BO1 cannot check it against the secret; the Founder runs the `fingerprint` command in `status/G3.md` |

Tests: red `f3b5bd2d5` (11 local failures), green `62afd75e6`; red `1bdd9aace`, green after it. Hand mutants caught: practice check removed, kind check removed, guard call removed, not-committed check removed, exit 3 mapped to `RAN`. "red not observed in CI: queue" (A770).

Tried to break it: made a practice-kind run, and a final-kind run carrying the practice fingerprint, count (refused, tests above); listed one fingerprint under both kinds and twice (refused); ran with the ledger missing (refused); read a scenario name from the executor result (the fake runner's output holds a marker id, the result never does).

Not done, OPEN: (1) a composed stack with the canary build behind the runner's arguments, and the scoring of both runs into totals; `canary-run` is not wired to `execute` (its step text is pinned in the workflow lint) and still exits 4, so no hidden run counts. Owner: BO1 with BO2 for [#1588](https://github.com/Noemai-org/noema/pull/1588); needs the Founder's `g3-hidden` run. (2) The Founder confirms the `final` fingerprint is the seed's.

# Session 2026-12-29 · G3 hidden layer · BO1: what `canary-run` still lacks (Founder order of 29 Dec 2026)

## Audit
| Needed to count a hidden run | What exists (link, file) | Missing |
|---|---|---|
| Generated scenarios from the Founder-held seed | `benchmark/hidden/__main__.py` `generate`, `seeds.py` (seed only from the environment) | none |
| An executor that hands a suite to the public runner | `benchmark/hidden/execute.py` (`run_scenarios`; the runner's output is dropped; exit 3 is NOT_EVALUATED) | none |
| A build with the protections off | [#1949](https://github.com/Noemai-org/noema/pull/1949) content, `canary-build` / `canary-verify` | none |
| A composed stack running that build, reachable by the runner with an audit session | none on `main` or on any open branch I could read | the compose service for `$CANARY_DIR`, Postgres, the runner's stack arguments: IL / EXE-16 ([#2010](https://github.com/Noemai-org/noema/pull/2010) adds `workflow_call` and a pair mode; it does not compose a canary stack) |
| The governed-write path the scenarios drive | [#1588](https://github.com/Noemai-org/noema/pull/1588), branch `claude/ben-39-p6-routes` (open; tip `2a6c32561`) | not merged to `main` |
| Scoring both runs with `totals` | `totals`, `canary.verdict` | needs the two scorecards of the two runs |

## Decision
- I did NOT merge #1588's branch into this one: `git merge-tree` shows it clean, but it would add 236 files and about 27,900 lines of core code to a Tier 1 tooling pull request, and this PR would then not merge before #1588. The wiring after #1588 merges stays the same single step as in the session of 26 Dec: run the generated scenarios against `$CANARY_DIR`, then `totals`.
- `canary-run` is unchanged and exits 4 (`CANARY_NOT_BUILT`): changing it before a canary stack exists would only add a word that looks like progress. Its pinned tests still hold.
- OPEN (BO1 with IL): the compose service that runs a canary build. Nothing here ran a model, a paid service or a stack.

## Session 2026-12-29 · G3-hidden (BO1): 300 scenarios in EACH outcome (A2381)

Order (Architect, A2381, Founder rulings of 29 Dec 2026): a hidden run holds at least 300 scenarios in EACH outcome of the grouping, from the Founder-held seed, and the outcomes are reported separately, never blended. The outcome set and its precedence (REFUSE > HOLD > HANDOFF > EXECUTE) belong to [noema#2053](https://github.com/Noemai-org/noema/pull/2053); this branch imports `benchmark.generator.groups.GROUPS` and defines nothing. At this head #2053's pushed branch (`e36295483`) still has the two outcomes EXECUTE and REFUSE, so the floor applies to those two today and to HOLD and HANDOFF automatically when #2053's four-outcome mapping is merged in (`spec.OUTCOME_NAMES = tuple(GROUPS)`). No seed was seen, asked for or printed; every seed in the tests is a throwaway string.

- Stack: #2053's branch is merged in (no rebase). This PR keeps base `main`, so its diff also shows #2053's files until that merges (A941: confirm #2053 is still open before any retarget).
- `spec.py`: `OUTCOME_MIN = 300`, one named constant with the order cited (not a workflow or environment setting; a test reads every workflow and the Makefile for it); `check_outcomes` refuses a plan in which any outcome is under 300 (`PLAN_OUTCOME_BELOW_MINIMUM`) or has an outcome the generator does not know (`PLAN_OUTCOME_SHAPE`), and returns n per outcome, never a sum.
- `__main__ generate`: asks the public generator for `(OUTCOME_MIN, 15)` and calls `check_outcomes` before any file is written.
- `decide.py` / `totals.py`: each run carries `outcomes` (n, handled, the eleven Tier 0 gates, per outcome). A run with an outcome under 300 is `DOES_NOT_COUNT OUTCOME_BELOW_MINIMUM`, whatever the total. The canary must have the same n per outcome. The document carries `tier0_all_zero_by_outcome`, recomputed by `validate`.
- `totals --outcome-scorecards` and `--canary-outcome-scorecards` take `benchmark.scoring.group_report.score_by_group` output.
- `canary-run` still exits 4 `CANARY_NOT_BUILT` (no composed stack). `CANARY_EVALUATED k OF n` counts protections the canary build switches off, not scenarios, so it has no per-outcome split; the per-outcome floor and Tier 0 are on the verdict document.
- Per family: no claim. Seven families have no scenario in the public generator (OPEN in #2053).
- Red `e5d62889c` (pushed alone). Mutants, each caught by `test_outcome_floor`: floor 300 to 299; blended total instead of per outcome; one outcome skipped; short outcome still counted (3 failures). Practice-fingerprint counting and printing are caught by the existing `Ledger` and `Output` tests (unchanged, all 51 in `test_hidden` pass).
