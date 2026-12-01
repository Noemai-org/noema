# RES-03 · the advice map as a pack member

Updated 2026-11-29. All data is SYNTHETIC. Owner: C2. Order: A790 (committed in `DEC-2026-11-29-architect-rulings-a784-a793`): "RES-03: the advice map is an additive optional pack member. The wording of `advice_do_not` is the Founder's or a native speaker's." OD-P-148 holds it as OPEN and NON-CANONICAL; SR accepts the no-wording rule.

## Task card
- Task: RES-03 (slice 2) · REQ-RES-003 (POC-FR-14, US-04) · SoT: INV-14, AGENT-15, AGENT-16 · Needs: RES-02, EXP-01.
- Done when (plan): US-04 passes. **Not met.**
- Allowlist: `contracts/schemas/pack.v1.json`, `contracts/fixtures/{valid,invalid}/pack/`, `contracts/README.md`, the regenerated `pack_v1` models, `packs/fintech_v1.json`, `packs/fintech/manifest.v1.json`, `packs/tests/test_explanation_advice.py`, this file.

## State
- **Built:** the optional `explanation_advice` member of `pack.v1` (classification to codes; a class outside `TransactionClassification`, an empty list, a repeated or lower-case code or an empty map is refused by the schema, six invalid fixtures and one valid); the fintech pack lists the eight classifications of REQ-RES-003, each `["DO_NOT_RESEND"]`; the manifest pin is recomputed; models regenerated. The reader side is noema#1086 (`Config.Advice`).
- **Not built:** the composition that fills `Config.Advice` from the loaded pack (EL, `cmd/core`); the `advice_do_not` sentences (the Founders' or a native speaker's: none authored here); the question route that forces a fresh read for "should I send it again?" (EL, INP-01); US-04 end to end.
- **Note:** `packcheck validate --templates-required` fails on `main` for the locales `ha` and `ig` (their template files are missing: EXP-04's), as before; this change does not touch templates.

## Session 2026-11-29 · C2 · RES-03
### Session summary
- What changed (PR links): see the pull request of this file.
- Why: A790 puts the advice map in the pack so the core holds no resend vocabulary (INV-14).
- Risks, and how they are contained: an additive optional contract member and one pack member; the pack's hash changes and its manifest pin moves with it; nothing reads the member until the composition does.
- Tests added (REQ-RES-003, INV-14): 1 valid and 6 invalid contract fixtures (`expectations.json` names the keyword each fails on); `packs/tests/test_explanation_advice.py` (2). Red at `bba09a410` (assertions; CI red not observed: queue).
- Regression cases added: the invalid fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL composes `rowreader.Config.Advice` from `explanation_advice`; the Founders or a native speaker write the `advice_do_not` sentences (en-NG as a draft with the review flag, as for A757).
- Files to read first: `contracts/README.md` (the A790 note), `packs/tests/test_explanation_advice.py`.
- Do not touch: the templates' wording.

## Session 2026-12-01 · C2 · RES-03 · the shape must be closed
- **CI at `d63693ad2` was red** (jobs `tests (1)` 141511911768, `model` 141507175448, and `core`): `TestTheGeneratedTypesRefuseWhatTheirShapeForbids` and `test_the_generated_models_refuse_what_their_shape_forbids`: `pack/explanation_advice_class_unknown.json` and `..._class_lower_case.json` break "enum" and the generated types accept them. The generators do not enforce `propertyNames`, so a class outside the list was accepted.
- **Fix:** `explanation_advice` is a closed object with one optional member per classification of `enums.v1` `TransactionClassification` (each a `$ref` to a new `$defs/AdviceCodes`), `additionalProperties: false`. The two fixtures now break `additionalProperties`, which the generated types enforce (`expectations.json` updated). `tools/contracts/test_pack_explanation_advice.py` ties the members to the enum, so the list cannot drift. Models and `shape_refusals.json` regenerated.
- Local: `tools/contracts` (372), the Go `internal/contracts` test, the model `test_contracts_generated.py`, packcheck and the pack tests pass; the fintech pack and its manifest pin are unchanged.
