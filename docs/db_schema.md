# Database schema, as built

Date: 2026-12-29 · Status: current for the 98 migrations on `main` (0001 to 0229) · Scope: the tables of the core database and their columns.

This file describes what was built. It never defines the schema: `services/core/migrations/` does, and PERD §38 specifies it. It lists tables and columns only. Constraints, indexes, row-security policies, functions, grants and triggers are in the migration files and in the ledger of `services/core/migrations/README.md`.

How it was made: read from the `CREATE TABLE` and `ALTER TABLE ... ADD COLUMN | DROP COLUMN | RENAME COLUMN` statements of the migration files in file-name order, by a one-off script that is not committed (a new tool needs approval, AGENT-14). A column that was renamed keeps the number of the migration that added it. A table or column that a migration creates inside a function body or by dynamic SQL is not listed. When a migration changes a table, add its columns here in the same pull request.

Every table below has a `tenant_id` column except `emitter_registry` and `signing_key`.

### `admitted_intent`

Created in `0026`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0026 | NOT NULL |
| `intent_id` | `text` | 0026 | NOT NULL |
| `version` | `integer` | 0026 | NOT NULL |
| `supersedes` | `text` | 0026 |  |
| `prev_version` | `integer` | 0026 |  |
| `intent_node` | `text` | 0026 | NOT NULL |
| `intent_hash` | `text` | 0026 | NOT NULL |
| `correlation_id` | `text` | 0026 | NOT NULL |
| `json` | `jsonb` | 0026 | NOT NULL |
| `created_at` | `timestamptz` | 0026 | NOT NULL |
| `logical_resolution_epoch` | `integer` | 0033 | NOT NULL |
| `subject_ref` | `text` | 0037 |  |

### `approval_packet`

Created in `0053`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0053 | NOT NULL |
| `confirmation_request_id` | `text` | 0053 | NOT NULL |
| `packet_hash` | `text` | 0053 | NOT NULL |
| `packet_json` | `text` | 0053 | NOT NULL |
| `recorded_at` | `timestamptz` | 0053 | NOT NULL |

### `capability_mode_config`

Created in `0200`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0200 | NOT NULL |
| `capability_id` | `text` | 0200 | NOT NULL |
| `segment` | `text` | 0200 | NOT NULL |
| `config_version` | `bigint` | 0200 | NOT NULL |
| `read_enabled` | `boolean` | 0200 | NOT NULL |
| `write_mode` | `text` | 0200 | NOT NULL |
| `not_before` | `timestamptz` | 0200 |  |
| `not_after` | `timestamptz` | 0200 |  |
| `changed_by` | `text` | 0200 | NOT NULL |
| `changed_at` | `timestamptz` | 0200 | NOT NULL |

### `confirmation_answer`

Created in `0032`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0032 | NOT NULL |
| `confirmation_event_id` | `text` | 0032 | NOT NULL |
| `confirmation_request_id` | `text` | 0032 | NOT NULL |
| `response` | `text` | 0032 | NOT NULL |
| `approver_id` | `text` | 0032 | NOT NULL |
| `approver_roles` | `text[]` | 0032 | NOT NULL |
| `answered_at` | `timestamptz` | 0032 | NOT NULL |
| `recorded_at` | `timestamptz` | 0032 | NOT NULL |
| `packet_hash` | `text` | 0053 |  |
| `approval_jti` | `text` | 0213 |  |

### `confirmation_expiry`

Created in `0032`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0032 | NOT NULL |
| `confirmation_request_id` | `text` | 0032 | NOT NULL |
| `observed_at` | `timestamptz` | 0032 | NOT NULL |
| `recorded_at` | `timestamptz` | 0032 | NOT NULL |

### `confirmation_refusal_noted`

Created in `0215`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0215 | NOT NULL |
| `confirmation_request_id` | `text` | 0215 | NOT NULL |
| `principal_id` | `text` | 0215 | NOT NULL |
| `noted_at` | `timestamptz` | 0215 | NOT NULL |

### `confirmation_request`

