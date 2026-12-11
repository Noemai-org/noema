# Session 2026-12-05 · TST-07 (CI side) · core-frozen-diff (IL)

## Session summary
- What changed (PR links): `tools/ci/core_frozen_diff.py` (a protected path: a Founder approves) with 10 behaviour tests; the workflow `core-frozen-diff.yml`; one step in `safeguards.yml`. Red first: commit `c209d638` holds the tests and no tool.
- Why: REQ-TST-011, INV-14, A850, A860: "the core is byte-identical across the portability test" (TST-07's done-when, due Tue 8 Dec). A pack-only change shows zero diff under `services/`.
- How it works: `snapshot` hashes the frozen roots (`services/` and `contracts/`: the name and the bytes of every file, caches and compiled files left out); the job then runs the packs (their tests, the pack checker, the conformance packs); `verify` fails (exit 1) and names every file added, changed or removed, and fails (exit 2) when the snapshot is missing or unreadable, never a pass. On a pull request `pack-only` also says whether the change touches `packs/`, `status/` and `docs/` only.
- Rehearsed here against `main`: the pack tests, the pack checker and the three conformance packs ran and the core stayed byte-identical (4026 files).
- Tests added (REQ-TST-011; INV-14): 10 in `tools/ci/test_core_frozen_diff.py`; 9 hand mutants of the tool killed (the cache skips, the file name in the digest, the changed-file report, the exit codes, the frozen roots, the pack-only rule).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: B adds the `tel` conformance run (REQ-TST-011's portability run) to the "Run the packs" step; it is B's pack and runs in CI only (plan §15.4 exception). TST-07 also needs ENV-23 and PCK-07 (the neutrality guards, noema PR for PCK-07), and "tel runs on the reference target" is ENV-21's and B's.
- Do not touch: the frozen roots list without a Founder's approval.

# Session 2026-12-10 00:55 WAT · TST-07 · A1053 scope (IL)

## Session summary
- What changed: `core_frozen_diff.py scope --base REF`: a change that adds or changes a pack (`packs/`) or a connector (the rooted `services/core/adapters/<target>/`) fails when it also touches `services/core` (the connector directory itself excepted), `services/model` or `contracts/schemas`. The job `core-frozen-diff.yml` runs it on a pull request, and builds the core binary twice (`go build -trimpath`, before and after the packs run) and compares them with `cmp`. 9 new tests (Scope, Workflow).
- Why: A1053 (DEC-2026-12-09-horizontal-neutrality): TST-07 proves the same binaries are byte-identical across the packs, and a pack or connector PR may not touch the core.
- Red `2cd938c9` was committed by mistake with 5,667 staged deletions from a checkout that had partly failed; `76016ef6` restores the tree (it differs from `cea16bdb` by the test file only). The deletions were on this branch for minutes; no CI result of `2cd938c9` counts.
- Not done: the packs in the tree are `fin`, `hc`, `ins`, `tel`; there is no `acct` pack, so "fin, acct and tel in one tenant" is shown for the conformance runs of the packs that exist (every `packs/conformance/*.json`, and `fin`'s validation), not in one running tenant. A tenant run needs the stack (G1) and an `acct` pack. The model service is Python source, not a binary: its byte-identity is the snapshot of `services/model`.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when an `acct` pack lands, add its conformance file under `packs/conformance/`; the loop picks it up. A tenant run of the three packs belongs to DEM-03.
- Do not touch: the frozen roots, `PROTECTED_PREFIXES` or `CONNECTOR_BASE` without a Founder's approval.

# Session 2026-12-10 WAT · TST-07 fin and acct in one tenant (A1053, A1095)

## Session summary
- What changed: `core-frozen-diff` validates `packs/acct_v1.json`, binds `fin` and `acct` to one tenant through the core's own `trust/packset.Resolve` (`tools/ci/tst07/`, run from a throwaway module), and compares the core binary of the pull request's base with this change's. Stacked on noema#1187; merges noema#1170's branch for the `acct` pack.
- Why: A1095 asks for TST-07 with `fin` and `acct` in one tenant.
- Does not show: a running core that serves both packs. `acct` has no manifest and the composition that loads a tenant's pack set is not built (`trust/packset` says so). No service, database or live stack. `tel` is not run.
- Tests added (REQ-TST-011, INV-14, INV-16): three in `tools/ci/test_core_frozen_diff.py`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when the pack-set composition exists, run the same two packs in a live stack; add `acct`'s manifest.

# Session 2026-12-11 · TST-07 (A1148, A1169)

## Session summary
- What changed (PR links): #1497. `packs/schemas/**` counts as a contract; an `_e2e` directory under adapters is a harness only if it holds `_test.go` files alone and nothing outside tests imports it; exemptions by PR number in `tools/ci/core_frozen_exemptions.json`, read from the base.
- Why: A1148 and A1169.
- Risks: an exemption reaches a PR only once the list is on that PR's base branch.
- Tests added: `tools/ci/test_core_frozen_diff.py`.

## Pre-work for the next agent
- Open questions (Architect): `adapters/outcome_e2e/` holds `doc.go` and `README.md`, so it does not qualify as a harness. #1185 has no exemption and changes a connector with the core.

# Session 2026-12-11 12:25 WAT · TST-07 (A1177)

## Session summary
- What changed (PR links): #1500. `packs/tests/` is not pack data; the scope diff is taken from the merge-base with the live base branch; #1185 is in the exemption list.
- Why: A1177. PRs failed for other people's merged work (#1185, #1489).
- Risks: the check is looser for pack tests and for #1185 only, each by ruling.
- Tests added: `PackTestsAreContractTests`, `TheLiveBase` (REQ-TST-011, INV-14).

## Pre-work for the next agent
- Exact next step: after #1500 merges, open PRs need a re-run to pick it up.
- Open questions (owner): none.

