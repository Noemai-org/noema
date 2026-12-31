# Session 2026-12-31 · CI-02 (IO, migration duplicates)

## Session summary
- What changed: `tools/ci/check_migration_order.py` also fails when the head's migration directory holds one number twice, except the two pairs main already has (0230 and 0232), each exactly twice. A number a per-file rule already named is not reported again.
- Why: the Architect's rulings of 31 Dec 2026, item 8 (the files stay; the check names the two known pairs as the only exceptions).
- Risks: a merge group's base holds queued pull requests, so a duplicate made by two queued pull requests is seen at the merge result, which is the intent.
- Tests added (REQ-DATA-001, REQ-TST-005, INV-11): `test_a_duplicate_number_in_the_head_tree_is_refused_even_when_the_base_passed_it`, `test_the_two_known_pairs_are_the_only_exceptions` (red commit first: 2 failures, then green: 18 pass).
- Hand mutant: removing 230 or 232 from `KNOWN_PAIRS` makes the check fail on main itself; widening the exception to three files fails the second test.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads `tools/ci/` (Tier 1 path).
- Do not touch: the files of the two known pairs.
