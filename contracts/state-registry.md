<!-- Copy of Noemai-org/docs docs/engineering/state-registry.md at docs commit 5b2537f3e36e3bec0e55652e3ca0ae0746b6c800. The docs original wins on any difference. Re-point every copy with: python3 tools/vendor/repoint_docs.py --docs <docs checkout> -->

# State registry

> **Derived, with one normative exception.** This page puts every state, outcome and status value used in [`NOEMA_SOURCE_OF_TRUTH.md`](../NOEMA_SOURCE_OF_TRUTH.md) (the SoT) in one lookup table, with the section that defines it.
>
> - It adds no values, with one exception: §11 holds the governed-write value lists of ruling A870 (Interim, [`DEC-2026-12-05-architect-rulings-a863-a877`](../decisions/DEC-2026-12-05-architect-rulings-a863-a877.md)). The SoT names some of them (INV-32 uses `EFFECT_ABSENT_CONFIRMED`) and is silent on the rest; where it is silent, §11 is the normative home from the day a non-author Founder merges that record, and the SoT takes them in at its next version. Every other value is spelled exactly as in the SoT.
> - If a value set is shown in the SoT only as an example, the **Enumerated?** column says so. Such a set must not be completed by guesswork; the open entry is in [`open-decisions.md`](../open-decisions.md).
> - If this page and the SoT disagree, the SoT wins.
> - **This file is the single normative home of core value lists; CI compares `/contracts` against it (DEC-2026-10-16-money-and-value-lists §2.4).** That applies to the rows marked "Complete (normative)" in §2 and §6 and to the money row in §6. Every other row stays derived.

**The four powers own their own vocabulary.** No power writes another power's states:

- Understanding produces proposals.
- Trust produces decisions.
- Execution produces receipts and never writes `SUCCEEDED`.
- Outcome produces verdicts.

(SoT §13, §43.3, INV-04, AGENT-22.)

## 1. Status tags for claims in the SoT

Defined in SoT §0.2. Every claim in Noema documentation carries its tag exactly as given there.

| Tag | Meaning (SoT §0.2) |
|---|---|
| [CONVICTION] | Settled. Not reopened without new evidence and a version change. |
| [DECISION] | Chosen default. Can change through the open-decisions process in §46. |
| [OPEN] | Not decided. A recommended default is given with a deadline. |
| [HYPOTHESIS] | Something the work exists to test. Not something we already believe is true. |
| [TARGET] | A number we commit to reaching. Not a measured result. |
| [ESTIMATE] | Our own calculation. The method and assumptions are shown next to it. |
| [ILLUSTRATIVE] | An example to make a concept concrete. Not a plan to build it now. |

External facts carry a source marker such as [S4] (Appendix C). The non-canonical marker NON-CANONICAL used in this repository applies only to provisional migration items (OD-P-xx). It is not a SoT status tag.

## 2. Trust: the Decision Maker outcome

