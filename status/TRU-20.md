# TRU-20 · P1 operator-role design note

State: design note written (`docs/design/operator-role.md`), no code. Draft PR; needs SR's read and the Founder's answers on its section 9.

# Session 2026-12-22 · TRU-20

## Session summary
- What changed: `docs/design/operator-role.md` (new folder `docs/design/`), this file.
- Why: plan v1.54 row TRU-20 (P1): "the operator role, its separate mode-change permission, identity-provider-backed authentication strength, and the approver channel (TRU-15, CON-12)"; PERD v1.41 REQ-TRU-017 "Security"; Founder report F-2, P1, P7 ("specified before the UI is built"). Done when: "Design note committed and read" (the read is SR's).
- Risks, and how they are contained: documents only. No code, contract, migration, threshold or dependency changed. The note proposes a credential (the `operator` token) built from what exists (the approval token pattern of noema#1556, `confirm.EvidencePolicy`, the `assurance` enum); it invents no identity provider and sets no number.
- Tests added: none (a design note). Regression cases: none. Debt entries: none.
- Conflicts raised: none. Two readings are applied as the safer one and listed as Founder decisions in section 9 (lowering without step-up; a raise refused while the kill switch is on).

## Audit table (AGENTS §3a)

| done_when item | What `main` already satisfies | Missing |
|---|---|---|
| The operator role | None. `edge/session/session.go:41-44` has four roles (`customer`, `ops`, `approver`, `audit`); none may change a mode. `cmd/ops` and `execution/controlplane/switch.go:19-27` have the kill switch roles `RoleVerify` and `RoleAdmin`. | The note: section 3 defines the `operator` audience and the permission `mode.change`. |
| Its separate mode-change permission | None. | Section 3 (own audience and permission, never a session, approval or service credential) and section 5 (what each role may and may not do). |
| Identity-provider-backed authentication strength | The pattern: `trust/confirm/evidence.go` (`EvidencePolicy`, `CheckEvidence`, `STEP_UP`), the `Assurance` enum in `contracts/schemas/enums.v2.json`, the approval token verifier in the open noema#1556. | Section 4 (raise needs STEP_UP, lowering a valid token; action-bound; once-only `jti`). |
| The approver channel (TRU-15, CON-12) | `trust/confirm/evidence.go` (merged, noema#1175); `status/CON-12.md`; the verifier is in the open noema#1556. | Section 1 and 5 keep the three confirmations separate; nothing is built here. |
| Design note committed and read | n/a | Committed on this branch; the read is SR's. |

## Overlap check (AGENTS §3b)
The only paths touched are `docs/design/operator-role.md` (new folder, new file) and `status/TRU-20.md` (new). No open pull request touches either (checked the 74 open pull requests' file lists on 22 Dec 2026 for `docs/design/` and `status/TRU-20`). Branch cut from `origin/main` at `f60475688`.

## Adversarial QA (what was checked, with the evidence)
- Every claim about existing code was read in the file named: `edge/session/session.go` (roles, one per token, 15-minute ceiling, no `jti`), `trust/confirm/evidence.go` (policy fields, `valid()`, `STEP_UP`), `execution/controlplane/switch.go` (`RoleVerify` set only, `RoleAdmin` set and clear), `cmd/ops/opslistener/listener.go` (`callerOf`: certificate chain, `MaxCertValidity`, common name), `contracts/schemas/enums.v2.json` (`Assurance`).
- The noema#1556 claims were read from the branch `origin/feat/TRU-15-approval-token` (`trust/approval/README.md`, `token.go`); the note says it is open and not merged.
- No number appears in the note except the 15-minute ceiling of `edge/session` (an existing constant, quoted as such). `MaxAge`, `AllowedAMR` and `PossessionAMR` are named as Founder data.
- No compliance claim, no industry term, no "Vellum".
- gitleaks and the neutrality guard are run before the push (results in the PR body).

## Open questions (owner: Founder)
See the note's section 9: lowering without step-up; a raise refused while the kill switch is on; the operator policy values; where a tenant's real or synthetic status lives; the Record event for a refused change; the operator group and issuer.

## Index rows to add (for the IO)
- `docs/README.md`: a row for `docs/design/operator-role.md` (TRU-20, REQ-TRU-017, REQ-SEC-001).
- `status/README.md`: `TRU-20.md` (IO slice, 22 Dec 2026): the operator role design note.

## Pre-work for the next agent
- Exact next step: SR reads the note; the Founder answers section 9; then the follow-up slice builds the `operator` token verifier and the `ops` route (the mode store is TRU-21).
- Files to read first: `docs/design/operator-role.md`, `trust/confirm/evidence.go`, `edge/session/session.go`.
- Do not touch: `edge/session` (SR path) until the Founder answers section 9.
