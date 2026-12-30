# Architecture, as built

Date: 2026-12-26 · Status: current for the write path and the verdict · Scope: how `services/core` makes a governed write on the ledger target and proves it.

This file describes what was built. It never defines architecture, requirements or contracts: the SoT, the PERD and `contracts/` do. Where the build differs from them, the difference is in "Deviations" with a pointer.

## Map: module, requirements, source

| Module (`services/core/`) | What it does | Requirements | Source |
|---|---|---|---|
| `migrations/`, `platform/db` | Forward-only SQL migrations, per-power roles, immutability triggers; `db.Migrate`, `db.OpenAsRole` | REQ-DATA-001, REQ-AUD-001 | PERD §38, §32.4 |
| `record/chain` | Append `record-event.v3` events to the per-tenant hash chain inside the caller's transaction; `Verify` | REQ-AUD-001 | PERD v1.17 §32.1, §32.4; SoT §43.6 |
| `platform/ids` | Prefixed ULIDs from the clock interface | (PERD §32.3) | PERD §32.3 |
| `platform/sigverify` | Version- and algorithm-aware verifier of grants and Record events: the algorithm is pinned per key ID, HMAC verifies only for replay and audit, a retired key authorises nothing new. Not yet wired into the live path (SEC-19 and SEC-20 do that) | REQ-SEC-005, REQ-AUD-006 | SoT §47.4 (v1.18, F-5) |
| `execution/controller` | Spend-and-dispatch E1 to E11, classification, sweeper; every dependency is a port | REQ-EXE-001..008 | PERD §27 |
| `execution/ledger` | Postgres implementation of the controller's `Ledger` and `GrantSource` | REQ-EXE-001, REQ-EXE-002, REQ-EXE-006, REQ-AUD-001 | PERD §27.1 E8, E11 |
| `execution/bridge` | `ConnectorDispatcher` (E9) and `ConnectorRevalidator` (E7) over a scoped connector, bound by the served packs | REQ-EXE-003, REQ-EXE-004, REQ-EXE-006, REQ-EXE-007, REQ-CAP-002 | PERD §27, §34.4 |
| `adapters`, `adapters/native`, `adapters/fineract` | The read ports; the connectors of `mock-ledger` and of Apache Fineract over `action-connector.v1` | REQ-ENV-001, REQ-CAP-007, REQ-EXE-007 | PERD §34.4 |
| `workflows` | Temporal workflow `ClarificationLapse`, the clarification timer; the table of which activity retries how | REQ-VER-004, REQ-EXE-006 | PERD §36.1; DEC-2026-10-20 D8 |
| `adapters/outcome_e2e` | End-to-end tests of the governed write, its receipt and its verdict, against the real mock-ledger | REQ-ENV-001, REQ-EXE-001..007 | status/ENV-03.md |
| `outcome/receiptsig` | Ed25519 verification of an Execution receipt with `core-execution`'s public key (verify-only `PublicKeys`); no private key | REQ-AUD-006, REQ-VER-001 | PERD §12 of DEC-2026-11-01, §29 |
| `outcome/verifier` | Verify by idempotency key after the settle window, from Outcome's own reads (no write method); fail closed; verdict signed through a `Signer` port; only a `VALID` receipt goes on to the reads (`ReceiptAuthenticity` port) | REQ-VER-001, REQ-VER-003, REQ-RCV-002 | PERD §29, §30 |
| `outcome/predicate` | Loads a pack's descriptors, variables and outcome definitions and type-checks every success predicate (`internal/predicate`) | REQ-VER-002 | PERD §29.2 |
| `outcome/store` | Postgres `verifier.Store` as `outcome_rw`: loads the receipt, stores verdict, RecoveryRequest, watch, Record events and outbox event in one transaction | REQ-VER-001, REQ-VER-003, REQ-VER-004, REQ-AUD-001 | PERD §29, §32.4 |
| `adapters/outcome_e2e` | US-06, US-16 and EC-E03 end to end against the real mock-ledger, with the test-only control client | REQ-VER-001, REQ-RCV-002 | DEC-2026-10-26 Amendment 1 |
| `trust/held`, `trust/held/heldstore` | The stored hold of an action and what an operator's one decision on it may be (UI-08, O9 of docs#485): a hold whose result is unknown takes only a re-check and a recorded outcome, never an override or a refusal; every other hold takes only an override or a refusal; void on another version or after the expiry; once; maker-checker; the bound of the operator's words has no default. Pure (`held`) and Trust's own insert-only store (`heldstore`, migration 0243). An override is never a bypass: Trust decides afresh | REQ-TRU-017, REQ-TRU-007, REQ-SEC-004; INV-03, INV-07, INV-12, INV-17; AGENT-16 | O9 of docs#485; status/UI-08.md |
| `console/read` (`HoldOf`), `console/web` (`NewHeldSource`) | The console's read of one action's hold through `console_held_t` (the console holds no table privilege) and the controls the page may draw from the stored state, the expiry and the decision already taken | REQ-UI-003, REQ-SEC-004; INV-07, INV-12 | O9 of docs#485; status/UI-08.md |
| `trust/operator` (`held.go`), `orchestrator/held/decidestore`, `cmd/ops` (`held.go`), `cmd/ops/opslistener` (`held.go`) | An operator's one decision on a held action (UI-08, O9 of docs#485): the operator token bound to the tenant, the action, the version shown, the decision, a hash of the words and the attestation (`held.override` for an override, `held.decide` for the rest); the ops route `POST /v1/ops/tenants/{tenant}/actions/{ref}/hold-decision` takes it with a closed body; a decision that is not a read needs a STEP_UP sign-in; the token is spent in the transaction that appends HOLD_DECISION_RECORDED (a hash, never the words) and stores the decision row, so a refused decision burns no token. The bound of the words is `NOEMA_OPS_HELD_REASON_MAX`, no default | REQ-TRU-017, REQ-SEC-001, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08, AGENT-13, AGENT-16 | O9 of docs#485; status/UI-08.md |
| `trust/held` (`release.go`), `trust/held/heldstore` (`Release`, `OverrideOf`), migration 0244 | What Trust takes from an override (UI-08, O4 and O9 of docs#485): the exact-bound approval of one hold's release condition, never a bypass. `Release` holds the override to the hold, its version, its event and its operator, refuses an unknown result, a refusal, an outcome, a changed intent and, whatever the override says, a prohibition or contradictory evidence that a fresh evaluation finds; `held_release` is spent once by a NEW decision and issues no grant | REQ-TRU-017, REQ-TRU-001; INV-03, INV-07, INV-17; AGENT-08 | O9 of docs#485; status/UI-08.md |
| `console/actions` (`held.*` kinds), `platform/operatoraction`, `console/opsclient` (`HeldDecide`), `console/web` (`held.go`) | The console's step-up for ONE exact decision on a held action (UI-08, A2305, A2381; O9 of docs#485): `POST /console/v1/actions/{ref}/hold/start` checks the permission, the words, the version shown and what the hold offers, then sends the person to the configured identity provider with a sign-in whose nonce is the hash of the hold, the version, the decision and a hash of the person's words (`operatoraction.HeldDecisionParams`, the hash `trust/operator.HeldActionHash` recomputes; fresh for every decision but a re-check); the generic confirmation sends the stored decision to the ops route once, with the token that came back; the answer is `console-held-result.v2`. The words stay in memory for the one confirmation and are in no hash, log or redirect | REQ-TRU-017, REQ-SEC-001; INV-03, INV-12, INV-17; AGENT-08, AGENT-13, AGENT-15, AGENT-16 | O9 of docs#485; status/UI-08.md |

## How a verdict is made (OUT-01)

0. A verification carries an ID (the delivery's). If a verdict is stored under it, `Verify` returns that verdict and reads and writes nothing; if another delivery wins the insert, the loser returns the winner's verdict.
1. `verifier.Verify` loads the receipt through `store.LoadReceipt` as a pointer (key, principal, `dispatched_at`), compiles the definition against the entities the pack declares, and returns `ErrSettleWindowOpen` while `dispatched_at` plus the settle window is ahead of the clock. Nothing is read or written until then.
2. `ReceiptAuthenticity` runs before any read and fails closed: only `VALID` goes on, and `NOT_CHECKED` can never give `ACHIEVED`. `outcome/receiptsig` verifies the receipt's Ed25519 signature with Execution's public key (DEC-2026-11-01 D4, D6, D7, §8); the reader of `signing_key` is W4.
3. Outcome reads the target itself through the connector: the effect by its idempotency key, then the state of the subject. Each read is on the retry budget; every attempt is a `VERIFICATION_READ`. An incomplete, malformed, refused, inconsistent or unbound read is `UNKNOWN`, never a negative and never a success.
4. The success predicate is evaluated by `internal/predicate`; ACHIEVED needs a true predicate and the key's own effect at the target.
5. `store.RecordVerdict` is one transaction: the database function `outcome_record_verdict` writes the verdict, its RecoveryRequest (every verdict except ACHIEVED) and its watch (PENDING_EXTERNAL); the Record events and the `recovery.requested` outbox event go in beside them. A failed append stores nothing (EC-E16).

## How a write flows

1. Trust issues a grant for one planned step; the orchestrator hands it to Execution through its executor port.
2. `controller.Execute` runs: E1 to E7 read and append `REVALIDATION_*` events; E8 is one SERIALIZABLE transaction in `ledger.Spend` (grant status, kill switch, idempotency record, `grant_spend`, `GRANT_SPENT`, `DISPATCH_ATTEMPTED`); E9 is one call through `bridge.ConnectorDispatcher`, for a capability the served pack binds to a connector (EXE-16); E10 classifies; E11 verifies the receipt's HMAC in the Controller (`completeReceipt`; a failure writes nothing) and then is one transaction in `ledger.Complete` (receipt, idempotency record, `RECEIPT`, outbox `outcome.verify`).
   A conditional write carries the grant's target versions (E9). If the target refuses them (409/412), E10 classifies `REJECTED_STALE_VERSION` and E11 also voids the spent grant in the same transaction as the receipt: the grant moves `SPENT → VOID`, then a RecoveryRequest to Trust, `recovery.requested` and `GRANT_VOIDED{REJECTED_STALE_VERSION}` (payload: `from_status` `SPENT`, `to_status` `VOID`, the receipt) are written after `RECEIPT` (REQ-EXE-004, INV-27, US-19; PERD v1.18 §38.2). Migration `0002` makes the database allow `SPENT → VOID` only when the grant's only receipt is a confirmed refusal. Nothing re-dispatches; `GRANT_SPENT` stays on the Record.
3. Nothing says "succeeded". Outcome's verdict is a separate step, triggered by the `outcome.verify` outbox event.

An escalation writes nothing at any target: it opens a handoff in the Record, and the handoff is worked in Noema's console (A2043, A2309).

## Verdict to lifecycle (REC-14)

One derived table maps each Outcome Verdict to the investigation state it leads to, with no new state: `services/core/orchestrator/verdictlifecycle` (README there). Only ACHIEVED is success (INV-04); UNKNOWN always leads to RECOVERING (INV-07). The tests are the guard.

## Deviations from the specification

- The one deviation listed here, about the case system's conditional create, ended with the case system (A2309, 26 Dec 2026).

Resolved on 27 Oct 2026 (DEC-2026-10-27-record-event-v2 and DEC-2026-10-27-actor-and-payload-hash): the Record events are `record-event.v3` (PERD v1.17 §32.1: tenant-scoped genesis hash, an emitter in `written_by`, a required principal in `actor`, `payload_hash` = SHA-256 of the RFC 8785 form with integers only) and `GRANT_VOIDED.reason` takes any of the nine reasons of PERD §27.1 and REQ-EXE-003. `record-event.v1` and `record-event.v2` (and their reconstruction schemas) are unchanged and no longer written. The SoT §43.6 example `"written_by": "TRUST"` is illustrative; the PERD narrows the field to the 17 service identities, and the next SoT version should change the example.