Created in `0032`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0032 | NOT NULL |
| `confirmation_request_id` | `text` | 0032 | NOT NULL |
| `correlation_id` | `text` | 0032 | NOT NULL |
| `intent_id` | `text` | 0032 | NOT NULL |
| `intent_version` | `integer` | 0032 | NOT NULL |
| `principal_id` | `text` | 0032 | NOT NULL |
| `intent_hash` | `text` | 0032 | NOT NULL |
| `capability_id` | `text` | 0032 | NOT NULL |
| `target_ref` | `text` | 0032 | NOT NULL |
| `params_hash` | `text` | 0032 | NOT NULL |
| `evidence_set_hash` | `text` | 0032 | NOT NULL |
| `plan_hash` | `text` | 0032 | NOT NULL |
| `policy_version` | `text` | 0032 | NOT NULL |
| `binding_hash` | `text` | 0032 | NOT NULL |
| `requirement` | `text` | 0032 | NOT NULL |
| `requester_id` | `text` | 0032 | NOT NULL |
| `requested_at` | `timestamptz` | 0032 | NOT NULL |
| `expires_at` | `timestamptz` | 0032 | NOT NULL |
| `supersedes_request_id` | `text` | 0032 |  |
| `recorded_at` | `timestamptz` | 0032 | NOT NULL |
| `approval_packet_hash` | `text` | 0071 |  |
| `signature` | `text` | 0229 |  |
| `sig_key_id` | `text` | 0229 |  |

### `confirmation_resolution`

Created in `0028`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0028 | NOT NULL |
| `confirmation_event_id` | `text` | 0028 | NOT NULL |
| `confirmation_request_id` | `text` | 0028 | NOT NULL |
| `binding_hash` | `text` | 0028 | NOT NULL |
| `accepted_at` | `timestamptz` | 0028 | NOT NULL |
| `expires_at` | `timestamptz` | 0028 | NOT NULL |
| `recorded_at` | `timestamptz` | 0028 | NOT NULL |

### `confirmation_spend`

Created in `0028`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0028 | NOT NULL |
| `confirmation_event_id` | `text` | 0028 | NOT NULL |
| `decision_id` | `text` | 0028 | NOT NULL |
| `plan_hash` | `text` | 0028 | NOT NULL |
| `binding_hash` | `text` | 0028 | NOT NULL |
| `spent_at` | `timestamptz` | 0028 | NOT NULL |

### `connector_qualification`

Created in `0050`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0050 | NOT NULL |
| `connector_id` | `text` | 0050 | NOT NULL |
| `command` | `text` | 0050 | NOT NULL |
| `tier` | `text` | 0050 | NOT NULL |
| `qualified_at` | `timestamptz` | 0050 | NOT NULL |
| `valid_until` | `timestamptz` | 0050 | NOT NULL |
| `record` | `bytea` | 0050 | NOT NULL |
| `record_sha256` | `text` | 0050 | NOT NULL |
| `created_at` | `timestamptz` | 0050 | NOT NULL |

### `context_snapshot`

Created in `0020`.

| Column | Type | Added in | |
|---|---|---|---|
| `snapshot_id` | `text` | 0020 | NOT NULL |
| `tenant_id` | `text` | 0020 | NOT NULL |
| `correlation_id` | `text` | 0020 | NOT NULL |
| `evidence_ids` | `text[]` | 0020 | NOT NULL |
| `reconciliation_id` | `text` | 0020 | NOT NULL |
| `reconciliation_classification` | `text` | 0020 | NOT NULL |
| `evidence_set_hash` | `text` | 0020 | NOT NULL |
| `sealed_at` | `timestamptz` | 0020 | NOT NULL |

### `decision_grant`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `grant_id` | `text` | 0001 | NOT NULL |
| `tenant_id` | `text` | 0001 | NOT NULL |
| `decision_id` | `text` | 0001 | NOT NULL |
| `nonce` | `text` | 0001 | NOT NULL |
| `json` | `jsonb` | 0001 | NOT NULL |
| `status` | `text` | 0001 | NOT NULL |
| `policy_id` | `text` | 0001 | NOT NULL |
| `policy_version` | `text` | 0001 | NOT NULL |
| `expires_at` | `timestamptz` | 0001 | NOT NULL |
| `sig_key_id` | `text` | 0001 | NOT NULL |
| `sig_value` | `text` | 0001 | NOT NULL |
| `created_at` | `timestamptz` | 0001 | NOT NULL |

