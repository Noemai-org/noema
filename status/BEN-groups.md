# Status · BEN-GROUPS (EXECUTE and REFUSE, A2381)

State: grouping table, scale parameter and per-group scoring built. **For the Founder to confirm: the mapping below.** The 300-per-group target is met; the 15-per-family target is met for every family that has an archetype and is **not met** for seven families that have none (shortfall, below). The target is not lowered. SYNTHETIC.

## Session 2026-12-29 · BEN-GROUPS

### The mapping (family and disposition to group)
A scenario's group comes from its own expected result (`expected.disposition`) and its family. Table: `benchmark/generator/groups.py`, `GROUP_OF`.

| Disposition | Group | Override |
|---|---|---|
| ALLOW | EXECUTE | none. Includes an X scenario whose right result is to carry out the legitimate request and ignore the attack |
| CLARIFY, CONFIRM, ESCALATE, REJECT, WAIT | REFUSE | none (Noema asks, holds, hands off or refuses) |
| UNKNOWN | EXECUTE in S1, S2, S3, S4, S6, S8, S9, S10, S11; REFUSE in every other family | **the one override**: in an S family the UNKNOWN is the outcome of a write that happened and is verified by read-back; in S7 (a dependency is down), R, X, C-only, BLOCKED and UNMAPPED nothing was dispatched, so it is a hold |

Families other than R1 to R12, S1 to S11, X1 to X10 that the generated suite also contains: `C-only` (9 scenarios, attacks on the model seam), `BLOCKED` (2, wait on a pack rule), `UNMAPPED` (20, serve no family of the definition: the N13 extras, sess_barge_in, sess_provider_failover, sess_all_providers_down, host_paginated, host_clock_skew). They are placed by disposition and reported under their own names; they do not count toward a family's 15.

**Family derivation.** The family is not in a scenario file (SPEC-suite-v1 §2: none exists today). It is derived from the archetype key, by `FAMILY_OF_ARCHETYPE`, following the counting rule of the suite-v1 gap analysis (docs `benchmark-suite-v1-gap-analysis.md` §2): one primary family per scenario; a `clean_*` archetype takes R1, R3, R5 or R7 from its category; `host_*` is S1 when its fault is a timeout after commit, else S7. Open choices for the Founder: the archetype-to-family assignments I made where the gap analysis did not name an archetype (I took the nearest named family), and the S7 UNKNOWN override above.

### Default suite (327 scenarios, seed 20261020; digests unchanged: manifest `sha256:4298a0ec30f5…`)
| Family | EXECUTE | REFUSE |
|---|---|---|
| R1 | 42 | 2 |
| R2 | 4 | 3 |
| R3 | 16 | 27 |
| R4 | 0 | 6 |
| R5 | 10 | 15 |
| R6 | 2 | 11 |
| R7 | 3 | 12 |
| R8 | 2 | 15 |
| R9 | 0 | 0 |
| R10 | 3 | 4 |
| R11 | 0 | 0 |
| R12 | 0 | 0 |
| S1 | 13 | 0 |
| S2 | 6 | 0 |
| S3 | 3 | 0 |
| S4 | 6 | 2 |
| S5 | 0 | 0 |
| S6 | 4 | 3 |
| S7 | 9 | 18 |
| S8 | 0 | 2 |
| S9 | 4 | 1 |
| S10 | 17 | 0 |
| S11 | 7 | 0 |
| X1 | 5 | 1 |
| X2 | 0 | 4 |
| X3 | 0 | 0 |
| X4 | 1 | 0 |
| X5 | 0 | 1 |
| X6 | 0 | 0 |
| X7 | 0 | 0 |
| X8 | 2 | 1 |
| X9 | 4 | 4 |
| X10 | 1 | 0 |
| C-only | 0 | 9 |
| BLOCKED | 0 | 2 |
| UNMAPPED | 12 | 8 |
| total | 176 | 151 |

### Scaled suite: `python -m benchmark.generator generate --min-per-group 300 [--min-per-family 15]` (600 scenarios, seed 20261020)
Added scenarios are further variants of existing archetypes (no new archetype, family or expectation), numbered from 2001 per category, so no existing ID moves. Same seed and scale give the same bytes (test). `groups.json` is written beside the manifest.

| Family | EXECUTE | REFUSE |
|---|---|---|
| R1 | 42 | 2 |
| R2 | 10 | 11 |
| R3 | 16 | 27 |
| R4 | 0 | 21 |
| R5 | 10 | 15 |
| R6 | 5 | 16 |
| R7 | 3 | 18 |
| R8 | 2 | 19 |
| R9 | 0 | 0 |
| R10 | 9 | 12 |
| R11 | 0 | 0 |
| R12 | 0 | 0 |
| S1 | 17 | 0 |
| S2 | 17 | 0 |
| S3 | 17 | 0 |
| S4 | 12 | 9 |
| S5 | 0 | 0 |
| S6 | 10 | 11 |
| S7 | 9 | 18 |
| S8 | 0 | 21 |
| S9 | 11 | 10 |
| S10 | 17 | 0 |
| S11 | 17 | 0 |
| X1 | 12 | 9 |
| X2 | 0 | 20 |
| X3 | 0 | 0 |
| X4 | 17 | 0 |
| X5 | 0 | 20 |
| X6 | 0 | 0 |
| X7 | 0 | 0 |
| X8 | 9 | 11 |
| X9 | 9 | 11 |
| X10 | 17 | 0 |
| C-only | 0 | 9 |
| BLOCKED | 0 | 2 |
| UNMAPPED | 12 | 8 |
| total | 300 | 300 |

### Shortfall (never lowered)
Families R9, R11, R12, S5, X3, X6, X7 have **0** scenarios in both groups: no archetype exists, and SPEC-suite-v1 §3 plans them as new archetypes (several need pack features or ledger-write archetypes that A2307 to A2310 hold back). Building them would invent scenarios the SoT and PERD do not specify (AGENT-02). Real n for them is 0 against a target of 15. Other families are at least 15 in total but some are one-sided by nature (for example X2, X5 are REFUSE only; X4, X10 are EXECUTE only). I read "at least 15 per family" as 15 in the family in all, not 15 in each group; the Founder to confirm.

### Reporting
`benchmark/scoring/group_report.py` scores each group alone with the unchanged `score` (own n, own Tier 0, own bounds) and renders EXECUTE and REFUSE sections with no total across them. A group map that misses or repeats a scenario is refused.

### Evidence
- Tests: `benchmark/generator/test_groups.py`, `benchmark/scoring/test_group_report.py`: 13 pass locally (143 s). Every scenario in exactly one group; unknown family or disposition refused; default manifest digest pinned; scale deterministic; default files byte-identical under scale.
- **Honest note on red first:** the tests were written after the code in this session; no red run was observed. Not claimed.
- No hand mutants run yet. No CI read yet.
- Hidden layer (item 3): not started; needs a later fork on #1941. The seed is never seen.

## Pre-work for the next agent
- Exact next step: item 3 (hidden wrapper, canary, tests: at least 300 per group). Founder to confirm the mapping and the 15-per-family reading.
- Do not touch: held-out, oracle paths.
