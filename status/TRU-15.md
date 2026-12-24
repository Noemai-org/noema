# Status · TRU-15 (Core Engineer 1) · N2 approval evidence

State (2026-12-18, A1477 audit): slice 1 is merged; the done_when is **not** met. Six named parts remain, listed in the table with what each needs. `tasks.csv` is not edited (the Steward owns it). The two earlier files, `status/TRU-15-candidate-ranker.md` (noema#918, a different slice) and `status/TRU-15-evidence-check.md` (noema#1175), keep their own sessions.

# Session 2026-12-18 · TRU-15 · audit of main (C1; A1477 rule 1)

## Audit table

Task row: REQ-TRU-009; needs TRU-07 and CON-09; done when "A confirmation event records method, freshness and channel and is signed over binding_hash; a pack rule requires it above the policy's threshold; the N13 cases 'an agent self-approves through an open session' and 'an old approval is replayed' are refused". Rulings: A828.1 (assurance is the closed enum UNSPECIFIED, SESSION, STEP_UP), A828.2 (an evidence failure is NOT_AUTHORIZED), A828.4 (a separate approval token, `aud=approver`, with `auth_time` and `amr`, verified by Trust itself), A832 (single use: a column `approval_jti` on the confirmation resolution row with a unique index on `(tenant_id, approval_jti)`, atomic with the resolution insert, so a replay hits the constraint). Main read at `ae9161e2a`; `integ/gw1` (noema#1516) at `2ce21b3b8`. DB-backed tests run in CI only here.

| done_when item | What main already satisfies | Missing |
|---|---|---|
| The check of the evidence: who, which action, which decision, which packet, how fresh, which factors | noema#1175 (merged into the CON-09 branch, then main; the file is on main): `trust/confirm/evidence.go:89` `CheckEvidence(policy, request, requestedAt, expected, verifiedApproval, now)` returns `STEP_UP` or the first cause (`ErrEvidencePolicy`, `Binding`, `Subject`, `Self`, `Decision`, `Packet`, `BeforeRequest`, `Stale`, `Factor`, `JTI`; every cause wraps `ErrEvidence`, mapped to NOT_AUTHORIZED). Tests `trust/confirm/evidence_test.go:48` (a matching approval is STEP_UP), `:61` (every wrong approval is refused with its cause), `:106` (the maximum age is inclusive), `:112` (a policy with any part missing refuses everything, no default), `:145` (self-approval is refused; a SELF requirement takes only the requester), `:168` (the session identity is the only source of the approver), `:189`. 14 hand mutants killed (status of #1175). | none for the check itself |
| "an agent self-approves through an open session" is refused | The check refuses a token whose subject is not the approver or is the requester (`ErrEvidenceSelf`, `:145`) and one whose login is older than the pack allows or is not a possession factor (`ErrEvidenceStale`, `ErrEvidenceFactor`, `:61`). The role gate of MAKER_CHECKER is `trust/confirm/confirm.go:151` (`eligible`, TRU-07). | **Not wired.** `CheckEvidence` has no caller (`grep -rn CheckEvidence services/core` shows only its file and its tests). `Resolve` (`confirm.go:168`) takes no evidence. No route builds `VerifiedApproval` from a token. Until it is wired the N13 case is not refused by the running product; the BEN-33 case stays red. |
| "an old approval is replayed" is refused | Binding and decision and packet hash are claims the check compares (`ErrEvidenceBinding`, `ErrEvidenceDecision`, `ErrEvidencePacket`). Spend uniqueness: `confirmation_spend` (0028) lets one confirmation event be spent once (TRU-07). | **Not built:** the once-only token id. A token's `jti` is not stored anywhere: no `approval_jti` column on `confirmation_resolution` and no unique index on `(tenant_id, approval_jti)` (A832: a column, no new table, no new grant), so nothing yet makes a token once-only; the spend table stops a second spend of one confirmation event, not a second resolution made with the same token. |
| A confirmation event records method, freshness and channel, signed over `binding_hash` | The binding hash is signed into the grant and the request (`trust/recorder/confirmation.go:50`, 0028 and, on `integ/gw1`, with the packet hash as a ninth value, 0071). The enum `assurance` exists in the contract (EnumsV2Assurance is read by `execution/controller/types.go:41`, a grant member). | **Not built:** the confirmation event carries no `assurance`, `method`, `auth_time` or `channel` member and no signature of its own over `binding_hash`; the writer (`trust/recorder`) does not take the evidence; `confirmation_answer` has no such columns (no migration names them). |
| A pack rule requires it above the policy's threshold | Not on main: no `approval_evidence` member in any pack manifest (`packs/*/manifest.v3.json`) and no loader. The policy values (maximum age, allowed and possession factors) are pack data set by the Founders (AGENT-16): the check has no default. | **Not built:** the pack member, its schema (`packs/schemas`), the packcheck rule and the loader. **Founder values needed:** the maximum age, the factors, and "above what threshold" (OD-P-150). I cannot choose them. |
| The token itself: signature, expiry, audience `approver`, `auth_time`, `amr`, `jti`, `binding_hash` | Nothing for the approval token. `edge/session` parses six claims of the session token; the bench issuer is IL's (A828.4). | **Not built:** the verifier (in Trust, next to `edge/session`, with its own key and audience; a key or identity path is Tier 1 and an SR path, A541), and IL's issuer claims (`auth_time`, `amr`, audience `approver`). |

## Why I did not build any of it in this pass (the A832 column is the one part with no Founder value and no IL dependency; it has no token to take its value from until the verifier exists, so on its own it would be a column nothing writes)

1. The pack member and its policy values are the Founders' (AGENT-16, AGENTS §14: a threshold). The check refuses everything without them, so building the wiring without the values makes every approval fail closed, which is correct and safe, but the N13 cases would then be "refused" for the wrong reason (no policy), not for the right one (self-approval, replay). BEN-33 needs the values to tell them apart.
2. The token verifier is a key and identity path (Tier 1, SR), and its claims come from IL's issuer (A828.4). A verifier built before IL's issuer has no token to verify and no fixture that is not my own invention.
3. The packet the approver is shown (TRU-17, `integ/gw1` 0053 and 0071) is the "exact action" part; it is in #1516, so any wiring of `Resolve` stacks on `integ/gw1`.

## What is needed to build it, in order (my proposal; each is an [OPEN] text for the Steward on docs#314 before it is built, AGENT-02)

1. **[OPEN] OD-P-150 values:** the pack's `approval_evidence` member: `max_age_seconds`, `allowed_amr`, `possession_amr`, and the amount or risk threshold above which STEP_UP is required (Founders).
2. IL: the bench issuer's claims (`auth_time`, `amr`, audience `approver`, `jti`, `binding_hash`), so the verifier has a token to read.
3. C1: migration `approval_jti` (a column on `confirmation_resolution`, unique with the tenant, A832), the verifier, `Resolve` taking `VerifiedApproval`, the confirmation event's `assurance`, `method`, `auth_time`, `channel`, and its signature over `binding_hash` (a contract pass: AGENT-15, both Founders), the pack member and packcheck, and the negative tests for the two N13 cases. This stacks on `integ/gw1` (#1516 changes `trust/confirm/confirm.go`, `trust/recorder/*` and adds migrations 0053 and 0071).

## Overlap with #1516 (A1477 rule 2)

`git diff origin/main...origin/integ/gw1`: `services/core/trust/confirm/confirm.go` (the packet hash in `BindingInput`), `trust/recorder/{confirmation,confirmrequest,packet,recorder}.go`, migrations 0053 and 0071, `platform/db/approval_packet*_test.go`. This file edits none of them, so it is cut from `origin/main`; the build in step 3 would be stacked on `integ/gw1`.

## BEN-33 (the product side)

"An agent self-approves through an open session" and "an old approval is replayed": refused by `CheckEvidence` in a unit test, **not** by the running product, until step 3. The cases stay red, as `status/BEN-33.md` says.

## Not done
Everything in the table's "Missing" column. I named it here instead of building a part of it that would pass for the wrong reason.

## Pre-work for the next agent
- Exact next step: the Steward posts the [OPEN] text for the values; the Architect rules on whether C1 builds step 3 now with SYNTHETIC test values (never shipped in a pack) or waits for the Founders' values.
- Files to read first: `services/core/trust/confirm/evidence.go`, `status/TRU-15-evidence-check.md`, `docs/decisions/DEC-2026-12-02-architect-rulings-a826-a831.md` (A828), `docs/decisions/DEC-2026-12-02-architect-rulings-a832-a834.md` (A832).
- Do not touch: `BindingHash`, the token's key and audience handling (SR path).