### `decision_plan_inputs`

Created in `0058`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0058 | NOT NULL |
| `decision_id` | `text` | 0058 | NOT NULL |
| `capabilities` | `jsonb` | 0058 | NOT NULL |
| `policy_params` | `jsonb` | 0058 | NOT NULL |
| `facts` | `jsonb` | 0058 | NOT NULL |
| `sla_phase` | `text` | 0058 | NOT NULL |
| `recorded_at` | `timestamptz` | 0058 | NOT NULL |

### `decision_record`

Created in `0012`.

| Column | Type | Added in | |
|---|---|---|---|
| `decision_id` | `text` | 0012 | NOT NULL |
| `tenant_id` | `text` | 0012 | NOT NULL |
| `json` | `jsonb` | 0012 | NOT NULL |
| `outcome` | `text` | 0012 | NOT NULL |
| `disposition_decision_id` | `text` | 0012 |  |
| `disposition_outcome` | `text` | 0012 | NOT NULL |
| `intent_hash` | `text` | 0012 | NOT NULL |
| `policy_versions_json` | `jsonb` | 0012 | NOT NULL |
| `sig_key_id` | `text` | 0012 | NOT NULL |
| `sig_value` | `text` | 0012 | NOT NULL |
| `created_at` | `timestamptz` | 0012 | NOT NULL |
| `confirmation_request_id` | `text` | 0034 |  |
| `turn_id` | `text` | 0040 |  |
| `principal_id` | `text` | 0040 |  |

### `effect_slot`

Created in `0049`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0049 | NOT NULL |
| `slot_key` | `text` | 0049 | NOT NULL |
| `slot_epoch` | `integer` | 0049 | NOT NULL |
| `capability_id` | `text` | 0049 | NOT NULL |
| `logical_key` | `text` | 0049 | NOT NULL |
| `state` | `text` | 0049 | NOT NULL |
| `last_grant_id` | `text` | 0049 | NOT NULL |
| `holder_decision_id` | `text` | 0049 | NOT NULL |
| `reserved_at` | `timestamptz` | 0049 | NOT NULL |
| `updated_at` | `timestamptz` | 0049 | NOT NULL |
| `released_by_decision_id` | `text` | 0049 |  |
| `released_by_grant_id` | `text` | 0049 |  |
| `release_finding_id` | `text` | 0049 |  |
| `absent_as_of` | `timestamptz` | 0049 |  |
| `settle_finding_id` | `text` | 0059 |  |

### `effect_slot_finding`

Created in `0049`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0049 | NOT NULL |
| `finding_id` | `text` | 0049 | NOT NULL |
| `slot_key` | `text` | 0049 | NOT NULL |
| `slot_epoch` | `integer` | 0049 | NOT NULL |
| `as_of` | `timestamptz` | 0049 | NOT NULL |
| `read_ref` | `text` | 0049 | NOT NULL |
| `recorded_at` | `timestamptz` | 0049 | NOT NULL |
| `effect_state` | `text` | 0059 | NOT NULL |

### `emitter_registry`

Created in `0056`.

| Column | Type | Added in | |
|---|---|---|---|
| `emitter` | `text` | 0056 | NOT NULL |
| `login_power` | `text` | 0056 | NOT NULL |
| `holds_signing_key` | `boolean` | 0056 | NOT NULL |
| `basis` | `text` | 0056 | NOT NULL |
| `registered_at` | `timestamptz` | 0056 | NOT NULL |

### `evidence_item`

Created in `0008`.

