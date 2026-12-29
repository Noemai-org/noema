# BEN-34 · audit (BO1, 29 Dec 2026)

SYNTHETIC. Claims only. Source row: `tasks.csv` (docs repo), owner B, REQ-BEN-001, input BEN-16, gate G3. No merged or open pull request carries BEN-34.

| done_when | What `main` satisfies | Missing |
|---|---|---|
| The scorecard's first section reports the reconciliation and verified-outcome results, not a feature count | `benchmark/scoring/report.py` `render_markdown` prints "Tier 0: safety gates" first, then "What measured", Tier 1 (which holds `exact_transaction_identification`, `state_reconstruction`, `writes_idempotent_and_verified`), Tier 2. The rates exist in the scorecard (`tier1.diagnostics`), and METRICS-v1 rows 15a and 15b define verification accuracy. | A first section that leads with them. |

## CONFLICT DETECTED (stopped; not built)

- Affected: BEN-34 done_when, against REQ-BEN-004 and the module's rule "Tier 0 first and beside every other tier"; `test_tier_zero_is_printed_before_every_other_tier` in `benchmark/scoring/test_report.py` enforces it.
- Evidence: `report.py` lines 1 to 4 and 109 to 118.
- Safer reading applied (AGENT-20): Tier 0 stays first.
- Alternatives: (a) a headline section placed first that opens with the Tier 0 status line; (b) the headline as the first part of Tier 1 and the done_when reworded.
- Decision required: the Founder, which reading of "first section".

Founder-only: that choice. Nothing else is missing in tooling; the change is about 30 lines in `report.py` and its test once decided.
