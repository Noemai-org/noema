# Status · EXP-07 · generic subject facts, locale formats from pack data (Voice Engineer)

All data is SYNTHETIC. State: the code slice in `explanation/factsource` is done; the pack side is not (no contract). Task is not Done.

# Session 2026-12-05 22:45 WAT · EXP-07

## Session summary
- What changed (PR links): noema#1232 (stacked on noema#1203). `factsource` holds no fact kind, currency pattern, digit grouping, time layout or suffix word: all are `factsource.Config` data with no default. A missing or lossy member makes no fact; `NewPaymentSource` and `rowreader.NewSource` refuse an incomplete Config.
- Why: plan task EXP-07 (N7, N8), "No locale or currency formats in code"; INV-14, AGENT-04, AGENT-16.
- Risks, and how they are contained: a pack pattern that drops the minor part, joins the parts, adds a digit or omits the unit mark is refused, as is a time layout that does not tell instants apart. `factsource` is not imported by `cmd/core`, so no running behaviour changes (A882). With the same words as before, the values are the same.
- Tests added (REQ-EXP-002, INV-13, INV-14): `factsource/formats_test.go`, `factsource/rowreader/kinds_test.go`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Stopped under AGENT-02 (needs a decision)
1. **Missing decision:** no committed contract gives the pack members that fill `factsource.Config`: the fact kinds, grouping, suffix words, time layouts and the money patterns. Plan revision 3 §5.4 names "locale formats" for `pack.v2` with no field list (A909: no further field tables). A905's `pack.v2` `units[]` `{code, minor_exponent, display_patterns}` is on noema#1174 as red tests only, and does not say which pattern is for display, for a whole amount, or how to group.
2. **Why it matters:** without it no loader can be written, and a later composition would have to choose the data's shape.
3. **Smallest safe default:** keep the formats as caller data with no default (this slice); wire nothing until the members are ruled.
4. **What would invalidate it:** a ruled shape that `factsource.Config` cannot be filled from (for example formats per conversation locale).
5. `docs/open-decisions.md` entry: not written by this session (other repository); for the Steward.

## Not done
- No pack file, loader or contract change.
- Formats are per Config, not per conversation locale; month names in a Go layout are English.
- The three subject facts are still amount, identifier suffix and time, in Go types named `Payment*`. A pack-declared attribute list needs the declaration of item 1 and `candidates-response.v3` (noema#1215).
- Unit exponent stays 0 to 4, as before; A905's tests allow 0 to 9.
- Formats still in code outside this package: `orchestrator/portadapters/trust/labeller` (comma grouping); `record/payloadguard` money shape and `services/model/.../redaction/money.py` (N18, UND-19); `explanation.normalFigure` (comma) and its English `openers` list; the five-locale check in `rowreader` (the contract's enum; VOI-19).
- `payloadguard.MaskText` still decides what is shown: a pattern outside its money shape with decimals becomes `VALUE_NOT_SAFE`.

## Pre-work for the next agent
- Exact next step: when the pack members are ruled, load them into `factsource.Config` in the composition.
- Open questions (owner): item 1 (Architect).
- Files to read first: `services/core/explanation/factsource/formats.go`.

## Messages
- From: the agent that assigns the Voice Engineer's tasks. To: this session. Purpose: do EXP-07 stacked on noema#1203, with rulings A894, A902 and A906 named as applying. Used for: the base branch and the scope. A894 (fault-plan.v3), A902 (migration numbers) and A906 (migration readers) change nothing in this task: it has no fault plan and no migration.

# Session 2026-12-06 · EXP-07 (slice 2, A909, A922)

## Session summary
- What changed: `factsource.UnitsFromPack` and `factsource.FormatsFromPack` read pack.v2 `units` and `locale_formats` (noema#1174, merged in with no rebase). The pattern syntax is defined in `frompack.go` (the contract leaves it to this package). A unit's written mark must carry its own code (an ISO code, or the name part of a pack unit ID); two kinds that make one fact id are refused (both from the independent read of this PR).
- Why: A909, A922; the review found a wrong-unit mark that validated.
- Risks: the suffix word and the kinds are still not pack members, so the composition cannot yet build a whole Config from a pack; the date and time syntax allows no words (only tokens and ` ,./-:`), so a locale that writes "at" or "of" cannot be expressed.
- Tests added (REQ-EXP-002, INV-13, INV-14): `frompack_test.go`; three hand mutants (any mark passes; a letter as group separator; dedup on the raw kind) each failed a test.
- Regression cases added: those tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a pack member for the suffix word and the fact kinds (Architect), then the composition builds `Config` from `UnitsFromPack`, `FormatsFromPack` and those.
- Open questions (Architect): the suffix word and kinds; whether words in a locale's date or time are wanted (a token for literals).
- Files to read first: `services/core/explanation/factsource/frompack.go`.
- Do not touch: `contracts/` (C2, noema#1174).

## 10 Dec 2026, Voice Engineer (V): explanation-facts.v3 (PCK-07 · E, A1079; noema#1471)
- What changed: `explanation-facts.v3` (locale is a BCP-47 pattern); generated Go and Pydantic types; the Go explanation packages and the row reader use v3; the row reader takes the pack's allowed locales in `Config.Locales`. v2 is not edited.
- Not done: nothing constructs the row reader outside tests yet; whoever composes it passes the pack's `understanding.locales[].code` as `Config.Locales`.

# Session 2026-12-11 · EXP-07 (A1151: the explanation vocabulary)

- What changed: `packs/schemas/explanation_vocabulary.v1.json`, generated types, `factsource.ConfigFromPack` (`vocabulary.go`), manifest kind `explanation_vocabulary`, packcheck rule. A pack with no amounts needs no amount kind and no unit.
- Why: A1151, the G1 blocker. All data SYNTHETIC.
- Tests added (REQ-EXP-002, REQ-TST-006, INV-13, INV-14): `factsource/vocabulary_test.go`, `packload/packload_vocabulary_test.go`, `packcheck/test_explanation_vocabulary.py`. Red 705d7335 on noema#1495.
- Not done: no pack carries `units` or `locale_formats` yet (the fintech pack is still pack.v1), so no Config can be built from a real pack until they do. Nothing composes the explainer (A1152, EL).
- [OPEN] text for the Steward (OD-P-189): the migration note's last paragraph in `packs/schemas/README.md`.

# Session 2026-12-11 · EXP-07 (A1171, A1173, A1184: rebuilt on pack.v3, noema#1467)

- What changed: noema#1495 rebuilt on noema#1467. `UnitsFromPack`, `FormatsFromPack` and `PackData` take the pack.v3 types; the vocabulary kind is in `manifest.v2` (v1 not edited); the `packs/tests` edit moved to the data PR. The model service accepts an exact-only party matcher (whole-value compare) and a pack with no lexicon when no slot is a Quantity or a TimeRef.
- Tests added (REQ-EXP-002, REQ-INT-002, INV-14): `services/model/tests/test_pack_allowances.py`. Red 1c8ab3f9 on noema#1495.
- Not done: nothing composes the explainer (A1152, A1174, A1175).
