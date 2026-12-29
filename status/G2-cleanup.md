# G2 · cleanup release (28 Dec 2026)

One release branch that merges, with merge commits, the seven small follow-up branches G2 opened for reviewer findings left open when noema#1830 merged (PCK-06, TRU-15, INP-01, BEN-12, TRU-14, TRU-07, UND-07). Each member's own status file is in this branch. The Founder's consolidation order of 28 Dec 2026: fewer pull requests, merge commits, members close with a link.

Attack pass on the whole: `git diff --stat origin/main...HEAD` lists only the members' paths; pre.sh (lint, neutrality, network guard) is clean at this head; the member tests ran together on PG17 (`./trust/confirm ./orchestrator/... ./platform/alerting ./record/reconstruct ./cmd/core`, all ok) and the benchmark runner tests pass. One finding of my own: the TRU-15 loader held a literal 86400 in `trust/`, which the `threshold-literal` lint refuses; the schema's maximum is now handed in by `cmd/core` and a test compares it with the schema file.
Not in this branch: #1958 and #1940 (contract changes, own PRs).