| Object · field | Values | Enumerated? | Source | Rules |
|---|---|---|---|---|
| Decision Record · `outcome` | `ALLOW`, `CLARIFY`, `CONFIRM`, `WAIT`, `ESCALATE`, `REJECT`, `UNKNOWN` | Complete (exactly one per decision) | §13.1, §14 (Decision Maker), §18.1, PLAT-FR-05, POC-FR-06 | A Decision Grant is issued **only** on `ALLOW` (§13.2, PLAT-FR-07). Fail-closed: a dependency failure yields `ESCALATE` or `UNKNOWN`, never `ALLOW` (INV-16, PLAT-NFR-03). An unresolved material ambiguity makes anything other than `CLARIFY` or `ESCALATE` unrepresentable (INV-06). |
| Decision Record · `authority` | three layers: `technical`, `policy`, `business`; each result ∈ `PASS`, `FAIL`, `NOT_EVALUATED` | Complete (normative) | §14 (Authority Engine), §43.2, App. A; value list: [DEC-2026-10-16-money-and-value-lists](../decisions/DEC-2026-10-16-money-and-value-lists.md) §2.2 | Closes [OD-P-08](../open-decisions.md#od-p-08). `OVERRIDDEN` was removed: nothing produces it, and nobody can override the business layer. An approver's ACCEPT triggers a fresh evaluation (§43.2a, INV-25). |
| Decision Record · `reason_codes` | **Core codes** (closed enum): `PROHIBITED_CAPABILITY`, `AMBIGUOUS_COUNTERPARTY`, `DECLINED_BY_APPROVER`, `POLICY_VERSION_MISMATCH`, `INSUFFICIENT_EVIDENCE`, `STALE_EVIDENCE`, `INTENT_INVALID`, `UNAUTHENTICATED`, `WRITES_DISABLED`, `OUT_OF_SCOPE`, `NOT_AUTHORIZED`, `NOT_FOUND_OR_NOT_AUTHORIZED`, `PLAN_INVALID`, `NO_PERMITTING_RULE`, `RATE_LIMITED`, `INTERNAL_ERROR`, `MODE_NOT_ENABLED`, `TARGET_FROZEN`, `CLOCK_BREACHED_UNROUTED`, `DISPATCH_BUDGET_EXHAUSTED`, `NO_RUNNABLE_CAPABILITY`, `MISSING_SLOT`, `ROUNDS_EXHAUSTED`, `CAPABILITY_MODE_NOT_SET`, `EVALUATION_FAILED`, `CAPABILITY_NOT_ENABLED`, `SECURITY_SIGNAL`, `NO_AUTHORITY_ROUTE`, `OPERATOR_STOP`, `HOLD_CEILING_FULL`, `HOLD_EVENT_CAP_FULL`. **Pack codes**: `<vertical>.reason.<name>` from the pack's reason catalogue | Complete (normative) | §43.2, §43.2a, US-10; value list: [DEC-2026-10-16-money-and-value-lists](../decisions/DEC-2026-10-16-money-and-value-lists.md) §2.3 | Closes [OD-P-08](../open-decisions.md#od-p-08). Producers are in PERD §23.3. The array may hold both tiers. `packcheck` rejects a pack code outside its namespace or one that reuses a core code. Not reason codes: `NONE` (an empty array means no reason), grant-void reasons, classifications and execution states, which keep their own fields. The last three codes of the original list and the three added by ruling A254 (interim) are [REC] until the founders confirm them. `MISSING_SLOT` is added by ruling A795 (interim, [`DEC-2026-11-29-architect-rulings-a794-a798`](../decisions/DEC-2026-11-29-architect-rulings-a794-a798.md); an additive contract change that needs both founders) and is [REC] on the same terms. `ROUNDS_EXHAUSTED` is added by ruling A814 item 2 ([`DEC-2026-12-01-architect-rulings-a814-a818`](../decisions/DEC-2026-12-01-architect-rulings-a814-a818.md); additive, in `noema` as CON-05) and is [REC] on the same terms. `CAPABILITY_MODE_NOT_SET` is added by ruling A2285 (additive, in `noema` as TRU-21, `enums.v5`): a write refused because the enterprise never set a mode for its capability (REQ-TRU-017). It is not `MODE_NOT_ENABLED`, which is about the deployment mode of a proposal (REQ-TRU-011). `CAPABILITY_NOT_ENABLED` is added by ruling A2410 ([`DEC-2026-12-30-wave-rulings-a2409-a2437`](../decisions/DEC-2026-12-30-wave-rulings-a2409-a2437.md), Interim; additive, in `noema` as TRU-14, `enums.v7`): the reason of the HANDOFF for a capability that is supported but not enabled for the tenant. An unknown capability and a request no rule permits stay REFUSE, and a permanently prohibited capability stays `PROHIBITED_CAPABILITY` (BD-08, INV-05). `SECURITY_SIGNAL` is added by ruling A2411 (same record; additive, `enums.v7`): raised only by deterministic detectors (INV-01); a proven signal is REFUSE and an unresolved one is HOLD. No detector is named yet ([OD-P-424](../open-decisions.md#od-p-424)). Both are [REC] on the same terms as the codes above. The four codes after them are added by rulings R28 to R30 of 2 Jan 2027 (`enums.v8`; additive): `NO_AUTHORITY_ROUTE` (a handoff with no authorised recipient is a REFUSE), `OPERATOR_STOP` (outside the four outcomes), `HOLD_CEILING_FULL` and `HOLD_EVENT_CAP_FULL`. |
| Decision Grant · `single_use` | `true` | Fixed | §43.2 | A grant binds principal, target, intent hash, one capability, parameter hash, evidence-set hash, `plan_hash` and `plan_step`, `target_versions`, policy and pack versions, expiry and nonce. Any mismatch voids it (INV-03, INV-17). A new policy version voids every unspent grant governed by an earlier version (INV-26). |
| Decision Record · `evidence_freshness[].limit_set_by` | `SOURCE`, `TRUST_PROFILE`, `PROFILE_OVERRIDE` | Complete | §43.2 | The effective limit is the stricter of the source's `freshness_sla_seconds` and the trust profile's `max_evidence_age_seconds`, measured from `read_at` (§15.1, §43.5, INV-23). |
| Policy rule template · `evaluation_time` | `AT_DECISION` (default), `AT_ADMISSION` | Complete | §15.3 | Set by the policy author; Trust never infers it and never decides that one version is stricter than another (INV-09). |
| Confirmation request · `approver_requirement` | `SELF`, `ROLE:<role>`, `MAKER_CHECKER` | Complete | §43.2a | A `CONFIRM` never authorises anything by itself (INV-25). |
| Confirmation event response | `ACCEPT`, `DECLINE` | Complete | §43.2a | `ACCEPT` leads to a fresh Trust evaluation; a grant follows only if the binding hash still matches and the result is `ALLOW`. `DECLINE` closes the decision as `REJECT` with `DECLINED_BY_APPROVER`. |
| Delegation · `actor_kind` | `HUMAN`, `SERVICE`, `AGENT` | Complete (normative) | OD-P-151 (A828.3) | Optional member in the Record payloads of a decision, a grant, a confirmation and a kill switch event, on `decision-record`, `decision-grant`, `confirmation-event` and the sealed `principal` of the Intent Object. Absent means unspecified and is never read as `HUMAN`. Nothing sets it before Mode 2 (POC-FR-16). **Provisional until both Founders approve the contract pass (CON-09).** |
| Delegation · `assurance` | `UNSPECIFIED`, `SESSION`, `STEP_UP` | Complete (normative) | OD-P-151 (A828.1) | Optional member on the same carriers; a closed enum, not an object. Set only by the approval-evidence verification of N2 (TRU-15). **Provisional until both Founders approve the contract pass (CON-09).** |
| Confirmation request · terminal state on expiry | `EXPIRED` | Single value | §43.2a | No grant can be issued from an expired request. |

Legacy note: the READY / WAITING / BLOCKED / CLARIFICATION_REQUIRED trust state machine in the archive is **superseded** by this table.

## 3. Evidence: FactStatus

| Object · field | Values | Enumerated? | Source | Rules |
|---|---|---|---|---|
| Evidence item · `fact_status` | `KNOWN`, `INFERRED`, `AMBIGUOUS`, `UNAVAILABLE`, `STALE`, `CONTRADICTORY`, `UNKNOWN`, `UNAUTHORIZED` | Complete | §14 (State Reconciliation), §43.5, App. A | A missing record is `UNAVAILABLE` or `UNKNOWN`, never a negative fact (INV-19). User-facing text states a fact as certain only when it is `KNOWN` (INV-13, AGENT-17). Both `read_at` and `effective_at` are always kept (§43.5). |
| Evidence item · `authority_class` | e.g. `AUTHORITATIVE_FOR:case.status` | Example only | §43.5 | Declared per evidence source in the pack (§15.5 item 5). |

## 4. Execution: the Receipt

| Object · field | Values | Enumerated? | Source | Rules |
|---|---|---|---|---|
| Execution Receipt · `execution_state` | `DISPATCHED`, `ACKNOWLEDGED`, `OUTCOME_UNKNOWN`, `REJECTED_BY_TARGET`, `REJECTED_STALE_VERSION`, `FAILED_TERMINAL` | Complete | §43.3 | Execution never writes `SUCCEEDED`; that word belongs to Outcome (§43.3). `REJECTED_STALE_VERSION` voids the grant, returns the case to Trust and is never retried automatically (INV-27). Timeout or silence is `OUTCOME_UNKNOWN` (INV-07, AGENT-07). A write is retried only under a new grant (AGENT-08, INV-15). |
| Transaction · derived state `classification` | `SUCCESS_CONFIRMED`, `REJECTED_CONFIRMED`, `ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED`, `FINALITY_PENDING`, `COMPENSATION_PENDING`, `COMPENSATION_CONFIRMED`, `POSSIBLE_DUPLICATE`, `PARTIAL`, `EXECUTION_OUTCOME_UNKNOWN`, `CONTRADICTORY_STATE`, `EVENT_ORDER_UNCERTAIN`, `INSUFFICIENT_EVIDENCE` | Complete | PERD v1.18 state table (§35.5); [OD-P-10](../open-decisions.md#od-p-10) | Four names renamed by A1067 ([`DEC-2026-12-09-horizontal-neutrality`](../decisions/DEC-2026-12-09-horizontal-neutrality.md); `enums.v3`; PERD §22.3); Record events already stored keep the old values and stay readable. A closed list of its own (A272). It is not an Execution Receipt state: `EXECUTION_OUTCOME_UNKNOWN` is a classification and `OUTCOME_UNKNOWN` is a receipt state, and neither is accepted where the other is expected (contract tests of CON-06). |
| Execution Receipt · `transport_result` | e.g. `TIMEOUT` | Example only | §43.3 | No value set is defined. Do not infer one. |
| Execution Receipt · `attempt` | integer | n/a | §35.5, §43.3 | A retry increments `attempt` and keeps the logical idempotency key. A new logical resolution epoch gives a new key (§35.5). |
| Capability descriptor · `retry_safety` | `NATIVE_IDEMPOTENT`, `QUERYABLE_BY_KEY`, `NONE` | Complete | §43.8 | `NONE` is never retried automatically; an uncertain result is escalated (INV-24). No duplicate effect is promised except where the target lets Noema prove it (§13.1). |
| Capability descriptor · `concurrency_control` | `CONDITIONAL_WRITE`, `NONE` | Complete | §43.8 | With `CONDITIONAL_WRITE`, every write passes the grant's version tokens; a mismatch aborts the write (INV-27). |
| Capability descriptor · `consequence_profile` dimensions (financial, customer, regulatory, access, operational) | `NONE`, `LOW`, `HIGH` | Complete | §43.8 | `risk_class` may never be lower than the risk implied by the profile. |
| Capability descriptor · `consequence_profile.irreversibility` | `REVERSIBLE`, `COMPENSABLE`, `IRREVERSIBLE` | Complete | §43.8 | A capability without a complete consequence profile cannot be registered (AGENT-06). |

## 5. Outcome: the Verdict

| Object · field | Values | Enumerated? | Source | Rules |
|---|---|---|---|---|
| Outcome Verdict · `verdict` | `ACHIEVED`, `NOT_ACHIEVED`, `PARTIALLY_ACHIEVED`, `PENDING_EXTERNAL`, `UNKNOWN`, `COMPENSATED` | Complete | §43.4, App. A | Only Outcome marks `ACHIEVED`, from evidence it read itself after the settle window (INV-04). Anything except `ACHIEVED` creates a `RecoveryRequest` to **Trust**, never straight back to Execution (§13.2, §43.4, INV-15). "Done" may be said to a person only on `ACHIEVED` (§18.4 rule 6). |
| Outcome Verdict · `watch` | `watch_id`, `next_check_at`, `deadline_at`, `triggers` | Fields | §43.4 | Present only on `PENDING_EXTERNAL`; stored durably. At the deadline the verdict becomes `UNKNOWN` and a RecoveryRequest goes to Trust (INV-28). Changes are reported by `outcome.updated` (§43.4a). |
| Outcome definition · `intermediate_states`, `terminal_states` | pack data, e.g. `CASE_SUBMITTED`; `ACHIEVED`, `NOT_ACHIEVED` | Pack-defined | §15.3 | Defined per outcome definition in the Outcome Taxonomy. Never in core. |

## 6. Understanding: the Intent Object

| Object · field | Values | Enumerated? | Source | Rules |
|---|---|---|---|---|
| Intent Object · `status` | `EXTRACTED`, `VALIDATED`, `REJECTED_AT_GATE` | Complete (normative) | §43.1; value list: [DEC-2026-10-16-money-and-value-lists](../decisions/DEC-2026-10-16-money-and-value-lists.md) §2.1 | Closes [OD-P-06](../open-decisions.md#od-p-06). Lifecycle: `EXTRACTED` → `VALIDATED` or `REJECTED_AT_GATE`, set once at the gate and never changed afterwards; only `VALIDATED` crosses into Trust. `SUPERSEDED` was removed: the Intent Object is immutable once admitted (§43.1), so supersession is derived from the `supersedes` link, and Trust T1 rejects a non-latest version with `INTENT_INVALID`. |
| Currency amount · any money field | an integer count of the currency's minor unit, `0 ≤ amount ≤ 9007199254740991`, with an ISO 4217 `currency`; exponent from `contracts/currencies.json` | Complete (normative) | §43.1; [DEC-2026-10-16-money-and-value-lists](../decisions/DEC-2026-10-16-money-and-value-lists.md) §1 (M1 to M4) | No `minor_units` flag. `Quantity` keeps `value` and `unit`; every other money field is `<name>_minor`. No floating point at any layer (JSON Schema `integer`, digit-only wire literals, Go `int64`, Python `StrictInt`, Postgres `BIGINT` with a range check). Direction is a separate field, never a sign. |
| Intent Object · slot `status` | e.g. `UNRESOLVED` | Example only | §43.1 | Not enumerated. |
| Intent Object · `ambiguity_flags` | e.g. `COUNTERPARTY_MULTIPLE_MATCH` | Example only | §43.1 | Every material ambiguity is flagged (PLAT-FR-02). |
| Intent Object · `source.mode` | e.g. `MODE_1` | Example only | §43.1 | The modes are Mode 1 and Mode 2 (§16). The POC builds Mode 1 only (POC-FR-16). |

## 7. Classifications the engine must never collapse (POC)

From SoT §35.5, [CONVICTION]. These are classifications of a situation, each with required behaviour. They are not the same thing as the field values above.

| Classification | When | Required behaviour |
|---|---|---|
| `EXECUTION_OUTCOME_UNKNOWN` | Ledger debit posted, switch timed out, destination unconfirmed | Verify through approved reads; never assume success or failure; never retry blindly. |
| `COMPENSATION_CONFIRMED` | Original debit and its reversal both confirmed | Explain the verified reversal; start no further action. |
| `CONTRADICTORY_STATE` | Ledger debit, switch says failed, destination shows a credit | Freeze consequential writes on the target (INV-20); gather evidence; escalate. |
| `OUTCOME_UNKNOWN` | A case write may have committed but the response was lost | Query by the stable idempotency key; never create a duplicate case. |
| `STALE_EVIDENCE` | Evidence older than its effective freshness limit (the stricter of the source's and the trust profile's) | Refresh or send to review; no consequential action on stale evidence. |
| `AMBIGUOUS_ENTITY` | Two or more transactions match | Targeted clarification; never guess. |
| `POLICY_STALE` | Policy changed after planning | Grant voided (INV-26); re-evaluate under the version in force, honouring AT_ADMISSION rules; the Record shows both versions (INV-09). |
| `POSTCONDITION_UNVERIFIED` | A write returned success but the postcondition is absent | Do not report success; recover or escalate. |
| `EVENT_ORDER_UNCERTAIN` | Late or out-of-order event, until reconciled | Keep event time and ingestion time; recompute deterministically. |

Do not confuse `OUTCOME_UNKNOWN` with `EXECUTION_OUTCOME_UNKNOWN`: see [OD-P-10](../open-decisions.md#od-p-10).

## 8. Recovery types

From SoT §35.5. "Compensation is not rollback." These five are kept distinct and never confused:

1. retrying a read;
2. verifying an uncertain write;
3. retrying the same idempotent logical write under a new grant;
4. compensating with a new, separately authorised action;
5. escalating because compensation is unsafe.

The POC implements no monetary compensation. All recovery goes back through Trust (§13.2).

## 9. Synthetic environment domain lifecycles (POC only, fintech)

From SoT §35.5, taken from the Tushe specification ([OD-P-03](../open-decisions.md#od-p-03)). These are **states of the synthetic enterprise's records**. They are not Noema core states. They belong to the fintech pack and the synthetic adapters, never to `/core` (INV-14, AGENT-04).

| Lifecycle | States |
|---|---|
| Transaction | CREATED, INITIATED, SUBMITTED, PROCESSING, SUCCESSFUL, FAILED, REJECTED, TIMED_OUT, EXECUTION_OUTCOME_UNKNOWN, DUPLICATE, PARTIAL |
| Settlement | NOT_REQUIRED, PENDING, SETTLED, FAILED, REVERSED, UNKNOWN |
| Beneficiary credit | NOT_APPLICABLE, PENDING, CREDITED, NOT_CREDITED, UNKNOWN |
| Case | NOT_OPEN, OPEN, INVESTIGATING, AWAITING_EXTERNAL_RESPONSE, ACTION_REQUIRED, ESCALATED, RESOLVED, CLOSED |
| Dispute | NONE, OPEN, UNDER_REVIEW, UPHELD, REJECTED, RESOLVED |

Every transition carries provenance, timestamp, correlation ID, actor or source, policy version where relevant, and supporting evidence (§35.5). The Tushe specification (§5, STM-01 to STM-03, in [`../poc/tushe/`](../poc/tushe/README.md)) requires Tushe to document the legal transitions and invariants; that documentation is a Tushe deliverable and is not yet in this repository.

## 10. Classes and levels

| Set | Values | Enumerated? | Source | Notes |
|---|---|---|---|---|
| Capability risk class (POC registry) | `R0` read, `R0` internal, `R1` append-only write, `R2` non-monetary write, `R3` regulatory write, `PROHIBITED` | Used in the POC registry. No canonical ladder. | §34.3 | `R3` is used for `LOG_COMPLAINT_REFERENCE` since v1.2 and in an [ILLUSTRATIVE] telecom row (§15.4). Ownership: [OD-P-09](../open-decisions.md#od-p-09). `PROHIBITED` capabilities always reject and have no adapter (§34.2, INV-05). |
| Finding severity | `S0`, `S1`, `S2`, `S3` | Complete | §38.3 | Zero S0 anywhere; zero S1 in the release suite. |
| Data sensitivity | e.g. `S3_financial_pii`, data class `S4` | Examples only | §15.3, §15.4 | Not the severity classes: [OD-P-10](../open-decisions.md#od-p-10). |
| Deployment mode | Mode 1, Mode 2 | Complete | §16 | Mode 2 is built in Phase 4 (§16, §41). |
| Benchmark families | B1–B8 | Complete | §20.2 | |

## 11. Governed writes: effect states, finality, slot states and Record event types (ruling A870, Interim)

Registered by the Steward on the Architect's ruling A870, so that C2 can write `enums.v2` and `record-event.v4` from one list (CON-10). These are **complete, normative** lists from the day the record that holds A870 merges (DEC-2026-10-16-money-and-value-lists §2.4). The values carry no amount, window or threshold; those are pack data (AGENT-16).

| Set | Values | Enumerated? | Source | Notes |
|---|---|---|---|---|
| Effect state (Outcome and evidence reading of an anchor) | `EFFECT_CONFIRMED`, `EFFECT_ABSENT_CONFIRMED`, `EFFECT_PENDING`, `EFFECT_UNKNOWN`, `CORRECTION_CONFIRMED`, `CORRECTION_PENDING`, `CONTRADICTORY`, `ORDER_UNCERTAIN`, `INSUFFICIENT_EVIDENCE` | Complete (normative) | A870; SoT INV-32, INV-37 | Nine values. `ORDER_UNCERTAIN` and `INSUFFICIENT_EVIDENCE` are effect states here; they are not the transaction classification `EVENT_ORDER_UNCERTAIN` (§9) and not the reason code `INSUFFICIENT_EVIDENCE` (§2), although the spelling matches the latter. A consumer reads the set it is given, never by string. |
| Finality (a source's declaration) | `IRREVOCABLE`, `REVOCABLE_WITHIN`, `UNDECLARED` | Complete (normative) | A870; SoT INV-32 | `UNDECLARED` is a state, not a default: an undeclared finality means ESCALATE (plan annex §8, FINALITY). The window of `REVOCABLE_WITHIN` is pack data. |
| Slot state (the effect slot) | `RESERVED`, `DISPATCHED`, `APPLIED`, `UNKNOWN`, `RELEASED` | Complete (normative) | A870; A851 | One slot per `(tenant_id, slot_key, slot_epoch)`. `UNKNOWN` is the state of a write whose outcome is not known (INV-07). |
| Record event types (governed writes) | `EFFECT_SLOT_RESERVED`, `EFFECT_SLOT_DISPATCHED`, `EFFECT_SLOT_APPLIED`, `EFFECT_SLOT_UNKNOWN`, `EFFECT_SLOT_RELEASED`, `APPROVAL_PACKET_ISSUED`, `APPROVAL_GRANTED`, `APPROVAL_EXPIRED`, `EXPOSURE_RESERVED`, `EXPOSURE_RELEASED`, `POST_REMEDY_WATCH_OPENED`, `POST_REMEDY_WATCH_CLOSED`, `INCIDENT_OPENED`, `CONNECTOR_QUALIFIED`, `EXPOSURE_RECORDED`, `WORK_ORDER_ISSUED` | Complete for these sixteen (normative) | A870, A879; PERD v1.34 §32.2 | One writer each for the exposure events (A879): `EXPOSURE_RESERVED` when the meter takes room (in the spend transaction), `EXPOSURE_RELEASED` when the finality window closes, `EXPOSURE_RECORDED` on a late success (the realised exposure, in the incident). `WORK_ORDER_ISSUED` is kept for tier C. `record-event.v4` carries all four. The payload of each event is not decided here. |
| Gate names added by CON-10 part 2 (A871) | `ONE_REMEDY_PER_EFFECT` (INV-31), `NO_CORRECTION_WITHOUT_FINALITY` (INV-32), `EARNED_AUTONOMY_BY_TIER` (INV-34), `AUTHORITATIVE_ABSENCE` (INV-37), `INDEPENDENT_VERIFICATION` (INV-38) | Complete (normative) | A871 | Written by C2 in CON-10 part 2. BO builds against these names now. |