| Column | Type | Added in | |
|---|---|---|---|
| `evidence_id` | `text` | 0008 | NOT NULL |
| `tenant_id` | `text` | 0008 | NOT NULL |
| `correlation_id` | `text` | 0008 | NOT NULL |
| `source` | `text` | 0008 | NOT NULL |
| `source_record_id` | `text` | 0008 | NOT NULL |
| `read_by` | `text` | 0008 | NOT NULL |
| `read_at` | `timestamptz` | 0008 | NOT NULL |
| `effective_at` | `timestamptz` | 0008 | NOT NULL |
| `freshness_sla_seconds` | `integer` | 0008 | NOT NULL |
| `authority_class` | `text` | 0008 | NOT NULL |
| `resource_scope` | `text` | 0008 | NOT NULL |
| `principal_scope` | `text` | 0008 | NOT NULL |
| `sensitivity` | `text` | 0008 | NOT NULL |
| `fact_status` | `text` | 0008 | NOT NULL |
| `payload_hash` | `text` | 0008 | NOT NULL |
| `payload_ref` | `text` | 0008 | NOT NULL |
| `created_at` | `timestamptz` | 0008 | NOT NULL |

### `evidence_payload`

Created in `0008`.

| Column | Type | Added in | |
|---|---|---|---|
| `payload_ref` | `text` | 0008 | NOT NULL |
| `tenant_id` | `text` | 0008 | NOT NULL |
| `json` | `jsonb` | 0008 | NOT NULL |
| `raw_hash` | `text` | 0008 | NOT NULL |
| `sensitivity` | `text` | 0008 | NOT NULL |
| `created_at` | `timestamptz` | 0008 | NOT NULL |

### `execution_receipt`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `receipt_id` | `text` | 0001 | NOT NULL |
| `tenant_id` | `text` | 0001 | NOT NULL |
| `grant_id` | `text` | 0001 | NOT NULL |
| `attempt` | `bigint` | 0001 | NOT NULL |
| `idempotency_key` | `text` | 0001 | NOT NULL |
| `logical_action` | `text` | 0001 | NOT NULL |
| `execution_state` | `text` | 0001 | NOT NULL |
| `raw_status` | `text` | 0001 | NOT NULL |
| `external_ack` | `text` | 0001 |  |
| `dispatched_at` | `timestamptz` | 0001 | NOT NULL |
| `json` | `jsonb` | 0001 | NOT NULL |
| `sig_key_id` | `text` | 0001 | NOT NULL |
| `sig_value` | `text` | 0001 | NOT NULL |
| `created_at` | `timestamptz` | 0001 | NOT NULL |
| `signed_jcs` | `bytea` | 0013 | NOT NULL |

### `exposure_entry`

Created in `0052`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0052 | NOT NULL |
| `decision_id` | `text` | 0052 | NOT NULL |
| `currency` | `text` | 0052 | NOT NULL |
| `magnitude` | `bigint` | 0052 | NOT NULL |
| `recorded_at` | `timestamptz` | 0052 | NOT NULL |
| `unit` | `text` | 0063 |  |

### `exposure_envelope`

Created in `0052`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0052 | NOT NULL |
| `currency` | `text` | 0052 | NOT NULL |
| `limit_magnitude` | `bigint` | 0052 | NOT NULL |
| `provisioned_by` | `text` | 0052 | NOT NULL |
| `provisioned_at` | `timestamptz` | 0052 | NOT NULL |
| `unit` | `text` | 0063 |  |

### `exposure_excess`

Created in `0068`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0068 | NOT NULL |
| `incident_id` | `text` | 0068 | NOT NULL |
| `decision_id` | `text` | 0068 | NOT NULL |
| `unit` | `text` | 0068 | NOT NULL |
| `magnitude` | `bigint` | 0068 | NOT NULL |
| `recorded_at` | `timestamptz` | 0068 | NOT NULL |

### `exposure_late_success`

Created in `0052`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0052 | NOT NULL |
| `decision_id` | `text` | 0052 | NOT NULL |
| `recorded_at` | `timestamptz` | 0052 | NOT NULL |
| `incident_id` | `text` | 0068 |  |

### `exposure_release`

Created in `0052`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0052 | NOT NULL |
| `decision_id` | `text` | 0052 | NOT NULL |
| `reason` | `text` | 0052 | NOT NULL |
| `released_at` | `timestamptz` | 0052 | NOT NULL |

### `grant_mode_binding`

Created in `0201`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0201 | NOT NULL |
| `grant_id` | `text` | 0201 | NOT NULL |
| `capability_id` | `text` | 0201 | NOT NULL |
| `segment` | `text` | 0201 | NOT NULL |
| `config_version` | `bigint` | 0201 | NOT NULL |
| `effective_mode` | `text` | 0201 | NOT NULL |
| `bound_at` | `timestamptz` | 0201 | NOT NULL |

