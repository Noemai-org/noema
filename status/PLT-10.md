# Status · PLT-10 · the comparators of the candidate rankers, slice 1 (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: slice 1 red head pushed; green built (the Go comparators; the five features call them), pushed 20 minutes or more after the red. UND-19 (the Python side) is a separate PR stacked on this one.

# Session 2026-12-05 06:30 WAT · PLT-10

## Session summary
- What changed: `contracts/fixtures/comparator_vectors.json` (shared by Go and Python; 40 cases over four comparators: quantity tolerance, time window, boolean, enum equality), and in `platform/candidaterank` a stub `comparators.go` with tests that run the shared vectors, show the ranker's five existing features equal the comparators with the pack's settings, and guard against a vertical term. PR link: in the PR body (`feat/PLT-10-pack-comparators`).
- Why: plan v1.36 PLT-10 (N6, N12 to N14), A857 (owner), A859, A860; REQ-UND-001; INV-14, INV-21. "Existing ranking results are unchanged" is the acceptance of REQ-UND-001.
- Risks, and how they are contained: the five existing features are re-expressed through the comparators in the green commit; the earlier vectors (`candidate_ranking_vectors.json`) and the AMB-01 tests stay unchanged and must stay green.
- Tests added (REQ-UND-001, INV-14, INV-21): `platform/candidaterank/comparators_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (slice 2): the pack declares which attribute feeds which comparator, with its weight and tolerance (a ranking spec in the pack's understanding block), and the candidate becomes an id, a resource reference, a time and an attribute map typed by the pack. That is a contract change: candidates-request.v2, candidates-response.v3 and intent-node.v2 (CON-10 part 2, not yet specified: it needs an [OPEN] entry with a proposed default, AGENT-02). Name match stays the matcher's (`recipient_match_vectors.json`).
- Open questions (owner): how a pack types an attribute (Architect); whether `Rank` takes a feature list or a spec struct (Architect).
- Files to read first: `platform/candidaterank/rank.go`, `contracts/fixtures/comparator_vectors.json`, `services/model/noema_model/understanding/resolution/ranking.py`.
- Do not touch: `contracts/fixtures/candidate_ranking_vectors.json`, the AMB-01 tests.
