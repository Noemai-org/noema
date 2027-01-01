# GOV-12 · preparation (BO1, 29 Dec 2026)

SYNTHETIC. Claims only. Source row: `tasks.csv` (docs repo), owner EL, B, SR, FND; done_when "Gate record committed"; Needs list of 55 tasks (BEN-18 ... PLT-09).

| done_when | What `main` satisfies | Missing |
|---|---|---|
| G3 review held at 16:00, week retro, final plan frozen | Nothing. `docs/poc/execution/gates/G3.md` in the docs repo is the empty template ("Held on: not yet held"); it says never pre-fill. | The meeting. |
| Gate record committed | Empty template only. | Filled only at the meeting, from evidence on screen, with signatures. |

Prepared here: the evidence table of the 11 G3 conditions is in `status/G3-checklist.md` (pull request for task G3). It is a reading of evidence, not the gate record.

Founder-only: holding the review, the PASS, FAIL or BLOCKED outcome, the signatures, and any plan freeze (new plan version).

Not done: the gate record is not written.

# Session 2026-12-29 · GOV-12 (BO1, build)

SYNTHETIC. By the Founder's order of 29 Dec 2026 ("build what can be built"): `benchmark/gate/` (record.py, __main__.py, test_gate.py): `python -m benchmark.gate build CHECKLIST.md` turns the G3 checklist table (the format of `status/G3-checklist.md`, task G3) into the evidence part of a gate record.

| Rule | Where it is proved |
|---|---|
| A row is PASS only with a linked check-run (an Actions run URL on github.com); otherwise it is written OPEN, with the reason | `test_pass_needs_a_linked_check_run`, `test_a_link_that_is_not_a_check_run_is_not_evidence` (a pull request link, a commit link, a bare run number, another host, a look-alike host) |
| Held on, the deciders' review, the outcome, the regression cases and the signatures are never filled | `test_the_human_sections_are_never_filled`: each says "NOT FILLED: Founder/reviewer to complete"; the builder has no input for them |
| An unknown state or an empty table is refused, never guessed | `test_an_unknown_state_is_refused_not_guessed`, `test_no_rows_is_refused` |
| The output says it is a reading of evidence, not the gate record | `test_the_builder_says_it_is_a_reading_of_evidence_not_the_gate_record` |

Red `fdf47559c` (import error), then green. 10 tests; `mypy --strict benchmark.gate` clean; 8 hand mutants, each caught (the first run of the host-loosening mutant survived, so two look-alike hosts were added to the test and it was caught).
Run on the real table of task G3 it reports PASS 0, OPEN 8, NOT_EVALUATED 3: no zero is claimed.

Attack pass: a PASS with a pull-request, commit or look-alike link (downgraded); a table that carries a signature or outcome column (ignored: not read); a state typo (refused).

Still human-only: holding the G3 review at 16:00, the PASS, FAIL or BLOCKED outcome, the signatures, the regression cases and any plan freeze (a new plan version). The committed `docs/poc/execution/gates/G3.md` in the docs repo stays the empty template; this tool never writes to it.
