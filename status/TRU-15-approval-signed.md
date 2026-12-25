# Status · TRU-15 · the approval's evidence in the Record, signed over the binding hash

State: built. Branch `feat/TRU-15-approval-signed`, stacked on noema#1610 (`feat/TRU-15-approval-wiring`). It also carries noema#1625 (SEC-20, Trust's Ed25519 signer) and the record-event contract 4.14 (`feat/G2-record-event-414`), which merge first. Other files of this task: `TRU-15.md`, `TRU-15-approval-token.md`, `TRU-15-wiring.md`.

# Session 2026-12-24 · TRU-15 · G2 (approval stream)

## Session summary
- What changed: an ACCEPT admitted on an approval token leaves its evidence in `CONFIRMATION_RECEIVED` (minor 4.14): the token's factors (`method`), the login time (`authenticated_at`), the channel's declared id and the binding hash, signed by Trust. The signature covers also the tenant, correlation, approver, request, confirmation, answer and key id, so the event and Trust's public key are enough to check it and it cannot be moved.
  - `trust/grants/approval_evidence.go` signs and verifies; `platform/sigverify` has the kind `ApprovalEvidenceV1` (Ed25519 of `trust` only) under the label `noema/confirmation-approval/v1`.
  - `orchestrator/portadapters/trustpg2`: the store compares the evidence's binding hash with the stored request's and appends the event in the answer's own transaction. No signer, or evidence out of form: no answer and no event.
  - `cmd/core/compose_approval.go`: `composeApprovalEvidence` gives the stores Trust's signer. The approval settings with no signer stop the process.
  - The channel is an optional member of the pack's approval-evidence document (`packs/schemas/approval_evidence.v1.json`). A document with none is a gate that refuses every approval.
  - Freshness: the pack states an approver's login age twice, `max_age_seconds` in the approval-evidence document and `approver_step_up_max_age_ms` in the governed-write limits. Both hold: the shorter one judges.
