# Status · AMB-04 (Core Engineer 2) · the SLOT question template

Updated 2026-11-27. All data is SYNTHETIC.

## State
- Order of the Architect, 27 Nov 2026: "A757: build the AMB-04 SLOT question template PR now (optional question_key in intent-node.v1, template key rule, fin.clarify.when text in en-NG with a native-speaker review flag, packcheck per locale); EL builds the resolver." (relayed; not yet committed as a ruling, so this file and the PR body are its record). Questions are `clarification.v1` mode SLOT (A582, A563, A591, A593, A600): the wording is a pack template named by `question_key`.
- Change record (Codex P1 on #1045): A757 is committed in `docs` as `docs/decisions/DEC-2026-11-27-architect-rulings-a753-a765.md` (docs#252, merged). Its migration notes record this contract change: an optional `question_key` on the slot declaration in `intent-node.v1.json`, additive, v1 (A698), in one contract and pack PR for both Founders. That record is the change request for this contract edit (plan §19, AGENT-15); no further decision is open.
- **Built in this PR (noema#1045):** (1) `intent-node.v1.json`: a slot declaration gains the optional `question_key` (pattern of a template id); (2) `packcheck` check `slot_questions` and the template coverage: a slot question has a text in every locale, a candidate_search slot carries none, a key is used once, a key with no slash that no slot names is refused; (3) the pack: the `when` slot names `fin.clarify.when`, `en-NG.json` holds its text, the manifest pin is recomputed; (4) the explanation and en-NG tests loop over summaries only and a new test covers the question keys.
- **The en-NG text is a draft for a native speaker** ("On which day, or at what time, did this happen?"). It is not reviewed (REQ-EXP-002 dependency, EXP-04). `pcm`, `yo`, `ha` and `ig` have no text; none is invented.
- **Not done:** the resolver that builds a SLOT card from the key (EL, A757); texts for the OPTIONS and ATTRIBUTE keys (`fin.clarify.options` and the four `by_*` keys); the four other locales (EXP-04); the answered SLOT value joining the intent as v(N+1) (A743, INP-01).

## Session 2026-11-27 · C2 (A757)

### Session summary
- What changed (PR links): noema#1045.
- Why: a missing optional slot (the time window) had no question wording; the core may not hold wording (INV-14), so the pack carries it.
- Risks, and how they are contained: a new optional contract member (additive, v1, A698). The pack file's SHA-256 changes, so the manifest pin is recomputed and the compile-acceptance fixture `boundary-a604` (the recorder's pin of the pack at its run) is not edited: it records the pack of its own run. A run dispatched after this merges pins the new hash itself.
- Tests added (REQ-AMB-004, REQ-EXP-002, INV-14): `SlotQuestions` (6) and two `TemplateCoverage` cases in `tools/packcheck/test_packcheck.py`; `test_templates_en_ng.py` (question keys equal the slot keys; the forbidden list and plain-language checks cover them); `explanation/questions_test.go`; contract fixtures `valid/intent-node/investigate_slot_question.json` and `invalid/intent-node/slot_question_key_not_a_template_id.json`.
- Regression cases added: the invalid fixture and the packcheck negatives above.
- Debt entries: none.
- Conflicts raised: the plan row AMB-04 is a different task from the order's "AMB-04 SLOT question template" (below).

## Change record and a conflict to record

The change record is the committed A757 (docs#252), named under State above: it carries this contract change's migration notes, which stand as the change request for the edit (Codex P1).

**Conflict to record (AGENT-26).** The plan row `AMB-04` is "Key-slot speech confidence: any key slot below 0.85 forces CLARIFY" (REQ-AMB-007; REQ-VOI-003; Needs VOI-03, AMB-01). The order of A757 calls this work "the AMB-04 SLOT question template". They are different work under one ID. This PR keeps the order's name and cites REQ-AMB-004 and REQ-EXP-002; it does not touch the 0.85 rule or the plan row. Recommendation: the Steward gives the SLOT question template its own task ID in the plan's next version (or a new row), and the Founders commit A757 with that ID; this PR then renames only its title and this file.

## Pre-work for the next agent
- Exact next step: EL builds the resolver over `question_key`; EXP-04 writes the four other locales with a native-speaker review and then the OPTIONS and ATTRIBUTE texts.
- Open questions (owner): who reviews the en-NG wording (Founders).
- Files to read first: `contracts/README.md` (the A757 note), `tools/packcheck/checks.py` (`check_slot_questions`), `packs/fintech/templates/README.md`.
- Do not touch: the pack's `fin.clarify.options` and `fin.clarify.by_*` keys (no text yet; not in this change).

# Session 2026-12-24 15:10 WAT · AMB-04 (the contract member of the adopted threshold; A1970, OD-P-270)

| Item | On `main` | Added here |
|---|---|---|
| Where the adopted threshold is stored (OD-P-270, A1970) | nowhere: `trust-limits.v3` is closed and has no member | the optional `speech_confidence_threshold_bp` |
| The loader | none | `trustlimits.Limits.SpeechConfidenceThresholdBP()`: the value, whether it is set, `ErrNotLoaded` |
| Its use | in noema#1669 (`understanding/interpreter/keyslot.go`), with a threshold passed in | not here |

Overlap: noema#1669 (`feat/AMB-04-voice-confidence`) edits `status/AMB-04.md` and no file of the contract or of `platform/trustlimits`.

## Session summary
- What changed (PR links): none open yet. The contract, its generated types, the loader and the README sections.
- Why: A1970 stores the adopted threshold in the pack; the contract had no place for it.
- Risks, and how they are contained: a pack without the member says "not set", so a consumer can only read speech as unclear; a value under the adopted 0.85 is refused by the schema and by the loader (tighten-only, DEC-2026-10-17, OD-P-30).
- Tests added (REQ-AMB-007, REQ-VOI-003, AGENT-15, AGENT-16): `platform/trustlimits/speech_test.go`; two valid and nine invalid fixtures.
- Red: `359ce572e`: `l.SpeechConfidenceThresholdBP undefined`, and the schema refused `speech_threshold_at_the_bound.json` ("Additional properties are not allowed").
- Hand mutants, each killed: the bound not checked, or lowered to 1 (`TestASpeechThresholdUnderTheAdoptedOneIsRefused`); an absent member read as the bound, and "set" for an absent member (`TestAnAbsentSpeechThresholdIsNotSetAndNeverDefaulted`); no minimum in the schema (`validate.py`, `speech_threshold_zero.json`).
- Regression cases, debt, conflicts: none. The bound of 8500 in the contract follows A233's form for the ambiguity floor; the Architect may confirm it.

## Pre-work for the next agent
- Exact next step: Trust and the interpreter read the member (noema#1669's threshold argument); the pack owner stores the value in a pull request of its own (A1053).
- Open questions (owner): the pack's value (pack owner).
- Files to read first: `contracts/README.md`, the section on this member.
- Do not touch: `packs/*/limits/trust_limits.json` in the same pull request as core.

# Session 2026-12-24 18:50 WAT · CAP-01, on this branch by the lead's order (an evidence source names its read capability; A1949)

| Item | On `main` | Added here |
|---|---|---|
| Which read capability's circuit guards a source's reads | noema#1548 names it in three settings, which A1949 forbids | the optional `evidence_sources[].read_capability` in `evidence-source.v1` |
| The check | none | packcheck `read_capability` |
| Its use | the core side, on noema#1548 | not here |

Overlap: noema#1747 and `feat/TRU-07-packet-labels-v3` edit other functions of `tools/packcheck/checks.py`. No branch had this member.

## Session summary
- What changed (PR links): noema#1746 gains the member, its generated types, the packcheck rule and the README sections. No version moves: like the speech threshold, it is an optional member added in place, and `pack.v3` reads its sources through `evidence-source.v1`.
- Why: A1949, core never finds a capability by a setting that names one.
- Risks, and how they are contained: absent is allowed, so every pack stays valid; a wrong name is refused with one problem that names the source; a core built before this refuses a pack with the member, so this core is deployed first.
- Tests added (REQ-CAP-003, REQ-CTX-001, INV-14, AGENT-15): `ReadCapability` in `tools/packcheck/test_packcheck.py` (absent, each of the four refusals, a shared capability, one problem for each source, the whole run); one valid and four invalid `evidence-source` fixtures.
- Red: `c86bb07c5`, "Additional properties are not allowed ('read_capability' was unexpected)" and no `check_read_capabilities`.
- Hand mutants, six, each killed: each of the four refusals dropped; the check not called; the source not named.
- Regression cases, debt, conflicts: none. The pull request now carries two task cards (AMB-04 and CAP-01); the lead ordered it.

## Pre-work for the next agent
- Exact next step: noema#1548 reads the member and drops its three settings; the values are in noema#1780.
- Open questions (owner): none.
- Files to read first: `contracts/README.md`, "evidence-source.v1 gains `read_capability`".
- Do not touch: pack values in the same pull request as core (A1053).
