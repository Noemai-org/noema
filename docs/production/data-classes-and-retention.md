# Data classes and retention

Date: 2026-12-22 · Status: DRAFT for the Founder (and for counsel where a row says so) · Task: GOV-41 (P11) · Builds on: GOV-25, DATA-01, REQ-DATA-003, SoT OD-08

All data in the POC is SYNTHETIC. This document defines no new rule. It collects what the SoT, the PERD and the repository already say about what Noema stores and for how long, and it leaves a marked blank wherever the Founder must choose a value. A retention period that is not in the SoT, the PERD or the repository is not written here.

## 1. The rules that already exist

- **SoT OD-08 (decided 17 Oct 2026, DEC-2026-10-17-open-decisions-closure):** minimal by default; raw audio is discarded after transcription unless a documented dispute needs it (consent, purpose, expiry and restricted access recorded); identifiers are masked before any model-provider call; synthetic data only until a partner-specific schedule exists. **No universal retention period is set.**
- **SoT §50.1:** principal-scoped reads, data minimisation, masking on every surface, tenant isolation of data, policy, packs, keys and records, configurable retention per tenant, pack and region, and no customer data used to train models without a written agreement and consent.
- **REQ-DATA-003 (PERD §38.3, P1):** apply the retention column of PERD §38.2 as the POC default, on synthetic data only. Real-data retention is OD-08, decided before the first design-partner data conversation. No stored object may contain a full account number.
- **GOV-25 (plan task, Backlog):** a partner data schedule and provider due diligence, approved with counsel's review, before any partner data enters any system. The schedule covers: data classes, purpose, region, access, retention, deletion, sub-processors and incident owner.

## 2. What Noema stores, by class

The class names below are this document's grouping of the PERD §38.2 entity table. The SoT does not define a data-class taxonomy; the sensitivity label of a field (for example `S3_financial_pii`) is pack data (`DataSensitivity` in `contracts/schemas/enums.v3.json`, whose description says the SoT gives examples only). This document does not define one.

"POC default" is the retention column of PERD §38.2, which applies to synthetic data only. "Real data" is blank on purpose.

| Class | Tables (PERD §38.2) | Why it is kept | POC default (synthetic only) | Real data | Deletion that exists today |
|---|---|---|---|---|---|
| Customer input | `canonical_input` | Reproduce what was understood | 90 d; raw text redacted after 30 d | `[FOUNDER VALUE]` | None built (DATA-01 is Backlog) |
| Session and request dedupe | `session`, `inbound_request` | Authenticate; make requests idempotent | 30 d each | `[FOUNDER VALUE]` | None built |
| Understanding and evidence | `intent_object`, `candidate_set`, `clarification`, `evidence_item`, `evidence_payload`, `context_snapshot`, `reconciliation_result`, `contradiction_freeze` | Explain and replay a decision | Life of environment | `[FOUNDER VALUE]` | None built |
| Authorisation and execution | `decision_record`, `confirmation_request`, `confirmation_event`, `plan`, `decision_grant`, `grant_spend`, `idempotency_record`, `execution_receipt` | Prove who authorised what; single use | Permanent (POC environment) | `[FOUNDER VALUE]` | None; insert-only by design |
| Outcome | `outcome_verdict`, `outcome_watch`, `recovery_request` | Prove the result | Permanent | `[FOUNDER VALUE]` | None; insert-only by design |
| The Record | `record_event`, `record_chain_head` | Hash-chained, append-only proof of every step | Permanent | `[FOUNDER VALUE]`, see section 4 | None; the role that writes has no UPDATE or DELETE (SoT §43 line "The Record is append-only") |
| Explanation | `explanation` | What the customer was told | Text 90 d; claims permanent | `[FOUNDER VALUE]` | None built |
| Outbound events | `outbox_event`, `callback_subscription`, `callback_delivery` | At-least-once delivery to the enterprise's listener | Outbox 30 d after dispatch; deliveries 90 d; subscription life of environment | `[FOUNDER VALUE]` | None built. The outbox migration notes that DATA-01's job will need DELETE (`services/core/migrations/0031_outbox_lifecycle.sql`, line 12) |
| Operations | `ops_alert`, `memory_observation` | Operator queue; operational memory | Life of environment; permanent | `[FOUNDER VALUE]` | None built |
| Policy, pack, tenant, keys | `policy_version`, `pack_version`, `tenant`, `principal_ref`, `signing_key` | Versioned configuration and identity | Permanent or life of environment | `[FOUNDER VALUE]` | None built |
| Raw audio | none in the core | Voice input | The core retains none: the input gateway refuses a non-null `voice.audio_ref` (`services/core/inputgateway/gateway.go`, line 402, "no audio is retained") | `[FOUNDER VALUE]`; no customer audio flow exists | See section 3 (bench host only) |
| Logs and traces | outside Postgres | Diagnosis | Not defined in the SoT, the PERD or the repository | `[FOUNDER VALUE]` | Not defined |
| Benchmark store | separate database | Evaluation | Synthetic only; never reachable from the runtime | Not applicable | Not applicable |
| Copies at a provider | outside Noema | Model and speech calls | Set by each provider's terms | See `model-provider-data-terms.md` | Not under Noema's control |

