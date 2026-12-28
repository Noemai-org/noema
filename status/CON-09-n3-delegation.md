# Session 2026-12-05 21:50 WAT · CON-09

## Session summary
- What changed (PR noema#1163, stacked on noema#1203; ruling A889): the in-place edits to `enums.v1`, `common.v1`, `decision-record.v2`, `decision-grant.v1`, `confirmation-event.v1` and `intent-object.v3` are dropped. The delegation members arrive as new versions: `decision-grant.v2` (`actor_kind`, `delegation_ref`, `assurance`, `slot_key`, `slot_epoch`, `approval_packet_hash`), `confirmation-event.v2` (the three delegation members) and `intent-object.v4` (the three delegation members on the sealed `principal`). Their types come from `enums.v2` and `common.v2` (noema#1203).
- Why: N3 (plan v1.35; A828.1, A828.3; OD-P-151) and A889 ("nothing is edited in place"; C1 owns these three versions). TRU-15 reads `assurance`; the slot members are what A890 puts on the grant.
- Signing labels (A889): `decision-grant.v2` signs under `noema/decision-grant/v2`; `intent-object.v4` names `noema/intent-object/v4`. `confirmation-event.v2` has no `sig`, so it has no label. `intent-object.v3` named no label (its `sig` is a marker the gate sets), so v4 takes the form of the decision record's label, which is the only form in use; the Founders confirm by approving.
- Risks, and how they are contained: old bytes are pinned by hash in `tools/contracts/test_n3_delegation_v2.py`; every member is optional and `null` is refused; nothing issues a v2 grant yet (`trust/grants` still signs v1), so no stored or signed document changes.
- Tests added: `tools/contracts/test_n3_delegation_v2.py` (REQ-AUD-004, REQ-TRU-008, INV-12, INV-03), `platform/crypto/grant_label_v2_test.go`; fixtures `{valid,invalid}/{decision-grant.v2,confirmation-event.v2,intent-object.v4}`.
- Regression cases added: the invalid fixtures (unknown actor kind, short delegation id, unknown assurance, slot key with a space, slot epoch zero, packet hash off pattern, old major).
- Debt entries: none. Conflicts raised: none.
- Not done: no issuer or reader uses the v2 grant; the Go Session types and the kill switch payload follow with TRU-15 and EXE-12.

## Pre-work for the next agent
- Exact next step: TRU-15 reads `assurance` from the verified approver token (A828.4) and signs the confirmation event over `binding_hash`; the slot key slice makes `trust/grants` issue `decision-grant.v2` under `GrantLabelV2`.
- Open questions (Founders): the three `ActorKind` values are C1's proposal (OD-P-151), decided by approval; the `intent-object.v4` label form (above).
- Files to read first: `contracts/README.md` (the N3 section), `tools/contracts/test_n3_delegation_v2.py`.
- Do not touch: `decision-grant.v1`, `confirmation-event.v1`, `intent-object.v3`, `common.v1`, `enums.v1` (pinned).

# Session 2026-12-06 06:00 WAT · CON-09

## Session summary
- What changed (PR links): noema#1323 re-opens the branch of noema#1163 onto `main` (A941; #1163 merged into `feat/CON-10-governed-writes-lists` after that branch had merged). Main merged in. `platform/crypto` gains `IntentObjectLabelV4` and `IntentObjectV4SigningMessage` (SR's finding), with `intent_label_v4_test.go`.
- Why: A941, A919 (the label follows the decision-record form).
- Risks, and how they are contained: nothing signs an intent object yet, so no caller changes; the cross-version test proves no object label verifies as another.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-008, INV-03, INV-12: three tests in `intent_label_v4_test.go`.
- Regression cases added: the cross-label test.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1175 and noema#1179 keep this branch as their base; merge this PR first.
- Open questions (owner): none.
- Files to read first: `services/core/platform/crypto/crypto.go`.
- Do not touch: the pinned v1, v2 and v3 contracts.

# Session 2026-12-18 17:55 WAT · CON-09 (C2, A1477: audit, then the one missing pin)

## Audit (A1477 §1) against `done_when`, main `ae9161e2a`

`done_when`: "The four contracts carry the three nullable members, additive in v1, with both Founders' approval; regenerated models and goldens agree; the docs state registry carries any new value in the same pass; no behaviour is attached".

| `done_when` item | What main already satisfies | What was missing |
|---|---|---|
| The four contracts carry the three members | `decision-record.v3`, `decision-grant.v2`, `confirmation-event.v2`, `intent-object.v4` (under `/properties/principal`) each declare optional `actor_kind`, `delegation_ref`, `assurance`, typed from `enums.v2` and `common.v2` (noema#1163 merged into its stacked base; noema#1323 re-opened it onto `main` under A941 and merged; noema#1175 TRU-15 merged into the CON-09 branch). Tests: `tools/contracts/test_n3_delegation_v2.py` (15, run here: OK), `test_decision_record_v3_signing.py`; labels `platform/crypto/grant_label_v2_test.go`, `intent_label_v4_test.go`; `trust/grants/record_v3_test.go`; `execution/controller/decode_test.go:58,91,117` | nothing |
| "additive in v1" | Superseded by ruling A889: nothing is edited in place; the members arrived as new versions, the old versions are pinned by hash (`PINNED` in `test_n3_delegation_v2.py`) | nothing (A889 governs the wording) |
| Both Founders' approval | Not an agent action. The contract PRs noema#1163 and noema#1323 are merged; whose approval each carried is the Founders' record, not read here | the Founders' own record of approval stays theirs |
| Regenerated models and goldens agree | `python3 -I tools/codegen/generate.py --check`: "the committed types are exactly what contracts/schemas generate" (run here). Go `internal/contracts/{decision_record_v3,decision_grant_v2,confirmation_event_v2,intent_object_v4}_gen.go`, Pydantic `services/model/noema_model/contracts/*`; every valid fixture round-trips through Go (`roundtrip_test.go`) and Pydantic (`test_contracts_generated.py`). No TypeScript type is generated for these four: `ui/src/contract_types` holds the contracts the UI reads (the UI does not read these) | nothing |
| The docs state registry carries any new value in the same pass | `contracts/state-registry.md:49-50` (the ActorKind and Assurance rows; the docs repository's `docs/engineering/state-registry.md` carries the same rows) | nothing |
| No behaviour is attached | `execution/controller/types.go:39-41` and `decode.go:44,72` read the members and act on none; nothing sets `actor_kind` or `delegation_ref` | nothing |
| OD-P-151 test: "an absent `actor_kind` is never read as `HUMAN`" | Not tested anywhere (grep of `test_n3_delegation_v2.py`, `decode_test.go`, `roundtrip_test.go`) | **this pin** |
| OD-P-151 carriers named in A828.3 not covered by the four contracts | the kill switch event payload (EXE-12, `record-event` payload, not a contract of the four) and the Session in the Go identity type (`orchestrator/ports.go`, `trust/intake/ports.go`) | not built here: "no behaviour is attached" and the Session type belongs to the code that reads it (TRU-15, EXE-12); named in the pre-work below |

Overlap with #1516: `services/core/internal/contracts/` has generated files in the integ/gw1 diff (`registry_gen.go`, approval-packet and intent-node files). This PR adds one new test file next to them and edits none: cut from `origin/main`, not stacked; if #1516 merges first the new file is unaffected.

## Session summary
- What changed (PR links): `services/core/internal/contracts/n3_absent_test.go` (new, test only) and this section.
- Why: the one OD-P-151 test the audit found missing: an absent delegation member decodes to nil and is not written back; a `null` is refused; no non-generated code assigns HUMAN as a default.
- Risks, and how they are contained: test only; no contract, generated file, threshold or behaviour changes.
- Tests added (REQ-TRU-008, INV-12; OD-P-151): `TestAnAbsentDelegationMemberDecodesToNilAndStaysAbsent` (every valid fixture of the four contracts, both cases, a guard that both occur), `TestANullDelegationMemberIsRefused` (4 contracts x 3 members), `TestNoCodeDefaultsAnAbsentActorKindToHuman` (line guard over `services/core`; a comparison with HUMAN is allowed, as N2's refusal rule needs).
- Regression cases added: none (no defect).
- Debt entries: none. Conflicts raised: none.

## Adversarial QA (A1477 §4)
- (a) Hand mutants, each caught: (M1) the Go grant decoder defaults a nil `actor_kind` to HUMAN: `TestAnAbsentDelegationMember...` fails; (M2) `actor_kind` dropped from the shape's non-null list (a `null` accepted): `TestANullDelegationMemberIsRefused` fails; (M3) `omitempty` removed from `actor_kind`: the absent-stays-absent test fails; (M4) a non-generated file assigns `contracts.EnumsV2ActorKindHUMAN` through a variable: `TestNoCodeDefaultsAnAbsentActorKindToHuman` fails and names `file:line`; a comparison `*k == ...HUMAN` in the same place passes.
- (b) Boundary: every valid fixture of the four contracts (present and absent), null in each of the three members of each contract (12), the sealed `principal` of the intent object.
- (c) Try-to-break: the guard is line-based, so a HUMAN assigned from a string built at run time is not seen; the typed tests are the stronger guard and they would see the value in the decoded type.
- (d) `git diff --stat`: one new test file under `services/core/internal/contracts/` and this status file. (e) gitleaks: in the PR. (f) CI and (g) trace check: in the PR.

## Not done
- The Session carrier (Go identity type) and the kill switch payload carrier: with TRU-15 (SR-read, merged) and EXE-12; they attach behaviour, which this task forbids.
- The Founders' approval record.

## Pre-work for the next agent
- Exact next step: none for CON-09 beyond the carriers above; the first reader of `actor_kind` (N2's refusal of an AGENT approver) must keep `absent` out of the HUMAN branch and may use the comparison form the guard allows.
- Files to read first: `contracts/schemas/decision-grant.v2.json`, `services/core/internal/contracts/n3_absent_test.go`.
- Do not touch: the pinned v1, v2 and v3 contracts.
