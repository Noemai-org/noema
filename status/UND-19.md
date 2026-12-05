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
