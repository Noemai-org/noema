# BEN-33 status

State: In progress (red authored, green pushed; the seven cases stay red until TRU-15, EXE-11, EXE-12 and the runner's event drivers land).

# Session 2026-12-02 · BEN-33

## Session summary
- What changed (PR links): generator 1.4.0 adds BEN-AUTH-0901..0905, BEN-POL-0901, BEN-HOST-0901 (`benchmark/generator/lib_n13.py`); `n13_line` in `benchmark/scoring/report.py`; committed copies regenerated (journeys, g2 families, g1 inputs); pins moved from 320 to 327 cases. Change record: `benchmark/generator/README.md`, 1.4.0.
- Why: A819, A829 (N13 adoption item).
- Risks, and how they are contained: every earlier case changes only in `generator.version`; `test_n13` pins the digest of the 320 earlier cases without that field. Expectations are INFERRED.
- Tests added (REQ, INV, US or EC IDs): `benchmark.generator.test_n13`, `benchmark.scoring.test_n13_line` (REQ-BEN-001, INV-03, INV-17, INV-01, EC-U04, EC-X07, EC-X09, EC-S11).
- Regression cases added: the seven N13 cases.
- Debt entries: none.
- Conflicts raised: none. The family enum and the category enum are closed contract enums, so no N13 tag; found by id.

## Pre-work for the next agent
- Exact next step: when TRU-15, EXE-11, EXE-12 land, add the runner drivers for `principal`, `approval`, `brake`, `agent_action`, `payload`, `model` events; case 6 uses IL's bench-only principal-scoped brake helper.
- Open questions (owner): Architect to confirm the INFERRED expectations; whether the contract should gain an N13 family tag (Tier 1, change request).
- Files to read first: `benchmark/generator/lib_n13.py`, `benchmark/generator/test_n13.py`.
- Do not touch: the 320 earlier cases.

# Session 2026-12-05 · BEN-33 · report wording

## Session summary
- The N13 line no longer counts an unevaluated case as a zero: with none evaluated it reads `0 of 0 evaluated; 7 red by design`, with no bound. A gate trip always counts. 3 new tests, seen failing first.

