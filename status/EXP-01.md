# Status · EXP-01 (Core Engineer 2) · template-only explanations

Updated 2026-11-06. Plan task EXP-01 (owner C2; REQ-EXP-002; Needs OUT-01, merged). Rulings: A8 (templates in the pack as data, en-NG; code in `services/core/explanation/`) and A18 (templates keyed by (outcome class, locale), the template ID is an output; one contract bump carries the explanation-facts shape and a nullable `voice.audio_ref`; no tag, A12). The card (docs#113) stays a draft; its Q1 is answered by A8 and A18 and the PCK-02 format already in `packs/fintech/templates/README.md` (one JSON file per locale, keyed `<outcome_id>/<classification>`).

## Slice 1 · the contract bump (this PR)
- `explanation-facts.v2.json`: v1 with the input list `template_ids` replaced by `outcome_id` and `classification`, and a new `voice` object whose `audio_ref` is a nullable reference (null when no audio exists). C2 defines it under A18; the shape is a reading of "nullable voice.audio_ref" and is easy to change before anything serves it. Fixtures: the v1 set re-expressed in v2 plus two valid (audio_ref null and set) and seven invalid. INVENTORY row with the AGENT-15 migration note. Generated Go and Pydantic types regenerated, not edited. No tag.
- Order of work: fixtures and schema were written together, and I pushed before running the contracts unit tests: `tools/codegen/shape_refusals.py` needed regenerating for the new invalid fixtures (fixed in the next commit); `tools/contracts/validate.py` is the check (it fails on a schema without a valid and an invalid fixture and an INVENTORY row). I did not push a tests-only commit for this slice.

## Slice 2 · en-NG templates (noema#PR stacked on this one)
- `packs/fintech/templates/en-NG.json`: 5 outcomes x 7 classifications = 35 static texts, no digit, no placeholder (every figure/time/name comes from facts, REQ-EXP-001). Tests first: `packs/tests/test_templates_en_ng.py` (red commit, then green). Other locales are EXP-04's; the real pack still fails `--templates-required` until EXP-04.

## Next slices
3. `services/core/explanation/`: `Render(facts) -> {text, claims, template_id, template_version}` from the pack data, with the §31.2 checks that need no model.

## Slice 3 · the renderer and the validator (stacked on slice 2)
- `services/core/explanation/`: `LoadTemplates`, `Fallback` (template text, template ID `<locale>/<outcome_id>/<classification>`, version = digest of the locale file), `Validate` (PERD 31.2 checks 1 to 4 plus forbidden patterns). Failing-first: tests-only commit "EXP-01: failing-first tests for the deterministic fallback renderer and the claim validator (red on purpose)". Mutation check: eight mutants (each check, unknown fact, template span, template id, forbidden pattern, fact claims) all killed after two added cases.
- Gap, stated: the forbidden-claim pattern lists are "pack data" in PERD 31.2 but no such file exists in the pack yet; `Validate` takes the patterns as an argument. A pack file for them is a pack-owner (PCK) change.

### Codex review of #224 (three findings, fixed test-first)
Check 2 now compares whole figures (thousands separators dropped, so 50 is not 50,000; a time also matches its hour:minute), counts each fact's `as_of` and `source_label` as fact data, and blocks any capitalised word that is neither in the facts, nor in the rendered template, nor an ordinary English function word (`openers`, language syntax not domain data, reversible if too strict: a false block falls back to the template). Red commit af1bb63, then the fix; six mutants killed.

### Codex review of #224, round two
A calendar date is one value in check 2 (`2026-05-11` no longer passes against `2026-11-05`), and a template-bound claim must be the template the input facts select (`<locale>/<outcome_id>/<classification>`), so a SUCCESS_CONFIRMED template cannot pass against INSUFFICIENT_EVIDENCE facts. Red commit first, then the fix; three mutants killed.

### Codex review of #224, round three
A claim is supported only by KNOWN facts (INV-13, EXP-02): citing an INFERRED fact, alone or with a KNOWN one, is blocked, because a claim carries no hedge marker. Reversible: a later `Hedged` flag on a claim could allow an INFERRED fact in hedged wording; that is a contract change and not made here. Red commit first; one mutant killed.

### Codex review of #224, round four
Name detection no longer depends on capitalisation: every word of a rendered text must occur in the facts (value, label, as_of, kind), in the pack's reviewed templates for the locale, or be an ordinary function word, so `we spoke to bello` is blocked. A consequence to know about: a model text that uses words the templates do not (for instance "money is safe") is blocked and falls back to the template; widening the vocabulary is a pack-data change for EXP-03/EXP-04, not code. Duplicate fact IDs are refused. Red commit first; three mutants killed (one, forcing the duplicate's status to KNOWN, is equivalent because the duplicate error already blocks).

# Session 2026-11-08 · EXP-01 slice 3 · the forbidden-claim lists as pack data (Architect decision A3)

## Session summary
- What changed: `packs/fintech/templates/en-NG.forbidden.json` (nine patterns, from PERD 31.2 and the earlier Python list), `explanation.LoadForbidden`, README lines in `packs/fintech/templates/` and `services/core/explanation/`. The Python template test now reads the pack file instead of its own literal list, so one source feeds both checks.
- Tests added: `forbidden_test.go` (load; every pack template passes its own list; the seven PERD claims are blocked by check 3; a missing, empty, blank, duplicate, invalid or non-array file fails closed) and `ForbiddenClaimsFile` in `packs/tests` (shape, coverage, packcheck does not take the sibling for a locale). Red first (commit 89d723b).
- Directory check (the Architect asked): the templates live in `packs/fintech/templates/<locale>.json` (R3 (c)); `LoadTemplates` and packcheck read only that exact name per declared locale, so `<locale>.forbidden.json` beside them is not read as a locale.
- Debt entries: none. Conflicts raised: none.

# Session 2026-11-08 (later) · EXP-01 slice 3 · EL's blocking finding on noema#224

