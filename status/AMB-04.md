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

# Session 2026-12-23 · AMB-04 · G2

This section is about the plan row AMB-04 (the key-slot speech-confidence rule), not the SLOT question template above. All data is SYNTHETIC.

## Audit

| done_when item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| Any key slot below the threshold forces CLARIFY, even with a unique match (REQ-AMB-007) | Any ambiguity flag makes an intent unresolved (`trust/decide/intent.go`, `Admit`) and stops T7. Nothing raised the flag. A turn the client declared as `voice` was run as if typed (`portadapters/interpreter/port.go`). | The core raises `KEY_SLOT_LOW_ASR_CONFIDENCE` before its gate (`understanding/interpreter/keyslot.go`). The turn then ends in AWAITING_CLARIFICATION and Trust is not asked. | The question itself ("Did you say ...?"): no question mode confirms a value, and a clarification is not recorded or delivered yet (AMB-02). |
| Property test: low key-slot confidence never yields a write decision | None | `TestPropertyALowKeySlotOnASpokenTurnNeverYieldsAWriteDecision` (real gate, any key slots, any threshold, a unique match) and `TestPropertyAnIntentWithLowKeySlotSpeechNeverPassesT7` | None |
| A provider with no confidence makes every key slot low (REQ-VOI-003) | Helper functions in `services/model/noema_model/voice/` | A missing, unreadable, out-of-range or contradictory value, or no configured threshold, reads as low (an out-of-range value is refused by the gate) | The model service carrying a real confidence: it refuses every channel but `text` (A228: voice stays refused in G1) |

## How it works

- **Who says a turn was spoken.** The channel of the recorded `INPUT_RECEIVED`, which the input gateway writes for the authenticated session before anything runs. `record/admission` reads anything but the word `text` as spoken. The model's answer never decides it (INV-02). The channel is the client's declaration in its request; the core has no other source for it.
- **What is compared.** The utterance's `source.asr_confidence` (the minimum over its tokens, A228), and the `confidence` of each Quantity, Party and TimeRef slot. The utterance's value also covers a key slot the model left out.
- **Safer readings taken (AGENT-20).** (1) An utterance below the threshold raises the flag even when it names no key slot, so a spoken turn may be asked about more often than the rule requires. (2) A slot's `confidence` is held to the same threshold on a spoken turn; the contract does not say whether it is the speech or the extraction confidence, and this can only tighten.
- **No number is in code.** `Config.KeySlotThresholdBP` has no value in `cmd/core`, so in production every spoken turn needs the user.

## Still needed for AMB-04 to be Done

1. **Contract and pack:** a member for the adopted threshold (0.85, DEC-2026-10-17, OD-P-30). Neither `pack.v3` (closed) nor `trust-limits.v3` has one. A change request (AGENT-15) decides the file and the name; the pack values follow in their own pull request (A1053).
2. **Wiring:** `cmd/core/wire_understanding.go` then sets `KeySlotThresholdBP` from each pack's data, at both places that build an Interpreter.
3. **Voice path:** the canonical input carries `voice` with its token confidences, the model service accepts it and fills `source.asr_confidence` (`asr_confidence_basis_points`) and each slot's confidence. Blocked by voice being refused in G1.
4. **The question** that confirms the value heard, and how its answer clears the flag (AMB-02, AMB-03).
5. The voice subset has not run; "0 decisions on a low key slot" is not measured there.

## Overlap

Checked against the open pull requests of 23 Dec 2026: none changes a non-test file of this change. noema#1630 changes `cmd/core/wire_understanding.go`, which this change does not touch. noema#1625 and noema#1585 add other files under `understanding/`; noema#1619 is the voice package of the model service, not touched.

## Session summary
- What changed (PR links): not published yet (branch `feat/AMB-04-voice-confidence`).
- Why: a spoken amount, name or time that was heard badly must be confirmed, never acted on.
- Risks, and how they are contained: a client that sends `channel: voice` today gets a clarification instead of an answer. That is intended until a confidence and a threshold exist. Typed turns are unchanged.
- Tests added (REQ-AMB-007, REQ-VOI-003, INV-02, INV-06): `understanding/interpreter/keyslot_test.go`, `orchestrator/portadapters/interpreter/spoken_test.go`, `orchestrator/portadapters/admissions/spoken_test.go`, `record/admission/spoken_test.go`, `trust/intake/key_slot_speech_test.go`.
- Regression cases added: the spoken turn that ran as typed (`spoken_test.go`).
- Debt entries: none.
- Conflicts raised: none new.

## Adversarial QA
- Hand mutants: 21, all killed: the comparison made exclusive, a missing threshold passing, the channel, the utterance or the slots ignored, a missing confidence accepted, each of the three slot types dropped, missing flags repaired, a repeated or unsorted flag, the model's flags dropped, the rule run on typed turns, the rule off, each bound of the configuration, each hop of the spoken fact dropped, an unknown channel read as typed, another event read as spoken.
- Boundary: 8490, 8499, 8500 and 8510 for each slot type and for the utterance; thresholds -1, 0, 1, 10000 and 10001.
- Empty and malformed: no slots, no flags, null flags, flags that are not text, a fraction, text for a number: the gate refuses each and nothing is saved.
- Try to break: the model claims the turn was typed, claims full confidence, omits the key slot, omits the confidence, or already raises the flag: the flag is there each time. Renaming a key slot's type is refused by the gate (`SLOT_TYPE`, an existing rule). A client that declares speech as `text` is not detected: the core has no other fact.
- Wrong tenant and wrong identity: unchanged checks in `record/admission`, the admissions port and the interpreter port; their tests pass.
- Concurrent, replayed, crash at each step: not applicable. The rule is a pure function of the proposal and the recorded input, and it adds no write; a replay reads the same event.

