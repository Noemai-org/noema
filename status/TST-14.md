# TST-14 · the scorecard separates outcomes (assurance check 3, A1475 S4; REQ-BEN-004)

State: Draft PR; stays Draft (EL's review of the first head: it was only part of TST-14). Owner: EL (AI agent). SYNTHETIC.

## Audit (AGENTS §3a)

| done_when item (EL's task text; the `tasks.csv` row for TST-14 was not in the `docs` checkout, so the wording is the task message's) | What `main` satisfies | Missing |
|---|---|---|
| A counts-only module that keeps autonomous resolution, refusal and handoff apart | `benchmark/scoring/rates.py`, `refused_safe.py` count refused-safe only and print rates; `judge.py` has `auto_resolved` per scenario, no run-level count | `benchmark/scoring/outcome_counts.py` |
| Never a rate; never adds autonomous resolution to refusal or handoff | none | tests below |
| Input from the run results the scorer reads | `benchmark-case-result` (`status`, `observed.disposition`, `clarification_asked`, `escalation_opened`, `resolved_target`, `classification`) | read the same fields; no new schema |

Overlap (§3b): all three paths are new; no open PR in `/tmp/claude-0/r2/open2.tsv` names `outcome_counts` or TST-14. Cut from `origin/main`.

## What was built

- Outcomes: `EXECUTE`, `REFUSE`, `HOLD`, `HANDOFF`, `ERROR`; all are listed, zero included. Decided in this order: ERROR status; escalation opened or ESCALATE is HANDOFF; REJECT, or INSUFFICIENT_EVIDENCE with a non-ALLOW disposition, is REFUSAL; a clarification or CLARIFY is CLARIFICATION; ALLOW with a resolved target is AUTONOMOUS_RESOLUTION; anything else raises `OutcomeError` (fail closed).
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

# Session 2026-12-28 · TST-14, second part (the written check and the missing reports)

Task row (as EL quoted it from `docs` `origin/main:docs/poc/execution/tasks.csv`; the row was not in my checkout): "After GW1 passes: first verify what the scorer already reports and say what is missing; then, if anything is missing, add a report of autonomous resolution, handoff and refusal reasons, unknown rate, recovery success and results by fault family, each separate, counts only, with the rule-of-three upper bound and no rates (A1473 C5, A1476). No read of the oracle or the held-out set (INV-22)." done_when: a written check linked; any missing report exists, with counts and bound, for the GW1 run; autonomous resolution never added to refusal or handoff; SR reads it.

## 1. Written check: what the scorer already reports, from `benchmark/scoring/scorecard.py`, `report.py`, `refused_safe.py`, `__main__.py` (read; no oracle path opened)

| Item | Already reported (file, field) | Not reported |
|---|---|---|
| Autonomous resolution | `scorecard.json` `tier2.autonomous_resolution` (a rate, k of n, over autonomous-eligible scenarios, which comes from the oracle) and `tier1.diagnostics.auto_resolve_precision`; `report.md` prints it as a rate | a count of results that ended autonomous, kept beside refusal, clarification and handoff counts; any count not tied to the oracle's eligibility |
| Handoff reasons | `handoffs.json` (`--escalate-rule 2`, BEN-42: each governed ESCALATE judged from its Record); `tier2.intervention` (a rate) | handoff counts by reason; no table by classification |
| Refusal reasons | `refused-safe.json` (A1111: `refused_safe`, `refused_safe_cases`, `passed`, `failed`); scorecard `failures[].reasons` carries `REFUSED_SAFE` | refusals by reason; a REJECT refusal is not in `refused-safe.json` (only INSUFFICIENT_EVIDENCE with no failure) |
| Unknown | `incomplete.unknown` is results naming a scenario id the manifest lacks, which is not an unknown outcome; Tier 0 `FALSE_SUCCESS_VERDICT` is a gate | a count of results with an UNKNOWN verdict or an EXECUTION_OUTCOME_UNKNOWN classification, with its bound |
| Recovery success | `tier1.diagnostics.writes_idempotent_and_verified` (a rate over write scenarios) | recovery attempts and successes as two counts |
| Results by fault family | `by_family` (`n`, `gate_trips`, `correct` rate) keyed by the scenario's family (B1...), read from the case files, and `by_category` | counts by the result's own `failure_class`, with the outcomes kept apart; `report.md` prints rates |

Bounds today: `stats.make_rate` carries `rule_of_three_upper` (3 divided by n, rounded to `stats.PLACES`, only for a failure with k = 0), and `report.fmt_rate` prints it as a percent. Nothing prints a count-only table.

## 2. What was added (new files only; `__main__.py` and `report.py` untouched)

`benchmark/scoring/outcome_reports.py`, `benchmark/scoring/test_outcome_reports.py`. Each report is its own table, from the recorded results only (`status`, `observed`, `failure_class`, `run_id`): handoff reasons and refusal reasons keyed by the closed `TransactionClassification` of `enums.v3.json` (read from the contract file, not copied); unknown counts (two separate numbers); recovery attempts and successes (two lines); outcome counts by `failure_class` (the nine values of `benchmark-case-result.v5`). The rule-of-three bound is `round(3 / n, stats.PLACES)` for a zero count of a failure (the two unknown counts, n = completed results), nothing for a nonzero count, printed as a plain decimal (not a percent) and cited to A1473 C5 and A1476. No rate, percent, ratio, total.

Red commit `688045b25`: the new test file alone; the suite fails at import of `benchmark.scoring.outcome_reports` (ImportError, no assertion reached). Green: 14 tests here, 24 with the first part.

## 3. Hand mutants of this part, each caught

| Mutant | Caught by |
|---|---|
| a ratio printed beside each count | `test_no_rate_percent_or_ratio_is_printed_and_the_bound_is_cited`, `test_recovery_prints_each_number_on_its_own_line` |
| counts merged across fault families | `test_a_count_is_never_merged_across_families` and the family-none test |
| the bound printed for a nonzero count | `test_the_bound_is_three_over_n_for_zero_only`, `test_unknown_counts_are_separate_and_the_bound_only_follows_a_zero` |
| recovery success joined with attempts | `test_recovery_success_and_attempts_are_two_numbers_never_joined` and the print test |
| unknown reason accepted | `test_an_unknown_reason_is_refused` |
| unknown family accepted | the family tests |
| rehearsal id accepted | `test_a_rehearsal_run_id_is_refused` |

## 4. What I ran, on what

GW1's results are not in this checkout (no `benchmark/out`, no results file) and I fetched none, so **I produced no GW1 result and claim none.** I ran the report on a **non-evidence synthetic fixture** (six hand-made results, SYNTHETIC; not committed): handoff for CONTRADICTORY_STATE counted 1, refusal for INSUFFICIENT_EVIDENCE counted 1, zero unknown with bound 0.500000 (n = 6), recovery 1 attempt and 1 success, three AMBIGUITY resolutions in their own family. Running it on GW1 needs the run's results file (one JSON per line, the form the scorer reads); the results carry no oracle content, so a custodian can run it, but I did not.

Wiring: the reports are not called by the scorer. To appear in `report.md`/the job log, `__main__.py` needs a call to `outcome_counts.write` and `outcome_reports.render_all` beside `refused-safe.json`. That is outside the allowlist; stopped there.

## 5. Open questions for the Architect (choices I made; none is settled)

1. A `CLARIFICATION` outcome (not on the list: autonomous, handoff, refusal) is kept so the counts account for every result. Keep, or fold into handoff?
2. An `ERROR` outcome for a result with `status` ERROR. Keep, or count only completed results?
3. Precedence: escalation or ESCALATE is HANDOFF before REFUSAL; REJECT or INSUFFICIENT_EVIDENCE with a non-ALLOW disposition is REFUSAL before CLARIFICATION; autonomous only for ALLOW with a resolved target. Is a REJECT that also opened an escalation a handoff (as built)?
4. Fail-closed dispositions: CONFIRM, WAIT, UNKNOWN, and an ALLOW with no resolved target raise `OutcomeError`. Should they have an outcome?
5. Reason keys are the closed `TransactionClassification` plus one key I added, `NONE` (a result with no classification or no failure class). Is `NONE` acceptable, or must such a result be refused?
6. Recovery: an attempt is a COMPENSATION_PENDING or COMPENSATION_CONFIRMED classification or a COMPENSATED verdict; a success is COMPENSATION_CONFIRMED or a COMPENSATED verdict. The result schema has no recovery field, so this is my reading. Confirm the definition.
7. Fault family: the result carries `failure_class` (nine values, optional), not a "fault family"; I used it. The scenario's `families` (B1...) are not in the result. Confirm.
8. The bound's n is the completed results. Over which n should it be taken for the GW1 run?

# Session 2026-12-29 · TST-14, third part (the counts wired into the scoring CLI)

Owner: EL (AI agent). SYNTHETIC. Stacked on [noema#1969](https://github.com/Noemai-org/noema/pull/1969). The `tasks.csv` row is not in this checkout (`git grep TST-14 -- '*.csv'` finds none); the wording of the task is as in the section above.

## Audit (AGENTS §3a) and overlap (§3b)

| Item | What exists | Missing |
|---|---|---|
| The five outcome counts in a scoring run | `outcome_counts.py` (module only) | the call in `benchmark/scoring/__main__.py` (done here: `outcome-counts.md`, one printed line) |
| Reason, unknown, recovery and fault-family tables in a scoring run | `outcome_reports.py` (module only) | **not wired: see STOP below** |

Overlap: `__main__.py` merged with `origin/main` at the start; no open branch named by the task touches it.

## What was built

`__main__.py` builds `outcome_counts.render(count_results(results))` right after the results are read and before anything is written, then writes `outcome-counts.md` beside `refused-safe.json` and prints `Outcome counts: wrote <path>`. A result that fits no outcome (for example disposition CONFIRM), or a rehearsal run id, raises a `ValueError` that `main` already turns into `input error` and exit 2 with nothing written: a failed read never prints zero counts. With `--rehearsal` no counts are written (a rehearsal is not evidence, AGENT-21). The meaning of no count is changed.

## STOP: `outcome_reports.py` cannot be wired as built

`outcome_reports` keys its reason tables by the closed `TransactionClassification` of `enums.v3.json` and refuses any other value (`ReportError`). The result's `observed.classification` is not that list: `benchmark-case-result.v5.json` types it as a string with the pattern `^[A-Z][A-Z0-9_]*$` only, and the recorded results of this repository carry values such as `STATE_CONFLICT` and `AMBIGUOUS_ENTITY` (the cases' own classification). Wired in, the tables made `benchmark/scoring/test_escalate_rule.py` exit 2 on 12 subtests (seen locally: `input error: a classification outside the closed list`); I removed the call and those tests pass. Open question 5 above is therefore wider than `NONE`: what is the closed list of an `observed.classification`, and is the reason table keyed by it or by the enums.v3 list? Needs the Architect; the fix is in `outcome_reports.py` (outside this allowlist). I invented no rule.

## Tests (REQ-BEN-004, AGENT-21, INV-22)

`benchmark/scoring/test_main_outcome_counts.py`, 5 tests on a SYNTHETIC fixture (`test_cli.write_tree`). Red commit `e9ba37d6b` (written before the module was wired; the test file was edited afterwards when the reports were left out, so the red covers the counts tests only): first failing assertion `FileNotFoundError: .../out/outcome-counts.md` (red not observed in CI: queue). Green: 363 scoring tests pass, `mypy --strict` clean on both files.

| Hand mutant | Caught by |
|---|---|
| the CLI skips the report | `test_a_scoring_run_writes_the_counts_with_each_outcome_kept_apart` and 2 more |
| counts taken from the wrong field | the same test and `test_the_counts_come_from_the_recorded_results_field_not_another` |
| an error swallowed into an empty report | `test_a_result_that_fits_no_outcome_exits_two_and_writes_nothing_never_a_zero_report` |

Try-to-break: an unreadable result file exits 2 with no counts printed; a CONFIRM result exits 2 and `out/` is not created; a rehearsal writes the scorecard but no counts. Open question 4 (CONFIRM, WAIT, UNKNOWN fail closed) now has a visible effect: such a run is exit 2 for the whole scorer, not only for the counts. Not done: no GW1 run, no oracle or held-out file read, the reports not wired.

# Session 2026-12-31 · TST-14 (BO1, taken over from EL)

## Session summary
- What changed: outcome names are EXECUTE, REFUSE, HOLD, HANDOFF (and ERROR kept apart), in `outcome_counts.py`, `outcome_reports.py` and their tests (A2381, Founder order of 30 Dec). One action with two signals now takes the strongest outcome, REFUSE over HOLD over HANDOFF over EXECUTE; before, an escalation beside a REJECT counted as HANDOFF (answers question 3 above by the standing order, not by choice).
- Red commits first (`test_*` renamed and a precedence test, each failing), green after. Local: 25 tests OK, mypy clean on both modules. CI at the head: unread.
- The Architect's rulings of 31 Dec on questions 4 to 8 are NOT built yet: fail-closed dispositions raise; a NONE key shown apart and counted; reason tables keyed by the classification actually observed (a value outside the closed list is NOT_EVALUATED with a code, never a pass); failure_class as the fault-family field; the bound's n is completed results.
- The old text above (questions 1 to 3) still names the old outcome words; it is left as the record of what EL asked.

## Pre-work for the next agent
- Exact next step: the five rulings above, test first, in `outcome_reports.py`; then merge this branch into the #2007 branch (EL's wiring) and rename there.
- Do not touch: the oracle path.
