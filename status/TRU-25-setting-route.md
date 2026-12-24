# Session 2026-12-24 · TRU-25 (an operator chooses where handoffs go)

## Audit and overlap
| Item (tasks.csv, TRU-25) | Before | Built here |
|---|---|---|
| The versioned setting, its Record event, a missing one fails closed | noema#1702 | Used, unchanged |
| An authenticated operator changes it | No: nothing called the store | The route on the ops listener, the token's action hash, the permission, one transaction |

Overlap: `cmd/ops`, `trust/operator` and `trust/modes/modestore` are noema#1628's and noema#1637's too. This pull request stands on noema#1712, which holds noema#1628. In their files it adds lines and moves two pieces into functions of their own (`operatorVerifier`, `forAction`); `spendToken` becomes `SpendToken`. noema#1637 will need a merge.

## Session summary
- What changed: `trust/operator/handoffsetting.go`, `cmd/ops/handoffsettings.go`, `cmd/ops/opslistener/handoffsettings.go` and the wiring.
- Why: A1867 asks that an authenticated operator changes the setting. Without a route only a test could.
- Risks, and how they are contained: a changed channel sends the next handoffs somewhere else. So every change needs a STEP_UP login, in either direction, and a token that names this exact choice. A handoff that is already decided keeps the version it was bound to (A1867).
- Choices made, each the safer reading (AGENT-20), for the Founder to confirm: the permission is its own, `handoff.setting`; choosing the console only also needs STEP_UP; the kill switch does not stop a choice, because a choice sends nothing.
- Tests added (REQ-TRU-017, REQ-AUD-001, REQ-SEC-001, REQ-SEC-004, REQ-SEC-006, INV-12, EC-E16): `cmd/ops/handoffsettings_test.go`, `cmd/ops/opslistener/handoffsettings_test.go`, `trust/operator/handoffsetting_test.go`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants: 25. 21 were killed. One (no certificate check in the handler) survived because the handshake refuses first; a test of the handler itself now covers it. One (a timeout of zero) is equivalent: the context is already over, so nothing is stored. Two did not compile and prove nothing.
- Boundary cases: an empty body, two documents, an oversized body, a tenant named in the body, a web address for a channel, a connector with no channel.
- Try to break it: a token of the mode route, a token for another choice (each member of the request in turn), another tenant's token, a session login, a used token, two operators who read the same version. Each is refused and nothing is written.
- `gitleaks` over the range and the repository's guards pass locally.

## Pre-work for the next agent
- Exact next step: GOVERNED refused without a declared handoff and a chosen destination (REQ-TRU-017).
- Open questions (owner): the three choices above (Founder); which enterprise group is given `handoff.setting` (the customer's setup).
- Files to read first: `docs/design/operator-role.md`. Do not touch: migration 0091.
