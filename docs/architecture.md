# Architecture, as built

Date: 2026-12-29 · Status: current for the write path and the verdict · Scope: how `services/core` makes a governed write on the ledger target and proves it.

This file describes what was built. It never defines architecture, requirements or contracts: the SoT, the PERD and `contracts/` do. Where the build differs from them, the difference is in "Deviations" with a pointer.

## Map: module, requirements, source

| Module (`services/core/`) | What it does | Requirements | Source |
|---|---|---|---|
| `migrations/`, `platform/db` | Forward-only SQL migrations, per-power roles, immutability triggers; `db.Migrate`, `db.OpenAsRole` | REQ-DATA-001, REQ-AUD-001 | PERD §38, §32.4 |
| `record/chain` | Append `record-event.v3` events to the per-tenant hash chain inside the caller's transaction; `Verify` | REQ-AUD-001 | PERD v1.17 §32.1, §32.4; SoT §43.6 |
| `record/outage`, `platform/signoutage`, `cmd/core/compose_signing_outage.go` | What a signing outage refused (table `signing_outage`, migration 0237), and the one `SIGNING_OUTAGE_RECOVERED` summary event after recovery. The port is `platform/signoutage`; the tracker is composed for each tenant on its own `orchestrator_rw` login, with a call timeout from configuration and no default, and is off until both settings are given | REQ-AUD-001, REQ-SEC-001, REQ-SEC-004 | SoT §47.4; A2133, A2401 |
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
| `platform/db` (tenant isolation) | Database-enforced tenant isolation: row security forced on the 36 non-registry tenant tables, keyed on `session_user`; proof in `platform/db` `tenant_*_test.go` (PLT-11) | REQ-SEC-004, REQ-DATA-001 | status/PLT-11.md |
| `platform/principalid` | The one principal id format (TRU-RELEASE-2); deviation: none | REQ-TRU-017, REQ-SEC-004 | A761; status/TRU-RELEASE-2.md |
| `platform/signer` | The one signing interface (interface only; imports nothing). `trust/grants/confirmation_request.go` signs the confirmation request; `execution/signing` `SignWith` is the one signing path, with ownership by identity; `tools/lint` rule `signing-ring-load` | REQ-SEC-005 | SoT §47.4; status/SEC-21.md |
| `trust/grants/trustkey`, `trust/custody`, `platform/sigverify/keydir`, `platform/sigverify/sigtest`, `trust/grants/granttest` | File backend of Trust's Ed25519 seeds (only `trust` imports it); custody opens the keys, publishes the public halves and probes the round trip; the public key directory and its append-only archive; `sigtest` and `granttest` are synthetic keys for tests only (lint `signer-test-import`) | REQ-SEC-005, REQ-SEC-009, REQ-EXE-001, REQ-AUD-006, AGENT-25 | SoT §47.4; INV-29, INV-03; status/SEC-20.md |
| `edge/session` (Authenticator seam), `edge/authtest` | The Authenticator seam of the edge and its conformance suite; `authtest` is a test helper that no production package imports | REQ-SEC-001, REQ-API-004 | SoT §47; INV-12, INV-16; `docs/security/authenticator-contract.md`; status/SEC-22.md |
| `trust/modes`, `trust/modes/modestore`, `orchestrator/portadapters/modegate`, `execution/controller` E6b | The mode data model of a capability and its enforcement in Trust and in Execution; deviation: none | REQ-TRU-017 | SoT §39; status/TRU-21.md |
| `trust/operator`, `orchestrator/portadapters/modesource`, `cmd/modeinit`, the mode route in `cmd/ops/opslistener` | The operator role (`trust/operator`), the sources of a capability's mode, `cmd/modeinit` and the mode route of the ops listener; deviation: none | REQ-TRU-017, REQ-SEC-001 | SoT §39; status/TRU-22.md |
| `orchestrator/portadapters/standing` | The real, synthetic and routed standing sources, the start-up refusal and the operator's suspension; deviation: none | REQ-TRU-017, REQ-SEC-004 | SoT §39; A1787; status/TRU-24.md |
| `trust/confirm` (`initiators.go`, `standing.go`, `refusal.go`) | The initiators, the standing check and the refusal of `trust/confirm` | REQ-TRU-017 (a), (b), (d) | SoT §39, §43.2a; status/TRU-23.md |
| `record/anchorstatus`, `cmd/record-anchor`, migration `0199_record_verification_result.sql` | The typed read of the last anchoring and its verification, and the command that runs the anchoring, verifies against the anchors and prints the status | REQ-AUD-007 | status/REC-07.md |
| `record/anchorcorrect`, `record/anchor/correction.go`, `record/verify/corrections.go`, `execution/signing` `AnchorCorrectionTag` | The operator's correction of an anchor | REQ-AUD-007 | status/REC-07-correction.md |
| `execution/controller/recover_loop.go`, `cmd/core/compose_execrecovery.go` | The caller of the Execution sweeper: `Recover` runs on an interval and a timeout that settings give (`NOEMA_EXECUTION_RECOVER_INTERVAL_MS`, `NOEMA_EXECUTION_RECOVER_TIMEOUT_MS`, both required, no default) | REQ-EXE-006, REQ-OPS-003, REQ-RCV-002 | PERD §27.1; INV-07; EC-E09; status/EXE-02-recover-caller.md |
| `outcome/store/receipt_refusal.go`, `cmd/core/wire_outcome_alarms.go`, migration `0102_outcome_receipt_refusal.sql` | The stored refusal of a receipt that Outcome would not trust, and the alarm over it; the table `outcome_receipt_refusal` is insert-only, with forced row security, for `outcome_rw` alone | REQ-SEC-005, REQ-AUD-006, REQ-OBS-001 | SoT §13.1, §38.3, §49; AGENT-21; status/OBS-06b.md |
| `platform/metrics`, `platform/alerting`, `platform/telemetry/corrcheck` | The metric registry; the must-be-zero list with generated rules and the Record bridge; the correlation checker | REQ-OBS-001, REQ-OBS-002, REQ-AUD-002, REQ-AUD-004, REQ-AUD-005 | SoT §38.3, §43.11, §48, §49; PERD §44.1; status/OBS-04.md |
| `cmd/core/obs_metrics.go`, `obs_listener.go`, `obs_observe.go`, `platform/metrics/nosource.go`, `platform/alerting/sources.{go,json}`, `record/chain` `Appender.Observe` | The metrics wiring: stage decorators, the mutual-TLS metrics listener, the Record observer; a counter with no source reads NO SOURCE; the append timing hook | REQ-OBS-001, REQ-OBS-002 | SoT §38.3, §48, §49; status/OBS-06.md |
| `cmd/core/readiness_dependencies.go`, `tools/contracts/v1_compat.py`, `contracts/v1-public-surface.json`, `docs/api/v1-compatibility.md`, `docs/deployment-portability.md` | The readiness probes; the pin of the v1 public surface and its check; the compatibility and portability notes | REQ-NFR-002, REQ-API-001; INV-16, INV-30 | PLAT-NFR-17; status/OBS-05.md |
| `platform/connectorsdk`, `platform/connectorsdk/conformance`, `adapters/conformance_e2e`, `docs/connectors/guide.md` | The connector SDK; the conformance suite; the test-only harnesses of the suite; the connector guide | REQ-CAP-007, REQ-EXE-010, REQ-CAP-003, REQ-TST-012, REQ-OPS-006 | SoT §39; INV-34; status/CON-13.md |
| `benchmark/measure` | Claim wording, the curve, business metrics, the evidence-panel data, gate coverage, label audit, evidence gates, autonomy and voice | REQ-TST-013, REQ-UI-003, REQ-VOI-003, REQ-VOI-005, REQ-SEC-004 | SoT §38.2 to §38.4, §38.6, §38.8, §39; POC-FR-17; status/BEN-40.md, status/BEN-41.md |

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

