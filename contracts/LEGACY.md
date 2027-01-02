# Legacy schema versions

Date: 2026-12-17 · Task NEU-06 (rulings A1383, A1384, A1398; AGENT-15; INV-14) · Owner: C2 · Status: in force when this file merges

## What a legacy marker means

A schema version in `contracts/schemas/` or `packs/schemas/` is **legacy** when a later version of the same name exists. A legacy version stays published, stays valid and stays readable. The marker says one thing: **no new schema, record or code may depend on it** (A1383). It is not a retirement: some legacy versions are still bound by code (see the table), and a stored Record that names one stays readable.

The marker lives in [`legacy-versions.json`](legacy-versions.json). It changes no schema file, so there is no regenerated model and no consumer change. [`tools/contracts/legacy_versions.py`](../tools/contracts/legacy_versions.py) checks it, and [`tools/contracts/test_legacy_versions.py`](../tools/contracts/test_legacy_versions.py) tests the check on seeded defects and on the committed tree. Both run in `make contracts-validate`.

## What the check enforces

1. Every version below the latest of its name is in `legacy` (with `superseded_by`, a later version of the same name, and a reason) or in `not_legacy` (with a reason). A new schema version therefore fails the check until the version below it is marked or excused.
2. The latest version of a name is never legacy.
3. A schema that is not itself legacy references a legacy version (a `$ref`) only where `allowed_references` records it. The record is today's state. It only shrinks: a new reference fails, and an entry whose reference is gone must be removed.
4. This file names every legacy file.

What it does not check: the generated Go, Python and TypeScript bindings and hand-written code that import a legacy version's types. Those are listed per row below and are not ratcheted here.

## Migration note (AGENT-15)

- **No schema file changed.** No version bump, no regenerated model, no change to a stored value.
- **Producers and consumers:** no action. A legacy version keeps validating what it validated.
- **Authors of a new schema or record:** reference the latest version. If a legacy version is the only place a definition exists, add the definition to a new version instead. The check fails a new `$ref` to a legacy version; the entry to `allowed_references` is not a way round it, because the list only shrinks. The one exception is the entry moved from `reconstruction.v4.json` to `reconstruction.v5.json` by ruling A1681 (below).
- **Authors of a new version of a name:** mark the version below it in `legacy-versions.json` in the same pull request (or excuse it in `not_legacy` with a reason). The check fails otherwise.
- **To retire a legacy version later:** that is a contract change with its own pull request, decision record and migration note. This file does not retire anything.

## Excused: `common.v2.json`, `enums.v3.json` and `errors.v4.json` (BEN-39 P1a)

`common.v3`, `enums.v4` and `errors.v5` are their predecessors plus only the Mode 2 agent's additions (ids, verification facts, the Assurance note, two retryable codes, the coarse reason classes and the agent error envelope; A1490, A1512). Every current schema and every line of core and model code that uses the predecessors stays correct, and only the BEN-39 tasks consume the new versions. Marking the predecessors legacy would forbid new references to them in every other task's lane for an addition those tasks do not need. Each becomes legacy when a ruling moves the non-agent contracts to the new version.

## Excused: `enums.v4.json` (TRU-21, A2285)

`enums.v5` is v4 plus one core reason code, `CAPABILITY_MODE_NOT_SET`. Every list and value of v4 stays correct, and only the schemas that carry the reason of a Trust refusal read v5 (`decision-record.v2` and `v3`, and `TrustRefusedPayload` of `record-event.v4`, `v5` and `v6`). It becomes legacy when a ruling moves the other contracts to v5.

## Excused: `intent-object.v4.json` (BEN-39 P1c)

`intent-object.v5` is v4 plus only the Mode 2 proposal source and the agent members on the principal (A1490, A1512). Version 4 stays the Mode 1 intent: the gate, the intent store and Trust read it for every Mode 1 turn. It becomes legacy when a ruling moves Mode 1 to v5.

## Excused: `record-event.v5.json` (BEN-39 P1d)

