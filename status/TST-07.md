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
