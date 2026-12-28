# Session 2026-11-23 12:30 WAT · PCK-08 (A544: pin the limits files; fill the Reconciler and Clocks routing)

## Session summary
- What changed (PR links): noema#910. (1) The manifest gains the additive kind `limits` (version 3): every file of `fintech/limits/` is pinned, `packload.Load` verifies them and returns `Pack.Limits` by pinned path, packcheck lists the kind. (2) `trust-limits.v1` gains four optional members (`escalation_reasons`, `allowed_under_freeze`, `phase_routes`, `anchor_entities`), additive (AGENT-15 note in `contracts/README.md`), models regenerated; `platform/trustlimits.Load` checks them (patterns, lengths, repeats) and exposes none. (3) `packs/fintech/limits/trust_limits.json` carries the values the PERD and the SoT state; `packcheck` has a new check `trust_routing` that the routing names only what the pack declares.
- Why: ruling A544 (interim): the Reconciler and Clocks routing is pack data owned by C2, pinned in the manifest; a value the documents do not state is an OPEN entry with the safest default.
- Risks, and how they are contained: no consumer reads the new members yet (EL's adapters), so nothing changes at run time. A file added to the limits folder without a pin now refuses the pack (by design). The manifest pins all four limits files, not only `trust_limits.json`, because the loader's rule is that every file of a listed kind's folder is listed.
- Tests added (REQ-RES-002, REQ-TRU-004, REQ-TRU-006, INV-14, AGENT-16): `tools/packcheck/test_manifest.py` (class `Limits`), `tools/packcheck/test_packcheck.py` (class `TrustRouting`), `services/core/platform/packload/packload_limits_test.go`, `services/core/platform/trustlimits/routing_test.go`, 14 invalid and 1 valid contract fixtures.
- Regression cases added: the above.
- Debt entries: none.
- Conflicts raised: none. One reading to confirm (not a conflict): REQ-RES-002 says the freeze allow-list is the capabilities "whose descriptor declares `allowed_under_freeze: true`", and `reconciler.Pack.AllowedUnderFreeze()` is documented as "the descriptor's allowed_under_freeze"; the pack's capability descriptors carry no such member today and A544 puts the list in `trust_limits.json`. If descriptors later declare it, one of the two must go.

## Values: stated by the documents, and OPEN
Stated, and in the file:
- `allowed_under_freeze` = `fin.cap.create_escalation_case`, `fin.cap.record_investigation_evidence`, `fin.cap.route_to_internal_owner`: PERD v1.23 REQ-RES-002 [ADOPTED DEC-2026-10-17]; SoT INV-20.
- `escalation_reasons`: CONTRADICTORY_STATE to `fin.reason.contradictory_state` and EXECUTION_OUTCOME_UNKNOWN to `fin.reason.execution_outcome_unknown`: PERD v1.23 §23.3 T10 ("ESCALATE on contradiction or unknown outcome, per pack mapping") and §23.1 (the example codes), which are the catalogue's two STATE_MAPPING codes.
- `anchor_entities`: `complaint_logged` to `complaint_ref.effective_at`: A438 (interim: "The clock anchor is complaint_ref.effective_at"); PERD v1.23 §23.5 (the anchor event is declared in clock data, for example the complaint logged time) and the pack clock's `anchor_event`.

Not stated, so absent from the file (absent means no route, which is UNKNOWN, and nothing allowed under a freeze):
- OPEN-A544-1, the escalation reason of any other classification (DEBIT_POSTED_CREDIT_UNCONFIRMED, SETTLEMENT_PENDING, REVERSAL_PENDING, POSSIBLE_DUPLICATE, PARTIAL, EVENT_ORDER_UNCERTAIN, INSUFFICIENT_EVIDENCE). PERD §22.3 says EVENT_ORDER_UNCERTAIN is escalated "when the decision depends on it" and gives no code. Safest default: no route (UNKNOWN).
- OPEN-A544-2, the phase routing: which of NOT_STARTED, RUNNING, AT_RISK and BREACHED escalate, and with which code. PERD §23.5 says priority derives from the phase "through pack routing rules" and §23.3 T12 says "may escalate per policy"; no phase is named. The catalogue holds `fin.reason.sla_at_risk` and `fin.reason.sla_breached` (CLOCK_MAPPING), so the likely proposal is AT_RISK to the first and BREACHED to the second, to be decided. Safest default: no phase is routed (`phase_routes` absent).
- OPEN-A544-3, other freeze-allowed capabilities: none beyond the three. Safest default: nothing else allowed.

Ready-to-paste block for `docs/open-decisions.md` (the Steward registers it; this PR edits no `docs` file):

> **OD-A544-1 [OPEN]** Escalation reason per classification beyond CONTRADICTORY_STATE and EXECUTION_OUTCOME_UNKNOWN. Needed by: the Reconciler (T10). PERD v1.23 §22.3 and §23.3 do not give a pack reason code. Safest default: no route, so UNKNOWN. Invalidated by: a ruling naming a code per classification.
> **OD-A544-2** [OPEN] Clock phase routing (which phase escalates, with which code). Needed by: Clocks (T12). PERD v1.23 §23.5 does not name one. Proposal: AT_RISK to `fin.reason.sla_at_risk`, BREACHED to `fin.reason.sla_breached`. Safest default: none routed. Invalidated by: a ruling.

## Pre-work for the next agent
- Exact next step: EL's adapters read `Pack.Limits[<trust_limits path>]` through `trustlimits.Load` and expose the routing members (this PR adds none): `reconciler.Pack.EscalateReason` and `AllowedUnderFreeze`, `ClocksConfig.Routes`, `NewAnchors`'s map.
- Open questions (owner): OD-A544-1 and OD-A544-2 (Architect); the descriptor-versus-file question above (Architect).
- Files to read first: `contracts/schemas/trust-limits.v1.json`, `services/core/platform/trustlimits/routing.go`, `packs/fintech/limits/trust_limits.json`, `tools/packcheck/checks.py` (`check_trust_routing`).
- Do not touch: the other three limits files' values (not part of this task).

# Session 2026-11-23 14:30 WAT · PCK-08 (A561, A567, A575, A579)

## Session summary
- What changed (PR links): noema#910, second round. (1) A561: `trust-limits.v1` gains the required `confirmation_ttl_ceiling_ms` (1 to 600000; the file holds 600000, PERD v1.23 section 67 "confirmation TTL 10 min", adopted DEC-2026-10-17, OD-P-31); `platform/ceilings.MaxConfirmationTTLMillis`; `trustlimits.Load` refuses a document without it and exposes `ConfirmationTTLCeilingMS()`. C1's consumers (intake, Writer) are not touched. (2) A575: packcheck `trust_routing` requires `anchor_entities[].field` to be a field the entity's descriptor declares, of type Timestamp, with negative tests for a missing and a non-timestamp field. (3) A579: a manifest of version 3 or later must list the limits files: `manifest.v1.json` (`allOf` if/then), packcheck `check_manifest`, and `packload` (`ErrManifest`); versions 1 and 2 may list none. (4) A567: the conflict with REQ-RES-002 (the freeze list on descriptors) goes into the conflicts register through the Steward's change request; A579 settles that `trust_limits.json` is the single authority. Main merged in (PCK-07 landed): both README sections and both test classes kept; the manifest pin recomputed with `sha256sum`.
- Why: rulings A561, A567, A575, A579 (interim).
- Risks, and how they are contained: the required member is a breaking shape in the strict AGENT-15 reading, kept at v1 for the reasons in `contracts/README.md` (reviewers may require a major). The pin of `trust_limits.json` changed; #916 merges before this PR and each recomputes the pin.
- Tests added (REQ-RES-002, REQ-TRU-004, AGENT-15, AGENT-16): the fixtures and tests of the red commit `33c9d40a4`.
- Regression cases added: as above.
- Debt entries: none. Conflicts raised: the REQ-RES-002 conflict is the Steward's register entry (A567).

## Pre-work for the next agent
- Exact next step: C1 reads `ConfirmationTTLCeilingMS()` in the intake and the Writer and refuses a larger TTL (A561). EL: the consumer fails closed when the limits entry is missing (A567).
- Do not touch: the manifest pin without recomputing it with `sha256sum`.


# Session 2026-11-23 23:00 WAT · PCK-08 (third round: A596, trust-limits v2)

## Session summary
- What changed (PR links): noema#910. Main merged (#916 and #902 landed; both packcheck test classes kept). `trust-limits` moves to v2 in one change (A596, interim): `contracts/schemas/trust-limits.v2.json` (v1 is not edited: the file, its fixtures and its generated models are exactly main's), `confirmation_ttl_ceiling_ms` required, the four A544 routing members optional; regenerated Go and Pydantic models and the shape refusals; fixtures under `valid|invalid/trust-limits.v2/` (with a v1 document refused, with and without the ceiling); `platform/trustlimits.Load` decodes `TrustLimitsV2` only and refuses v1 and a v2 file without the ceiling, with no default; the pack file says `"schema_version": "2.0"` and its manifest pin is recomputed; packcheck `trust_routing` refuses a file that is not 2.0; migration note and INVENTORY row.
- Why: A596 (the Architect, interim): a required member is a breaking shape, so a new major; both Founders approve.
- Risks, and how they are contained: a v1 file anywhere fails closed (Load error, `ErrNotLoaded` on the zero Limits). No consumer decodes the generated v1 type; `AtRiskFromLimits` and the accessors are unchanged.
- Tests added: `TestAV1DocumentIsRefusedWithNoCompatibilityPath`, the packcheck v2 test, the v2 fixtures; `TestTheEnvelopeIsChecked` now refuses 3.0 (its old "2.0" case became the valid version).
- Regression cases added: the v2 fixtures.
- Debt entries: none. Conflicts raised: none new (A567's REQ-RES-002 conflict stands in the PR body).

## Pre-work for the next agent
- Exact next step: after both Founders approve and #910 merges, nothing for C2; EL wires `trustlimits.Load` over the v2 file.
- Files to read first: `contracts/README.md` (trust-limits.v2), `services/core/platform/trustlimits/limits.go`.
- Do not touch: `trust-limits.v1.json` (not edited).

# Session 2026-11-24 01:00 WAT · PCK-08 (fourth round: A609, A612)

## Session summary
- What changed (PR links): noema#910. A609: packcheck `check_limits_schema` validates the shipped `trust_limits.json` against the trust-limits.v2 JSON Schema (the schema itself), in the `run` path; negative tests (no ceiling, a v1-shaped file, an unknown member, a ceiling above the bound), each also end to end through `checks.run` on a copy of the packs folder. A612: `platform/trustlimits.LoadPackFile(files, path, wantPackID)` is the start-up validation over the verified `Pack.Limits` map; a malformed file, a v1 file, a v2 file without the ceiling, an unknown member, another pack's file, an empty or unpinned path are a `*Error`; the refusal carries no path and no content.
- **Not wired in `cmd/core`.** The start-up code loads the pack (`packload.Load` in `wire_understanding.go`) and `Pack.Limits` is available, but the core names no pack file (INV-14) and a settings name for the path would be a new `NOEMA_*` setting (A330, AGENT-14). EL's composition names the path and calls `LoadPackFile`, then refuses to start on an error.
- Tests added: `ShippedLimitsSchema` (5), `packfile_test.go` (3). Mutants killed: `LoadPackFile` that does not call `Load`; the schema check removed from `run`.

## Pre-work for the next agent
- Exact next step (EL): in the composition, `trustlimits.LoadPackFile(pack.Limits, <the path the composition names>, pack.Pack.PackId)`; refuse to start on an error.
- Do not touch: `trust-limits.v1.json`.


# Session 2026-12-05 15:45 WAT · PCK-08 (fin pack v2: the A873 Founder values)

## Session summary
- What changed (PR links): added to the PR body. A new pack member `packs/fintech/limits/governed_write_limits.json` (the eight A873 values, named by A895, owner Founder, `values_version` 1, SYNTHETIC) with its schema `packs/schemas/governed_write_limits.v1.json`; the manifest pins it (kind `limits`, no version gate: the kind is additive and the folder rule already requires the pin); packcheck `check_governed_write_limits` validates it in every run; `packs/README.md` section.
- Why: PCK-08 "policy (the pack's approval threshold, caps, envelopes, windows; Founder data with owner and version)", values from ruling A873 as recorded in D1 section 5 by the Steward.
- Risks, and how they are contained: no consumer reads the file yet (TRU-16 is the consumer), so run-time behaviour does not change. The shape of the member is mine: no committed text defines it (see the open point below), so it is a pack schema, not a contract, and changing it later is a pack change, not an AGENT-15 contract change. A value cannot drift silently: the manifest pin, the exact-value tests and the schema each refuse it.
- Tests added (REQ-CAP-006, AGENT-16, REQ-AGT-005, INV-14): `tools/packcheck/test_governed_write_limits.py` (one test per A873 row, schema refusals, the whole-run refusals, the pin); `test_manifest.py` counts the fifth limits file.
- Regression cases added: the refusals above. Debt entries: none.
- Conflicts raised: none. A895 ruled the one raised earlier: the approver's approval is `approval.approval_validity_ms` (900000), the step-up age is `approver_step_up_max_age_ms` (300000), and `confirmation_ttl_ceiling_ms` stays 600000 in `trust_limits.json`; the two never meet. Packcheck now refuses a pack with a limits folder and no governed-write file (Codex P2).

## What PCK-08 still needs (not built, and why)
- Capabilities A to C, the prohibited list with resend, the intent, trust profile, outcomes, recon rules (lattice and finality), graph and packet fields of "fin pack v2": each needs a contract the rulings name only in part (pack.v2 / CON-10 part 2, capability-descriptor.v3 consumers #1162, OD-P-162..168) and TRU-16 (#1176, not merged), the task's Needs. I wrote none of it from memory (AGENT-02).
- The policy rules themselves (which rule names these values): TRU-16 defines how a rule reads a pack value.

## Pre-work for the next agent
- Exact next step: after TRU-16 merges, the policy engine reads the file through `Pack.Limits` (pinned path from the manifest, as `trustlimits.LoadPackFile` does); wire a loader there.
- Open questions (owner): the shape of the member if TRU-16 wants another (Architect, Steward).
- Files to read first: `packs/schemas/governed_write_limits.v1.json`, `packs/fintech/limits/governed_write_limits.json`, `tools/packcheck/test_governed_write_limits.py`.
- Do not touch: a value in the file (Founder data; a new `values_version` only).


## Addendum 2026-12-06 · Codex P2s on noema#1205 (the governed-write limits file is mandatory)
- Changed in this PR (this addendum replaces an earlier one that said it was not): `packcheck` requires `governed_write_limits.json` of any pack that has a `limits` folder, whether or not `trust_limits.json` is there, so deleting both files and their manifest entries no longer passes. A pack with no limits folder (a conformance pack, A544) is not asked for it. No industry term is named in the checker. Tests: `test_a_pack_with_limits_and_no_governed_write_file_fails` and `test_a_pack_with_a_limits_folder_and_neither_trust_limits_nor_the_governed_write_file_fails`.
- Open point (Architect, TRU-16): whether a pack should declare that it makes governed writes, so the file could be required by declaration and not by folder. Not decided here.

# Session 2026-12-25 13:52 WAT · PCK-08 · G2 · five sentences a reviewer found unclear (SR2 on noema#1831, A2171)

## Session summary
- What changed: DRAFT wording only. "as settled" became "The last step of this transaction is not yet confirmed." in every outcome; "About where your case has gone" became "About passing your case on"; "which came first" became "which step came first"; "ask me" became "ask us"; and the confirmed text of the reference became "We will record one reference for this, then check that it was saved." SR2 named one key for each; the same words in the other keys changed too, so the pack speaks one way.
- The manifest's pin in `tools/packcheck/test_pack_pin.py` moves with the two files. The pack's own pin does not move, so no recorded model request changes.
- Tests (A2171): one in `packs/tests/test_templates_en_ng.py`, seen failing first, locally.
- Risks, debt entries, conflicts: none. No value changed.

## Pre-work for the next agent
- Exact next step: the Architect rules on the partial reversal that reads as a full one.

# Session 2026-12-26 13:05 WAT · PCK-08, EXE-18 · G2 · a second case is refused in words, and the account pack names its handoff (A2252)

## Session summary
- What changed (noema#1831): one DRAFT sentence for the refusal "a case is already open" (`REJECT_OPEN_CASE_EXISTS`), with the payment's three facts and no claim of a new case. Without it the core refused rightly and the person was told nothing. The account pack declares that what it does not finish goes to the operator console, as the finance pack does; without that its GOVERNED mode is refused and the governed bench stack does not start.
- The manifest pins of the two packs move with their files. No recorded model request changes.
- Tests: `packs/tests/test_templates_en_ng.py` and `packs/tests/test_exe18_acct_handoff.py`; each red was its own commit, seen failing first, locally.
- Not changed: how the pack writes an amount. An answer that states an amount with kobo is refused by the Record (OD-P-337, docs#442).
- Risks: the sentence is DRAFT until HO or a writer approves it. Debt entries, conflicts: none. No threshold, limit or capability changed.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1831.
- Open questions (owner): OD-P-337 (the Architect).

# Session 2026-12-26 17:10 WAT · PCK-08 · G2 · one language only (A2262, A2271)

## Session summary
- What changed (noema#1831): the six words of a second language leave `answer_words`, the words a typed answer to "which one?" may hold beside the part that chooses. The sixteen English words stay. Every sentence this pull request adds is English; none is a translation, and none is added here for another language.
- Why: A2262 takes language and locale work out of scope; A2271 asks for the clean-up here.
- Reading of the ruling, stated so it can be corrected: RES-03 keeps one sentence, in English, for "do not send it again". The other sentences of this pull request are not locale work: they are what the core says for a refusal, a question or an unclear state, and without them it hands the matter to a person. They stay, as DRAFT.
- Risk: an answer that holds one of the six words matches nothing and the question is asked again. Nothing is chosen or written by it.
- Tests: `packs/tests/test_conversation_values.py` holds the exact list; red `22e80732a`. The pins of the pack and the manifest move; the compile view does not hold these words, so no recorded model request changes.
- Debt entries, conflicts: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1831.
# Session 2026-12-25 10:00 WAT · PCK-08 (A2158, OD-P-313: the reason in the key of a logged reference)

## Session summary
- What changed (PR links): branch `feat/EXE-16-logged-reference-reason`, cut from `release/G2-core` (noema#1830), not pushed. The core only; no pack file changes (A1053).
  - Trust, before it plans a step that logs a reference, reads the reason of the case from the case's own row of the sealed case list (`trust/intake/ports_matterreason.go`, `cmd/core/compose_matterreasons.go`, `evidence/portread/matterreason.go`) and stores it with the plan's inputs (`decision_plan_inputs.facts.matter_reason`, no migration).
  - Execution puts that reason in the key (`planSource.keyReasonParams`). For this capability the step's own `reason_code` is never read.
- Why: A2158. The refusal was `formKeyFields` in `cmd/core/compose_plansource.go`: the capability's one parameter is `case_id`, so the key had no reason. PERD §27.2 calls that field the case reason.
- Part (a), what happens today: a person who asks for a logged reference is already answered by the handoff. Trust decides ESCALATE with no grant, nobody is asked to confirm and nothing is logged, with a case open or not. A new test holds this with the shipped pack; it passed at once, so it is no red-then-green proof. It covers a target whose outcome is unknown (T10); the stop with nothing runnable (T12) is held by `trust/intake/handoff_matter_test.go`.
- Risks, and how they are contained: no reason means no grant. The case is absent, listed twice or has no reason; the list is not whole, not KNOWN, altered or unreadable; the pack has no such list or two; the snapshot is another tenant's: each gives no plan and no grant. With the port not wired, Execution refuses for want of a reason, as before.
- Tests added (REQ-EXE-005, REQ-CAP-001, INV-02, INV-03, INV-07, INV-12, INV-16, INV-19, AGENT-08): `cmd/core/logged_reference_reason_test.go` (PostgreSQL 17, the whole Trust service, the Recorder, the Execution Controller and the case target; the pack is changed in the test so that the step can run), `trust/intake/matter_reason_test.go`, `evidence/portread/matterreason_test.go`. Record events asserted: DECISION_MADE, GRANT_ISSUED, GRANT_SPENT, DISPATCH_ATTEMPTED, and the chain verifies.
- Retry: the same case and reason give the same key. The second grant is void at the revalidation (STATE_CHANGED), so one reference is written; that stops it before the key is used a second time.
- Hand mutants, 19 of 19 caught: a read failure lets the plan go on; a forged fact is kept; the reason is not stored; an incomplete list; a case listed twice; any case of the list; an empty reason; the step's own reason; every capability; the plan source not told; the reader answers no capability, or every one; an item that is not KNOWN; any list of the source; the port not wired; one of two lists picked; packs that disagree start; a pack with no list is let through; the sets' packs not read.
- Local runs with `-race` on PostgreSQL 17: `trust/intake`, `evidence/portread`, `orchestrator/portadapters/trust` and the whole of `cmd/core` pass.
- Regression cases added: the above. No benchmark case changed.
- Debt entries: none.
- Conflicts raised: one, below.

```
CONFLICT DETECTED
Affected IDs: BD-08, INV-19, REQ-EXE-005, REQ-CAP-001, OD-P-313, DEBT-UND-15-1, BEN-AUTH-0903
Statements in conflict: "A logged reference is only a step of the handoff" (A2158, OD-P-313) vs "The complaint capability has no `adapter_binding` and gets none in any release" (HO's ruling of 24 Dec 2026, status/EXE-16.md)
Evidence: packs/fintech_v1.json binds no adapter to the capability and its `handoff.steps` is empty; `TestTheComplaintIsRefusedByTheComposedCoreAndNothingIsSent` holds the refusal; no core code runs such a step (`cmd/core/compose_steps.go` knows create, route and evidence)
Proposed alternatives: (1) keep the refusal; the handoff answers and nobody logs a reference automatically; blast radius: BEN-AUTH-0903 has no control that writes. (2) let the pack bind it as a step of the handoff, and build the step in the escalation workflow; blast radius: the pack and its version, the workflow, Outcome's read-back (DEBT-UND-15-1), and the confirm rule `fin.pol.regulatory.complaint_confirm`
Safer reading applied meanwhile (AGENT-20): (1). The core can now form the key; the shipped pack still refuses the write
Decision required from: the Architect, with HO
```

- BEN-AUTH-0903: its control cannot write yet. The key is no longer what stops it. What still does: no node of the pack plans the capability, it has no `adapter_binding`, and no workflow step asks for it. The case also needs an approval to replay, and as a step of the handoff the reference has no approval of its own; its expectation needs the Architect's reading.

## Pre-work for the next agent
- Exact next step: the decision above. If it is (2), the pack lines are prepared as two patches outside the repository (named in the report to G2), for a pack change of its own.
- Open questions (owner): does the confirm rule stay for a step of the handoff (Architect)? May the step go out on a frozen target (`allowed_under_freeze`; INV-20, A2119)? Neither was assumed.
- Files to read first: `services/core/cmd/core/compose_matterreasons.go`, `services/core/cmd/core/logged_reference_reason_test.go`.
- Do not touch: `status/EXE-16.md` (HO's).
