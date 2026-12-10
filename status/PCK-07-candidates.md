

# PCK-07 candidate resolution declared by the pack: state

State: PR open (stacked on #1185); step 1 of 3 (contracts, packcheck, fixtures).

# Session 2026-12-10 WAT · PCK-07 (A1049, A1051; A6, A10, A11)

## Session summary
- What changed (PR links): the pull request of branch `feat/PCK-07-candidates-generic`, stacked on #1185. New `contracts/schemas/pack.v3.json` (ranking as `features[]` of five kinds; nodes at `intent-node.v2`), `packs/schemas/manifest.v2.json` (`party_matcher` replaces `recipient_matcher`), packcheck rules for both, fixtures `valid/pack.v3` and `invalid/pack.v3`, regenerated Go and Pydantic models and shape refusals, INVENTORY and README.
- Why: A1049 (the core and the model work on universal concepts), A1051 (neutrality ratchet), findings A6, A10, A11 of the neutrality register.
- Risks, and how they are contained: additive; every old file is untouched, so nothing on `main` changes behaviour. The fintech pack is NOT moved in this step (see "Not done").
- Tests added (INV-14, AGENT-04, AGENT-15, REQ-AMB-003): `tools/contracts/test_pck07_pack_v3.py` (schema), `tools/packcheck/test_candidate_ranking.py` (cross-rules, manifest v2).
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: below.

## CONFLICT DETECTED: candidates-request and candidates-response v4
- Affected: the order for this work names `candidates-request` and `candidates-response` v4 (A6, A10, A11).
- Evidence: `candidates-request.v2` (filters keyed by pack attribute: RANGE, WINDOW, TEXT, EQUALS) and `candidates-response.v3` (`attributes[]` and `feature_scores` per pack feature id) already carry pack-declared candidates and name no attribute and no feature. No delta that a v4 pair would add was found; the core reader still serves v1 and v2 and the model client speaks v2 and v3, which is a consumer gap, not a contract gap.
- Proposed alternative: no v4 pair (AGENT-15 allows no bump without a change); the core reader moves to serve request v2 and response v3.
- Blast radius: none now; if a v4 pair is wanted, it is a new pair beside v2 and v3.
- Decision required: the Architect says whether a v4 pair is wanted and what it must add.

## Pre-work for the next agent (the core fork and the model fork)
- Exact next step, core: `services/core/platform/packload/packload.go` and its matcher kind constant (`recipient_matcher` becomes `party_matcher` for a manifest v2; reads the manifest by file name); `trustpack` decodes `PackV3` (generated `pack_v3_gen.go`) and `IntentNodeV2`; `platform/candidaterank` (`Config.Weights` fixed five fields, `Candidate`, `Target`, `Features`) becomes a list of declared features and kinds; `ranker/ranker.go`, `labeller/labeller.go`, `trust/candidates.go` (currency and direction literals) and `evidence/candidates_api/reader.go` read the declared fields; `cmd/core/wire_*` reads the pack through the v3 types; recipientmatch to partymatch is C2's.
- Exact next step, model: `noema_model/understanding/resolution/{config,ranking,types,matcher}.py` and `evidence/{client,attributes}.py` read `understanding.ranking.features[]` and `candidate_features` through `noema_model/contracts/pack_v3.py`; `packconfig.py` reads `party_matcher`.
- Then, in one change: move `packs/fintech_v1.json` to pack.v3 (candidate_features rows, ranking.features `amount` tolerance 0.35 ratio 0.01 unit field `currency`; `recipient` alias 0.25; `temporal` 0.20 and 7200 s; `relationship` exact 0.10; `type_direction` categorical 0.10; floor 0.70, max 20), its nodes to `intent-node.v2`, `fintech/manifest.v1.json` to `manifest.v2.json` listing `party_matcher`, and `fintech/lexicons/recipient_matcher.json` to `party_matcher.json`, recomputing the SHA-256 pins; golden vectors in `contracts/fixtures/candidate_ranking_vectors.json` keep their values.
- Open questions (owner): the v4 question above (Architect).
- Files to read first: `contracts/schemas/pack.v3.json`, `tools/packcheck/checks.py` (`check_ranking_features`), `contracts/fixtures/valid/pack.v3/synthetic_fintech.json`.
- Do not touch: `pack.v2.json`, `manifest.v1.json` and `packs/fintech_v1.json` until the loaders can switch together.

## Not done
- The fintech pack is not moved. Moving it in this step would break every reader that decodes it as pack.v1 (the core pack loader and the model's pack config) and the v1 manifest check's pack-file glob (`fintech_v*.json`), so it moves in the same change as those readers.
- Core and model code.

# Session 2026-12-10 · merge of the core and model work

## Session summary
- What changed (PR links): #1467 now holds `feat/PCK-07-candidates-core` (fin pack at pack.v3, `candidaterank` and `ranker` over declared features, `party_matcher`) and `feat/PCK-07-candidates-model` (model resolution over declared fields, request v2 / response v3). Neutrality baseline 4634 to 4615.
- Risks: one assertion was removed in `test_ranking.py` (a five-digit `account_last4` must raise): the model's `Candidate` no longer has that field. A reviewer accepts this or says where the check lives.

## Pre-work for the next agent
- Exact next step: move `evidence/candidates_api/reader.go`, `trust/candidates.go` and `trust/ownership` to request v2 / response v3 (finding A6); then `labeller` reads declared fields; whoever wires the candidates adapter fills `CandidateNode.Permitted` from the pack.
- Open questions (owner): does the Architect want a candidates v4 pair (CONFLICT block on #1467)?

# Session 2026-12-10 · A1087, A1088, A1097

## Session summary
- What changed (noema#1467): `pack.v3` gains `archetype_bindings[]` and `outcome_bindings[].subject_variable`; the fintech pack declares both and `units[]`; packcheck holds the A1088 unit rules and refuses malformed pack-declared candidate fields; the base was merged again and `candEnumsOK` restored for its currency-table test.
- Why: A1087, A1088, A1097. The candidates v4 question is closed by A1097.
- Risks: none to the running path; no consumer reads the two new members yet.
- Tests added: `tools/packcheck/test_a1087_pack_v3.py` (18; INV-14, AGENT-15, REQ-CTX-007).
- Debt entries: none. Regression cases: the same file.
- Conflicts raised: A6 cannot name the attribute a source value fills without a pack member or a configuration map (CONFLICT block in the PR body).

## Pre-work for the next agent
- Exact next step: after the Architect picks (recommended: an optional neutral `source` role on a `candidate_features` row), move `evidence/candidates_api/reader.go`, `trust/candidates.go`, `trust/ownership`, `labeller`, `ranker`, `partymatch` and `explanation/factsource` to request v2 / response v3 together, and fill `CandidateNode.Permitted` where the node is built.
- Open questions (owner): the role mapping (Architect); whether `route_to_internal_owner` and `record_investigation_evidence` need a `subject_variable` (C2); #1185's baseline is 41 counts below the tree it holds (#1185's owner).
- Files to read first: the CONFLICT block on noema#1467; `contracts/schemas/candidates-response.v3.json`.
- Do not touch: `services/core/adapters` types (A1052, another owner).
