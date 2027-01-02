# Status · TRU-15 wiring (Core Engineer 1) · the approval token on the human approval channel

Updated 2026-12-22. Task TRU-15; REQ-TRU-009; ruling A1774 (the two defaults accepted: the token travels in a request header on the human approval channel, never on the agent API; the pack's `approval_evidence` policy is its own optional pack document; with no policy every approval is refused) and A1755 (SYNTHETIC values that never ship). Stacked on noema#1556 (the verifier).

# Session 2026-12-22 · TRU-15 wiring

## Session summary
- What changed (PR links): this PR (`feat/TRU-15-approval-wiring`, STACKED ON noema#1556).
  - Route (`cmd/core/confirmations_route.go`): an ACCEPT on `POST /v1/confirmations/{id}` needs the header `X-Noema-Approval-Token` when an `ApprovalEvidence` gate is configured. The route verifies the token with the verifier (`trust/approval`), then runs `confirm.CheckEvidence` against the stored request (its binding and packet hash, its time and its decision, all read by the store) and the session's tenant and approver. Every failure is one refusal (403 APPROVER_NOT_ELIGIBLE, fixed text, one fixed log line, no cause). A DECLINE needs no token. The token's once-only id and the earned assurance (`STEP_UP`) go to the store.
  - Store (`trustpg2`, migration `0077_confirmation_answer_approval_jti.sql`): `confirmation_answer.approval_jti`, `UNIQUE (tenant_id, approval_jti)` (A832); a reused token is `ErrApprovalReplayed` and records nothing; `Lookup` also returns `RequestedAt` (database clock) and `DecisionID` (read from the stored packet).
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
- Hand mutants, each killed: the empty-token check removed (`...NoTokenIsRefused`); the JTI not passed to the store (`...GoodToken...`); the gate asked for a DECLINE (`TestADeclineNeedsNoToken`); the policy replaced by a permissive one (`NoPolicy`, `WrongApproval`); the request time ignored (`WrongApproval`); the unique key removed from 0077 (`...OnceOnlyIDApprovesOneRequest`); an empty JTI stored instead of NULL (`...NeverCollides`); the loader without `DisallowUnknownFields`, without the pack-id check, without `valid()` and with a missing document read as an error (each in `policyfile_test.go`).
- Not killed: the unique key without the tenant (`UNIQUE (approval_jti)`): one tenant in the test cannot tell the two apart; the tenant guard of 0028 and row security keep a login to its tenant, and a second-tenant case is a follow-up.
- Boundary and fault cases: no header, a verifier that refuses, an empty or partial policy (4 shapes), ten wrong approvals (password factor, no possession factor, a login before the request, too old, another action, decision, packet, person, tenant, no once-only id), a replayed token, an identical retry with the same token (stored result), a DECLINE with no token, a document that is not JSON, has two documents, an unknown member, another pack's, a missing, zero or fractional age, no factors, a possession factor not allowed.
- Try-to-break: the header is the human approval channel's only; an agent session that holds the approver's session still cannot approve without a token it never receives; a token for another request fails the binding; a token reused on another request fails the unique key; the body cannot carry a token (the decoder is strict).
- `git diff --stat origin/feat/TRU-15-approval-token..HEAD`: `services/core/cmd/core/**`, `services/core/trust/confirm/**`, `services/core/orchestrator/portadapters/trustpg2/**`, `services/core/migrations/0077_*` and its README entry, `packs/schemas/approval_evidence.v1.json`, `tools/packcheck/**`, `status/TRU-15-wiring.md`.

## Not done
- **The composition in `cmd/core`**: building the verifier and the policy from settings (issuer, the verification keys, the maximum lifetime, the skew, and the pack path of the document). Those are new settings, so they need an approved [OPEN] entry first (AGENT-14); the text is with the Steward on docs#314. Until it is built, no route has a gate and the product behaves as before.
- **The record event's assurance, method, auth_time and channel members, and its signature over the binding hash** (a contract pass: AGENT-15). The route passes the assurance to the store; the event does not carry it yet.
- IL's issuer minting `jti`, `binding_hash`, `decision_id` and `packet_hash` (A1773): IL's, in a new file, stacked on this branch.
- The Founders' values: none shipped; the SYNTHETIC document lives only in tests.
- Migration number: 0077 is a claim, renumbered from 0075 on 24 Dec 2026 (0074 to 0076 are claimed elsewhere); the later PR renumbers (A34). The independent migration read is owed (A685).

## Pre-work for the next agent
- Exact next step: the composition commit once the settings are approved; then IL's issuer, stacked on this branch.
- Open questions (owner): the setting names (Architect, docs#314); the record event's members (Architect, contract pass).
- Files to read first: `cmd/core/confirmations_route.go`, `trust/confirm/evidence.go`, `trust/confirm/policyfile.go`, `migrations/0077_*`.
- Do not touch: noema#1556's branch (IL stacks on this one).

# Session 2026-12-23 · TRU-15 (A1810)

## Session summary
- What changed (PR noema#1610): (1) the route now requires the approver's token for any ACCEPT whose request is not `SELF`, whether or not a gate is composed; with no gate composed an approver ACCEPT is refused 403 and the store is never called. The end user's own confirmation (`SELF`) keeps its own path with no approver token and records no approver assurance. A DECLINE grants nothing and needs no gate. (2) The composition `cmd/core/compose_approval.go` builds the gate from six settings, all or none, no default in code (`NOEMA_APPROVAL_ISSUER`, `_KID`, `_KEY_FILE`, `_MAX_LIFETIME_MS`, `_SKEW_MS`, `_EVIDENCE_PATH`); unset means no gate and then no approver approval is accepted. Lifetime and skew are Founder values (AGENT-16) and no agent sets them. The policy is the pack's own document read from the manifest-pinned bytes; none pinned means an empty policy and every approval refused. (3) A two-tenant store test: the same `approval_jti` in two tenants must both succeed.
- Why: A1810 (the Architect found that a route with no gate composed asked for no token, which is fail-open for an approver approval).
- Risks, and how they are contained: approver ACCEPTs in the bench and G1 flows now refuse until IL's issuer exists and the six settings are set. The route can tell the two kinds apart by `req.Requirement` (SELF or not), so no stop was needed. The `_KID` and `_EVIDENCE_PATH` settings are two more than the four named in the [OPEN] on docs#314 (the verifier looks keys up by kid, and the core names no pack file); flagged to the Architect.
- Tests added: `TestAnApproverApprovalWithNoGateComposedIsRefused`, `TestAnApproverDeclineWithNoGateComposedIsRecorded`, `TestTheRequestersOwnConfirmationNeedsNoApproverToken` (replaces `TestWithNoGateConfiguredNothingIsRequiredOrRecorded`, which asserted the fail-open behaviour), `TestTheSameOnceOnlyIDInAnotherTenantIsNotAReplay`, and eight composition tests in `compose_approval_test.go` (REQ-TRU-009; INV-11, INV-12, INV-25; AGENT-16).
- Red then green: route red `61cf36994` (green `b7ef485f3`), store test `32183b675`, composition red `db4f23551` (green in the next commit). Red not observed in CI: queue.
- Mutants killed: gate keyed on `Evidence != nil` again; gate asked of every ACCEPT including SELF; nil gate skipping `verified`; `UNIQUE (approval_jti)` without the tenant; composition: partial settings accepted, lifetime and skew not passed, issuer ignored, kid ignored, policy dropped, pack id unchecked, zero skew refused, zero lifetime accepted.
- Existing route tests that ACCEPT an approver now run under a SYNTHETIC gate (`confGate`); no assertion was edited.
- Debt entries: none. Conflicts raised: none.
- Not done: the binding-hash signature and the assurance members (EL's additive contract pass); IL's issuer; C2's independent read of migration 0077.

## Pre-work for the next agent
- Exact next step: C2 reads migration 0077; IL mints tokens (A1773) and sets the six settings; SR reads once.
- Do not touch: the route's SELF path.

# Session 2026-12-24 · TRU-15 (G2 completion, approval stream)

## Session summary
- What changed (PR noema#1610): (1) the base (noema#1556, with main) is merged; the only conflict was the migrations README; the migration is renumbered from 0075 to `0077_confirmation_answer_approval_jti.sql` (main holds 0075), its SQL is unchanged. (2) `cmd/core/approval_n13_test.go`: the two N13 cases refused by the composed product, over a migrated PostgreSQL with two tenants, the real edge, session check, route, gate, store and Record.
- Why: the done_when names both N13 cases; the earlier tests proved each part, not the composed path.
- Tests added (REQ-TRU-009, REQ-TRU-017, INV-11, INV-12, INV-25): `TestN13AnAgentCannotSelfApproveThroughAnOpenSession` (ten attempts with the approver's live session, and the requester with a token of their own), `TestN13AnOldApprovalCannotBeReplayed` (nine replays: the same once-only id on another request, decision, binding and tenant), `TestN13OneTokenIDPresentedTwiceAtOnceApprovesOneRequest` (`-race`).
- They passed when written: the behaviour was already on this branch. The proof that they can fail is the mutants.
- Regression cases added: none (no defect found). Debt entries: none. Conflicts raised: none.

## done_when
| Item | State |
|---|---|
| The N13 cases are refused | Met here, on PostgreSQL, by the two tests above |
| A pack rule requires it | Met for the rule: a request whose requirement the pack sets to another person (not `SELF`) is accepted only with the token; the lifetime, freshness and factors are pack or environment values with no default. The shipped pack has no `limits/approval_evidence.json`, so every such approval is refused until the Founder gives the values |
| The event records method, freshness and channel, signed over the binding hash | Not here: `feat/TRU-15-approval-signed`, stacked on this branch |

## Adversarial QA
- Hand mutants, each killed by an N13 test: the once-only id not passed to the store; the binding not compared; the token's tenant not compared; a login from before the request allowed; the decision not compared; the token's audience not checked; the gate asked only when one is composed. Two of them (the login time, the decision) survived the first version of the tests, which were then extended.
- The limit named here before (one verified pack's policy judged every request) is closed by the session below.

## Pre-work for the next agent
- Exact next step: SR's read. C2 read the migration (READY, 23 December 2026) as 0075; the SQL is unchanged, and a renumber needs no second read (AGENTS section 11).
- Open questions (owner): the policy values and the channel id (Founder).

# Session 2026-12-24 17:00 WAT · TRU-15 (the policy of the owning pack)

## Session summary
- What changed (PR noema#1610): an approval is judged by the evidence policy of the pack that owns the request's capability in the request's tenant (`cmd/core/compose_approval_policies.go`; `ApprovalEvidence.PolicyOf`). It is read from the tenants' pack sets, or from the one pack of a process that has none. No owner, two owners in one tenant, or an owner with no document: no policy, so every approval is refused.
- Why: one process serves several packs, and one pack's login age and factors judged every request. A stricter pack was loosened by a looser one.
- `NOEMA_APPROVAL_EVIDENCE_PATH` may now hold several paths, separated by commas, because each pack pins its document at a path of its own. One path works as before. For example: `one/limits/approval_evidence.json,two/limits/approval_evidence.json`.
- Risks, and how they are contained: a capability that the one pack does not declare had that pack's policy and now has none (refused). A document that is not valid, names another pack, or is one of two for a pack stops the process.
- `ApprovalEvidence.Policy` stays for a route built over one policy (tests, and the branches stacked here). The composition always sets `PolicyOf` and leaves `Policy` empty.
- Tests added (REQ-TRU-009, REQ-TRU-016, INV-12, INV-16, INV-25, AGENT-16), in `cmd/core/approval_packs_test.go`: two packs whose policies differ in both directions (an older login; another factor), over PostgreSQL, with two tenants; two and three owners; a tenant with no set; the composed process.
- Tests changed: `buildApprovalEvidence` takes the pack sets, and `aaPack` now declares the capability its requests name. No assertion is weaker.
- Red: `0332e3919` (does not compile: no `policyFor`, no pack sets). Red not observed in CI: nothing was pushed.
- Hand mutants, eight, each killed by a named test: the sets not passed; another capability's policy; the first or the last of two owners wins; the third owner of a capability gets it back; another tenant's set answers; the one pack consulted beside the sets; two documents of one pack; an empty path.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of this change.
- Open questions (owner): the policy values of each pack (Founder).
- Files to read first: `cmd/core/compose_approval_policies.go`.
- Do not touch: the order of the checks in `confirm.CheckEvidence`.

# Session 2026-12-24 23:30 WAT · TRU-15 · G2 (two open review notes on noema#1610)

## Session summary
- What changed: the verifier refuses a `jti` that the column `confirmation_answer.approval_jti` would refuse (`trust/approval/token.go`, `jtiForm`). Before, such a token passed the verifier and the insert then failed, so the person read an outage instead of a refusal.
- Why: SR2's note, one rule for the token and the column.
- Tests added (REQ-TRU-009, INV-12, INV-25): three rows of `TestEveryRefusalIsOneErrorSoACallerLearnsNothingAboutWhichCheckFailed` (a space, a line break, 129 characters). Red first in its own commit.
- Regression cases added: those rows. Debt entries: none. Conflicts raised: none.
- Not changed, and why: the schema's maximum of `max_age_seconds` is not repeated in the loader. It is the pack schema's number; Trust's code holds no limit of its own (AGENT-16). `tools/packcheck` refuses a pack above it in CI, before the pack can be pinned by its digest.

## Pre-work for the next agent
- Exact next step: the review of this head.
- Do not touch: `BindingHash`, the audience.

# Session 2026-12-25 05:00 WAT · TRU-15 · G2 (the migration is 0075 again, A1983)

## Session summary
- What changed (PR noema#1610): `0077_confirmation_answer_approval_jti.sql` is now `0075_confirmation_answer_approval_jti.sql`, and the comments that name it follow. noema#1168's migration moved to 0074, so 0075 is free. No SQL statement changed: a renumber needs no second read (A1226). C2 read it as 0075 on 23 December 2026.
- Why: ruling A1983. The older sections of this file keep the number the file had then.
- Tests: `platform/db` and `orchestrator/portadapters/trustpg2` pass. Regression cases added: none, because no behaviour changed.

## Pre-work for the next agent
- Exact next step: the review of this head, then the release pull request noema#1830.

---

# Session 2026-12-28 · TRU-15 (IO findings pass)

## Session summary
- Fixed EL P2 (route read the literal "SELF"; now `confirm.RequirementSelf`), SR2 note (one rule for the token id: `jtiForm` in `trust/confirm/evidence.go` is the character set and length of the column in 0075), SR2 note (the policy loader enforces the schema's maximum of `max_age_seconds`, 86400).
- Red commits: `68594d56a` (`TestEveryWrongApprovalIsRefusedWithItsCause` jti cases: first failure `got "STEP_UP", <nil>; want ... no once-only id`; `TestADocumentThatIsPresentButCannotBeReadIsAnError` over-age: `loaded {MaxAge:24h0m1s ...}`), `4f05ac588` (`TestTheSelfRequirementNameIsOneConstant`: `undefined: confirm.RequirementSelf`). Run locally, red not observed in CI: queue (A770).
- Not done, not IO's: a CHECK in the migration that ties a non-SELF ACCEPT to a non-null `approval_jti` (EL P2): the table does not hold the requirement, so it needs a design decision and changed SQL, which needs a new independent C2 read; the migration number is taken at merge time (A1952); the Architect's order that this PR is closed or rebuilt, carried by #1830 (A2269).