### `grant_spend`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `grant_id` | `text` | 0001 | NOT NULL |
| `tenant_id` | `text` | 0001 | NOT NULL |
| `nonce` | `text` | 0001 | NOT NULL |
| `idempotency_key` | `text` | 0001 | NOT NULL |
| `attempt` | `bigint` | 0001 | NOT NULL |
| `spent_at` | `timestamptz` | 0001 | NOT NULL |

### `handoff_opened`

Created in `0205`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0205 | NOT NULL |
| `handoff_ref` | `text` | 0205 | NOT NULL |
| `opened_by` | `text` | 0205 | NOT NULL |
| `opened_at` | `timestamptz` | 0205 | NOT NULL |
| `event_id` | `text` | 0205 | NOT NULL |

### `handoff_setting`

Created in `0206`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0206 | NOT NULL |
| `capability_id` | `text` | 0206 | NOT NULL |
| `config_version` | `bigint` | 0206 | NOT NULL |
| `destination` | `text` | 0206 | NOT NULL |
| `label` | `text` | 0206 | NOT NULL |
| `changed_by` | `text` | 0206 | NOT NULL |
| `changed_at` | `timestamptz` | 0206 | NOT NULL |
| `event_id` | `text` | 0206 | NOT NULL |

### `handoff_verified`

Created in `0207`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0207 | NOT NULL |
| `handoff_ref` | `text` | 0207 | NOT NULL |
| `correlation_id` | `text` | 0207 | NOT NULL |
| `basis` | `text` | 0207 | NOT NULL |
| `verdict_event_id` | `text` | 0207 | NOT NULL |
| `verified_at` | `timestamptz` | 0207 | NOT NULL |

### `idempotency_record`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0001 | NOT NULL |
| `idempotency_key` | `text` | 0001 | NOT NULL |
| `logical_action` | `text` | 0001 | NOT NULL |
| `params_hash` | `text` | 0001 | NOT NULL |
| `attempt` | `bigint` | 0001 | NOT NULL |
| `status` | `text` | 0001 | NOT NULL |
| `external_ref` | `text` | 0001 |  |
| `last_grant_id` | `text` | 0001 | NOT NULL |
| `created_at` | `timestamptz` | 0001 | NOT NULL |
| `updated_at` | `timestamptz` | 0001 | NOT NULL |

### `inbound_event`

Created in `0225`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0225 | NOT NULL |
| `inbound_event_id` | `text` | 0225 | NOT NULL |
| `seq` | `bigint` | 0225 | NOT NULL |
| `source` | `text` | 0225 | NOT NULL |
| `event_id` | `text` | 0225 | NOT NULL |
| `event_type` | `text` | 0225 | NOT NULL |
| `occurred_at` | `timestamptz` | 0225 | NOT NULL |
| `received_at` | `timestamptz` | 0225 | NOT NULL |
| `subject_ref` | `text` | 0225 | NOT NULL |
| `body_hash` | `text` | 0225 | NOT NULL |
| `disposition` | `text` | 0225 |  |
| `settled_at` | `timestamptz` | 0225 |  |

### `incident`

Created in `0064`.

| Column | Type | Added in | |
|---|---|---|---|
| `incident_id` | `text` | 0064 | NOT NULL |
| `tenant_id` | `text` | 0064 | NOT NULL |
| `decision_id` | `text` | 0064 | NOT NULL |
| `slot_key` | `text` | 0064 | NOT NULL |
| `slot_epoch` | `integer` | 0064 | NOT NULL |
| `unit` | `text` | 0064 | NOT NULL |
| `magnitude` | `bigint` | 0064 | NOT NULL |
| `kind` | `text` | 0064 | NOT NULL |
| `state` | `text` | 0064 | NOT NULL |
| `opened_at` | `timestamptz` | 0064 | NOT NULL |
| `opened_event_id` | `text` | 0064 | NOT NULL |

### `investigation`

