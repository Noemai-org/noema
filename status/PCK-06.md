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

# Session 2026-12-18 19:40 WAT · PCK-06 (C2, A1477: audit; the display half is a stop; noema#1310 is superseded)

## Audit (A1477 §1) against `done_when`, main `ae9161e2a`

`done_when`: "A rule may carry control_refs; reconstruction and export show them with the label "reference, not a claim"; no validation against an external standard". REQ-AUD-003; needs PCK-01.

| `done_when` item | What main already satisfies | What is missing |
|---|---|---|
| A rule may carry `control_refs` | noema#1174 (merge `6f1a87608`): `contracts/schemas/policy-rule.v2.json:63` (optional; 1 to 16 opaque strings, 1 to 120 characters, unique, no line break: ruling A896, OD-P-156 closed), `pack.v2.json` reads its rules at `policy-rule.v2`; generated Go and Pydantic; fixtures `valid/policy-rule.v2/{control_ref_longest,control_refs_most,dedupe,one_control_ref}.json`, `valid/pack.v2/with_control_refs.json`, 9 invalid policy-rule cases and `invalid/pack.v2/{control_refs_empty,control_ref_with_newline}.json`; tests `tools/contracts/test_pck06_control_refs.py` (9, run here: OK; `:47` bounds), `test_a922_pack_v2.py` (22, OK) | nothing |
| The label "reference, not a claim" is attached | `policy-rule.v2.json:64` (the member's description), `contracts/README.md:447,466`, `test_pck06_control_refs.py:53` `test_the_description_says_a_reference_is_not_a_claim` | nothing at the contract |
| No validation against an external standard | `test_pck06_control_refs.py:57` `test_a_reference_that_looks_like_a_standard_is_just_a_string`; `invalid/pack.v2/compliance_claim_member.json` (a compliance-claim member is refused) | nothing |
| **Reconstruction and export show them** | the label exists; the values are served nowhere | **the whole half.** (1) The Record holds no rule: `POLICY_EVALUATED` is projected (`record/reconstruct/project.go:90`: `policy_id`, `policy_version`, `reason_codes`) but no code appends it (grep of `services/core`, main and `origin/integ/gw1`) and no payload names a rule, so a reconstruction cannot know which rule's `control_refs` to show. (2) "Export" is three different things on main: `record/export` (the neutral benchmark `audit_record`: digests, no payload text), `record/bundle` (the whole chain for offline verification) and `record/disclosure` (an allowlisted range: `DECISION_MADE`, `VERDICT` only); which of them shows a control reference, and where the label sits, is not decided. (3) The two ways to get the tags (the rule's id in the Record, looked up in the pack at the policy version; or the tags copied into the event) are a Record or a pack-lookup change: Tier 1 and a contract member (AGENT-15) |

## noema#1310 is superseded and should be closed (not closed by this PR)
#1310 "pack.v2 reads intent nodes at intent-node.v2 (A905)" was stacked on #1215, which merged on 9 Dec, and is `mergeable_state: dirty`. Its change edits `pack.v2.json` in place. `main` now has `pack.v3.json` (PCK-07, A1049 and A1051): "pack.v2 with `intent_nodes` read at `intent-node.v2` ... The old file is untouched" (`contracts/INVENTORY.md`). Merging main into #1310 conflicts in four files and, resolved, would put the same change into `pack.v2` that `pack.v3` carries, against the rule that an issued version is not edited in place (A889). Merge aborted; nothing pushed to #1310. I recommend closing it; the closing is the Founder's or SR's call, so I did not.

## Why the display half is a stop and not built (AGENTS section 14; A1477 section 8)
It needs: a producer for `POLICY_EVALUATED` that names the rule that decided (a Trust change, REC-14 slice 2's first point); a choice between a lookup by `policy_id` and `policy_version` and copying the tags into the event; and the choice of export. The smallest safe default (AGENT-02), for the Architect: the Record event names the rule IDs only (`rule_ids`); reconstruction serves them and, beside them, the `control_refs` of those rules read from the pack at the recorded policy version, as one fact `control_refs` whose text always carries the label `reference, not a claim` (so a reader of the JSON cannot drop it), and no export shows them until the Architect names which one. Invalidated by: a pack the reconstruction service cannot read at a past version (the pack's hash is in the Record, so it would need the pack archive), which would make copying the tags into the event the only option. It stacks on `integ/gw1` (A1440 in `record/reconstruct`) and on REC-14 slice 2.

## Session summary
- What changed (PR links): this audit section only. Why: A1477 section 1. Risks: none (documents only). Tests added: none. Debt entries: none. Conflicts raised: none (missing decision).

## Adversarial QA (A1477 section 4)
- (a) No code in this PR. Run here: `test_pck06_control_refs.py` 9 tests OK, `test_a922_pack_v2.py` 22 OK, `tools/codegen/generate.py --check` exact. (b), (c) not applicable. (d) `git diff --stat`: `status/PCK-06.md` only. (e) gitleaks, (g) trace check: in the PR. (f) CI: in the PR.

## Not done
- The display half; closing #1310.

## Pre-work for the next agent
- Exact next step: the Architect's choice among the options above; then REC-14 slice 2 (the producer) and the projection, stacked on `integ/gw1`.
- Do not touch: `pack.v2.json` (an issued version), `policy-rule.v2.json`.

# Session 2026-12-23 20:40 WAT · PCK-06 · the core reads a pack whose rules carry `control_refs` (G2, A1845)

## Audit against `done_when`, main `78a91b241`

