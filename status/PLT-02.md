# Status · PLT-02 (Session A) · CI safeguards

Updated 2026-10-24.

## State
- Merged: gitleaks (`.gitleaks.toml`, default rules on, one scoped allowlist for the public SHA-256 digests in `contracts/fixtures/golden_vectors.json`), dependency pins, environment-reference and secret-name checks, the PR trace check, `pr-base-guard` and `main-merge-audit`, with canaries (`tools/ci/run_canaries.py`).
- 24 Oct 2026: a full-history gitleaks scan of `noema` found nothing (result on noema#61).

## Change of 26 Oct 2026 (Founder-approved; this PR)

- The safeguards secret scan no longer scans every remote ref. `tools/ci/gitleaks_range.py` scans only the commits of the change: a pull request's `base.sha..head.sha`, or `before..sha` for a push; with no usable base it scans the head's own ancestry, never other refs. The range is printed in the log. `test_gitleaks_range.py` (6 tests, real pinned gitleaks) proves a secret on another branch is not scanned, a secret in the range is found, and gitleaks's own default would have scanned the other branch.
- Why: the abandoned branch `sa/env-03-case-adapter` (one placeholder finding, never in a PR) made `checks` fail on every pull request.
- Not changed: no rule disabled, no allowlist entry, no path excluded. A scheduled full-history scan of `main` is not part of this change.

## Open
- The `docs` repository has no `.gitleaks.toml`; its scan reports 8 findings assessed as synthetic test vectors (result on noema#61). Founders decide whether to add a scoped allowlist there.

## Messages
None sent or accepted for this task.

# Session 2026-11-08 12:30 WAT · PLT-02

## Session summary
- What changed: `tools/ci/install_tools.sh` curl calls now retry (5 times, all errors including HTTP 5xx, 3 s apart, 120 s cap). The SHA-256 verification is unchanged.
- Why: main was red on e208173. `Install pinned scanners` failed with `curl: (22) … 504` from GitHub's release download in `checks` and the three `images` jobs; five attempts of run 42467064026 each lost a different job to the same transient 504 or 502.
- Risks, and how they are contained: a retry cannot weaken the pin; the downloaded archive is still checked against the pinned SHA-256 before it is unpacked, so a bad body still fails.
- Tests added: shown against a local server that returns 504 twice then 200: old flags exit 22, new flags exit 0 (no repository test; shell-only change).
- Regression cases added: none (upstream availability fault; see Risks).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none.
- Open questions (owner): none.
- Files to read first: `tools/ci/install_tools.sh`.
- Do not touch: the pinned versions and SHA-256 values.

## Session 2026-11-29 · PLT-02 · A798: refuse committed testdata/rapid files
- `tools/ci/check_no_rapid_files.py` fails when any tracked file sits directly under a `testdata/rapid/` directory and is not in BASELINE (the three real-defect files committed before: INV-03, INV-07, the principal-and-tenant one). A genuine new counterexample is added to BASELINE in a reviewed PR with its regression test (AGENTS.md section 15, 2026-11-15). Wired into `safeguards.yml` with its test. Hand mutants killed: BASELINE exemption removed, segment-adjacency rule dropped. Red not observed in CI (A770 queue).

## Session 2026-11-29 · PLT-02 · A784: reduce-compile-recordings.yml (IL)
- What changed: a dispatch-only, main-only workflow that downloads the artifact `bench-live-compile-46196532115` (the runner's `gh` CLI, `actions: read`; no new third-party action to pin), runs C2's `python -m benchmark.compile_acceptance.fixtures reduce` and `check`, and pushes the result under `services/model/tests/fixtures/replay/<run id>/` to a NEW branch `fixtures/compile-run-10` (fails if it exists; no force; no pull request). Two jobs: `reduce` (read only, runs the repository's code) and `push` (`contents: write`, runs no repository code, refuses any staged path outside the replay fixtures). `ALLOW_WRITE` gets its one reviewed entry; `OWN_GROUP` lists the workflow; its guard test has 5 tests.
- Tests: `tools/ci/test_reduce_compile_recordings_workflow.py` (A784, A261). Hand mutants, all killed: force push, `contents: write` at the top level, main-only guard removed, the download without the run id, write on the reduce job, credentials persisted in the reduce job, wrong `--head-sha`, `check` dropped, `git add -A`. Red not observed in CI (written with the workflow, A770 queue).
- Not done: a live run (it needs a dispatch from main after merge, which only a person with Actions rights does); the artifact layout (`recordings/manifest.json` at its root) is read from `bench-live-compile.yml`, not observed, because this session's proxy blocks the artifact host. The first dispatch is the proof; the job fails closed if the layout differs.
- Do not touch: `fixtures.py` (C2's).

## Session 2026-11-29 (second) · PLT-02 · A784 fix: no persisted checkout token (PLT-05)
- I ran `check_workflow_permissions`, `check_pins` and `check_no_admin_in_workflows` on #1092 but not `check_checkout_credentials`, which would have failed its `push` job (`persist-credentials: true`). Fixed: every checkout is `persist-credentials: false`; the push step takes the token from its own `GH_TOKEN` and passes it in the push URL (the runner masks it). The guard test now asserts every job's checkout and the push form. Mutant (credentials persisted in the push job) killed.

## Session 2026-11-28 · PLT-02 · A770: docs-only and status-only pull requests skip the heavy jobs (IL)
- **What changed:** `tools/ci/docs_only.py` decides from the changed files whether the heavy jobs run. Only a `pull_request` event ever skips, and only when every changed file is a `.md` file outside `contracts/`, `packs/`, `tools/`, `.github/`, `deploy/`, `AGENTS.md` and `CLAUDE.md`, or sits under `status/`; an empty or unreadable list runs them. A `changed` job (full history, no stored token) runs it in `arch-lint`, `compose` (`grantdrill`, `compose`), `contracts` and `safeguards` (`images`, `codegen-diff`); those jobs wait for it and run only when it says so. The secret scan and the PR trace (`checks`) are never gated.
- **Concurrency (the other half of A770):** already in place. Every workflow that runs on a pull request has a per-PR group with `cancel-in-progress` true only for `pull_request` (guard: `tools/ci/test_workflow_concurrency.py`, passes); the three workflows without a group (`docs-drift`, `main-merge-audit`, `tushe-fixture-load`) never run on a pull request and must not be cancelled. Nothing to add there.
- **Tests, red first:** `tools/ci/test_docs_only.py` (8 tests; run by `safeguards`) failed before the script existed. Three hand mutants are killed (a code tree dropped from the list, the event check removed, the gate removed from `arch-lint`).
- **A770's exception to AGENT-11 and A455:** this PR's own red was seen locally, not in CI, because the runners are queued ("red not observed in CI: queue"). The local red is the failing run of `test_docs_only.py` before `docs_only.py` existed.
- **Not claimed:** that the gated jobs report skipped on a docs-only pull request: that is shown by the first such pull request after this merges.

## Session 2026-11-29 · PLT-02 · A798: #1056 fixes
- `docs_only.py`: `git diff --name-only --no-renames` (a code file renamed to a `.md` file lists both paths, so it is not a docs change), and under `status/` only `*.md` skips the heavy jobs (any other status file is code). Tests: `status/new-file.txt` moved from the skip list to the code list (the one assertion edited, as A798 asks), plus two new tests; two hand mutants killed. Red not observed in CI (A770 queue).

## Session 2026-12-01 · PLT-02 · SR's condition on noema#1108
- `violations` tested the first index of `testdata` and `rapid`, so `services/rapid/x/testdata/rapid/T/a.fail` slipped through. It now tests every adjacent pair. The test adds that path and one more with an earlier `testdata`; the old rule is a hand mutant, killed. The merge of main conflicted only in this file (both sections kept). Red not observed in CI (A770 queue).

## Session 2026-12-02 · PLT-02 · A818: pr-base-guard reads the base from the live API
- `pr-base-guard.yml` already listed `edited` among its trigger types (a retarget fires it); what it lacked was a live base: it read `github.event.pull_request.base.ref`, which a re-run of an older run replays. The step now reads `gh api repos/<repo>/pulls/<n> -q .base.ref` at run time with a read-only token (`pull-requests: read` added) and fails closed when the API gives nothing. A title-only edit is still skipped. `tools/ci/test_pr_base_guard_workflow.py` (4 tests, wired into safeguards) pins the trigger types, the live read, the fail-closed paths and the permissions; 4 hand mutants killed (wrong field, payload read, `edited` dropped, permission dropped). Red not observed in CI (A770 queue). Not run live: only a real retarget proves it.

# Session 2026-12-10 · PLT-02 (A1106)

## Session summary
- What changed (PR links): the PR of `chore/PLT-02-added-file-size`. `tools/ci/check_added_file_size.py` refuses a change that adds a file over 1,000,000 bytes; a step of `safeguards.yml` runs it on the same range as the secret scan. The A798 `testdata/rapid` check is unchanged.
- Why: A1106.
- Risks: it reads base against head, so a file added and removed inside one branch passes and stays in that branch's history (A1106 squash-merges those).
- Tests added: `tools/ci/test_check_added_file_size.py`.

## Pre-work for the next agent
- Exact next step: SR reads it (Tier 1).

# Session 2026-12-11 12:35 WAT · PLT-02 (A1179)

## Session summary
- What changed (PR links): #1502. The head commit is part of every pull-request workflow's concurrency group.
- Why: A1179. A green push cancelled the red commit's run, so the failing test was never observed (it happened on #1498).
- Risks: superseded commits now run to the end, so the runner queue is longer. Runs of the same commit still cancel each other.
- Tests added: `test_a_new_commit_never_cancels_the_run_of_the_commit_before_it` (AGENT-11).

## Pre-work for the next agent
- Exact next step: if the queue grows too long, say so to the Architect; do not remove the commit from the group.


# Session 2026-12-19 · PLT-02 (A1506c, IL)

## Session summary
- What changed: `.github/workflows/safeguards.yml` now runs `test_check_pr_trace`, `test_g1_record_access` and `test_reduce_compile_recordings_workflow`, which nothing ran. A new guard, `tools/ci/test_safeguards_wires_every_ci_test.py`, fails when any `tools/ci/test_*.py` is not named in `safeguards.yml`.
- Red: `36f9d7d0c` (the guard alone; local run fails listing four missing names, the guard itself included). Red not observed in CI: queue (A770).
- Finding: the ruling says five unreferenced tests. On `origin/main` I find three (plus the guard). `origin/integ/gw1` adds three more, `test_compose_entrypoints_exist`, `test_seed_envelope_columns` and `test_stack_check_services`, none wired. That is six together, not five. When #1516 merges, this guard goes red until its three are wired, which is the guard doing its job; EL needs to add three lines to `safeguards.yml` on integ/gw1 (I never push to it, A771).
- Risks: Tier 1 (`.github/`). The three newly wired tests pass locally.

## Pre-work for the next agent
- Exact next step: SR reads; after #1516 merges, wire its three tests.
- Do not touch: integ/gw1.


# Session 2026-12-22 · PLT-02 (EL; the red `checks` job on `main`)

## Session summary
- What changed: `.github/workflows/safeguards.yml` runs `tools/ci/test_compose_entrypoints_exist.py` and `tools/ci/test_seed_envelope_columns.py`, the two GW1 stack-check tests (A1368) that #1516 brought to `main`. This is the step IL's 19 Dec pre-work named ("after #1516 merges, wire its three tests"); the third, `test_stack_check_services`, was already run by the regression-link step.
- Why: #1562 (the unwired-test guard) merged after #1516, so `main` went red. Red seen in CI on `main` at `7a0ffd182` (run 51031475481, job `checks`): `test_every_ci_test_file_is_referenced_by_the_safeguards_workflow`, first failing assertion `missing == []`, listing `['test_compose_entrypoints_exist', 'test_seed_envelope_columns']`. Reproduced locally at `origin/main`.
- Green: the guard passes locally with the step added. Both wired tests pass locally (`python3 -I`, 2 tests each, no network, no Docker).
- Risks: Tier 1 (`.github/`). One added step, no new tool, no permission change: `check_workflow_permissions`, `check_no_admin_in_workflows`, `check_checkout_credentials` and `test_workflow_concurrency` all pass.
- Tests added: none; the guard is the test. Regression case: the guard itself, which now fails on any future unwired `tools/ci` test.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads (`.github/`), then the Founder merges; `main`'s `checks` job goes green.
- Do not touch: the guard; it is the regression check.

# Session 2026-12-11 · PLT-02 (A1144)

## Session summary
- What changed (PR links): the PR of `chore/PLT-02-added-file-size-history`, stacked on #1479. The size check reads every commit of the range.
- Why: A1144 (SR's follow-up).
- Risks: a branch whose history already holds an oversized file stays red until it is rebuilt; on 10 Dec that was every pull request holding commit `22198efd` (A1106).
- Tests added: `tools/ci/test_check_added_file_size.py` (history, growth, merge cases).

## Pre-work for the next agent
- Exact next step: SR reads it (Tier 1).


# Session 2026-12-22 12:00 WAT · PLT-02 (docs-drift)

## Session summary
- What changed: the vendored copies re-pointed to docs `a3da20598b8d95089d90190d9a0fd66fbd97d8ea` with `python3 -I tools/vendor/repoint_docs.py --docs <docs checkout at a3da205>`. Content changed only in `AGENTS.md` (the §6 speech-provider row, docs#415); `CLAUDE.md`, `contracts/state-registry.md`, `contracts/perd-32-2-event-types.md` and `services/core/orchestrator/perd-28-2-state-machine.md` change their header commit only. Nothing hand-edited.
- Why: red on `main` at `12d73a1a3` (run 51043721113, job `drift`): "AGENTS.md: differs from docs a3da205". docs#415 changed the row and merged first.
- Green: `--check --ignore-commit` against the same docs commit passes locally ("all vendored copies already match docs a3da205"). Local only, not CI evidence.
- Risks: `AGENTS.md` and `CLAUDE.md` are Tier 1 (SR re-reads them, A1224); the change is the docs original's, copied.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads `AGENTS.md`, then a non-author Founder merges; `docs-drift` goes green.
- Do not touch: the copies by hand; the docs original wins.

# Session 2026-12-26 05:55 WAT · PLT-02 (HO, the time limit of the core shards)

## Session summary
- What changed: `core.yml` runs each shard with `-timeout 20m`. Go's own limit is 10 minutes for a package.
- Why: `cmd/core` took 187 s in CI on noema#1787, 327 s on noema#1792 and 427 s on noema#1794. A slow runner could pass 600 s and fail a good change. The Founder approved the limit on 26 Dec 2026.
- Risks, and how they are contained: a test that hangs is found ten minutes later. No test is changed or skipped.
- Tests added: `TheShardsTimeLimit` (REQ-TST-005). Red `7774f8f1f`.
- Regression cases added: none; nothing has timed out yet.
- Debt entries: none. The time of `cmd/core` itself is noted in `status/EXE-18.md`.
- Conflicts raised: none. noema#1856 edits other lines of `core.yml`.

## Pre-work for the next agent
- Exact next step: SR's read (`.github`), then a Founder's approval.
- Open questions (owner): none.
- Files to read first: `tools/ci/test_go_shards.py`.
- Do not touch: nothing.