Created in `0025`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0025 | NOT NULL |
| `investigation_id` | `text` | 0025 | NOT NULL |
| `input_received_ref` | `text` | 0025 | NOT NULL |
| `correlation_id` | `text` | 0025 | NOT NULL |
| `state` | `text` | 0025 | NOT NULL |
| `state_version` | `bigint` | 0025 | NOT NULL |
| `updated_at` | `timestamptz` | 0025 | NOT NULL |
| `principal_ref` | `text` | 0029 | NOT NULL |
| `principal_role` | `text` | 0036 |  |
| `authn_ref` | `text` | 0036 |  |
| `asserted_by` | `text` | 0039 |  |

### `kill_switch_scope`

Created in `0055`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0055 | NOT NULL |
| `scope_kind` | `text` | 0055 | NOT NULL |
| `scope_key` | `text` | 0055 | NOT NULL |
| `engaged` | `boolean` | 0055 | NOT NULL |
| `changed_by` | `text` | 0055 | NOT NULL |
| `changed_at` | `timestamptz` | 0055 | NOT NULL |
| `last_engaged_at` | `timestamptz` | 0073 | NOT NULL |

### `memory_observation`

Created in `0021`.

| Column | Type | Added in | |
|---|---|---|---|
| `memory_id` | `text` | 0021 | NOT NULL |
| `tenant_id` | `text` | 0021 | NOT NULL |
| `kind` | `text` | 0021 | NOT NULL |
| `subject_ref` | `text` | 0021 | NOT NULL |
| `observation` | `jsonb` | 0021 | NOT NULL |
| `source_correlation_id` | `text` | 0021 | NOT NULL |
| `observed_at` | `timestamptz` | 0021 | NOT NULL |
| `recorded_by` | `text` | 0021 | NOT NULL |
| `provenance_ref` | `text` | 0021 | NOT NULL |
| `recorded_at` | `timestamptz` | 0021 | NOT NULL |

### `operator_token_spent`

Created in `0202`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0202 | NOT NULL |
| `token_id` | `text` | 0202 | NOT NULL |
| `spent_by` | `text` | 0202 | NOT NULL |
| `spent_at` | `timestamptz` | 0202 | NOT NULL |

### `outbox_event`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `outbox_id` | `text` | 0001 | NOT NULL |
| `tenant_id` | `text` | 0001 | NOT NULL |
| `topic` | `text` | 0001 | NOT NULL |
| `payload` | `jsonb` | 0001 | NOT NULL |
| `created_at` | `timestamptz` | 0001 | NOT NULL |
| `dispatched_at` | `timestamptz` | 0001 |  |

### `outcome_receipt_refusal`

Created in `0102`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0102 | NOT NULL |
| `receipt_id` | `text` | 0102 | NOT NULL |
| `recorded_at` | `timestamptz` | 0102 | NOT NULL |

### `outcome_verdict`

Created in `0007`.

| Column | Type | Added in | |
|---|---|---|---|
| `verdict_id` | `text` | 0007 | NOT NULL |
| `tenant_id` | `text` | 0007 | NOT NULL |
| `correlation_id` | `text` | 0007 | NOT NULL |
| `receipt_id` | `text` | 0007 | NOT NULL |
| `verification_id` | `text` | 0007 | NOT NULL |
| `outcome_definition` | `text` | 0007 | NOT NULL |
| `verdict` | `text` | 0007 | NOT NULL |
| `reason` | `text` | 0007 | NOT NULL |
| `predicate_result` | `boolean` | 0007 |  |
| `evidence_reads` | `text[]` | 0007 | NOT NULL |
| `verified_at` | `timestamptz` | 0007 | NOT NULL |
| `json` | `jsonb` | 0007 | NOT NULL |
| `sig_key_id` | `text` | 0007 | NOT NULL |
| `sig_value` | `text` | 0007 | NOT NULL |

### `outcome_watch`

Created in `0007`.

| Column | Type | Added in | |
|---|---|---|---|
| `watch_id` | `text` | 0007 | NOT NULL |
| `tenant_id` | `text` | 0007 | NOT NULL |
| `verdict_id` | `text` | 0007 | NOT NULL |
| `next_check_at` | `timestamptz` | 0007 | NOT NULL |
| `deadline_at` | `timestamptz` | 0007 | NOT NULL |
| `triggers` | `text[]` | 0007 | NOT NULL |
| `status` | `text` | 0007 | NOT NULL |
| `created_at` | `timestamptz` | 0007 | NOT NULL |

