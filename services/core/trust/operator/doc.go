// Package operator verifies the operator token that lets one person change a capability's mode (TRU-22, P1 and P7; REQ-TRU-017, REQ-SEC-001; INV-12, INV-25; SoT v1.18 §39, BD-17;
// docs/design/operator-role.md sections 3 and 4).
//
// The token is its own credential: ES256, with the audience `operator`. A session token, an approval token (audience `approver`) and an agent credential are all refused as one, and the reverse. The
// package checks the signature against a key it holds by `kid`, the issuer, the audience, the expiry, the issue time and a maximum lifetime, and returns a Verified: the operator, the tenant, the
// permissions, the strength of the login, the action the token is for and the once-only id, all read from the verified token and from nothing else (INV-12). Anything it cannot check is refused with
// one error, ErrInvalid. A token that is authentic but is for another tenant or another action is ErrNotForThisRequest. Time comes from platform/clock only (INV-21).
//
// What this package decides and what it leaves:
//   - It decides who the operator is and how strongly they logged in (modes.AssuranceStepUp or modes.AssuranceSession). The strength is judged against the operator policy the deployment gives; with no
//     policy no login is ever STEP_UP, so every raise is refused and a lowering still works.
//   - It does not decide whether the change is allowed. That is modes.Decide, which needs the permission `mode.change`, a STEP_UP login for a raise, and the rest.
//   - It does not remember a token. The once-only id is spent in the same transaction as the change (modestore), so a refused change does not burn a token and a replay of an accepted one is refused.
//
// The action hash binds the token to one change: the SHA-256 of the RFC 8785 text of the tenant and every member of the request (ActionHash). The enterprise's identity provider computes the same
// hash when it issues the token; the claim names are a proposal that the issuer of the synthetic operator token and this package must agree on before either merges (AGENT-15).
//
// A token may instead be for opening one handoff (EXE-18, A2021): VerifyOpen and OpenActionHash bind it to that handoff of that tenant, and the caller checks the permission `handoff.open`. The two kinds of action
// never share a hash.
//
// There is no number in this package: the lifetime, the skew, the issuer and the policy are configuration (AGENT-16). The composition (cmd/ops) holds the lifetime to the 15-minute ceiling of edge/session; Trust imports nothing of the edge.
package operator
