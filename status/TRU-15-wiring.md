# Status · TRU-15 wiring (Core Engineer 1) · the approval token on the human approval channel

Updated 2026-12-22. Task TRU-15; REQ-TRU-009; ruling A1774 (the two defaults accepted: the token travels in a request header on the human approval channel, never on the agent API; the pack's `approval_evidence` policy is its own optional pack document; with no policy every approval is refused) and A1755 (SYNTHETIC values that never ship). Stacked on noema#1556 (the verifier).

# Session 2026-12-22 · TRU-15 wiring

## Session summary
- What changed (PR links): this PR (`feat/TRU-15-approval-wiring`, STACKED ON noema#1556).
  - Route (`cmd/core/confirmations_route.go`): an ACCEPT on `POST /v1/confirmations/{id}` needs the header `X-Noema-Approval-Token` when an `ApprovalEvidence` gate is configured. The route verifies the token with the verifier (`trust/approval`), then runs `confirm.CheckEvidence` against the stored request (its binding and packet hash, its time and its decision, all read by the store) and the session's tenant and approver. Every failure is one refusal (403 APPROVER_NOT_ELIGIBLE, fixed text, one fixed log line, no cause). A DECLINE needs no token. The token's once-only id and the earned assurance (`STEP_UP`) go to the store.
  - Store (`trustpg2`, migration `0075_confirmation_answer_approval_jti.sql`): `confirmation_answer.approval_jti`, `UNIQUE (tenant_id, approval_jti)` (A832); a reused token is `ErrApprovalReplayed` and records nothing; `Lookup` also returns `RequestedAt` (database clock) and `DecisionID` (read from the stored packet).
  - Pack: `packs/schemas/approval_evidence.v1.json`, packcheck `check_approval_evidence` (the optional file `limits/approval_evidence.json`), and `confirm.LoadEvidencePolicy` (no document is an empty policy, which refuses every approval; a present document that cannot be read is an error).
- Why: A1774. The two N13 cases (an agent approving through an open session; a replayed or old approval) are refused by the route once the gate is composed.
- Risks, and how they are contained: with no gate composed the route behaves as before (`TestWithNoGateConfiguredNothingIsRequiredOrRecorded`); the gate is not composed in `cmd/core` yet (below). Nothing in `/contracts` changes. The header is read in one file (`TestOnlyTheConfirmationRouteReadsTheApprovalHeader`).
- Tests added (REQ-TRU-009, INV-12, INV-25, AGENT-16): `cmd/core/confirmations_evidence_test.go` (9), `orchestrator/portadapters/trustpg2/evidence_store_test.go` (3, real PostgreSQL), `trust/confirm/policyfile_test.go` (3), `tools/packcheck/test_approval_evidence.py` (10).
- Regression cases added: none (no defect).
- Debt entries: none. Conflicts raised: none.

## Red then green
| Piece | Red | Green |
|---|---|---|
| Route | `0c5f97a87` (does not compile; red not observed in CI: queue) | `3bbaae878` |
| Store and migration | `4028e528a` (does not compile; the store tests ran locally against PostgreSQL and passed at the green) | `cf6e42293` (+ `c95e91489`, a lint fix) |
| Pack document and loader | `8d89d186c` (packcheck: no schema, no function; Go: undefined) | `e1352dfe1` |

## Adversarial QA
- Hand mutants, each killed: the empty-token check removed (`...NoTokenIsRefused`); the JTI not passed to the store (`...GoodToken...`); the gate asked for a DECLINE (`TestADeclineNeedsNoToken`); the policy replaced by a permissive one (`NoPolicy`, `WrongApproval`); the request time ignored (`WrongApproval`); the unique key removed from 0075 (`...OnceOnlyIDApprovesOneRequest`); an empty JTI stored instead of NULL (`...NeverCollides`); the loader without `DisallowUnknownFields`, without the pack-id check, without `valid()` and with a missing document read as an error (each in `policyfile_test.go`).
- Not killed: the unique key without the tenant (`UNIQUE (approval_jti)`): one tenant in the test cannot tell the two apart; the tenant guard of 0028 and row security keep a login to its tenant, and a second-tenant case is a follow-up.
- Boundary and fault cases: no header, a verifier that refuses, an empty or partial policy (4 shapes), ten wrong approvals (password factor, no possession factor, a login before the request, too old, another action, decision, packet, person, tenant, no once-only id), a replayed token, an identical retry with the same token (stored result), a DECLINE with no token, a document that is not JSON, has two documents, an unknown member, another pack's, a missing, zero or fractional age, no factors, a possession factor not allowed.
- Try-to-break: the header is the human approval channel's only; an agent session that holds the approver's session still cannot approve without a token it never receives; a token for another request fails the binding; a token reused on another request fails the unique key; the body cannot carry a token (the decoder is strict).
- `git diff --stat origin/feat/TRU-15-approval-token..HEAD`: `services/core/cmd/core/**`, `services/core/trust/confirm/**`, `services/core/orchestrator/portadapters/trustpg2/**`, `services/core/migrations/0075_*` and its README entry, `packs/schemas/approval_evidence.v1.json`, `tools/packcheck/**`, `status/TRU-15-wiring.md`.

## Not done
- **The composition in `cmd/core`**: building the verifier and the policy from settings (issuer, the verification keys, the maximum lifetime, the skew, and the pack path of the document). Those are new settings, so they need an approved [OPEN] entry first (AGENT-14); the text is with the Steward on docs#314. Until it is built, no route has a gate and the product behaves as before.
- **The record event's assurance, method, auth_time and channel members, and its signature over the binding hash** (a contract pass: AGENT-15). The route passes the assurance to the store; the event does not carry it yet.
- IL's issuer minting `jti`, `binding_hash`, `decision_id` and `packet_hash` (A1773): IL's, in a new file, stacked on this branch.
- The Founders' values: none shipped; the SYNTHETIC document lives only in tests.
- Migration number: 0075 is a claim (0072 to 0074 are claimed elsewhere); the later PR renumbers (A34). The independent migration read is owed (A685).

## Pre-work for the next agent
- Exact next step: the composition commit once the settings are approved; then IL's issuer, stacked on this branch.
- Open questions (owner): the setting names (Architect, docs#314); the record event's members (Architect, contract pass).
- Files to read first: `cmd/core/confirmations_route.go`, `trust/confirm/evidence.go`, `trust/confirm/policyfile.go`, `migrations/0075_*`.
- Do not touch: noema#1556's branch (IL stacks on this one).