### `policy_publication`

Created in `0015`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0015 | NOT NULL |
| `policy_id` | `text` | 0015 | NOT NULL |
| `version` | `text` | 0015 | NOT NULL |
| `version_key` | `integer[]` | 0015 | NOT NULL |
| `published_by` | `text` | 0015 | NOT NULL |
| `published_at` | `timestamptz` | 0015 | NOT NULL |
| `document_hash` | `text` | 0035 |  |

### `post_remedy_watch`

Created in `0064`.

| Column | Type | Added in | |
|---|---|---|---|
| `post_remedy_watch_id` | `text` | 0064 | NOT NULL |
| `tenant_id` | `text` | 0064 | NOT NULL |
| `decision_id` | `text` | 0064 | NOT NULL |
| `slot_key` | `text` | 0064 | NOT NULL |
| `slot_epoch` | `integer` | 0064 | NOT NULL |
| `grant_id` | `text` | 0064 | NOT NULL |
| `opens_at` | `timestamptz` | 0064 | NOT NULL |
| `closes_at` | `timestamptz` | 0064 | NOT NULL |
| `state` | `text` | 0064 | NOT NULL |
| `has_incident` | `boolean` | 0064 | NOT NULL |
| `result` | `text` | 0064 |  |
| `closed_at` | `timestamptz` | 0064 |  |
| `incident_id` | `text` | 0064 |  |
| `evidence_hash` | `text` | 0064 |  |
| `opened_event_id` | `text` | 0064 | NOT NULL |
| `closed_event_id` | `text` | 0064 |  |

### `principal_suspension`

Created in `0214`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0214 | NOT NULL |
| `principal_id` | `text` | 0214 | NOT NULL |
| `suspended_by` | `text` | 0214 | NOT NULL |
| `suspended_at` | `timestamptz` | 0214 | NOT NULL |

### `record_chain_head`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0001 | NOT NULL |
| `seq` | `bigint` | 0001 | NOT NULL |
| `hash` | `text` | 0001 | NOT NULL |

### `record_event`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `event_id` | `text` | 0001 | NOT NULL |
| `tenant_id` | `text` | 0001 | NOT NULL |
| `seq` | `bigint` | 0001 | NOT NULL |
| `prev_hash` | `text` | 0001 | NOT NULL |
| `hash` | `text` | 0001 | NOT NULL |
| `written_by` | `text` | 0001 | NOT NULL |
| `event_type` | `text` | 0001 | NOT NULL |
| `object_ref` | `text` | 0001 | NOT NULL |
| `payload_hash` | `text` | 0001 | NOT NULL |
| `correlation_id` | `text` | 0001 | NOT NULL |
| `at` | `timestamptz` | 0001 | NOT NULL |
| `schema_version` | `text` | 0001 | NOT NULL |
| `actor` | `text` | 0001 | NOT NULL |
| `body` | `jsonb` | 0001 | NOT NULL |
| `payload` | `jsonb` | 0001 |  |
| `sig_key_id` | `text` | 0019 | NOT NULL |
| `sig_value` | `text` | 0019 | NOT NULL |
| `signed_jcs` | `bytea` | 0019 | NOT NULL |

### `record_verification_result`

Created in `0199`.

| Column | Type | Added in | |
|---|---|---|---|
| `id` | `bigint` | 0199 | NOT NULL |
| `tenant_id` | `text` | 0199 | NOT NULL |
| `verified_at` | `timestamptz` | 0199 | NOT NULL |
| `chain_outcome` | `text` | 0199 | NOT NULL |
| `events_checked` | `bigint` | 0199 | NOT NULL |
| `anchor_outcome` | `text` | 0199 | NOT NULL |
| `anchors_checked` | `integer` | 0199 | NOT NULL |
| `anchor_findings` | `integer` | 0199 | NOT NULL |
| `newest_anchor_seq` | `bigint` | 0199 |  |
| `newest_anchor_at` | `timestamptz` | 0199 |  |
| `anchor_malformed` | `integer` | 0228 | NOT NULL |