| `done_when` item | What main already satisfies | What is missing |
|---|---|---|
| A rule may carry `control_refs` | The contract (`policy-rule.v2.json:63`, `pack.v3`), its fixtures and tests | **The core refused such a pack.** `platform/packdoc` reduced rules to the version 1 view, which has no such member, and `trust/policy` refused an unknown field. The 18 Dec audit read the contract only. Built here. |
| Reconstruction shows them | Rule IDs: #1667 (open) | The served contract has no member that ties a reference to its rule, and the core holds only the current version's policy document. See "Stopped" below. |
| Export shows them | Nothing | A1754: no export until the Architect names one (OD-P-257). |
| The label; no validation against a standard | The contract's text and tests | Nothing for the contract. |

Overlap: no open pull request touches `trust/policy` or `platform/packdoc`. Cut from `main`.

## Session summary
- What changed: `platform/packdoc/control_refs.go` (new) holds the member to the contract; `trust/policy/load.go` accepts it and does not keep it; `packdoc.go` leaves it out of the view. The check is in `platform` because the lint keeps numbers out of decision code, and these two are bounds on a tag, not thresholds.
- Why: no pack has the member today, so nothing was broken or hidden. The first pack to add one would have stopped the core from starting.
- Risks, and how they are contained: a reference changes no decision, because the compiled rule does not keep it. It does change the policy document's hash, so a new tag needs a new publication, like any change of the document. A reference outside the bounds refuses the pack.
- Tests added (REQ-AUD-003, REQ-TRU-004): `trust/policy/control_refs_test.go`, `platform/packdoc/control_refs_test.go` and `control_refs_contract_test.go` (the bounds are read from the schema file), `trust/intakeadapters/control_refs_test.go` (the shipped pack with tags on every rule).
- Regression cases added: the red tests. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- 14 hand mutants, each caught: the empty, count, length, character-count, empty-string, line-break (two), repeat and null checks; the call removed in the loader and in the view; the view step removed; the view step made to drop other members; both bounds moved.
- Boundary cases: 0, 1, 16 and 17 references; 120 and 121 characters of two bytes each; null; a member that is not a list; a reference on the policy or at the top of the pack; a version 1 pack, which still refuses the member.
- Tenant, identity, replay and crash cases do not apply: this is a pure read of a document before the core starts.
- Seen while testing, not changed: `policy.Parse` alone accepts a member name in another letter case, as Go's decoder does, for every member. The core's other pack reader refuses such a pack, so it cannot start with one.

## Stopped: showing the references in the reconstruction
Two things are missing, and both need the Architect (AGENT-02):
1. **The served contract.** `reconstruction.v4.json` facts are single values or flat lists, so no fact can tie a reference to its rule. It needs a minor version (AGENT-15): `{rule_id, control_refs}` entries, the constant label, and a "not available" state.
2. **A past version's document.** The database keeps the version and hash, not the document (DEBT-23), and the core loads the current pack only.
- Smallest safe default: show references only when the core holds the recorded version and its hash equals the published one; otherwise say "not available". Never show another version's references. Until ruled, nothing is shown.
- Also to rule: the reconstruction masks runs of five or more digits, so `ISO 27001` would show as `ISO *****`. The simplest answer is for `packcheck` to refuse such a reference; that narrows A896.
- What would change the default: a ruling that the Record event carries the references itself. That amends A1752.

## Pre-work for the next agent
- Exact next step: the ruling above, then the contract minor on #1667.
- Do not touch: `packs/` in this pull request (A1053).

# Session 2026-12-24 WAT · PCK-06 · the reconstruction shows the references (evidence stream; A1958)

Branch `feat/PCK-06-control-refs-shown`, stacked on noema#1667 (REC-14) with noema#1682 (this task's reader) merged in.

| `done_when` item | Shown by | Missing |
|---|---|---|
| A rule may carry `control_refs` | noema#1682 | - |
| The reconstruction shows them, labelled "reference, not a claim" | `record/reconstruct/control_refs.go`; `control_refs_test.go` (the match by policy, version and hash; another version, another hash, an unpublished document, another tenant's publication: nothing shown); `cmd/core/compose_policydocs_test.go` (the served route holds the loaded packs' documents) | no pack has a reference yet, so a real run shows none |
| The export shows them | **narrowed by A1958**: the reconstruction only, no export change | - |
| Nobody validates them against a standard | nothing does | - |

- What changed: the files above, `cmd/core/compose_policydocs.go`, one field of `Components` and one handler field. No contract change: the items use the served fact types.
- Red `466022a99`: `control_refs_test.go:61` (the POLICY facts lack `control_refs`), `compose_policydocs_test.go:21` and `:43`.
- Why the hash: a pack changed after a decision could otherwise put a reference beside a rule that never carried it. The Record holds the published hash, so the pair is checked, not assumed.
- `wire_readiness_test.go` names `PolicyDocuments` among the fields that are not components (it is optional data, like `EventLabels`).
- Risks: a reader cannot tell "no reference" from "document not held"; the README says so. A long number in a reference is masked ("Standard 12345" shows as "Standard *2345").
- Overlaps: `cmd/core/compose.go` (three small hunks; many open branches edit the file).
- Mutants: 8 run by hand (hash, empty hash and version not compared; label dropped; another rule's reference; mask removed; hash left out; handler not given them); all killed by `control_refs_test.go` and `compose_policydocs_test.go`.
- Debt entries: none. Conflicts raised: none (A1958 decides the export wording).

## Pre-work for the next agent
- Exact next step: after #1667 and #1682 merge, retarget this branch to `main`. Producer of `POLICY_EVALUATED` with rule IDs: noema#1658.
- Do not touch: `packs/` in this pull request (A1053).
