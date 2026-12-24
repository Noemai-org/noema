# NEU-06 · legacy markers on superseded contract versions

Date: 2026-12-17 · Owner: C2 (rulings A1383, A1384, A1398) · Status: markers done; two parts of the task held, one reported

This file records what was done and what was not. It defines no requirement, contract or decision. The inventory it builds on is `status/NEU-01.md` (noema#1518).

## Done

- `contracts/legacy-versions.json`: 57 superseded versions marked legacy (55 in `contracts/schemas`, plus `packs/schemas/manifest.v1.json` and `manifest.v2.json`), each with its latest version and a reason; one superseded version excused (`candidates-request.v2.json`, see below); 102 existing references from 63 non-legacy schemas recorded in `allowed_references`.
- `tools/contracts/legacy_versions.py` and `test_legacy_versions.py` (17 tests): every superseded version must be marked or excused; the latest version is never legacy; a non-legacy schema may not gain a reference to a legacy version, and the record of today's references only shrinks; `contracts/LEGACY.md` names every legacy file. Hand mutants run on the committed tree (a marker removed, a stale allowed reference, a new `$ref` to `errors.v1.json` in `pack.v3.json`) each fail the test.
- `contracts/LEGACY.md`: what the marker means, the migration note (AGENT-15), the excused version, the table of legacy versions.
- No schema file changed, so there is no version bump and no regenerated model.

The marker means "no new schema, record or code may depend on it" (A1383). It does not retire anything: `common.v1` is still `$ref`'d by 103 schemas, `enums.v1` is referenced by 126 core and model source files, the chain writer still signs `record-event.v3` (NEU-01 Q3).

## Not done, and why

| Part of the task | State | Reason |
|---|---|---|
| Mark the candidates v1 and v2 versions legacy | Request v1 and response v1 and v2: done. **Request v2: not marked.** | `candidates-request.v3` is v2 with `filters` allowed empty, for kinds a pack marks `time_bounded: false` (A1184, A1187 (3)). A time-bounded kind is still asked with v2: core reads it at `services/core/evidence/candidates_api/reader.go:28`, the model client builds it with `build_request_v2`. Marking it would say something the code does not do. Needs a ruling (NEU-01 Q1). |
| Move `packs/schemas/fin/**` under the fin pack | **Held until GW1 merges.** | The 12 schemas are named by 20 `input_schema` entries in `packs/fintech_v1.json` (12 files exist, 8 are for prohibited capabilities with no file), and `packs/fintech/manifest.v3.json` pins the SHA-256 of `fintech_v1.json`. Both files are in the diff of noema#1516, which ruling A1386 keeps this pull request from touching. noema#1516 also adds `packs/fintech/schemas/` itself. Also to change in the same move: 20 entries in `benchmark/policies/fintech_v1_policy_3_2.json`, `packs/tests/test_a1314_followup_reason.py:25-27`, `packs/schemas/README.md`, `synthetic/toolfacade/README.md:93`. |
| Move `packs/schemas/tel/recredit_bundle.v1.json` under the telecom pack | Not done (outside the card's text). **Correction to NEU-01:** the NEU-01 row says no file references it. The telecom conformance pack (line 181, under `packs/conformance/`) names it as `input_schema` and `packs/tests/test_tel_conformance.py:163` lists it. | The move edits the conformance pack and its test; TST-08 (the telecom proof) is C2's after GW1. Not touched. |
| Remove the three `pack_id_literal` findings | **Not removed.** `governed_write_limits.v1.json`: held (modified by noema#1516). `packet_labels.v1.json`: a new version `packet_labels.v2.json` is added by noema#1516, and a new version leaves the v1 literal in place. `manifest.v1.json`: v2 and v3 already name no pack; the literal stays in v1 because `packs/tests/test_manifest_schema.py` validates a fin manifest against it. | Removing a literal from a published version is an edit to a published schema, which AGENT-15 does not allow without a version bump, and a version bump does not remove the literal from the version below. Left as H entries with the reason above after GW1; the Founder decides whether an in-place compatible edit is wanted instead (a loosening of a const to the pattern v2 already uses). |
| Lower the baseline | **No.** 4,249 findings before and after. | A marker changes no schema, so it cannot change a finding. The two parts that would (the fin move, the literals) are held or need a decision. NEU-06 cannot lower the baseline until GW1 merges. |
| Point `contracts/README.md` and `contracts/INVENTORY.md` at `contracts/LEGACY.md` | Held. | Both are in noema#1516's diff. One line each, after GW1. |

## Open questions (Founder or Architect)

- NEU-01 Q1 (candidates-request v2), Q3 (what a marker may claim), Q4 (description-only leaks need a version or an approved in-place fix).
- Q14 (new): may the three `pack_id_literal` findings stay as H entries with a written reason (the card says "the three literals are gone"), or is an in-place compatible loosening of `manifest.v1.json` and `packet_labels.v1.json` wanted, with a dated migration note?

# Session 2026-12-17 · NEU-06

## Session summary
- What changed (PR links): see the pull request that carries this file.
- Why: ruling A1384 and the A1398 order.
- Risks, and how they are contained: a marker could be read as a retirement; `contracts/LEGACY.md` says it is not, and lists what still binds each version. The check has no effect outside `tools/contracts` and `make contracts-validate`.
- Tests added: `tools/contracts/test_legacy_versions.py` (A1383, AGENT-15, INV-14).
- Regression cases added: seeded defects in the same file.
- Debt entries: none.
- Conflicts raised: the order says "move `packs/schemas/fin/**`" and "remove the three literals", the A1386 path rule keeps noema#1516's files out of reach. The safer reading (hold) is applied.

## Pre-work for the next agent
- Exact next step: after GW1 merges, move the fin schemas (edit `packs/fintech_v1.json`, repin its SHA-256 in `packs/fintech/manifest.v3.json`, move 12 files, update the 20 policy entries and the two tests), mark `packet_labels.v1` and `governed_write_limits.v1` legacy when their successors exist, add the README and INVENTORY pointers.
- Open questions (owner): Q1, Q3, Q4, Q14 (Founder or Architect).
- Files to read first: `contracts/LEGACY.md`, `status/NEU-01.md` sections 4 and 8.
- Do not touch: the files in noema#1516's diff until it merges.

## Rulings A1412 to A1417 (relayed by the Architect, 17 Dec 2026; not yet committed)

- Q1 (A1412): candidates-request v2 stays active for time-bounded kinds. The registry already says so, and `test_candidates_request_v2_is_not_legacy_while_a_time_bounded_kind_is_asked_with_it` pins it.
- Q3 (A1417): a legacy marker is a test that counts the existing references and fails on a new one; there is no common.v3. `tools/contracts/test_legacy_versions.py` already does this (`test_a_new_reference_to_a_legacy_version_is_refused`, `test_a_stale_allowed_reference_must_be_removed`); no change is needed.
- Q4 (A1417): published contracts are not edited in place; they wait until after GW1. This pull request edits none.