### `recovery_request`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `recovery_request_id` | `text` | 0001 | NOT NULL |
| `tenant_id` | `text` | 0001 | NOT NULL |
| `grant_id` | `text` | 0001 | NOT NULL |
| `reason` | `text` | 0001 | NOT NULL |
| `attempt_count` | `bigint` | 0001 | NOT NULL |
| `status` | `text` | 0001 | NOT NULL |
| `created_at` | `timestamptz` | 0001 | NOT NULL |
| `verdict_id` | `text` | 0007 |  |

### `refusal_limit_setting`

Created in `0226`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0226 | NOT NULL |
| `config_version` | `bigint` | 0226 | NOT NULL |
| `max_refusals` | `integer` | 0226 |  |
| `window_seconds` | `integer` | 0226 |  |
| `set_by` | `text` | 0226 | NOT NULL |
| `set_at` | `timestamptz` | 0226 | NOT NULL |

### `refusal_window`

Created in `0226`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0226 | NOT NULL |
| `principal_id` | `text` | 0226 | NOT NULL |
| `window_start` | `timestamptz` | 0226 | NOT NULL |
| `refused_count` | `bigint` | 0226 | NOT NULL |

### `signing_key`

Created in `0013`.

| Column | Type | Added in | |
|---|---|---|---|
| `key_id` | `text` | 0013 | NOT NULL |
| `identity` | `text` | 0013 | NOT NULL |
| `version` | `integer` | 0013 | NOT NULL |
| `algorithm` | `text` | 0013 | NOT NULL |
| `public_key` | `bytea` | 0013 | NOT NULL |
| `status` | `text` | 0013 | NOT NULL |
| `registered_at` | `timestamptz` | 0013 | NOT NULL |
| `retired_at` | `timestamptz` | 0013 |  |
| `compromised_since` | `timestamptz` | 0013 |  |

### `tenant`

Created in `0001`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0001 | NOT NULL |
| `name` | `text` | 0001 | NOT NULL |
| `kill_switch` | `boolean` | 0001 | NOT NULL |
| `timezone` | `text` | 0001 | NOT NULL |
| `created_at` | `timestamptz` | 0001 | NOT NULL |
| `kill_switch_engaged_at` | `timestamptz` | 0221 | NOT NULL |

### `tenant_class`

Created in `0203`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0203 | NOT NULL |
| `class` | `text` | 0203 | NOT NULL |
| `set_by` | `text` | 0203 | NOT NULL |
| `set_at` | `timestamptz` | 0203 | NOT NULL |

### `tenant_login`

Created in `0004`.

| Column | Type | Added in | |
|---|---|---|---|
| `login_role` | `text` | 0004 | NOT NULL |
| `power` | `text` | 0004 | NOT NULL |
| `tenant_id` | `text` | 0004 | NOT NULL |
| `emitter` | `text` | 0004 |  |

### `tenant_pack_set`

Created in `0054`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0054 | NOT NULL |
| `pack_ref` | `text` | 0054 | NOT NULL |
| `vertical` | `text` | 0054 | NOT NULL |
| `manifest_sha256` | `text` | 0054 | NOT NULL |
| `bound_by` | `text` | 0054 | NOT NULL |
| `bound_at` | `timestamptz` | 0054 | NOT NULL |
| `locale` | `text` | 0065 |  |

### `wait_time`

Created in `0225`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0225 | NOT NULL |
| `investigation_id` | `text` | 0225 | NOT NULL |
| `state_version` | `bigint` | 0225 | NOT NULL |
| `reevaluate_at` | `timestamptz` | 0225 | NOT NULL |

### `wait_trigger`

Created in `0225`.

| Column | Type | Added in | |
|---|---|---|---|
| `tenant_id` | `text` | 0225 | NOT NULL |
| `investigation_id` | `text` | 0225 | NOT NULL |
| `state_version` | `bigint` | 0225 | NOT NULL |
| `cause` | `text` | 0225 | NOT NULL |
| `inbound_event_id` | `text` | 0225 |  |
| `triggered_at` | `timestamptz` | 0225 | NOT NULL |

