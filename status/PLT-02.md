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

# Session 2026-12-25 14:30 WAT · PLT-02 (CI capacity: A2183, A2205, A2207, A2208)

## Audit (AGENTS 3a, 3b)

| Done when (A2208) | What `main` already satisfies | Missing |
|---|---|---|
| 1. Cancel superseded runs, spare red commits | Nothing cancels across heads: every group holds the head SHA (A1179, `tools/ci/test_workflow_concurrency.py`), and a concurrency group cannot read a commit message | `tools/ci/cancel_superseded.py`, `.github/workflows/cancel-superseded.yml`, the reviewed `actions: write` grant |
| 2. Skip heavy jobs on a docs-only push | `docs_only.py` (A770) gates `arch-lint`, `compose`, `contracts` and the safeguards images; ten component workflows used an inline `git diff \| grep` that skips on docs outside their tree but runs for a module README inside it, and `core` did not run for `contracts/`, `packs/`, `deploy/` or `.github/` | `tools/ci/changed_gate.py`, used by the ten, with the docs-only rule first and the core regex widened |
| 3. Job-level skip, never a workflow-level `paths:` filter on a required check | The seven required checks (read from branch protection on 25 Dec 2026) all start on every pull request | A test that holds it. Eight non-required workflows keep a workflow-level filter (see Deviations) |
| 4. A change only under `benchmark/fault_plans/` runs the hostility proxy | Its regex did not name `fault_plans/` | The regex, and `docs_only.py` treats `.md` under `benchmark/fault_plans/` as checked content |

Overlap (3b): `.github/workflows/*` and `tools/ci/*` are touched by no other open pull request that I found; `safeguards.yml` gets two test steps at the end of the docs-only block.

## Deviations the Architect or SR may overrule

1. **"Contains red".** A plain substring would protect `Authored`, `wired`, `required`, `reduced`, `ordered` and `stored`, which is most commits, and nothing would be cancelled. `red` is matched as a word; `fail` and `: test` as substrings; the `Co-Authored-By`, `Claude-Session` and `Signed-off-by` trailers are not part of the message. To change it: `RED` in `cancel_superseded.py`.
2. **Eight workflows keep a workflow-level `paths:` filter** (anchor-aws, anchor-store-spike, audit-tests, mock-race, pgsodium-spike, vellum-pin, vellum-profile, vellum-stack). None produces a required check. Turning them into job-level skips would start eight more runners on every push, against the purpose of A2207. A test pins the list, so a new one fails it.
3. **The core filter now also runs for `contracts/`, `packs/`, `deploy/` and `.github/`** (it did not), as A2207 says never to skip on them. This makes core run on more pull requests than before, never fewer, except docs-only ones.
4. **The canceller itself needs a runner**, so under a deep queue it may wait. After merge, one `workflow_dispatch` with an empty `pr_number` clears the backlog; I ask before doing that.

## QA (AGENTS 12)

- Hand mutants (11), each caught by a test: gate ignores docs-only; gate runs on non-PR events never; empty list not run; regex ignored; canceller cancels the live head; unreadable message not spared; `red` as a substring; trailers counted; closed PR not skipped; 403 not a warning; `fault_plans/` not a code tree.
- Boundaries: empty and blank change list runs; rename of code to `.md` runs (diff read with `--no-renames`); invalid regex exits 2; two quick pushes cancel only the older head (live head read from the API); a head whose message 404s is spared; a cancel answered 409 is skipped; closed PR cancels nothing; fork token (403) warns and passes.
- Try to break: a commit message can say "red" to dodge cancellation, which only costs the committer's own runs; a pull request that edits `cancel_superseded.py` runs the edited copy with `actions: write` (same trust class as any `.github` edit; SR reads it; a follow-up can pin the script to the base ref).
- `git diff --stat` is inside `.github/workflows`, `tools/ci`, `status/PLT-02.md`. gitleaks and the CI run are in the PR.

## Pre-work for the next agent
- Exact next step: after merge, read the queue (`gh api "repos/Noemai-org/noema/actions/runs?status=queued&per_page=1" --jq .total_count`), compare it with 1133 queued and 13 in progress (25 Dec 2026, 13:44Z).
- Do not touch: the concurrency groups (A1179).

## Red result in CI (25 Dec 2026, 17:50 UTC)