- Why: the done_when; the coordinator's instructions of 24 December on the channel and the two ages.
- Risks, and how they are contained: a confirmation with no token (the person's own, `SELF`), a DECLINE and every event stored before are written as before (3.0). No lifetime, age or factor is in code.
- Not a second signer: SEC-21-1 (noema#1690) signs the confirmation request, another document under another label. It gives this branch nothing to reuse but the same `Signer`.
- Tests added (REQ-TRU-009, REQ-AUD-001, REQ-SEC-005; INV-11, INV-12, INV-25, EC-E16, AGENT-16): `cmd/core/approval_signed_event_test.go`, `trustpg2/approval_event_test.go`, `trust/grants/approval_evidence_test.go`, `TestApprovalEvidenceIsAKindOnlyTrustSigns`, `TestTheStricterOfThePacksTwoFreshnessLimitsJudgesAnApproval`, `TestAPackThatDeclaresNoChannelComposesAGateThatRefusesEveryApproval`, one case in `test_approval_evidence.py`.
- Tests changed: two rigs of `main` (`us18_rig_test.go`, `exe10_switch_no_restart_test.go`) sign with Trust's Ed25519 test key (noema#1625's own version of them), because SEC-20 removed the HMAC ring; no assertion changed. The N13 rig is composed with `composeApprovalEvidence`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## done_when
| Item | Evidence |
|---|---|
| A confirmation event records method, freshness and channel and is signed over `binding_hash` | `TestAnApprovalRecordsItsMethodFreshnessAndChannelSignedOverTheBinding`: route, gate, store and Record on PostgreSQL; the public key verifies the event; the chain verifies |
| A pack rule requires it above the policy's threshold | `approval_threshold_test.go` (the session below): above the threshold only the approver's token gives a grant, at it or below it nobody is asked. The pack's confirmation rule names who approves; every requirement that is not the requester's own (`SELF`) needs the token. The shipped pack gives no approval-evidence document, so every such approval is refused until the Founder gives the values |
| The two N13 cases are refused | `approval_n13_test.go` (noema#1610), run here over the signed composition |

## Adversarial QA
- Red: `CONFIRMATION_RECEIVED at 3.0 records no approval evidence`; `sigverify: the kind is not known: "noema/confirmation-approval/v1"`; `the governed limit is stricter: got ... MaxAge:5m0s ...; want a login of at most 1m0s`.
- Hand mutants, each killed: the longer login age taken; the gate composed with no signer; a missing channel accepted; the time of the ACCEPT recorded for the login time; the evidence not passed to the store; the binding hash not compared; the form not checked; evidence with no once-only id; evidence on a DECLINE; an approval stored with no signature; the approver, the answer and the key id each left out of the signed bytes; a key that is not Trust's; a shared secret allowed for the kind. The key id survived first; `TestTheSignedBytesOfApprovalEvidenceAreTheContracts` was added for it.
- Boundary and fault cases: another action's evidence, another tenant's, another approver's, an answer turned round, a changed time or channel, a repeated or free-text factor, no factor, no time, no channel, evidence on a DECLINE, evidence with no once-only id, no signer, another ring's key, a Record emitter's key, a shared secret, the approver's own identical retry (one event).

## Pre-work for the next agent
- Exact next step: noema#1625, the contract 4.14 and noema#1610 merge first.
- For TRU-23 (stacked on noema#1610): its interfaces are unchanged. A rig that sends an approver's ACCEPT through the real store and `RecordEvents` needs a `Signer` on `RecordEvents` and a `Channel` in its `EvidencePolicy`, or the store refuses the answer.
- Open questions (owner): the policy values, the factors and the channel id (Founder). Whether one of the two login ages should go (Architect).
- Files to read first: `cmd/core/compose_approval.go`, `orchestrator/portadapters/trustpg2/record_approval.go`, `trust/grants/approval_evidence.go`.
- Do not touch: the signed members, which the contract lists.

# Session 2026-12-24 18:30 WAT · TRU-15 (the owning pack, the threshold)

## Session summary
- What changed (PR noema#1762): noema#1610 is merged in, so the evidence policy, its channel and its login age are those of the pack that owns the request's capability. The channel written into the Record is that pack's. The shorter of a pack's two login ages is taken for each pack alone.
- Also merged: `feat/G2-record-event-414` at `ed3517d3e` (a gofmt fix of `execution/ledger/ledger_test.go`).
- The pack rule is proven end to end on PostgreSQL (`cmd/core/approval_threshold_test.go`): pack data, governed gate, intake, Recorder, approval packet, route, token, signed event, continuation, grant. One minor unit above the pack's threshold, five attempts without the approver's own token are refused with nothing granted, and the token gives one grant. At the threshold and one unit below it, the remedy is granted with no request.
- This proves code that already existed, so there is no red commit: the mutants below show that the tests can fail. The rig answers with doubles for policy, reconciliation and the plan; the threshold is synthetic test data (`testdata/approval_threshold_limits.json`), which no pack ships.
- Tests added (REQ-TRU-009, REQ-TRU-015; INV-03, INV-12, INV-25, INV-34, AGENT-16): the two threshold tests, `TestTheGovernedLoginAgeOfOnePackIsNotAnothers`, and the recorded channel of each pack in `TestEachRequestIsJudgedByThePolicyOfThePackThatOwnsItsCapability`.
- Tests changed: `us18_rig_test.go` and `us18_doubles_test.go` take an optional remedy; the story of US-18 is as before. Calls take the pack sets.
- Hand mutants, eight, each killed by a named test: the threshold reached instead of passed; the gate never asks; the gate always asks; the token needed only when it is sent; the refused token let through; the governed login age ignored; a missing channel accepted; another pack's channel recorded.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1625, the contract 4.14 and noema#1610 merge first.
- Open questions (owner): the policy values, the factors, the channel id and the threshold of each pack (Founder).
- Files to read first: `cmd/core/compose_approval_policies.go`, `cmd/core/approval_threshold_test.go`.
- Do not touch: the signed members, which the contract lists.

# Session 2026-12-24 19:10 WAT · TRU-15 (SR2's condition 4)

## Session summary
- What changed (PR noema#1762): the store refuses a once-only id with no evidence, as it already refused evidence with no once-only id. Red `d7a6023c6`.
- The once-only id is in no event and not in the signed evidence: the row of `confirmation_answer` is the only place that holds it (SR2's condition 5; also in `trust/confirm/README.md`).
- Tests changed: three tests of the once-only id now give the evidence with it, as the approval gate does; no assertion changed.
- Regression cases added: the new line of `TestAnApprovalIsStoredWithItsSignedEvidenceOrNotAtAll`. Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 02:50 WAT · TRU-15 · G2

- SR asked on noema#1745 whether a real signature passes the audit reader, because Trust's Record key is `core-trust.ed25519.<n>`. An approval is signed by the grant signer, `trust.ed25519.<n>`, so it does; no test showed it. `TestAnApprovalIsStoredWithItsSignedEvidenceOrNotAtAll` now reads the stored event back through the reconstruction with payloads and wants it whole. Hand mutant: the reader's pattern changed to `core-trust` drops the signature and the test fails. No product code changed.
