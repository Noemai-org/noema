# Status · PCK-06 · control references on policy rules (Core Engineer 2)

Updated 2026-12-04. All data is SYNTHETIC. State: red head pushed (tests and fixtures); green built locally (the two schemas, regenerated models, INVENTORY rows, README note), pushed 20 minutes or more after the red.

# Session 2026-12-04 23:30 WAT · PCK-06

## Session summary
- What changed: tests and fixtures for `policy-rule.v2` (the v1 rule plus optional `control_refs`) and a minimal `pack.v2` (pack.v1 whose policy rules are `policy-rule.v2`). PR link: in the PR body (`feat/PCK-06-control-refs`).
- Why: plan v1.35 PCK-06 (N9, A863 to A877), A859; AGENT-15 (a new version file beside the old, the old bytes pinned).
- Risks, and how they are contained: a control reference is an opaque tag, never a compliance claim (AGENTS section 10); it is not validated against any external standard, and its description says so. The bounds (1 to 16 items, 1 to 120 characters, unique, no line breaks) are ruled by A896 (bounds on a tag, not safety thresholds); they close OD-P-156 and the schema enforces them as ruled.
- Tests added (AGENT-15, REQ-POL): `tools/contracts/test_pck06_control_refs.py`, fixtures under `contracts/fixtures/{valid,invalid}/{policy-rule.v2,pack.v2}`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: show `control_refs` in the reconstruction and the export. That needs a reconstruction contract version after v3, so it stacks on CON-10 (#1162).
- Open questions (owner): whether the pack loader should move to `pack.v2` now or with CON-10 (Architect).
- Files to read first: `contracts/schemas/policy-rule.v1.json`, `contracts/schemas/pack.v1.json`, `contracts/README.md`.
- Do not touch: `policy-rule.v1.json`, `pack.v1.json` (pinned).


# Session 2026-12-05 21:00 WAT · PCK-06 (N18: units[])

## Session summary
- What changed (PR links): noema#1174. `pack.v2` gains the optional `units[]` `{code, minor_exponent, display_patterns}` (A905, A909); contracts README and INVENTORY updated; the `control_refs` bounds are cited to A896 (they stay 16 items of 120 characters; this answers Codex's P1, which read them as unapproved defaults).
- Why: A905 (N18: the core takes money-string patterns and units from the pack, never from code), A896 (the bounds), A909 (the field list is complete).
- Risks, and how they are contained: additive and optional, so a pack without `units` stays valid and `pack.v1` refuses it; nothing reads `units` yet. Three sub-shapes are mine, as the smallest defaults, and are named in the PR as points for the Architect: the pack unit ID form (`<vertical>.unit.<name>`), the exponent bound 0 to 9, and the pattern bounds (1 to 8 patterns of 1 to 40 characters).
- Tests added (INV-14, AGENT-04, AGENT-15, REQ-API-001): `tools/contracts/test_n18_pack_units.py`; fixtures `valid/pack.v2/with_units.json` and five invalid `units_*` fixtures.
- Regression cases added: the five invalid fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the core reads `units[]` (N18 consumer slice) in place of the currency literals of noema#1204; `packcheck` checks that unit codes are unique and that every currency a pack uses has a unit.
- Open questions (owner): the three defaults above (Architect).
- Files to read first: `contracts/schemas/pack.v2.json`, `tools/contracts/test_n18_pack_units.py`.
- Do not touch: `pack.v1.json`, `policy-rule.v1.json` (bytes pinned).


# Session 2026-12-06 04:10 WAT · PCK-06 (A922: capabilities at v3, candidate_features[], locale_formats)

## Session summary
- What changed (PR links): noema#1174. `pack.v2` reads capabilities at `capability-descriptor.v3`; gains the optional `candidate_features[]` and `locale_formats`; the `units[]` wording says A922 adopted the unit ID form, the exponent bound and the pattern bounds; fixtures migrated (each `revalidation_reads` name wrapped as `{name, comparison: EQUALS_GRANT}`), INVENTORY, README, models.
- Why: A922 (this answers Codex's `units[]` P2; unblocks EL's noema#1170), A909 (plan section 5.4 names `candidate_features[]` and the locale formats).
- Risks, and how they are contained: pack.v2 is no longer a superset of pack.v1, stated in the migration note; nothing reads pack.v2 yet. The entry members of the two new lists are my smallest defaults (A922 names the lists, not their members): the attribute table entry `{key, value_type?, filter?, values?}` mirrors the table noema#1215 reads as data, and the locale entry is `{locale, date, time, number}`.
- Tests added (INV-14, AGENT-04, AGENT-15, EXP-07): `tools/contracts/test_a922_pack_v2.py`; `test_pck06_control_refs.py` now wraps the read names when it migrates a v1 pack (the same claim, with the one migration stated).
- Regression cases added: four invalid pack.v2 fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1215's client reads `candidate_features[]` from the loaded pack instead of data passed in; the pack loader moves to pack.v2 with the pack's data migration; pack.v2 moves to intent-node.v2 after noema#1215 merges (stacked, A936).
- Open questions (owner): the two list-entry shapes (Architect).
- Files to read first: `contracts/schemas/pack.v2.json`, `tools/contracts/test_a922_pack_v2.py`.
- Do not touch: `pack.v1.json`, `policy-rule.v1.json` (bytes pinned).


# Session 2026-12-06 13:00 WAT · PCK-06 (pack.v2 at intent-node.v2, A905, A936)

## Session summary
- What changed (PR links): noema#1310, stacked on noema#1215 (the branch also holds a merge of noema#1174, where `pack.v2.json` is created). `pack.v2` reads `intent_nodes` at `intent-node.v2`; the v1-to-v2 migration test now also moves a node's `matcher_ref` and `expected_direction` under `party_matcher`; INVENTORY row, README migration note, models.
- Why: A905 (`party_matcher` replaces the two v1 members), A936 (stacking allowed).
- Risks, and how they are contained: nothing reads `pack.v2` yet. The one mapping A905 leaves open, `expected_direction: X` to `expected_values: {direction: X}`, is my smallest default and is named in the PR for the Architect. `packs/fintech_v1.json` still carries `matcher_ref` (a v1 pack) and is not moved here.
- Tests added (INV-14, AGENT-15, REQ-INT-005): two tests in `tools/contracts/test_pck06_control_refs.py`; fixtures `valid/pack/with_matcher_and_expected_direction.json`, `valid/pack.v2/with_party_matcher.json`, two invalid pack.v2 fixtures.
- Regression cases added: the two invalid fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after noema#1215 and noema#1174 merge, move `packs/fintech_v1.json`, packcheck and the loaders to `pack.v2` (Architect's word on timing).
- Open questions (owner): the `direction` mapping (Architect).
- Files to read first: `contracts/schemas/pack.v2.json`, `tools/contracts/test_pck06_control_refs.py`.
- Do not touch: `pack.v1.json`, `intent-node.v1.json` (bytes pinned).