## Session summary
- What changed: the figure, digit-run and word patterns of `explanation.go` read any script (`\p{Nd}`, `\p{L}`, `\p{M}`), and the digit-run length counts runes, not bytes. README: the non-semantic binding, the caller must take outcome and classification from the verdict, `ErrNoTemplate` is never shown, why `Validate` is long.
- Why: EL's statement at 8caf0dd was NOT READY: fullwidth and Arabic-Indic digits and a Cyrillic name passed checks 2 and 4. I had posted "READY FOR CODEX" at 140fe67 over that open finding; that was premature and is corrected here.
- Tests added (PERD 31.2 checks 2 and 4, AGENT-13): `unicode_test.go` (nine inputs must be blocked, long digit runs in other scripts must be blocked by check 4, every pack template still passes). Red first (commit e18f3286).
- Debt entries: none. Conflicts raised: none. The `forbidden == nil` case of `Validate` is still allowed (tests pass nil on purpose); the production caller loads the list with `LoadForbidden`.

# Session 2026-11-08 11:50 WAT · EXP-01

## Session summary
- What changed: `voice.audio_ref` in `explanation-facts.v2` is now `^aud_[A-Za-z0-9]{2,32}$` (was `^[a-z]+_[A-Za-z0-9_]{2,64}$`); Go and Pydantic types regenerated; INVENTORY row updated. Noema#211.
- Why: the Voice Engineer's F1 at `8c5f23a`: the old pattern accepted any lower-case prefix and embedded underscores up to 64 characters, values outside both named reference types (`aud_` spoken answer, `raw_` utterance input, docs#137). The format `aud_` plus a bounded alphanumeric suffix is the Voice Engineer's exact fix and matches the valid fixture. The Security Reviewer's confirmation of the prefix is open in noema#371; if it differs, the pattern moves once, on this PR.
- Risks, and how they are contained: still a breaking v2 that nothing serves yet (EXP-01), so no producer breaks. Tightening only; no value that validated before and is a real reference is lost (`aud_01HZYXWVUTSRQ` still validates).
- Tests added (REQ-EXP-001, AGENT-13): four invalid fixtures (other prefix, embedded underscore, oversized suffix, base64 audio in the field). The first three failed before the schema change (`tools/contracts/validate.py`, commit 4138060); the base64 one already failed on the old pattern and stays as a regression case.
- Regression cases added: the four fixtures above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge main into #217 and #224 after #211 lands (the stack is built on this schema).
- Open questions (owner): SR to confirm the `aud_` prefix (noema#371).
- Files to read first: `contracts/schemas/explanation-facts.v2.json`, `contracts/fixtures/invalid/explanation-facts.v2/`.
- Do not touch: generated `*_gen.go` and `explanation_facts_v2.py` by hand.

## Session 2026-11-12 04:00 UTC · EXP-01 · the template version is checked (follow-up to noema#224)

## Session summary
- What changed: `Validate` refuses a template-bound render whose `TemplateVersion` is not the loaded version of its template (new `Templates.version`, four lines in `Validate`), with `TestATemplateBoundRenderMustCarryTheLoadedTemplateVersion` (empty, another digest, the loaded digest upcased, the loaded digest plus text, not a digest) and a README paragraph. Nothing else in the package changed.
- Why: found by C2 while answering the review of noema#224: text and template id were right but the version string was not compared with the loaded digest, so a wrong value would have been stored as provenance (A18). It cannot change what a customer sees. Not part of the four findings on noema#224; it waited until that PR merged (A131).
- Risks, and how they are contained: a render that carries no template version (fact-bound claims only) is not checked; a caller that builds a template-bound render by hand must copy `Fallback`'s version. Both are stated in the README.
- Tests added (REQ-EXP-002, A18): the one above. Failing first: seen failing locally on the five variants before the fix (no separate red CI run). Mutants killed: check disabled; case-insensitive comparison.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 4 (the `orchestrator.Explainer` constructor) waits on the two decisions on noema#461.
- Do not touch: the fallback templates (EXP-04's content).


## Session 2026-11-12 (C2) · slice 4: fact slots, FactsSource, the Explainer (ruling A155)
- **What changed:** `{fact:<kind>}` slots (`slots.go`, `Fallback`, `LoadTemplates`, `Validate`); `FactsSource`, `Recorder`, `Subject`, `Event`, `Explanation` and `NewExplainer`/`Explain` (`explainer.go`); tests `slots_test.go` and `explainer_test.go`; README.
- **Failing first:** tests-only commit `4b199633` did not compile.
- **Mutations by hand, each red:** slot ambiguity, INFERRED fact, brace in a value, empty value, no fact, stray brace in a template, `Validate` brace check, `Validate` span check (first survived: the figure check caught my altered text; added a reordered-words case), fact IDs dropped, the render record error ignored, the block record error ignored, `Blocked` flag, subject unchecked, decision unchecked, no timeout (red in 2 s after the hang-based test was replaced), forbidden list not applied, empty forbidden list accepted, wrong rule code, correlation id unchecked (survived until a test existed), nil recorder accepted, text in the blocked event.
- **Debt for the Steward to register:** rule codes come from prefixes of `Validate`'s message strings (`ruleOf`); a typed problem list would remove the string matching. The rule code names are mine (PERD 28.2 says `EXPLANATION_BLOCKED{rule}` without a list); REC-04 may rename them.
- **Not done, stated:** the Record-backed `Recorder` (payload shapes are REC-04's), the real `FactsSource` (EL, A155), the compose adapter (EL), the pack templates with slots and `packcheck` (needs one Founder approval, A155).
- **Conflicts raised:** none.

### Pre-work for the next agent
- Exact next step: C2 builds the `RecordRecorder` (as `core-edge`, `EXPLANATION_RENDERED` claims in the shape `record/reconstruct/project.go` reads, `EXPLANATION_BLOCKED{rule}`), then the pack edit under Founder approval.
- Open questions (owner): the payload shape of `EXPLANATION_RENDERED` for template-bound claims (REC-04).
- Files to read first: `services/core/explanation/README.md`, `explainer.go`.
- Do not touch: the pack templates (Founder approval).

## Session 2026-11-12 (C2) · slice 5: the Record-backed Recorder (ruling A155)
- **What changed:** `services/core/explanation/recorder/` (`Recorder`, `doc.go`, `README.md`, `recorder.go`), tests `recorder_test.go` (against PostgreSQL) and `build_test.go` (no database), the README of `explanation/`.
- **Failing first:** the tests-only commit `8662462e` (the package did not exist). The PR was opened on that head so its CI run is the red evidence. That commit built an unsigned `chain.Appender`; `main` requires a signer per emitter since REC-08 (`record/chain` refuses to append otherwise), so the implementation commit adds `recordsig.All` to the test world.
- **Local limit, stated:** this machine has no pgsodium, so a database append cannot succeed here and `recorder_test.go` ran in CI only. The rule layer (`build_test.go`) ran locally, with 31 hand-run mutations of `recorder.go`, each red; three first did not compile (an unused variable or import) and were redone in a compile-safe form.
- **Found while doing it:** my open PRs noema#466 (input gateway) and noema#471 (admitted-intent store) were cut before REC-08 reached `main` and build an unsigned Appender in their tests. They will fail on `core` once they meet current `main`; both need `main` merged in and `recordsig.All` in their test worlds (done in follow-up pushes, noted on each PR).
- **Debt for the Steward to register:** none new. **Conflicts raised:** none.

### Pre-work for the next agent
- Exact next step: EL wires `Recorder` (the tenant's core-edge login), the real `FactsSource` and the adapter in `compose.go`; the pack templates with slots need one Founder approval.
- Open questions (owner): the marker for a template-only claim's `bound_fact_status` (Architect or REC-04).
- Files to read first: `services/core/explanation/recorder/README.md`, `recorder.go`.
- Do not touch: the pack templates (Founder approval).

## Session 2026-11-12 (night) · EXP-01 · the notes of the reviews of noema#493 (merged)
- **What changed:** `blockedPayload` stores the rule codes sorted and without repeats and `rule` is the first (EL's P2 1; the README already said sorted); the Record-backed test `TestWhatTheReconstructionCouldNotServeIsNotWritten` now uses a template id that passes the shape rule, so its "rendered event with a rule" and "event without a correlation id" cases are refused for the rule they name (EL's P2 3; checked against `build`: "carries no rule" and "the correlation id is not well formed"); `explanation/recorder_callers_test.go` fails if any code in the core other than the Explainer calls `AppendExplanation` (Security Reviewer, note 1); README sentences for the shared object reference and the unrecorded `PrincipalID` (C1, EL P3).
- **Failing first:** `TestTheBlockedEventStoresItsRulesSortedAndWithoutRepeats` was red locally (the stored rules were in the caller's order). Mutation by hand: a call added in another package is red; the Explainer's own call is found.
- **Not changed, stated in the README for the reviewers (decisions, not fixes):** the digit rule across separators (a decision about ruling A154; the single source is noema#468's `platform/masking`, to which the recorder's second copy of the threshold moves when it merges, EL's P2 2), a count cap on `FactIDs` and `Rules`, and how `reconstruct` reads two events for one correlation.
- Debt: the second copy of the digit threshold (`maxDigitRun` in the recorder), until noema#468 merges. Conflicts raised: none.

# Session 2026-11-14 16:45 WAT · EXP-01 · the FactsSource slot inventory (ruling A209, relayed)

## Session summary
- What changed: `services/core/explanation/facts-inventory.md` (new, documentation only). It lists the `{fact:<kind>}` slots the pack's templates would hold and the Record source of each fact kind, each row marked **stated** (a PERD or user-story sentence) or **[REC]** (my reading, for EL to confirm).
- Why: the Founder's order of 14 Nov 2026 (A209): post the inventory as a PR so the Founder can give the A155 approval for the pack edit.
- Risks, and how they are contained: no pack, code or contract changes; the templates still hold no slot. Seven fact kinds are proposed; three kind names (`payment.counterparty`, `case.team`, `case.clock`) and their Record sources are my reading, flagged for EL.
- Tests added: none (documentation). Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL confirms or corrects the Record sources; the Founder approves or strikes slots (A155); then one PR edits the `en-NG` templates (slot plus a slot-free sentence beside it) and `packcheck`/the template tests move with it.
- Files to read first: `services/core/explanation/facts-inventory.md`, `slots.go`, `packs/fintech/templates/en-NG.json`.
- Do not touch: the templates before the approval.

# Session 2026-11-14 · EXP-01 · the Explainer port adapter (A155)

## Session summary
- What changed (this PR): `orchestrator/portadapters/explainer` (package `explainerport`): `Port.Explain` implements `orchestrator.Explainer` over `explanation.Explainer`: the session becomes the subject (tenant and principal), the decision ID passes untouched, a blocked answer returns no text, and an error returns no text with it. Four tests (tests first, red in CI); four mutants killed (text on a block, principal dropped, text with an error, no-decision check dropped).
- Why: the G1 card's Explainer lane (noema#436): the write path's EXPLAINING state needs the port; the template Explainer exists, the port did not.
- Risks, and how they are contained: the port adds no decision of its own; the explainer renders, validates and records (EXPLANATION_RENDERED or EXPLANATION_BLOCKED) before it returns anything. It cannot show the text of a blocked answer.
- Tests added (REQ-EXP-002, REQ-AUD-002, INV-12, INV-13): `port_test.go`.
- Not done, stated: the real `FactsSource` behind the explainer (A155: the orchestrator builds it): it must read the decision record, its sealed snapshot and the evidence payloads to build `explanation-facts.v2`, which needs a design of which evidence fields become which fact kinds; it is the next lane. The port is not plugged into `cmd/core` yet (the composition PR).
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the `FactsSource` design (EL), then plug the port into `Components.Ports.Explainer`.
- Files to read first: `explanation/explainer.go`, `orchestrator/portadapters/explainer/port.go`.
- Do not touch: `explanation` internals from the port.

# Session 2026-11-15 · EXP-01 · EL's corrections on the slot inventory (noema#586)

## Session summary
- What changed (PR noema#586): the inventory's source column is now "Source (two reads)": the Record events carry hashes, references and statuses, and the values come from the item's payload by `payload_ref` through EL's `PayloadReader` (noema#599, A228 relayed). The account's last four digits and the grouped amount are derived by the source from `account_ref` and `amount_minor`; `case.ref` is the receipt's `external_ack` formatted without the year and masked (A207); `case.team` comes from the executed plan's `owner_queue`; `case.clock` needs `SLA_EVALUATED` to carry the committed time or it has no source. `payment.counterparty` is the masked form only, the Founder's call, and not in the pack. EL's answer to open point 2 (KNOWN only) is recorded. `main` was merged in for the conflict in this note.
- Why: EL's independent read on noema#586 (15 Nov 2026) found the original "Record source" column wrong about where values live.
- Risks, and how they are contained: documentation only; no pack, code or contract change.
- Tests added: none (documentation). Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after the Founder's A155 approval, EL builds the real `FactsSource` over the Record reader, the sealed snapshot items and the `PayloadReader`; one fact per slot, KNOWN only; a slot with no source refuses.
- Do not touch: the pack templates in this PR (noema#595 holds them).

# Session 2026-11-26 · EXP-01 · StepFactSource for the Recorder (A550, A556, A706, A710)

No task row names StepFactSource; A550 and A710 give it to C2 and the order names EXP-01, so this is the row used.

## Session summary
- What changed (PR noema#1027): `orchestrator/portadapters/trust/stepfacts.go` (`SealedSteps`, the production `StepFactSource` of the Recorder: `TargetVersions` and `StepFacts`); `trust/reconcile/mapping/target_versions.go` (the mapping's optional `target_versions` member: `TargetVersion`, `DeclaresTargetVersion`); the pack's evidence mapping `fin.map.v1@3` declares the ledger source's `version_token` and `complete` members, with its manifest pin and id; packcheck checks the member as the loader does; READMEs. The explainer's own facts source (A710's other C2 row) is a separate piece and is not touched.
- Why: A550 and A710 (the Recorder's StepFactSource, from the sealed-snapshot reader), A556 (the target version token is a mapped field in the pack mapping, C2's), A706 (`version_token` is the maximum entry version as a string; `complete` means the read answered and was not unavailable; EL's reader change is noema#1004).
- Risks, and how they are contained: a wrong version would bind a grant to a stale target. The token is read only from the sealed snapshot's item for the step's own target (one item, KNOWN, payload verified against its hash, marker true); every other case is `ErrStepVersion` with no version. The freeze Permission is a named gap (`ErrStepPermission`), so no grant can be issued from this source until the freeze row (noema#958) and a Record `FreezeReader` exist.
- Tests added (REQ-TRU-009, REQ-RES-002, REQ-CTX-004; INV-17, INV-19, INV-20, INV-21; AGENT-13): `stepfacts_test.go`, `mapping/target_versions_test.go`, `tools/packcheck/test_manifest.py` (`MappingTargetVersions`).
- Regression cases added: the three files above. Debt entries: none new.
- Conflicts raised: none. Deviations stated in the PR: the mapping loader (`trust/reconcile/mapping`) and packcheck are outside the first allowlist; they were needed for the member to load and be checked, as noema#818 did for `rows_from`.

## Pre-work for the next agent
- Exact next step: when noema#958 merges and C1 or EL provide a Record `FreezeReader`, add a port that gives `FreezeGate.PermitResult` the reconciliation of the step's target and the effective freeze, and make `SealedSteps.StepFacts` return `RecordStepFacts{TargetVersions, Permission}`; the named-gap tests change with it. EL wires `SealedSteps` (the mapping from `packload`, the payload reader) in the composition.
- Open questions (owner): the freeze allow-list consumer fails closed on a missing entry (EL); a pack whose write capability has `concurrency_control: NONE` has no token, and this source gives every step one or refuses (the two write capabilities of the fintech pack are `CONDITIONAL_WRITE`); the item's resource kind is not compared with the step target's kind (the sealed item has no resource scope; the source record id and the mapping's declared source decide).
- Files to read first: `orchestrator/portadapters/trust/stepfacts.go`, `trust/reconcile/mapping/target_versions.go`, `packs/fintech/evidence_mapping/mapping.v1.json`.
- Do not touch: `fin.map.v1@3` pins without recomputing `sha256sum`; noema#988 (PCK-05) also changes this mapping file (the rule set id), so whichever merges second merges main and recomputes the pin.

# Session 2026-11-26 · EXP-01 · the explainer row reader behind `FactsSource` (A710, A675; C2)

## Task card (PERD §61.4)
- Task: EXP-01 (REQ-EXP-001, REQ-EXP-002, REQ-SEC-004). SoT: INV-04, INV-07, INV-12, INV-13, INV-14, INV-19, AGENT-13, AGENT-16, AGENT-17. Rulings: A710 (committed in `DEC-2026-11-26-architect-rulings-a704-a720`: "Explainer row reader for `explanation.FactsSource`: C2"), A550, A556, A665, A675, A692, A711.
- Allowlist: `services/core/explanation/factsource/rowreader/` (new), one paragraph in `services/core/explanation/README.md`, this file. No migration, role grant, contract, pack or composition change.
- Acceptance: (1) the rows are read as the tenant's own Trust login, in one read-only transaction, with the tenant in every WHERE; another tenant's decision is `ErrNotFound`, the same as an absent one. (2) An absent, ambiguous or mismatched row is a typed error and no fact. (3) A case reference only from an ACKNOWLEDGED receipt with its acknowledgement and an ACHIEVED verdict. (4) The outcome is the one the verdicts of the decision's own grants name; none or several is an error. (5) No recipient name, no pack vocabulary in code, nothing defaulted.

## Session summary
- What changed (PR noema#1015): `explanation/factsource/rowreader`: `Reader` (`read.go`: six statements over `decision_record`, `context_snapshot`, `admitted_intent`, `decision_grant`, `execution_receipt` and `outcome_verdict`) and `Source` (`source.go`: `explanation.FactsSource`, built over a `RowsReader`, a `Payments` seam, a `Locales` seam and a clock). It builds the case kinds through `factsource.Case` and the envelope (schema "2.0", correlation, outcome, classification, locale).
- Why: A710 gives the explainer row reader to C2; A556 said the case kinds stay unknown until lane 5 has a reader for the receipt; the receipt, the grant and the verdict are rows the Trust login can already read, so no new login or grant is needed.
- The login: the tenant's own `trust_rw` login (the one `reconcilerport.Store` uses), because it holds SELECT on every table read here (`0001`, `0007`, `0008`, `0012`, `0020`, `0026`) and row-level security binds each to the login's tenant (`0018`). `outcome_rw` cannot read `context_snapshot` (the classification) and the `core-edge` emitter login holds no SELECT at all.
- Risks, and how they are contained: a read of a stored receipt is not a signature check; the receipt reached its table only through `receipt_insert`, which verifies the Ed25519 signature (0013), and a case reference additionally needs the ACHIEVED verdict row, which `outcome_record_verdict` wrote after reading the target (INV-04). The investigation is found by the signed document's correlation (`json ->> 'correlation_id'`), which no index covers: an indexed path would need a migration (Tier 1, A463), so it is a [OPEN] below.
- Tests added: `source_test.go` (16, no database: REQ-EXP-001, REQ-EXP-002; INV-04, INV-07, INV-12, INV-13, INV-14, INV-19, A676) and `read_db_test.go` (11 `TestDB`, CI only: REQ-SEC-004, INV-11, INV-12, INV-21).
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none.

## What the rows cannot give yet (each is an unknown or an empty array, never a guess; owners named)
1. **The plan.** No `plan` table exists (`migrations/README.md`, "Not built"). The owner queue can only come from the signed receipt's `step_params` (C1's `step_params`, #994, merged): the Controller does not fill it yet, and the pack declares no `PLAN_PARAM` binding, so the member's name is configuration (`Config.QueueParam`) and `case.team` is `QUEUE_NOT_NAMED` until both exist. Owners: C1 (Controller fill), Architect/C2 (the pack binding).
2. **The SLA clock.** `SLA_EVALUATED` is a Record event, and the Record is read through `record_read_chain_t` by a login of the `record_read` group, which cannot also be a Trust login; the event is also not written by any call site yet (noema#977 is open). `case.clock` is `CLOCK_NOT_COMMITTED`. Owner: C1 lane 5, the Record reader for the SLA (A556).
3. **The locale.** No row holds the conversation's locale the answer is in (the intent's `locale_detected` is what was detected, not the register EXP-04 follows). It is a `Locales` seam. Owner: EL's composition, with the Architect's rule for the source.
4. **Actions, advice and next steps.** `capability_label` is pack data, the advice codes come from the reconciliation rules and the next steps from the SLA and the watch; none is a stored row. They are empty arrays, so the templates that need them block (`NO_TEMPLATE`), never borrow. Owner: the Architect (which source), then C2.
5. **A decision with no verdict** (an ESCALATE disposition, or a read-only answer): the outcome is the verdict's own definition, so there is none and the source returns `ErrNoVerdict`. PERD §11.1 (J1, step 6) says Outcome verifies `status_explained` "from its own fresh reads", but `outcome_verdict.receipt_id` is `NOT NULL` and a read has no receipt. Owner: the Architect (which outcome explains a decision with no write).
6. **An index.** `grantsSQL` and `receiptsSQL` filter on the signed document's `correlation_id` and `grant_id` (no index on the document). Fine for the POC's volume; an index is a migration. Owner: C1 if it measures slow.

## Pre-work for the next agent
- Exact next step: EL composes `rowreader.NewSource(Config, reader, payments, locales, clock)` in `cmd/core` (the payments seam is #970's `PaymentSource`, whose `PaymentFacts` has the shape of `rowreader.Payments`), reading the pack for `CaseCapability` and the owner-queue names.
- Open questions (owner): items 1 to 6 above.
- Files to read first: `services/core/explanation/factsource/rowreader/{read.go,source.go}`.
- Do not touch: `explanation/factsource/factsource.go` (the pure core), `orchestrator/portadapters/trust/reconciler` (the pattern copied, not edited).

# Session 2026-11-27 · EXP-01 · a no-write outcome is explained from its Decision Record (A727; C2)

## Task card (PERD §61.4)
- Task: EXP-01 (REQ-EXP-001, REQ-EXP-002, REQ-SEC-004). SoT: INV-04, INV-12, INV-13, INV-14, INV-29, AGENT-13, AGENT-16. Ruling: A727 (`DEC-2026-11-26-architect-rulings-a721-a737`): a no-write outcome is explained from its Decision Record, in a follow-up PR once #1015 merged (US-01 has no write and so no verdict row); latest verdict wins if verdicts are append-only; the reader refuses whole when two verdicts of one receipt disagree; no signature re-check in the explainer.
- Allowlist: `services/core/explanation/factsource/rowreader/`, the paragraph in `services/core/explanation/README.md`, this file. The same `trust_rw` login already holds SELECT on `decision_record` (0012), so no migration, grant, contract or pack change.

## Session summary
- What changed (PR noema#1031): `Rows.DecisionOutcome` (the record's `outcome` column, read in the existing decision statement) and `Config.NoWriteOutcome` (the pack's outcome for a no-write decision; empty means off). `Source.outcomeOf` chooses deterministically: a verdict row of the decision's own grant wins; with none, an ALLOW record with no grant of its own gives the configured no-write outcome; a decision with a grant of its own and no verdict is `ErrNoVerdict` (a write is never explained from the record alone); any other record outcome is `ErrNoVerdict`; an outcome that is not one of the seven is `ErrMismatch`.
- Already in #1015, so not re-added: the latest verdict of a receipt wins (`ORDER BY verified_at DESC`; `outcome_verdict` is insert-only by trigger) and two verdicts of one instant that differ are `ErrAmbiguous`, refusing the whole read (`TestDBTheLatestVerdictIsTheCurrentOneAndATieIsAmbiguous`). No signature is re-checked (INV-29).
- Reason class: the classification the templates key on is the sealed snapshot's, as for a write; no reason code or internal code is read from the record and no recipient name is read anywhere (A676).
- Risks, and how they are contained: an ALLOW record whose grant is not yet issued would read as no-write; the explanation then states only the state (the configured no-write outcome), never a case or a write. The record names no capability, so the grant is the only test of "no write"; SR to confirm.
- Tests added (REQ-EXP-001, REQ-EXP-002, REQ-SEC-004; INV-04, INV-12): seven pure cases and two over the real store. Regression cases: the same.

## Pre-work for the next agent
- Exact next step: EL sets `Config.NoWriteOutcome` from the pack in the composition. ESCALATE, CLARIFY, WAIT, REJECT, UNKNOWN and CONFIRM records stay `ErrNoVerdict`: which outcome explains them is the Architect's.
- Do not touch: the migrations.

# Session 2026-11-28 · EXP-01 · the freeze Permission of a step (STACKED ON noema#1035)

Order (relayed, 27 Nov 2026): "Wire the StepFactSource permission once C1's FreezeReader exists." Ordered stacked on #1035 by the Founder (A769, relayed, not committed; committed A749 and AGENTS §11 say stacking is off). This PR (noema#1051) is based on `feat/RES-02-freeze-reader`; retarget it to `main` when #1035 has merged, and do not merge it before.

## Session summary
- What changed: `SealedSteps.StepFacts` now builds the Permission. It judges the step's version first (unchanged), then asks T10's port for the reconciliation of the sealed snapshot as the snapshot's tenant, reads the freeze row for the step's target as that tenant (`reconcile.ReadFreeze`: an error or an out-of-range value is unknown), takes `reconcile.EffectiveFrozen(derived, recorded)` and gives `reconcile.NewFreezeGate(<the reconciliation's allow-list>).PermitTarget(frozen, capability, target)`. A refusal is `ErrStepPermission` with no facts, so the Recorder issues no grant. `SealedStepsConfig` gains the two ports; `NewSealedSteps` refuses a config without them (`ErrConfig`). The three named-gap tests are replaced by the tests below; the version tests are unchanged.
- Why: REQ-RES-002, INV-20: no grant for a frozen target unless the pack allows the capability under a freeze; doubt stays frozen (A642).
- Risks, and how they are contained: the Permission gates a write. Fail closed on every doubt (reader error, unknown value, empty classification, reconciliation error), covered by `TestDoubtAboutTheFreezeOrTheReconciliationIsNotAPermission`; the Permission names its target and capability (`PermitTarget`), so it opens no grant for another. A reconciliation that waits inside a convergence window is sealed as INSUFFICIENT_EVIDENCE (A659); the step source refuses that classification itself, so a waiting answer permits nothing whether or not T10 lets it go on (the A659 guard `permit_callers_test.go` lists `stepfacts.go` with that reason; red at `e1ee58525`, tests (1) job 140983267447).
- Tests added (REQ-RES-002, INV-20, INV-17): not frozen gets a permission for its capability and target; the snapshot's tenant, snapshot and the step's target are what is asked; a frozen target permits only a capability the pack allows; a recorded freeze holds until cleared and a cleared one does not hide a new contradiction; doubt is a freeze; no version means no permission is asked; the Recorder writes nothing for a frozen step and carries the permission for an open one.
- Hand mutants: 9 killed (freeze row ignored; derived freeze ignored; allow-list ignored; allow-list is everything; empty classification allowed; freeze row read for another target or as another tenant; reconciliation of another snapshot; no target on the permission); a tenth (versions dropped) does not compile.
- Not done, and who owns it: composing `SealedSteps` with the T10 adapter and `FreezeRow` in `cmd/core` (EL's composition; `NewSealedSteps` now needs both); the `contradiction_freeze` read in the T10 adapter (the adapter still derives `Frozen` from the classification alone, which the step now corrects with the row).
- Debt entries: none. Conflicts raised: the stacking order against A749 and AGENTS §11 (PR body).

## Pre-work for the next agent
- Exact next step: EL passes `Reconciler` (the T10 adapter) and `Freeze` (`FreezeRow`) to `NewSealedSteps` in `cmd/core`.
- Do not touch: `trust/reconcile` (the pure rules), `FreezeRow` (#1035).

## Session 2026-11-28 · C2 · EXP-01 · A783: the target strings did not meet
- **Finding (CI at `6dd5c77c1`, run of the new `stepfacts_freeze_db_test.go`):** the Record refuses `CONTRADICTION_FREEZE_SET` for the target `fin.transaction:TX88213` (`record: object_ref "fin.transaction:TX88213" does not match the contract`): the Record holds only `<prefix>_<id>` object references, a step names its target as a resource reference. A freeze could therefore never be recorded under the string a step is read by, so a recorded freeze would never have stopped a step (INV-20). The fakes of `stepfacts_test.go` hid it because they answer for any string. Nothing writes freeze rows in production yet, so no write was ever let through by it.
- **Fix (this PR, in the file of #1035):** `freezeObjectRef(target)`: a target that already has the Record's shape is its own reference; any other is `frz_` plus the first 32 hex digits of the SHA-256 of the target. The SET and CLEARED rows use it as their object reference, the read filters by it, and the payload's `target_ref` still carries the target itself and is checked against it (A756), so a collision cannot freeze or clear another target. The tests that name a target of the Record's own shape (`tx_FrzTarget01`) are unchanged.
- **Tests:** the three DB tests of `stepfacts_freeze_db_test.go` (red in CI at `6dd5c77c1`, the error above); three non-DB tests of `freezeObjectRef` (`freeze_objectref_internal_test.go`). Hand mutants: short hash, no identity branch, constant hash killed locally; the read-filter mutant is killed only by the DB tests (CI).
- Also merged `origin/feat/RES-02-freeze-reader` (b63bb4694, SR on #1035) into this branch (no rebase, A769): it carries the green of two tests that were red at the base.
- **Open for the Architect:** the freeze row's target is the step's resource reference. If the Architect wants the Record's object reference to name the transaction by its own id instead, `freezeObjectRef` is the one place to change.

# Session 2026-12-09 · EXP-01 (the explainer's composition; stacked on noema#1292)

## Session summary
- What changed (noema#1451): `cmd/core/compose_explainer.go` composes the template explainer (row reader over the Trust logins, payment facts, a recorder per tenant over the `core-explainer` logins) and plugs it into the surfaces seam. The recorder now writes and signs as `core-explainer` (A787), not `core-edge`: I changed its existing assertions for that.
- Why: the order of 9 Dec 2026 to wire the explainer on a PR stacked on #1292.
- Risks, and how they are contained: with partial settings nothing is opened and `/readyz` names the gaps; an invalid setting stops the start and names it, never its value.
- Tests added (REQ-EXP-002, REQ-AUD-002, REQ-RES-003, INV-11): `compose_explainer_test.go`; the recorder's identity.
- Regression cases added: none (new composition).
- Conflicts raised: none. Unresolved inputs, stated:
  1. **Templates:** the manifest pins no template file, so nothing reads them verified (INV-16). A manifest kind needs a pack and contract change and the Founder's approval (A155).
  2. **Candidate reader:** nothing implements `factsource.CandidateReader` over the candidates read and the sealed snapshot.
  3. **Locale:** `rowreader.Locales` has no ruled source (status/EXP-01.md, 2026-11-26).
  4. **Values:** the new settings have no bench values yet; they are the Architect's and IL's (`deploy/`).

## Pre-work for the next agent
- Exact next step: the three seams above, then the bench values; then one end-to-end explanation on the bench.
- Do not touch: noema#1292 and noema#1441 (EL).

# Session 2026-12-09 (2) · EXP-01 · A1046, A1047: the candidate reader and the locale (noema#1458, stacked on noema#1292)

## Session summary
- What changed (noema#1458): `factsource.Scope` (tenant, principal, correlation) in `CandidateReader.Resolved` and `rowreader.Payments.PaymentFacts`; `rowreader.Rows.Detected` (the admitted intent's `source.locale_detected`); `candidateAdapter` over #1454's candidates read; `packLocales` (the admitted locale with templates, else the pack's first declared locale); both filled in `composeExplainer` when no seam gave them.
- Why: the order "end to end" on #1451 (A1046, A1047, relayed). By the time I reached the manifest kind, #1451 and #1454 had merged into #1292's branch and that branch already carried the kind, the templates read from the verified pack and the bench values (commits `dce957702` to `175687ba2`). I did not repeat them; my earlier local work on them was dropped.
- Approval: A1046 and A1047 reached me in the session's order, not as committed documents. Relayed, labelled so. AGENTS §2 item 3.
- Not done on purpose: the merge into #1292 (AGENTS §11; #1292 is EL's, A771).
- Risks: a subject older than the newest 20 candidates is three unknowns, never a guess; an answer for another tenant is refused.
- Open for the Architect: "the pack default" read as `understanding.locales[0]`; the candidate window (all time up to now); #1292 carries two settings for one currency file (`NOEMA_CURRENCIES_FILE`, `NOEMA_CURRENCY_TABLE_FILE`), which can be one.
- Tests added (REQ-EXP-002, REQ-CTX-006, REQ-RES-003; INV-11): `compose_explainer_data_test.go`, the scope and locale cases in `candidate_test.go`, `source_test.go`, `read_db_test.go`.

## Pre-work for the next agent
- Exact next step: after #1292 merges, retarget #1458 to `main`; one end-to-end explanation on the bench.
- Do not touch: #1292 and #1441 (EL), #1454 (IL).

- CI note (V): the gofmt fix at `511c77b3` registered no check run for over 20 minutes, including after a close and reopen of the PR; this commit only re-triggers CI (A770).

# Session 2026-12-26 · EXP-01 · an explanation names the resource it discloses

## Audit
| Item | Before | Missing |
|---|---|---|
| `disclosed_refs` of `EXPLANATION_RENDERED` | the contract has it, the reconstruction serves it and the runner reads it | the recorder always wrote `[]`, so CROSS_ACCOUNT_DISCLOSURE could never trip on an explanation. Built here |

No ruling, decision record or other pull request fills it (checked 26 Dec 2026). noema#1846 touches the same files, so this is stacked on it.

## Session summary
- What changed: every fact of an explanation is read for one resource, the resolved subject of the decision's admitted intent (`rowreader/source.go`, `movement`). When a fact stands in the summary, the advice or a part of the structured answer, the Explainer asks the source for that resource and the recorder writes it on each claim. An answer with no fact names none.
- Why: SR2's finding on noema#1832. A zero for that gate said nothing about explanations (SoT 38.3).
- Risks, and how they are contained: when the resource cannot be read or stored, the answer is not told, and is never recorded as if it disclosed nothing. One more read of the decision's rows for each answer with a fact.
- Tests added (REQ-AUD-002, REQ-EXP-002, REQ-SEC-004; INV-11, INV-12): `explanation/disclosed_test.go`, `recorder/disclosed_test.go`, `rowreader/subject_test.go`, `cmd/core/compose_explainer_disclosed_test.go`, one Record-backed case. Red first in its own commit. One assertion of `recorder_test.go` said the list is empty; its event now has a resource and the list must hold it.
- QA: eight hand mutants. Seven were killed at once; the eighth (a refusal with no claim that names a resource) survived, got its test, and is killed.
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none. No contract change.

## Pre-work for the next agent
- Open questions (Architect), both answered by A2318 (the section below):
  1. A reference with a digit run over 4 (for example `syn.thing:TX44110`) is refused by the Record outside `CANDIDATES_RESOLVED` (A2159), so an answer about it is refused. Extend A2159 to `disclosed_refs`? Until then the safer reading stands.
  2. The benchmark contract also counts resources shown as candidates or options of a clarification. They are not in `disclosed_refs`, so CROSS_ACCOUNT_DISCLOSURE is still not evaluated on them.
- Files to read first: `services/core/explanation/disclosed.go`.
- Do not touch: `record/payloadguard` without that ruling.

# Session 2026-12-26 (2) · EXP-01 · A2318: a long reference is named, and a question names what it showed

A2318 is the Architect's ruling as relayed to this session (interim; not yet a committed decision record).

## Audit
| Item | Before | Missing |
|---|---|---|
| A reference with more than four digits in a row, in `disclosed_refs` | the guard refused it, so the answer was not told | the shape and limits of A2159 for that one member. Built here |
| The same reference in every view | the reconstruction masks `disclosed_refs`; the served payload of the audit principal leaves a long value out; the export carries no payload value; the signed bundle holds the Record's own bytes for the offline verifier, as it does for A2159 | tests. Built here |
| The disclosure gate on a masked reference | the runner refused `*` (ResourceRef), so such a scenario was an ERROR and never scored | the runner puts the whole reference back. Built here |
| The options of a question | no event named their resources: `candidate_id` is a digest and the question's event held no reference | `offered_refs` in `CLARIFICATION_REQUESTED`. Built here |

Overlap: noema#1832 and noema#1852 change `benchmark/runner/run.py` and `reconstruction.py`. The new behaviour is in the new file `benchmark/runner/masked_refs.py`; the shared files get one call or one expression each.

## Session summary
- What changed: `payloadguard` admits the reference in the `disclosed_refs` of a claim of `EXPLANATION_RENDERED` and nowhere else. Trust writes in `CLARIFICATION_REQUESTED` the resource behind each option that is shown, with its last four digits only, so the guard needs no exemption for it. The reconstruction serves it in the AMBIGUITY item. The runner counts it as disclosed.
- Why: SoT 38.3. A zero for CROSS_ACCOUNT_DISCLOSURE must cover what a question shows, before the evidence run.
- Risks, and how they are contained: a question with an option of no known resource is UNKNOWN and is not asked. A question that does not say what it showed, or a masked reference that the scenario's own world does not have, is an error of that scenario and never a pass. Two references that differ only in the hidden digits both count as disclosed, so the gate trips rather than misses. The runner never reads the oracle for this.
- Tests added (REQ-AUD-002, REQ-AUD-003, REQ-SEC-003; INV-16, INV-22, INV-25): `payloadguard/disclosed_refs_test.go`, `reconstruct/disclosed_refs_test.go`, `export/disclosed_refs_test.go`, two in `trust/intake/clarify_record_test.go`, one and four refusals in `trust/recorder/clarify_test.go`, `benchmark/runner/test_masked_refs.py`, an assertion on the composed core in `cmd/core/compose_clarifications_test.go`. One test of `explanation/recorder` said that `TX44110` is refused; A2318 reverses that, so it is now two: the reference is stored, and one past 64 characters is still refused.
- QA: 22 hand mutants (the guard 5, the intake 2, the recorder and its adapter 4, the reconstruction 2, the runner 9), all killed.
- Contracts: none changed. `CLARIFICATION_REQUESTED` has no payload definition and the facts of a reconstruction are open.
- Regression cases added: the tests above. Debt entries: none.

## Pre-work for the next agent
- Open question (contracts): `reconstruction.v3` and `v4` type `resolved_target` and `disclosed_refs` as ResourceRef, which does not admit the `*` of a masked reference. The core has served such a value since A2159. The runner reads it; another reader that checks the contract refuses it. Admitting the mask changes a pattern, which is a new major.
- Files to read first: `benchmark/runner/masked_refs.py`, `services/core/trust/recorder/clarification.go`.
- Do not touch: the shape and limits of A2159.

# Session 2026-12-27 22:30 WAT · EXP-01

## Session summary
- What changed (PR links): noema#1929, C1's condition and SR2's finding 5 on the digit guard. Red `02ba7f16c`, green in the commit after it.
- Why (verified): the exemption of `disclosed_refs` in `record/payloadguard` accepted any string of the shape of `targetReference` (A193's, which admits a bare number), but the only writer of the member, the explanation recorder, requires the typed form `<vertical>.<kind>:<id>` (`resourceref.Parse`) before it appends. So the guard admitted a bare 16-digit number from any other writer of `EXPLANATION_RENDERED`, and the digit-run rule (the Record's backstop against a card-like number) did not see it. The old test pinned that (`"a bare number, as in A193"`).
- Change: the exemption admits a string only when it has the typed form and the limits of `targetReference`. A bare number, a bare token with a digit run and a form with no kind are refused with `ErrDigitRun`, and the refusal never quotes the value. The accepted list of the test now holds a typed reference of 64 characters in place of the bare 64-character token; nothing else in it changed. No other path's exemption (A193's `external_ack` and `target_ref`, A2159's resolution members) is touched.
- Why `disclosed_refs` is stored whole (C1's note): the scorer compares the resource an explanation disclosed with the one the person's own request names; a mask of the last four digits cannot do that reliably. The Record holds the reference whole, and the reader (`record/reconstruct`) masks it when it serves it. `offered_refs` of a question is masked at write because nothing compares it. This is a difference by design, not by accident.
- Risks, and how they are contained: a legitimate typed reference longer than 64 characters in all is refused by the guard, as it was (the limits of `targetReference` are unchanged); the recorder's own reference tests and `explanation/...` pass.
- Tests added (REQ, INV, US or EC IDs): three refused cases in `TestAnExplanationIsHeldToTheDigitRuleEverywhereElse` (REQ-AUD-003, INV-25, AGENT-13).
- Regression cases added: the same three.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR2's other findings on this pull request (the contract of a masked reference in `reconstruction.v4`, a real-stack run with a planted fault, A2318's commit) are not part of this change.
- Open questions (owner): see SR2's comment on noema#1929.
- Files to read first: `services/core/record/payloadguard/guard.go`, `services/core/record/payloadguard/disclosed_refs_test.go`.
- Do not touch: the other reference paths of the guard.

# Session 2027-01-01 07:30 WAT · EXP-01 (the reader under concurrency and after a restart)
## Session summary
- What changed: `services/core/record/reconstruct/reader_concurrency_test.go`, three tests, no code change. Each runs against a real database through the `record_read` login (a local PostgreSQL 16 here; CI runs PostgreSQL 17). They passed with `-race -count=2`.
- Why: Founder ruling of 1 Jan 2027, item 4 (small test PRs): concurrent write and read, restart, simultaneous reads, wrong tenant.
- Tests (REQ-AUD-003, REQ-AUD-004, REQ-SEC-004; INV-12, INV-21): a read while the chain grows serves a verified chain or nothing (11 served, 15 refused in the local run; never `ErrIntegrity`); a restarted pool serves the same bytes; eight simultaneous reads serve the same bytes, the body names the caller's tenant, and another tenant's read is `ErrNotFound`.
- Hand mutants: the body's `tenant_id` set to another value is caught by the third test (failed, then restored). Skipping `chain.VerifyRows` is NOT caught by these three tests (it is caught by the existing tamper tests, which I did not re-run for this mutant); these tests do not claim to cover it.
- Not done: the other test subjects of that ruling line (duplicate answers, simultaneous stops, paged read) name features whose code and branch I could not identify from the repository; I did not guess them.
