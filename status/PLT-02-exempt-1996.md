# Session 2026-12-31 · PLT-02 (IO, exemption entry for noema#1996)

## Session summary
- What changed: one entry (`1996`) in `tools/ci/core_frozen_exemptions.json`, and the committed-list test names it. Ruling: the Architect's ruling of 31 Dec 2026 (number assigned by the Steward), same class as A1785 and A2127. Never A2384.
- Why: [noema#1996](https://github.com/Noemai-org/noema/pull/1996) edits `services/core/adapters/gwsyn/ledger_stack_test.go`, counted as a connector (A1169), together with core files. The split was tried first: that test uses the new `internal/testport` helper, so it cannot compile in a pull request without it.
- Merge order: the Founder merges this exemption first, because the table is read from the base branch.
- Tests: `test_the_committed_list_is_...` (red commit first, then green).

## Pre-work for the next agent
- Exact next step: SR reads `tools/ci/`; after merge, [noema#1996](https://github.com/Noemai-org/noema/pull/1996) merges main in and its `core-frozen-diff` is re-read.
- Do not touch: the other entries.
