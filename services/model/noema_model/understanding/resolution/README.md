# services/model/noema_model/understanding/resolution

Date: 2026-12-06 · Status: built deterministic ranking over the pack's declared features, and the party matcher

## What this is for

When a request could mean several of the customer's own records, this code ranks the candidates by plain arithmetic and decides whether one can be auto-resolved. No model, clock, randomness or I/O: everything is exact fractions so a replay gives identical scores. The ranking proposes a state; Trust decides.

## Tasks and requirements

No task ID found in tasks.csv, status/ or the code.

- PERD REQs: REQ-AMB-002, REQ-AMB-003, REQ-AMB-007.
- SoT IDs cited by the code: INV-06, INV-21.

## What is done

`ranking.py`, `config.py`, `matcher.py`, `types.py`. Tests: `tests/test_ranking.py`, `tests/test_ranking_vectors.py`, `tests/test_matcher.py`, `tests/test_matcher_vectors.py`.

### Detail kept from the earlier README

**What it does.** Ranks the principal's own candidate records by deterministic code and applies the auto-resolve rule (REQ-AMB-003). Includes the D5 composed party matcher. No model, no clock, no randomness, no I/O. Everything is exact fractions, so a replay gives bit-identical scores.

**REQs.** REQ-AMB-002, REQ-AMB-003, REQ-AMB-007; INV-06, INV-21.

| File | Holds |
|---|---|
| `ranking.py` | `rank(...)`: score = sum of weight x feature, the auto-resolve rule, the content hash, the `CANDIDATES_RESOLVED` payload |
| `config.py` | `RankingConfig`: weights, margin, floor, bounds and tolerances, read from pack data as exact numbers (a float is refused) |
| `matcher.py` | `PartyMatcher`: aliases, folding, phonetic keys, token order, initials; data from the file the pack's node names (`disambiguation.party_matcher.matcher_ref`) |
| `types.py` | plain frozen data: `Candidate`, `Target`, `Context`, `Resolution`, `ResolutionState`, `Why` |

#### The rule, as built

Auto-resolve only if all hold: exactly one top score; top minus second at least the margin (second is 0 when alone); top at least the floor; no material flag; no low-ASR key slot. More than `max_candidates_before_escalate` candidates at or above the floor is `TOO_MANY_CANDIDATES`, checked first. Anything else is `AMBIGUOUS` with every failing rule listed in `why_not`. Ranking proposes a state; Trust decides.

Features (each in [0, 1]) are the pack's declared ones (pack.v3 `understanding.ranking.features`), each computed by its kind: `tolerance` falls in a straight line from 1 (exact) to 0 at the declared ratio of the wanted magnitude, in the wanted unit; `temporal` is 1 inside the window and falls to 0 over the declared seconds; `alias` is the party matcher's score of the declared text field; `exact` is 1 for a boolean field that is true; `categorical` is 1 when the candidate's field equals the value the intent expects for it. A feature with nothing to compare scores 0, which can only lower a score. The code names no field, unit, direction or feature id (A1049).

**The numbers are not here.** The weights, margin, floor, limit of four, tolerances and the matcher's tier scores come from pack data. The adopted values are in PERD REQ-AMB-003; the tests use them as test values only.

**Tests.** `tests/test_ranking.py`, `tests/test_matcher.py`.

## What is not done

Nothing recorded as unbuilt. The adopted numbers are pack data and are not in this folder; the tests use them as test values only.

## Blockers and constraints

No number is set here (AGENT-16): weights, margin, floor, limit of four and tolerances are pack data read as exact numbers, a float is refused. No clock or randomness.

## What it needs

Pack data: the party matcher file the pack names, the pack's `candidate_features` and its `understanding` block.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Pipeline | classifies and proposes | [services/model/noema_model/understanding/pipeline/README.md](../pipeline/README.md) |
| Pack matcher data | party matcher aliases and tiers | the file named by the pack's `disambiguation.party_matcher.matcher_ref` |
| Packs | data the service reads (never imports as code) | [packs/README.md](../../../../../packs/README.md) |
| Core matcher | the Go twin that shares vectors | [services/core/evidence/recipientmatch/README.md](../../../../core/evidence/recipientmatch/README.md) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_ranking.py tests/test_ranking_vectors.py tests/test_matcher.py tests/test_matcher_vectors.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: the old README (kept), file listing. Not recorded: a task ID.
