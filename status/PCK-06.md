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

# Session 2026-12-07 14:00 WAT · PCK-06 (Codex P2 on #1174: the shapes of candidate_features[] and locale_formats)

## Session summary
- What changed (PR links): noema#1174. `candidate_features[]` is exactly the attribute row of the table A922 adopts for noema#1215 (`key` and `value_type` required, `filter`, `values`; 1 to 16 rows; the cross-rules of `attributes.py`; no upper bound on a value set). `locale_formats` keeps the four members the ruling names and enforces only a non-empty single-line string for each; its format patterns, lengths and list bounds are gone. Fixtures migrated (the score-only entry is dropped; three invalid fixtures added; the bad-locale fixture is now a newline), models and shape list regenerated.
- Why: Codex's P2 (comment 4815320283): A922 names the two members and rules no entry shape for them; my own bounds should not be enforced (AGENT-02).
- Risks, and how they are contained: nothing reads `pack.v2` yet, so no pack changes. The score-only feature ids of the adopted table (`features`, at most 16) have no pack member: A922 names none, so none is added here. EXP-07 (noema#1232) reads `Locale`, `Date`, `Time`, `Number` and parses the pattern itself; the member names are unchanged.
- Tests added (INV-14, AGENT-04, AGENT-15, EXP-07): `tools/contracts/test_a922_pack_v2.py` (eight failed on the red head `d0bd76ce`).
- Regression cases added: three invalid pack.v2 fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Architect rules the `locale_formats` entry shape (locale form, format syntax, length, list bounds) and where the table's score-only feature ids live; the Steward opens the [OPEN] entry (AGENT-02 step 5).
- Files to read first: `contracts/schemas/pack.v2.json`, `tools/contracts/test_a922_pack_v2.py`.
- Do not touch: `pack.v1.json`, `policy-rule.v1.json` (bytes pinned).
