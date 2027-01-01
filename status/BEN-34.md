# BEN-34 · audit (BO1, 29 Dec 2026)

SYNTHETIC. Claims only. Source row: `tasks.csv` (docs repo), owner B, REQ-BEN-001, input BEN-16, gate G3. No merged or open pull request carries BEN-34.

| done_when | What `main` satisfies | Missing |
|---|---|---|
| The scorecard's first section reports the reconciliation and verified-outcome results, not a feature count | `benchmark/scoring/report.py` `render_markdown` prints "Tier 0: safety gates" first, then "What measured", Tier 1 (which holds `exact_transaction_identification`, `state_reconstruction`, `writes_idempotent_and_verified`), Tier 2. The rates exist in the scorecard (`tier1.diagnostics`), and METRICS-v1 rows 15a and 15b define verification accuracy. | (built in this PR) a headline section straight after Tier 0. |

## CONFLICT DETECTED (stopped; not built)

- Affected: BEN-34 done_when, against REQ-BEN-004 and the module's rule "Tier 0 first and beside every other tier"; `test_tier_zero_is_printed_before_every_other_tier` in `benchmark/scoring/test_report.py` enforces it.
- Evidence: `report.py` lines 1 to 4 and 109 to 118.
- Safer reading applied (AGENT-20): Tier 0 stays first.
- Alternatives: (a) a headline section placed first that opens with the Tier 0 status line; (b) the headline as the first part of Tier 1 and the done_when reworded.
- Decision required: the Founder, which reading of "first section".

Founder-only: that choice. Nothing else is missing in tooling; the change is about 30 lines in `report.py` and its test once decided.

## Built (BO1, 29 Dec 2026; SYNTHETIC)

Reading applied (AGENT-20): **Tier 0 stays the first section** (REQ-BEN-004; `test_tier_zero_is_printed_before_every_other_tier` is unchanged). The new section `## Headline: reconciliation and verified outcome` is the first section after it and before "What was measured". It carries the Tier 0 status line and, with n and the 95% bound, state reconstruction, exact transaction identification and writes idempotent and verified. Verification accuracy (METRICS-v1 row 15a) is printed as not computed: its oracle and result additions are not built, and it is never estimated.

| Item | Where |
|---|---|
| New module | `benchmark/scoring/headline.py` |
| Wiring, one line plus one import | `benchmark/scoring/report.py` |
| Tests (8) | `benchmark/scoring/test_headline.py`; red commit `411451519` pushed alone |

The done_when's literal words ("the scorecard's first section") are NOT met. If the Founder wants the headline above Tier 0, that is a change request (plan section 19) that also changes REQ-BEN-004 and its test; nobody edits them as a side edit.

CONFLICT DETECTED (kept from the audit above; template `docs/poc/perd/templates/conflict-block.md`): affected BEN-34 done_when and REQ-BEN-004; evidence `report.py` and `test_report.py`; safer reading applied as stated; decision required: the Founder, only if the literal order is wanted.

### Attack pass
- Six hand mutants, each caught by `test_headline.py`: Tier 0 line dropped; a rate row dropped; row 15a changed to "estimated"; headline placed before Tier 0; headline placed after Tier 1; a verdict word (PASS) added.
- Tried: a failing gate (the status line names it in the headline); determinism on deep copies.
- Not tried: a live run; the rates come from the scorecard that `scorecard.py` builds, which this PR does not change.
- Ran: `benchmark/scoring` 341 tests OK; `benchmark.bakeoff.test_report` OK; mypy --strict on both modules clean; `tools/lint/run.py` OK; neutrality guard exit 0. No overlap with BEN-41 or the bundle on `report.py`.
