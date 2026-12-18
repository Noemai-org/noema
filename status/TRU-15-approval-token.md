# Status · TRU-15 · the approval token verifier (C1; PR noema#1556)

State (2026-12-18): one part of the TRU-15 done_when is built, with SYNTHETIC test keys. The audit of the whole task is `status/TRU-15.md` on noema#1553. `tasks.csv` is not edited (the Steward owns it).

# Session 2026-12-18 WAT · TRU-15

## Session summary
- What changed (PR links): new package `services/core/trust/approval` (`token.go`, `token_test.go`, `README.md`), cut from `origin/main`. It verifies the separate approval token of A828.4 and returns `confirm.VerifiedApproval`.
- Why: A1477 and the Founder's "Build with synthetic". This is the "token itself: signature, expiry, audience `approver`, `auth_time`, `amr`, `jti`, `binding_hash`" row of the audit table.
- Risks, and how they are contained: a key and identity path (Tier 1, SR). Nothing calls the verifier yet: `confirm.Resolve` is untouched (it overlaps #1516), so product behaviour does not change. No number is in the code (the lint rule `threshold-literal` holds); the lifetime, skew and issuer are configuration with no default.
- Tests added (REQ-TRU-009; INV-12, INV-25, INV-21): 32 refusal cases, the good token, a tampered claim, the high-S and short-signature spellings, a respelled signature, a clock that moves past expiry, and 8 start-up refusals.
- Regression cases added: none (no defect).
- Debt entries: none. Conflicts raised: below.

## What this does not do (the rest of the audit's Missing column)
| done_when item | Status |
|---|---|
| The once-only `jti` column on `confirmation_resolution` with a unique index (A832), atomic with the resolution insert | Not built. It is written by `trust/recorder/confirmation.go`, which `integ/gw1` changes, so it stacks on #1516. |
| `Resolve` takes a `VerifiedApproval` and calls `CheckEvidence` | Not built, same overlap (`trust/confirm/confirm.go`). |
| The confirmation event's `assurance`, `method`, `auth_time`, `channel` and its signature over `binding_hash` | Not built: a contract pass (AGENT-15; both Founders). |
| The pack member `approval_evidence` and its loader | Not built: its policy values are the Founders' (OD-P-150, AGENT-16); with synthetic values only in tests. |
| IL's issuer for the bench token | IL's. The claim names below are my proposal to IL. |
| The N13 cases refused by the running product | Not yet: they are refused by `CheckEvidence` in a unit test only, until the wiring. |

## CONFLICT / OPEN: the claim names (AGENT-15)
The token claims are a contract between Trust and IL's issuer and no document spells them. Proposal, following `confirm.VerifiedApproval`: `iss`, `aud` (= `approver`), `sub`, `tenant_id`, `jti`, `iat`, `exp`, `auth_time`, `amr` (list of strings), `binding_hash`, `decision_id`, `packet_hash`. Header: `alg` ES256, `kid`, optional `typ`. If IL's issuer differs, the claim names here change, nothing else. Decision required: the Architect (or IL, if A828.4 already fixes them).

## Adversarial QA (A1477 item 4)
- (a) Hand mutants (16): audience, issuer, low-S, algorithm, header members, login after issue, maximum lifetime, jti, factors, zero login time, expiry, issue time in the future, curve, negative skew, strict base64, tenant. Two survived the first test file (issue time in the future, strict base64); two tests were added and both mutants are now killed. All 16 killed.
- (b) Boundary and fault cases: a session token's audience, an audience list, none algorithm, HMAC, a header naming its key, expiry at and beyond the skew, a lifetime above the maximum, `exp` not after `iat`, a login after the issue, each claim missing, empty strings, an empty factor list, four parts, an empty token.
- (c) Try-to-break pass: a changed claim under the same signature, the high-S spelling of a valid signature, a short signature, a respelled last base64 character, a key of another curve in the config: all refused.
- (d) `git diff --stat origin/main`: `services/core/trust/approval/**` and this file only.
- (e) gitleaks clean on `origin/main..HEAD`.
- (f) Full CI at the head: pending.
- (g) `check_pr_trace.py` passes on the PR body.

## Pre-work for the next agent
- Exact next step: after IL fixes the claim names and #1516 merges, stack on `integ/gw1`: the `approval_jti` migration (next free number at merge, A34), `Resolve` taking `VerifiedApproval`, and the contract pass.
- Files to read first: `trust/confirm/evidence.go`, `trust/approval/token.go`, `status/TRU-15.md` (noema#1553).
- Do not touch: `BindingHash`, `edge/session`.