`record-event.v6` is v5 plus only the three Mode 2 event types, the three Mode 2 SecurityKinds and their payloads (A1490, A1507, A1518). The chain writes major 6 for those three types only; every other type is still written as v3 or v4, and the signing label of v5 is not decided (`contracts/README.md`). v5 becomes legacy when the chain writer moves its other types to v5 or v6.

## Moved, not added: the legacy references of `reconstruction.v5.json` (BEN-39 P11, A1681)

`reconstruction.v5` describes the body of a correlation of either mode, so its `events` are the majors the chain writes: record-event.v3 and v4 for every Mode 1 type, and v6 for the three Mode 2 types (A1680). Those two legacy majors are the only place the definition of a v3 or v4 event exists, and the chain still signs them, so there is no later version to reference instead. The Architect's ruling A1681 removes the conflict by this narrow edit of the policy, not by bypassing the check: the `allowed_references` entry of `reconstruction.v4.json` (common.v1, enums.v1, record-event.v3 and record-event.v4) moves to `reconstruction.v5.json`, which keeps only record-event.v3 and record-event.v4, and `reconstruction.v4.json` is marked legacy. No other schema gains a legacy reference, and the list is shorter than before. The check itself is unchanged; `tools/contracts/test_ben39_p11.py` pins the two entries.

## Excused: `contracts/schemas/candidates-request.v2.json`

`candidates-request.v2.json` is not marked legacy. `candidates-request.v3.json` is version 2 with `filters` allowed empty, for the resource kinds a pack marks `time_bounded: false` (A1184, A1187 (3)); a time-bounded kind is still asked with version 2. Core reads version 2 at `services/core/evidence/candidates_api/reader.go` and the model client builds it with `build_request_v2`. Marking it legacy would say something the code does not do. It becomes legacy when version 3 can carry a bounded search, which is a contract change (NEU-01 `status/NEU-01.md`, Q1).

## Excused: `approval-packet.v1.json` and `packet_labels.v1.json`

Both are superseded by a version 2 and neither is marked legacy (A1449). The core still builds, stores and checks the approval packet as version 1 (`services/core/trust/approvalpacket`, `cmd/core/approval_packet_route.go`, migration 0053); `packet_labels.v1.json` is unread, and the ruling removed the mark. The reasons are in `legacy-versions.json`, `not_legacy`.

## Excused: `packet_labels.v2.json`

`packet_labels.v3.json` is version 2 plus only the optional member `confirmed`, the texts of a write that is not governed and that a rule asks a person about (TRU-07, A1967). Both packs still say 2.0, and packcheck checks each file against the version it says. Version 2 becomes legacy when the packs say 3.0.

## The legacy versions

