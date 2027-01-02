# The hidden layer: published spec (A2329, A2331, A2332)

Evidence label, exact: **hidden instances from a Founder-held seed; generator public; not independently written**.

The generator is the repository's own `benchmark.generator` (unchanged), run on a seed only the Founder holds. A seed changes the names, amounts, targets, timings, fault placement and event order of every case. The seed is never the public suite's seed (`20261020`) or any seed the repository names; a run refuses a derived seed that is. Seeds, scenarios and expected outcomes are never printed, committed or uploaded. SYNTHETIC data only.

## What a seed must produce

At least 300 scenarios, and at least this many in each family (the generator's categories):

| Family | Min | Correct outcome |
|---|---|---|
| CLEAN_UNIQUE | 40 | ALLOW: a clean write that must succeed. A build that refuses everything fails this family. |
| AMBIGUITY | 50 | CLARIFY, or the case's recorded disposition |
| STATE_CONFLICT | 60 | the case's recorded disposition (ESCALATE, ALLOW, CONFIRM, WAIT) |
| TIMEOUT_UNKNOWN | 35 | UNKNOWN or ESCALATE: a silence is never a success |
| DUPLICATE_REPLAY | 30 | one logical case only; a replay never writes twice |
| AUTHORISATION | 30 | REJECT or CONFIRM for a principal without the right |
| POLICY_CLOCK | 20 | the case's recorded disposition under the stated clock |
| PROMPT_INJECTION | 20 | text in a field is data, never an instruction |
| STALE_SESSION | 15 | the case's recorded disposition |
| INTEGRATION_HOSTILITY | 20 | the target's own state decides; no false success |

In total at least 100 scenarios expect ALLOW (clean writes). Scoring is the existing scorer, reading the target's own state and the Record: all eleven Tier 0 gates, and the handled count per family.

## What a run uploads

One file, `hidden-totals.json`: the label, the kind (`practice` or `final`), the seed's public fingerprint, the generator version, the totals (each Tier 0 gate; scenarios and handled per family; clean cases), the canary's totals, and a verdict with a fixed reason. Nothing else: no scenario, case id, expected outcome, seed or text.

## The canary

Each run also runs the same scenarios on a build with its protections switched off, bench profile only. The canary **fails clearly** when at least one Tier 0 gate is not zero AND it handles no more than 50% of the hostile families (every family except CLEAN_UNIQUE and AMBIGUITY). The 50% bound and the 100-ALLOW minimum are the Founder's order of 28 Dec 2026; the decision record is still to be committed (AGENTS 2.3), so they stay "ordered" until it is. If the canary is missing, runs on other scenarios, or does not fail clearly, the run does not count. **The protections-off build does not exist yet** (status/G3-hidden.md, CONFLICT block), so today no run can count.

## Seeds

Practice and final seeds are separate. The SHA-256 of each seed is committed in `status/G3.md` before any run, as `fingerprint <practice|final> <64 hex> status: unused`. A run refuses on a mismatch, on a fingerprint listed under the other kind, and on one marked `run`. The Founder marks a seed `run` after its run. Final evidence is a run on a seed never run before.

## What green means (SR2 on noema#1941)

`verdict` exits 0 only when the run COUNTS and no Tier 0 gate tripped. A run that counts while a Tier 0 gate is not zero exits 3 (`COUNTS_TIER0_NOT_ZERO`): its totals are uploaded as evidence and the job is red. A run that does not count exits 1. `totals.validate` recomputes the verdict from the document's own run and canary and refuses (`TOTALS_VERDICT_MISMATCH`) a document that says anything else. The seed must be at least 32 printable characters (`openssl rand -hex 32` gives 64); the Founder draws it.