- Red commit `270f8519c`: its `checks` job failed in CI (run 51794831794), at the step `test_docs_only.py` (the new step's file name held the word "changed", which that older test forbids in the job), before it reached the two new tests. The two new tests' own failures (`ModuleNotFoundError` for `cancel_superseded` and `changed_gate`) were observed locally only.
- This section is itself a documentation-only change (a status note), pushed on top of the green code head `12f6ad960` as the proof that such a push skips the heavy jobs and leaves no check pending.

## A2231: the merge_group trigger (26 Dec 2026)

- Audit: no workflow had a `merge_group` trigger, so a merge queue would wait for every required check for ever. The eight workflows that produce the checks the Founder will require are now triggered by `merge_group: types: [checks_requested]`, with no branch or path filter: `core` (core, tests, static, grantdrill), `compose`, `contracts`, `arch-lint`, `model`, `safeguards` (checks, images, codegen-diff), `pr-base-guard`, `regression-link`.
- `core-frozen-diff` is not in the ruling's list and reads a pull request's base (the `tst07` step), so it is left out until it is required; adding it needs `merge_group.base_sha` there.
- The change gates already run everything off a pull request (`changed_gate.py`, `docs_only.py`), so on a merge group every heavy job runs; no job's own condition skips one (a test evaluates each `if`).
- `pr-base-guard` and `regression-link` pass on a merge group with a step of their own and run no other step: the guard fails closed unless the merge group's `base_ref` is `refs/heads/<default branch>`; regression-link prints a line (the pull request was checked as a pull request). `safeguards` reads `merge_group.base_sha .. head_sha` for the secret scan, the added-file-size check and the neutrality ratchet (`before` does not exist on that event); its PR-trace step waits for a pull request.
- Changed an existing test, narrowing it: `test_regression_link_workflow.py` asserted that the file has no `if:`; it now asserts that every `if:` is an event-name condition and none reads the action, so no pull request event is skipped.
- What the Founder does next (A2231): turn on the protection with the required checks, "Require merge queue" with merge commits, and one approval. Agents change none of those settings (AGENTS 11). The queue's behaviour on a real merge group is not observable until then: this PR proves the workflows' shape, and the first queued merge is the live check.
- Hand mutants (7), each caught: no trigger on `model`; the guard accepting any base; the guard's pull request step not gated; the range head not read from the merge group; the regression step running on a merge group; a job skipped on a merge group; a branch filter on `merge_group`.

### A2231 result in CI (26 Dec 2026)

- The two earlier heads of this change (`f705dbbd4` red, `865fd1374` green) started no workflow run at all: the pull request was `dirty` (a conflict with `main` in `safeguards.yml`'s step list), and GitHub starts no pull_request run on a conflicted pull request. Merging `main` in (`b9ca1c602`, one conflict, both sides' steps kept) fixed it. Lesson for the next agent: a head with no check-runs at all and `mergeable_state: dirty` is a conflict, not a queue.
- Green head `b9ca1c602`: 32 of 32 check-runs success, `core` aggregate included (safeguards run 51899270853; its `checks` job ran `test_merge_group_trigger.py`). The cancel job ran on that head and cancelled 0 runs (the two earlier heads had none to cancel), so an observed cancel of a superseded run is still not shown.
- Red `f705dbbd4`: it got no CI run of its own. Re-run locally in a clean checkout of that commit: `test_merge_group_trigger.py` fails 7 of 11 (3 errors, 4 failures). Posted on the pull request.
- Not observed: a real queued merge; it needs the repository's merge-queue setting, which agents do not change.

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

# Session 2026-12-28 · PLT-02 (C1, A2237: a new migration sorts after every migration on its base)

## Audit table (AGENTS section 3a)
| Item | What `main` already had | What was missing |
|---|---|---|
| A new migration number is above every migration on its base | `Migrate` sorts by name and accepts a gap (`platform/db/db.go:96`); no check of the order of a change's files | `tools/ci/check_migration_order.py`, its test, and a step in the `safeguards` job |
| The check runs on a merge group | `safeguards.yml` already has `merge_group` and the `merge_group.base_sha` range (A2231) | The new step uses the same range for a merge group |

Overlap (3b): `.github/workflows/safeguards.yml` is edited by other open pull requests; this change adds two steps before the existing "Added-file size check tests" step. `tools/ci/test_merge_group_trigger.py` changes one number (3 range steps become 4).

## Session summary
- What changed (PR links): noema#1977. A script that lists the migration files a change adds (against the merge base) and refuses any whose number is not above the highest on the base, a duplicate number among the new files, and a new `.sql` that `Migrate` would refuse by name. Wired into `safeguards` for a pull request (against the live tip of its base), a merge group (its base commit) and a push (the commit before).
- Why: A2237. A database that ran 0199 before a later-merged 0103 would apply them in a different order from a fresh one.
- Risks, and how they are contained: a legitimate change fails when `main` passes its number; the message names the file and the next free number. A stacked pull request is checked against its own base. A changed or removed merged file is not this check's rule (the checksum is).
- Tests added: `test_check_migration_order.py` (REQ-TST-005, REQ-DATA-001): 16 cases, including IO's 0103 against 0199, the same number, a number that main passed after the branch was cut, a duplicate, a bad name, a file removed on the base, and the wiring (merge group base, the live base ref).
- Regression cases added: none (a guard, not a fix).
- Debt entries: none. Conflicts raised: none.

## Checks done
- Red `66eff7686` (the test only; fails on import). Posted as "red not observed in CI: queue" if CI has not run it by the green.
- Hand mutants, each caught by the test: `<=` to `<`; diff against the base instead of the merge base; the duplicate check off; the diff filter changed; the pull-request base read from the event's sha instead of the live ref.
- `test_merge_group_trigger.py`, `test_docs_only.py`, `test_cancel_superseded.py`, `test_ci_capacity_gates.py`, `check_workflow_permissions.py`, `check_pins.py`, `check_no_admin_in_workflows.py` pass locally.
- Not observed: a real merge queue (the setting is the Founder's); the step in CI.

## Pre-work for the next agent
- Exact next step: SR reads (`.github`, `tools/ci`), then a Founder's approval. Renumber the open chains above 0229 (#1685, #1797, #1835, #1837, #1957, #1908) as their authors rebase; this check will fail them until they do.
- Open questions: whether to also refuse an edited or removed merged file (proposed, not built).
- Files to read first: `tools/ci/check_migration_order.py`.
- Do not touch: other pull requests' migration numbers (A771).

# Session 2026-12-27 15:10 UTC · PLT-02 (C1, the core test shards rebalanced; the Architect's order of 27 Dec 2026 to IL, taken by C1 because the CI-capacity change is C1's since A2208)

## Session summary
- What changed: `tools/ci/go_shard_weights.json` holds the measured seconds of 201 packages (it held 22 from 12 Nov); `tools/ci/go_shards.py` prints each shard's packages longest first; `tools/ci/test_go_shards.py` replays the plan against `tools/ci/testdata/go_shard_measured.json`. The 20 minute limit, the shard count and everything else are unchanged.
- Why: shard 0 of `tests` took 16 m 47 s on main (882 s of test step), shard 1 7 m 21 s, shard 2 10 m 55 s. Most packages added since 12 Nov were not in the weights file and counted 2 s, so `cmd/core` (404 s) and `platform/db` (307 s) were placed as if they were instant: the sums of seconds the shards held were 1611, 955 and 1708. Go also starts the packages of one command in the order they are listed, and the list was by name, so `platform/db` started at about +577 s and was the last to finish.
- Measured (three main runs, 27 Dec: 52106462506, 52069869796, 52058111110): per-package seconds were stable between runs (`cmd/core` 405/420/311, `platform/db` 307/315/276, `execution/ledger` 238/265/231).
- Predicted from those numbers, replaying the shard in its printed order with three packages at a time (the rate shards 1 and 2 ran at on main: 324 s predicted for 345 s observed, 589 for 565): shard sums 1365, 1356 and 1345 s, and 456, 452 and 449 s of test step, against 674, 324 and 589 predicted for the plan that ran. With two packages at a time, which is what the shard that held `cmd/core` and `platform/db` behaved like (870 s predicted for 882 s observed), the three shards would take about 680 s, so the test step may be 8 to 11 minutes and the job about 10 to 13 minutes. That is a prediction. What counts is the `tests (n)` durations of this pull request's own run and of the first run on main after it merges; both are read and posted before this is called done.
- Risks, and how they are contained: a stale weight changes the balance, never the coverage (every package stays in exactly one shard; the tests prove it). The order of the list changes when a package starts, not whether it runs. `-timeout 20m` is untouched, so a package that hangs is still found at the same time.
- Tests added: `TheBusiestShardOnMain` (4 tests) in `tools/ci/test_go_shards.py`; the existing balance tests pass on the new weights.
- Debt: the weights are measured by hand from a run on main. A refresh is a manual step (the weights file says how); a job that rewrites them from a run would be a new tool and is not proposed here.

## Pre-work for the next agent
- Exact next step: read the `tests (n)` job durations of this pull request's head and of the first run on main after the merge; if a shard is over about 12 minutes, refresh the two files from that run.
- Open questions (owner): none.
- Files to read first: `tools/ci/go_shards.py`, `tools/ci/test_go_shards.py`.
- Do not touch: `core.yml`'s `-timeout 20m`.

# Session 2026-12-28 · PLT-02 · review sweep on noema#1951 (IO sub-agent)

| finding | reviewer, head | state | resolution |
|---|---|---|---|
| `contracts` and `core-frozen-diff` fail: `test_gwsyn_pack.InNoTenantsPackSet.test_no_deployment_service_manifest_or_tenant_pack_names_it`; the weights file and the measured fixture name the bench pack's connector package (A964) | SR, `0324a0399`, jobs 161204292028 and 161188238486 | fixed | both entries removed from `tools/ci/go_shard_weights.json` and `tools/ci/testdata/go_shard_measured.json`; the package counts the 2 s fallback. The guard passes locally (`python3 -m unittest packs.tests.test_gwsyn_pack`) |
| `tests (2)` fails: `TestNoFileOutsideTheCoreNamesTheQualificationKeySettings` (`boundary_test.go:139`, A1024); the same two files name `execution/connector/qualsig` | SR, `0324a0399`, job 161207178912 | fixed | `qualsig`, `qualsig/sign` and `qualsig/internal/ring` removed from both files; `mayNameQualificationKeys` is not touched. The test passes locally |
| Re-measure after the fix | SR | OPEN | what counts is the `tests (n)` durations of the final head and of main after merge |
| Duplicate of #1948 | SR | OPEN | Founder/Architect: merge one |
| A1737: red `92fa0159f` has a local result only | SR | open | local result is in the PR comment of 27 Dec; the red run was not observed in CI |

The red for the two fixed findings is the existing guards failing at `0324a0399` in CI; they were also run here before the change (both failed) and after (both pass). No new test was needed: the guards are the tests.

# Session 2026-12-29 · PLT-02 (C1, noema#1977: main merged, the ledger harness port race)

## Session summary
- What changed (PR links): https://github.com/Noemai-org/noema/pull/1977. Merged `main` into the branch (conflict only in this file: both sides added a session section, both kept). The red of the first head was `core/gwsyn` `TestHandMutantsOfAConnectorAreFailedByTheSuite`: `ledgerharness: the ledger stopped at start … listen tcp 127.0.0.1:33335: bind: address already in use`. Cause: `freeAddr` picks a port, closes it, and the ledger binds it later; another process of the job can take it between. Fix in `services/core/adapters/gwsyn/ledger_stack_test.go`: a start that meets a taken port picks new ports and starts again (five attempts); each health check is bounded (2 s), because a holder that accepts and never answers made the start wait for ever; an answer from the other holder after the ledger stopped is not taken as the ledger's.
- Why: the red was the harness, not the migration-order check.
- Risks, and how they are contained: test-support code only (`package gwsyn_test`); nothing in the core imports it. A real startup failure other than a taken port is still reported as before.
- Tests added: `TestTheLedgerStartsAgainOnNewPortsWhenAFreePortWasTakenBeforeItBound` (REQ-TST-001; AGENT-11). Red commit `a13b84af0` (locally: "the start did not return in 90 seconds"); green is the next commit.
- Hand mutants run, each caught by that test: one attempt only; no timeout on the health check.
- Regression cases added: the test above.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read every check at the head; the first red here was a port race, so a second `address already in use` elsewhere means another harness uses `freeAddr`.
- Files to read first: `services/core/adapters/gwsyn/ledger_stack_test.go`.
- Do not touch: other agents' branches (A771).
