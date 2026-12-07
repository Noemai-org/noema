# services/core/platform/candidaterank

Date: 2026-12-06 · Status: built library (ranker and comparators); the Trust adapter exists but `cmd/core` does not compose it

## What this is for

When a customer's words match several possible targets (for example several transactions), Trust must decide whether one is clearly the right one or whether to ask. This package is that decision, with no model involved: it scores each candidate in whole basis points (10000 is the best), orders them, and applies the auto-resolve rule. Every number it compares comes from the caller (the pack), never from this package (AGENT-16). The Trust side calls it through `orchestrator/portadapters/trust/ranker`.

## Tasks and requirements

- AMB-01 – Deterministic ranking (pack weights, tie-breaks), the margin, the floor and the audit payload – Backlog, blocked=true (tasks.csv says; the code and `amb01_*_test.go` exist, see section 10)
- PLT-10 – Go and Python candidate rankers and the shared comparators – Unassessed (comparators slice 1 is in this folder)
- UND-19 – the Python side of the same conversion – Unassessed
- TRU-15 – the old README names this task; tasks.csv's TRU-15 is "N2 · Approval evidence", so the link is not confirmed
- CON-10 – contracts part 1 (part 2 pending) – Unassessed
- PERD: REQ-AMB-002, REQ-AMB-003, REQ-AMB-004, REQ-UND-001. SoT: INV-01, INV-14, INV-21, AGENT-16. Rulings A555, A559, A560, A566, A676, A725.

## What is done

- `rank.go`: `Config.Rank` scores (five weighted features, floored once), orders (score, newer time, ID) and applies the rule: auto-resolve only if exactly one top score, margin and floor met, no material flag, no low ASR confidence; more than the cap above the floor is `TOO_MANY_CANDIDATES`. Decisions use exact scaled integers (A566).
- `parse.go`: `ParseBP` reads "0.35" or "7/20" as exact basis points without a float. `share.go`: `ShareBP`.
- `comparators.go`: four generic comparators (quantity tolerance, time window, boolean, enum equality).
- `audit.go`: `Resolution.AuditPayload()` is the payload of the `CANDIDATES_RESOLVED` Record event; it writes nothing.
- Tests: `rank_test.go`, `amb01_boundary_test.go`, `amb01_audit_test.go`, `amb01_a725_test.go`, `comparators_test.go`, `vectors_test.go` (shared vectors `contracts/fixtures/candidate_ranking_vectors.json` and `comparator_vectors.json`).

## What is not done

- No caller composes the ranker in production: `grep` finds `candidaterank` imported only by `orchestrator/portadapters/trust/ranker` (and a test); `cmd/core` does not import the adapter.
- Slice 2 of PLT-10: the pack declaring which attribute feeds which comparator, and the candidate as a pack-typed attribute map (depends on CON-10 part 2).
- The Record append of `CANDIDATES_RESOLVED` is the composition's job, not this package's.
- The recipient matcher is not here: it is `evidence/recipientmatch` (no non-test importer found).

## Blockers and constraints

- No numeric literal other than 0 and 1 in `trust/` decision code, which is why this lives in `platform/`.
- A zero `Config` is refused (`ErrConfig`); thresholds are pack data and provisional until GOV-06 (tasks.csv: In progress, blocked).
- INV-14: no industry or country term. INV-01: no model.

## What it needs

GOV-06 adoption of the thresholds; CON-10 part 2 for slice 2; EL's composition of the adapter in `cmd/core`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `orchestrator/portadapters/trust/ranker` | the adapter that implements Trust's `CandidateRanker` port | [ranker](../../orchestrator/portadapters/trust/ranker/) |
| `platform/ceilings` | bounds on options shown | [ceilings](../ceilings/) |
| `evidence/recipientmatch` | produces the recipient share fed to `ShareBP` | [recipientmatch](../../evidence/recipientmatch/) |
| Python reference | `services/model/noema_model/understanding/resolution/ranking.py`, same vectors | [model](../../../model/) |
| Shared vectors | `contracts/fixtures/` | [fixtures](../../../../contracts/fixtures/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race -count=1 ./platform/candidaterank/` (from the old README; the Python side: `python -m pytest tests/test_ranking_vectors.py` from `services/model/`).

## Sources and gaps

Read: all `.go` file headers, the old README, tasks.csv rows, import grep. Gaps: whether AMB-01 should be Done is for the Steward; TRU-15 link not confirmed.