## Security as built

The security documents describe the system as built; they define no requirement. One row each (SEC-23).

| Document | What it is | Requirements | Source |
|---|---|---|---|
| `docs/security/threat-model.md` | The threat model | REQ-SEC-007 | SoT §47 |
| `docs/security/data-flow.md` | The data flows and who reaches what | REQ-SEC-002 | SoT §35.6, §47.1 |
| `docs/security/threat-to-test-map.md` | Which test covers which threat | REQ-SEC-007 | |
| `docs/security/security-overview.md` | The overview | | |
| `docs/security/soc2-evidence-collection.md` | A starting inventory of where evidence for each control family sits; it claims nothing | | |

## Deviations from the specification

- The one deviation listed here, about the case system's conditional create, ended with the case system (A2309, 26 Dec 2026).

Resolved on 27 Oct 2026 (DEC-2026-10-27-record-event-v2 and DEC-2026-10-27-actor-and-payload-hash): the Record events are `record-event.v3` (PERD v1.17 §32.1: tenant-scoped genesis hash, an emitter in `written_by`, a required principal in `actor`, `payload_hash` = SHA-256 of the RFC 8785 form with integers only) and `GRANT_VOIDED.reason` takes any of the nine reasons of PERD §27.1 and REQ-EXE-003. `record-event.v1` and `record-event.v2` (and their reconstruction schemas) are unchanged and no longer written. The SoT §43.6 example `"written_by": "TRUST"` is illustrative; the PERD narrows the field to the 17 service identities, and the next SoT version should change the example.