## 3. What is built today (checked on `main` at `f60475688`, 22 Dec 2026)

- **No retention or deletion job exists in `services/core`.** `grep` finds no `DELETE FROM` in non-test Go code and no purge code. DATA-01 is Backlog in `tasks.csv`. The 30 d, 90 d and "raw text redacted after 30 d" rows above are therefore a specification, not a behaviour.
- **I found no database scanner for full account numbers** (the REQ-DATA-003 test "PII scanner on benchmark databases"). I did not search beyond `grep` for the obvious names. Treat the acceptance criterion as not evidenced.
- **Masking exists.** `services/model/noema_model/platform/masking.py` masks a digit run longer than the pack's `masking-limits.v1` value to its last four digits, and the contract admits one value only. The core has `services/core/platform/masking`. Masking is a control on what leaves, not a retention control.
- **Raw audio, bench host only.** `deploy/compose/audio-store/` holds host scripts: a private directory (mode 0700), a daily purge by file age, and a per-speaker removal that writes a count-only log. Its two settings have no default (AGENT-16). The plan's value is 90 days from analysis and 7 days for a withdrawn recording (`deploy/compose/audio-store/README.md`). The scripts are not installed on any host that the repository records. `services/model/noema_model/voice/retention.py` only reports what is due; it deletes nothing.
- **The Intron integrator account's retention is zero days** (A379, DEC-2026-11-19-founder-intron-data-terms-a377-a379). That is the Founder's setting, stated by the Founder, not verified by Noema.

## 4. Open questions (Founder, with counsel)

1. **Real-data retention for every row above.** Write the value and its basis per tenant, pack and region (SoT §50.1).
2. **Erasure against an immutable Record.** The Record is append-only and hash-chained, so deleting a stored event breaks the chain. No document in the SoT, the PERD or the plan says how a deletion right and the chain fit together. The Record holds masked fields and only descriptor-declared payload fields (PERD §38.3), which narrows the problem and does not close it. This needs a Founder decision before any real data is stored. I did not invent an answer.
3. **Region.** Which region holds each class, per customer (GOV-25). The first production shape in the build report v5.3, P14, is a dedicated single-tenant deployment in a customer-approved region; no region is chosen in the repository.
4. **Log and trace retention.** Not defined anywhere I read.
5. **Legal hold and dispute holds.** OD-08 allows raw audio to be kept for a documented dispute; no similar rule exists for other classes.
6. **Who owns incident notice** (GOV-25 field "incident owner"), and the notice period: `[FOUNDER VALUE]`.

## 5. How to use this

A junior engineer building DATA-01 starts from section 2: one deletion job per row that has a period, with a test that proves the row is gone and the Record still verifies. A Founder fills the blank cells, and counsel reads the document before it goes to a partner. The partner-facing schedule (GOV-25) is a copy of section 2 with every blank filled and agreed in writing; none exists today.

## Sources

SoT §46 OD-08, §50.1, §50.4 (retention, deletion, export, residency listed as readiness work); PERD §38.1 to §38.3; plan task rows GOV-25 and DATA-01 in `docs/poc/execution/tasks.csv` (docs repository); `docs/decisions/DEC-2026-11-19-founder-intron-data-terms-a377-a379.md` (docs repository); the files named in the table.
