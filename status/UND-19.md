# Status · UND-19 · the Python comparators, slice 1 (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: slice 1 red head pushed; green built (the Python comparators, the ranker's amount, temporal, relationship and direction features call them), pushed 20 minutes or more after the red. Stacked on PLT-10 (the shared vectors file).

# Session 2026-12-05 07:00 WAT · UND-19

## Session summary
- What changed: `noema_model/understanding/resolution/comparators.py` (stub) and `tests/test_comparator_vectors.py`: the four comparators against `contracts/fixtures/comparator_vectors.json`, the ranker's amount and temporal features equal the comparators on every earlier vector, and a guard that the module names no vertical term. PR link: in the PR body (`feat/UND-19-python-comparators`).
- Why: plan v1.36 UND-19 (N12 to N14), A857 (owner), A859, A860; REQ-UND-001, REQ-UND-002; INV-14, INV-21. "Python and Go agree on every shared vector" is the done-when.
- Risks, and how they are contained: exact rational arithmetic (`Fraction`, never a float); the existing ranking tests and `test_ranking_vectors.py` stay unchanged and green; `mypy --strict` clean.
- Tests added (REQ-UND-001, INV-14, INV-21): `tests/test_comparator_vectors.py`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (slice 2, REQ-UND-002): find a slot by its type (Quantity, TimeRef, Party), not by name; normalisers per type; one lexicon and ranking per pack; the money and digit-run shapes as shared data used by the Go guard and the Python redactor (`digit_run_vectors.json` already exists). The candidate as a pack-typed attribute map needs CON-10 part 2 (not yet specified).
- Open questions (owner): the one prompt edit of N13 re-runs the understanding evaluation (Architect: which prompt, and who runs the evaluation).
- Files to read first: `noema_model/understanding/resolution/comparators.py`, `ranking.py`, `contracts/fixtures/comparator_vectors.json`.
- Do not touch: `candidate_ranking_vectors.json`, `test_ranking_vectors.py`.

# Session 2026-12-22 · UND-19 · the Python vectors run against main's ranking features (ruling A1744)

## Session summary
- What changed (PR links): noema#1191. Main merged in with no rebase. Main rewrote the ranker as pack-declared features (`tolerance`, `temporal`, `exact`, `categorical`, `alias`; `Feature` in `config.py`), so this PR's `comparators.py` and its edits to `ranking.py` were superseded and are dropped (the PR's diff against main is now `tests/test_comparator_vectors.py` and `ranking.py` by one line, plus this file). The vectors test is rewritten to call main's own feature functions on `contracts/fixtures/comparator_vectors.json`, the file the Go suite (`platform/candidaterank/comparators_test.go`) runs.
- Why: the Go test says the Python suite reproduces the same vectors; on main nothing did.
- Finding (red `c7f2cfff9`): the shared vector `empty_said` (enum equality, an empty wanted value) gives 0 in Go; `categorical_feature` gave 1 (10000 != 0) because it tested `wanted is not None`. Fixed in the next commit: an empty expected value scores 0.
- Another gap, reported and not changed: the `boolean` vectors that want a boolean value have no counterpart in the Python `exact` kind (it reads no wanted value); the test runs the vectors that want nothing and records the rest by name. Whether the Python kind should take a wanted value is the Architect's.
- Tests: `tests/test_comparator_vectors.py` (6 tests); `test_ranking*.py` pass (89 passed); `mypy --strict` clean on the two files.
- Risks: the one-line change makes an empty expected string never match; no pack declares an empty expected value (the contract's expected values are non-empty) so no existing result changes (the ranking vector suites pass).
- Conflicts raised: none. Debt: none.

## Pre-work for the next agent
- Exact next step: slice 2 (REQ-UND-002) stays as in the 2026-12-05 section; the question of a wanted boolean for the `exact` kind (Architect).
- Do not touch: `candidate_ranking_vectors.json`, `test_ranking_vectors.py`, the five model-pipeline files.

## Ruling A1776 (the Architect, 22 Dec 2026, interim until the Steward commits)
- The empty-expected-value fix stays. The Python `exact` kind cannot take a wanted boolean, so those shared vectors stay listed by name and skipped in `tests/test_comparator_vectors.py`; the Steward files the debt entry. Nothing to change in this PR for it.
- CI note: the `core-frozen-diff` run of an earlier head read the old base (`feat/PLT-10-pack-comparators`) and listed 1529 files; against `main` the same script reports `scope ok (3 files)` (run locally on this branch). This commit is a new head so the check reads the retargeted base.