## Pre-work for the next agent
- Exact next step: the change request for the threshold member (item 1).
- Open questions (owner): where the threshold lives, `trust-limits` or `understanding` in the pack (Architect); whether a spoken utterance that names no key slot should be asked about (Architect).
- Files to read first: `understanding/interpreter/keyslot.go`, REQ-AMB-007, REQ-VOI-003, A228.
- Do not touch: the value 0.85 (AGENT-16).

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

# Session 2026-12-24 (wiring) · AMB-04 · G2

Ruling built: A1970. The threshold is the pack's `speech_confidence_threshold_bp` (trust-limits.v3, noema#1746, merged into this branch). It replaces items 1 and 2 of "Still needed" above.

## Session summary
- What changed: `cmd/core/compose_speech.go` reads the threshold; `wire_understanding.go` gives it to the Interpreter at both places that build one.
- Why: at or above the pack's threshold, speech is treated like typed text; below it, the person is asked.
- Risks, and how they are contained: the shipped pack states no value yet, so every spoken turn is still asked about. Limits that are pinned and cannot be read stop start-up. The core holds no number.
- Tests added (REQ-AMB-007, A1970): `TestAMB04ASpokenTurnIsHeldToItsOwnPacksThreshold` (real PostgreSQL and mutual TLS, both places, 8500 and 8499, another pack's value, no value), `TestAMB04TrustLimitsThatCannotBeReadStopStartup`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Still needed for AMB-04 to be Done
1. The value 8500 in the pack's trust limits (the pack owner; the values pull request).
2. The voice path in the model service (voice is refused in G1, A228).
3. The voice subset has not run.

## Overlap
noema#1746 (merged here; this pull request is stacked on it). No other open branch changes `compose_speech.go`. The composed test of a spoken question on the whole intake is in noema#1680, which stacks on this branch.

## Pre-work for the next agent
- Exact next step: the pack value.
- Files to read first: `cmd/core/compose_speech.go`, `understanding/interpreter/keyslot.go`.
- Do not touch: the bounds in the contract.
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
||||||| merged common ancestors
<<<<<<<<< Temporary merge branch 1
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
||||||||| f84378bad
=========
# Session 2026-12-24 (wiring) · AMB-04 · G2

Ruling built: A1970. The threshold is the pack's `speech_confidence_threshold_bp` (trust-limits.v3, noema#1746, merged into this branch). It replaces items 1 and 2 of "Still needed" above.

## Session summary
- What changed: `cmd/core/compose_speech.go` reads the threshold; `wire_understanding.go` gives it to the Interpreter at both places that build one.
- Why: at or above the pack's threshold, speech is treated like typed text; below it, the person is asked.
- Risks, and how they are contained: the shipped pack states no value yet, so every spoken turn is still asked about. Limits that are pinned and cannot be read stop start-up. The core holds no number.
- Tests added (REQ-AMB-007, A1970): `TestAMB04ASpokenTurnIsHeldToItsOwnPacksThreshold` (real PostgreSQL and mutual TLS, both places, 8500 and 8499, another pack's value, no value), `TestAMB04TrustLimitsThatCannotBeReadStopStartup`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Still needed for AMB-04 to be Done
1. The value 8500 in the pack's trust limits (the pack owner; the values pull request).
2. The voice path in the model service (voice is refused in G1, A228).
3. The voice subset has not run.

## Overlap
noema#1746 (merged here; this pull request is stacked on it). No other open branch changes `compose_speech.go`. The composed test of a spoken question on the whole intake is in noema#1680, which stacks on this branch.

## Pre-work for the next agent
- Exact next step: the pack value.
- Files to read first: `cmd/core/compose_speech.go`, `understanding/interpreter/keyslot.go`.
- Do not touch: the bounds in the contract.

# Session 2026-12-24 (second) · AMB-04 · hand mutants

- 13 hand mutants of the threshold and the key-slot rule: 11 were caught by the tests that stood.
- One was not: a number of the core's own for a pack that pins no limits file. `TestAMB04APackWithNoLimitsGivesNoThreshold` now catches it. No non-test code changed.
- One changes nothing that can be seen: without the upper bound in `reaches`, a confidence above 10,000 counts as heard well, but the gate refuses that intent anyway (`TestTheRuleNeverRepairsAnObjectTheGateRefuses`). The bound stays as a second guard.
||||||| merged common ancestors
>>>>>>>>> Temporary merge branch 2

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

---

# Session 2026-12-28 · AMB-04 (IO findings pass)

## Session summary
- SR2 found two hand mutants alive (read of 26 Dec): `reaches` without its upper bound, and `heardWell` with unreadable `slots` treated as heard. Both are now held by `keyslot_internal_test.go` (`TestAConfidenceOffTheScaleIsNeverHeardWell`, `TestSlotsThatCannotBeReadAreNeverHeardWell`), killed with each mutant applied by hand (3 failing assertions each) and passing on the real code. No code of the rule changed.
- The body's file list now names the `cmd/core` wiring and the `trust/intake` test.
- Not done, not IO's: retarget to `main` (the base #1746 merged on 26 Dec); this code is also in release #1830 (merge one, never both); A2257 takes voice out of the POC, and the Architect says whether this still merges; Codex asks to close it as superseded by v4.3; the threshold value (a Founder's, proposed in #1780).