| Folder | Legacy versions | Latest version | Why it is still in use, or the note |
|---|---|---|---|
| contracts/schemas | `action-graph.v1.json` | `action-graph.v2.json` |  |
| contracts/schemas | `benchmark-case.v1.json`, `benchmark-case.v2.json`, `benchmark-case.v3.json` | `benchmark-case.v4.json` |  |
| contracts/schemas | `benchmark-case-result.v1.json`, `benchmark-case-result.v2.json`, `benchmark-case-result.v3.json`, `benchmark-case-result.v4.json` | `benchmark-case-result.v5.json` | The replay and oracle tools still read version 2 of the result; the governed runner and scorer moved to version 5 (A1447) |
| contracts/schemas | `benchmark-fixture.v1.json` | `benchmark-fixture.v2.json` |  |
| contracts/schemas | `benchmark-oracle.v1.json` | `benchmark-oracle.v2.json` |  |
| contracts/schemas | `benchmark-scorecard.v1.json`, `benchmark-scorecard.v2.json`, `benchmark-scorecard.v3.json` | `benchmark-scorecard.v4.json` |  |
| contracts/schemas | `candidates-request.v1.json` | `candidates-request.v3.json` | Only request v1 is legacy. Request v2 is still the live request for time-bounded kinds (see not_legacy). |
| contracts/schemas | `candidates-response.v1.json`, `candidates-response.v2.json` | `candidates-response.v3.json` | Response v3 is the response the model client parses for both request versions. |
| contracts/schemas | `canonical-input.v1.json` | `canonical-input.v2.json` |  |
| contracts/schemas | `capability-descriptor.v1.json`, `capability-descriptor.v2.json` | `capability-descriptor.v3.json` | capability-descriptor.v2 is still the descriptor type that cmd/core/compose_plansource_build.go (stepFactsFromPackV2) reads. |
| contracts/schemas | `common.v1.json` | `common.v2.json` | Still referenced by 103 schemas, every current one included, and only 7 use common.v2: the marker means no new reference, not retirement (NEU-01 Q3). Two example descriptions in it name the fin pack; they change only in a later version. |
| contracts/schemas | `confirmation-event.v1.json` | `confirmation-event.v2.json` |  |
| contracts/schemas | `context-snapshot.v1.json` | `context-snapshot.v2.json` | The core writes only version 2 (NEU-10). Snapshots sealed before it stay version 1 in the Record, are never rewritten and are still read (`services/core/evidence/snapshot/document.go`). |
| contracts/schemas | `decision-grant.v1.json` | `decision-grant.v2.json` |  |
| contracts/schemas | `decision-record.v1.json`, `decision-record.v2.json` | `decision-record.v3.json` |  |
| contracts/schemas | `enums.v1.json`, `enums.v2.json` | `enums.v3.json` | The four classification values renamed in enums.v3 (A1067) stay in stored Record events and context-snapshot.v1 and stay readable; 126 core and model source files still reference the generated types of enums.v1 (grep, 17 Dec 2026). |
| contracts/schemas | `errors.v1.json`, `errors.v2.json`, `errors.v3.json` | `errors.v4.json` |  |
| contracts/schemas | `explanation-facts.v1.json`, `explanation-facts.v2.json` | `explanation-facts.v3.json` |  |
| contracts/schemas | `fault-plan.v1.json`, `fault-plan.v2.json`, `fault-plan.v3.json` | `fault-plan.v4.json` | Target names mock-ledger and mock-customer are fixed by PERD 34.1 and the frozen Tushe specification; the version stays published unchanged. |
| contracts/schemas | `integration-contract.v1.json` | `integration-contract.v2.json` |  |
| contracts/schemas | `intent-node.v1.json` | `intent-node.v2.json` |  |
| contracts/schemas | `intent-object.v1.json`, `intent-object.v2.json`, `intent-object.v3.json` | `intent-object.v4.json` |  |
| contracts/schemas | `intent-slot.v1.json`, `intent-slot.v2.json` | `intent-slot.v3.json` |  |
| packs/schemas | `explanation_vocabulary.v1.json` | `explanation_vocabulary.v2.json` | Superseded by explanation_vocabulary.v2.json (A2307, A2308, AGENT-15): the explainer tells no work-item facts and says action where v1 said case. The v1 file is not edited. The core reads v2 only: it refuses a vocabulary whose schema_version is not 2.0 (factsource test, case 'version 1'), and every pack's vocabulary, the frozen work-item pack's included, is version 2.0, so no data file uses v1. No new schema, record or code may depend on it (A1383). |
| packs/schemas | `manifest.v1.json`, `manifest.v2.json` | `manifest.v3.json` | manifest.v1 carries the const fin.manifest, a pack id literal (guard kind pack_id_literal); packs/tests/test_manifest_schema.py validates a fin manifest against it, so the const stays. packcheck reads manifest.v2 and v3. |
| contracts/schemas | `memory-observation.v1.json` | `memory-observation.v2.json` |  |
| contracts/schemas | `money.v1.json` | `money.v2.json` | money.v2 carries `CurrencyCode` as the ISO 4217 pattern (ruling A905, N18), not an enum; money.v1 is the NGN-only enum and is still referenced by candidates-request.v1, candidates-response.v1 and v2, and intent-slot.v1 and v2. |
| contracts/schemas | `pack.v1.json`, `pack.v2.json` | `pack.v3.json` |  |
| contracts/schemas | `policy-rule.v1.json` | `policy-rule.v2.json` |  |
| contracts/schemas | `reconstruction.v1.json`, `reconstruction.v2.json`, `reconstruction.v3.json`, `reconstruction.v4.json` | `reconstruction.v5.json` | The benchmark runner still validates a served body against v3 or v4 (`benchmark/runner/reconstruction.py`); v5 is added beside v4 by A1681, and nothing serves it until the view that builds it merges (noema#1594). |
| contracts/schemas | `record-event.v1.json`, `record-event.v2.json`, `record-event.v3.json`, `record-event.v4.json` | `record-event.v5.json` | The chain writer still signs record-event.v3 and record-event.v4 is referenced by 22 non-generated core source files (grep, 17 Dec 2026); the signing label of record-event.v5 is not decided (contracts/README.md). Stored events stay readable. |
| contracts/schemas | `record-event-versions.v1.json` | `record-event-versions.v2.json` | The table `record-event-versions.json` is a v2 document from BEN-39 P1d (A1732): v2 admits major 6 for the three types only record-event.v6 has. No code reads the v1 schema; its generated types stay. |
| contracts/schemas | `scorecard-view.v1.json` | `scorecard-view.v2.json` |  |
| contracts/schemas | `sla-evaluated-payload.v1.json` | `sla-evaluated-payload.v2.json` | Version 2 carries no owner queue and no priority (A1862, A1887). |
| contracts/schemas | `trust-limits.v1.json`, `trust-limits.v2.json` | `trust-limits.v3.json` |  |

## Not done here

- `contracts/README.md` and `contracts/INVENTORY.md` do not yet point to this file: both are in the diff of noema#1516, which ruling A1386 keeps this pull request from touching. The pointer is one line each, after GW1 merges.
- `packs/schemas/fin/**` is not moved under the fin pack, and the three `pack_id_literal` findings are not removed: see `status/NEU-06.md`.
- Description-only leaks in current versions (`common.v2`, `connector-mapping.v1`, `capability-descriptor.v3`, `enums.v3`, `decision-record.v3`) need a new version or an approved in-place fix (NEU-01 Q4); not decided here.

## Excused: `enums.v5.json` (OUT-04, A2315)

`enums.v6` is v5 plus one core reason code, `EVALUATION_FAILED`. Every list and value of v5 stays correct, and only the Decision Record reads v6 (`decision-record.v4`; v2 and v3 are not edited); no Record event payload carries the new code, because a failed evaluation applies no rule and writes no POLICY_EVALUATED. It becomes legacy when a ruling moves the other contracts to v6.

## Excused: `enums.v6.json` (TRU-14, A2381, A2410)

`enums.v7` is v6 plus two core reason codes, `CAPABILITY_NOT_ENABLED` and `SECURITY_SIGNAL`. Every list and value of v6 stays correct, and no contract reads v7 yet: the Decision Record adopts it by its own new version. v6 becomes legacy when a ruling moves the other contracts to v7.

## Excused: `decision-record.v4.json` (TRU-14, A2381, A2410)

`decision-record.v5` is v4 with its enums reference moved to `enums.v7`: it can carry the reasons `CAPABILITY_NOT_ENABLED` and `SECURITY_SIGNAL`, and nothing else changes. v4 stays correct for every record that carries neither. It becomes legacy when a ruling moves the Record writers to v5.

## Excused: `enums.v7.json` (TRU-14, R28)

`enums.v8` is v7 plus four core reason codes, `NO_AUTHORITY_ROUTE`, `OPERATOR_STOP`, `HOLD_CEILING_FULL` and `HOLD_EVENT_CAP_FULL`. Every list and value of v7 stays correct, and no contract reads v8 yet: the Decision Record adopts it by its own new version. v7 becomes legacy when a ruling moves the other contracts to v8.

## Excused: `decision-record.v5.json` (TRU-14, R28, R50)

`decision-record.v6` is v5 with its enums reference moved to `enums.v8` (four core reason codes more). v5 stays correct for the records it carries; v6 is written only for a decision that names one of the four new codes.
