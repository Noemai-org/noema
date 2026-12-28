# TST-14 · the scorecard separates outcomes (assurance check 3, A1475 S4; REQ-BEN-004)

State: In review (draft PR). Owner: EL (AI agent). SYNTHETIC.

## Audit (AGENTS §3a)

| done_when item (EL's task text; the `tasks.csv` row for TST-14 was not in the `docs` checkout, so the wording is the task message's) | What `main` satisfies | Missing |
|---|---|---|
| A counts-only module that keeps autonomous resolution, refusal and handoff apart | `benchmark/scoring/rates.py`, `refused_safe.py` count refused-safe only and print rates; `judge.py` has `auto_resolved` per scenario, no run-level count | `benchmark/scoring/outcome_counts.py` |
| Never a rate; never adds autonomous resolution to refusal or handoff | none | tests below |
| Input from the run results the scorer reads | `benchmark-case-result` (`status`, `observed.disposition`, `clarification_asked`, `escalation_opened`, `resolved_target`, `classification`) | read the same fields; no new schema |

Overlap (§3b): all three paths are new; no open PR in `/tmp/claude-0/r2/open2.tsv` names `outcome_counts` or TST-14. Cut from `origin/main`.

## What was built

- Outcomes: `AUTONOMOUS_RESOLUTION`, `CLARIFICATION`, `REFUSAL`, `HANDOFF`, `ERROR`; all are listed, zero included. Decided in this order: ERROR status; escalation opened or ESCALATE is HANDOFF; REJECT, or INSUFFICIENT_EVIDENCE with a non-ALLOW disposition, is REFUSAL; a clarification or CLARIFY is CLARIFICATION; ALLOW with a resolved target is AUTONOMOUS_RESOLUTION; anything else raises `OutcomeError` (fail closed).
- Refuses a rehearsal run id (`benchmark.rehearsal.label.refuse`, as `benchmark/scoring/__main__.py` does) and any path naming `benchmark-heldout` or an oracle. Reads no oracle.
- Not wired into `__main__.py`: that is outside the allowlist.

## Tests (REQ-BEN-004, INV-22, AGENT-21)

Red commit `58da023af`: the test file alone; first failure `ModuleNotFoundError`/ImportError on `benchmark.scoring.outcome_counts` (the module did not exist, so the suite fails at import). Green: 10 tests.

## Attack on my own work

Hand mutants, each caught by a test (run locally):

| Mutant | Caught by |
|---|---|
| handoff returned as refusal | `test_autonomous_resolution_is_never_added_to_refusal_or_handoff` and 2 more |
| a ratio printed beside each count | `test_no_rate_is_printed`, `test_every_outcome_appears_even_at_zero_count` |
| unknown label accepted | `test_an_unknown_outcome_label_is_refused` |
| zero rows dropped | `test_every_outcome_appears_even_at_zero_count` and 2 more |
| rehearsal id accepted | `test_a_rehearsal_run_id_is_refused_as_evidence` |
| held-out/oracle path check removed | `test_it_reads_no_oracle_and_refuses_a_held_out_path` |
| refusal and handoff also added into autonomous | the first test and `test_it_reads_a_results_file_and_writes_the_counts` |

Try-to-break: a result with `observed` missing, an empty `observed`, an ALLOW with no target, a CONFIRM disposition and a lower-case label all raise rather than land in a bucket; a mixed-case `Rehearsal-` id is refused; a bad JSON line raises without echoing its text (A1310).

## Open points for the owner

- CONFIRM, WAIT and UNKNOWN dispositions have no outcome here and are refused; the judge does not score them either. If a run can end in them, the founder or architect names the outcome.
- Wiring the counts into `report.md` or the CLI is a separate change (`__main__.py`, `report.py` are outside this allowlist).

## Pre-work for the next agent

- Exact next step: wire `outcome_counts.write` beside `refused-safe.json` in `benchmark/scoring/__main__.py`.
- Do not touch: `benchmark/oracle_client/`, anything held-out.
