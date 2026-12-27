# Security inventory of the schema at migration 0218 (generated)

**27 Dec 2026 (Core Engineer 1, C1), for the Security Reviewer.** As-built, not authority: the SoT, the PERD and the rulings decide. SYNTHETIC test database only. This file is the data behind [`schema-security-audit-0218.md`](schema-security-audit-0218.md); read that first.

## Pin
- Repository `noema`, `main` at commit `591cd4875f0d63cf95887cb25cd25c29397fad9c`.
- Migrations: 88 files in `services/core/migrations/`, highest `0218_handoff_one_index.sql`. Digest (SHA-256 of the lines `<sha256>  <file>` in file-name order, listed in section 9): `64b998f12e05def716cc522291d511415fa7016270ff73086009816d3b651d7d`.
- Method: every migration applied, in order, by the repository's own non-superuser harness (`exposureNonSuperMigrated`: a login that is a member of `noema_migrator` and nothing more), on PostgreSQL 16 with the group roles the harness creates from `deploy/compose/postgres/init.sh`. The catalogs were then read as the cluster superuser. The queries are in Appendix A of the audit. Test-created tenant logins are left out.
- Owners: an object created by the migration login shows as `migration login`; in a deployment that role is `noema_migration_login`.

## 1. Roles
| Role | Login | Superuser | Bypass RLS | Create role / db |
|---|---|---|---|---|
| `evidence_rw` | no | no | no | no |
| `evidence_verify` | yes | no | no | no |
| `execution_rw` | no | no | no | no |
| `noema_migrator` | no | no | no | no |
| `orchestrator_rw` | no | no | no | no |
| `outcome_rw` | no | no | no | no |
| `record_append` | no | no | no | no |
| `record_emitter` | no | no | no | no |
| `record_read` | no | no | no | no |
| `record_verify` | no | no | no | no |
| `trust_rw` | no | no | no | no |

Memberships among them: `noema_migrator` is a member of `record_append` with admin option. The harness (`testpg`) creates `evidence_verify` as a login and the other roles as `NOLOGIN` groups; `init.sh` also creates `noema_migration_login`, `noema_core`, `temporal` and `noema_verify`, which the harness does not (audit section 6).

### Schemas
| Schema | Owner | ACL |
|---|---|---|
| `noema_sig` | `noema_migrator` | `{noema_migrator=UC/noema_migrator}` |
| `public` | `pg_database_owner` | `{pg_database_owner=UC/pg_database_owner,=U/pg_database_owner,record_append=U/pg_database_owner,noema_migrator=C/pg_database_owner,trust_rw=U/pg_database_owner,execution_rw=U/pg_database_owner,outcome_rw=U/pg_database_owner,evidence_rw=U/pg_database_owner,orchestrator_rw=U/pg_database_owner,record_read=U/pg_database_owner,record_emitter=U/pg_database_owner,record_verify=U/pg_database_owner,evidence_verify=U/pg_database_owner}` |

## 2. Tables, views and sequences in `public`
`TID` = has a `tenant_id` column. `RLS`/`FORCE` = row security enabled / forced. Kind: r table, v view, S sequence.
| Object | Kind | Owner | TID | RLS | FORCE | Policies | Test files naming it |
|---|---|---|---|---|---|---|---|
| `admitted_intent` | r | migration login | y | y | y | 2 | 25 |
| `approval_packet` | r | migration login | y | y | y | 2 | 9 |
| `capability_mode_config` | r | migration login | y | y | y | 4 | 14 |
| `confirmation_answer` | r | migration login | y | y | y | 2 | 18 |
| `confirmation_expiry` | r | migration login | y | y | y | 2 | 4 |
| `confirmation_refusal_noted` | r | migration login | y | y | y | 2 | 6 |
| `confirmation_request` | r | migration login | y | y | y | 2 | 25 |
| `confirmation_resolution` | r | migration login | y | y | y | 2 | 6 |
| `confirmation_spend` | r | migration login | y | y | y | 2 | 10 |
| `connector_qualification` | r | migration login | y | y | y | 3 | 4 |
| `context_snapshot` | r | migration login | y | y | y | 2 | 19 |
| `decision_grant` | r | migration login | y | y | y | 5 | 83 |
| `decision_plan_inputs` | r | migration login | y | y | y | 3 | 10 |
| `decision_record` | r | migration login | y | y | y | 5 | 68 |
| `effect_slot` | r | migration login | y | y | y | 4 | 14 |
| `effect_slot_finding` | r | migration login | y | y | y | 3 | 11 |
| `emitter_registry` | r | noema_migrator | - | - | - | 0 | 4 |
| `evidence_item` | r | migration login | y | y | y | 3 | 22 |
| `evidence_payload` | r | migration login | y | y | y | 1 | 18 |
| `execution_receipt` | r | noema_migrator | y | y | y | 1 | 30 |
| `exposure_entry` | r | migration login | y | y | y | 3 | 15 |
| `exposure_envelope` | r | migration login | y | - | - | 0 | 7 |
| `exposure_excess` | r | migration login | y | y | y | 3 | 8 |
| `exposure_late_success` | r | migration login | y | y | y | 3 | 10 |
| `exposure_release` | r | migration login | y | y | y | 3 | 18 |
| `grant_mode_binding` | r | migration login | y | y | y | 2 | 7 |
| `grant_spend` | r | migration login | y | y | y | 1 | 56 |
| `handoff_decision` | v | record_append | y | - | - | 0 | 0 |
| `handoff_item` | v | record_append | y | - | - | 0 | 1 |
| `handoff_opened` | r | migration login | y | y | y | 3 | 9 |
| `handoff_setting` | r | migration login | y | y | y | 4 | 11 |
| `handoff_verified` | r | migration login | y | y | y | 3 | 7 |
| `idempotency_record` | r | migration login | y | y | y | 1 | 17 |
| `incident` | r | migration login | y | y | y | 2 | 27 |
| `investigation` | r | migration login | y | y | y | 2 | 101 |
| `kill_switch_scope` | r | migration login | y | y | y | 5 | 9 |
| `memory_observation` | r | noema_migrator | y | y | y | 1 | 3 |
| `operator_token_spent` | r | migration login | y | y | y | 2 | 5 |
| `outbox_event` | r | migration login | y | y | y | 1 | 22 |
| `outcome_receipt_refusal` | r | migration login | y | y | y | 1 | 3 |
| `outcome_verdict` | r | migration login | y | y | y | 1 | 21 |
| `outcome_watch` | r | migration login | y | y | y | 1 | 4 |
| `policy_publication` | r | migration login | y | y | y | 3 | 18 |
| `post_remedy_watch` | r | migration login | y | y | y | 3 | 12 |
| `principal_suspension` | r | migration login | y | y | y | 3 | 5 |
| `record_chain_head` | r | noema_migrator | y | y | y | 2 | 21 |
| `record_event` | r | noema_migrator | y | y | y | 2 | 137 |
| `record_verification_result` | r | migration login | y | y | y | 3 | 6 |
| `record_verification_result_id_seq` | S | migration login | - | - | - | 0 | 0 |
| `recovery_request` | r | migration login | y | y | y | 1 | 15 |
| `schema_migration` | r | migration login | - | - | - | 0 | 7 |
| `signing_key` | r | noema_migrator | - | - | - | 0 | 15 |
| `tenant` | r | migration login | y | y | y | 5 | 776 |
| `tenant_class` | r | migration login | y | - | - | 0 | 6 |
| `tenant_login` | r | record_append | y | - | - | 0 | 29 |
| `tenant_pack_set` | r | migration login | y | - | - | 0 | 10 |

## 3. Table privileges (what each role holds, besides the owner)
S select, I insert, U update, D delete, T truncate, R references, G trigger. A privilege held on some columns only is in the next table. PUBLIC holds nothing on any table.
| Object | Grants |
|---|---|
| `admitted_intent` | `execution_rw` S; `orchestrator_rw` SI; `trust_rw` S |
| `approval_packet` | `trust_rw` SI |
| `capability_mode_config` | `execution_rw` S; `record_append` SI; `trust_rw` S |
| `confirmation_answer` | `trust_rw` SI |
| `confirmation_expiry` | `trust_rw` SI |
| `confirmation_refusal_noted` | `trust_rw` SI |
| `confirmation_request` | `trust_rw` SI |
| `confirmation_resolution` | `trust_rw` SI |
| `confirmation_spend` | `trust_rw` SI |
| `connector_qualification` | `execution_rw` S; `record_append` SI; `trust_rw` S |
| `context_snapshot` | `evidence_verify` S; `trust_rw` SI |
| `decision_grant` | `execution_rw` S; `outcome_rw` S; `trust_rw` SI |
| `decision_plan_inputs` | `execution_rw` S; `trust_rw` SI |
| `decision_record` | `execution_rw` S; `outcome_rw` S; `trust_rw` SI |
| `effect_slot` | `execution_rw` S |
| `effect_slot_finding` | `execution_rw` S; `outcome_rw` S |
| `emitter_registry` | `record_append` S |
| `evidence_item` | `evidence_rw` SI; `evidence_verify` S; `outcome_rw` S; `trust_rw` S |
| `evidence_payload` | `evidence_rw` SI; `outcome_rw` S; `trust_rw` S |
| `execution_receipt` | `execution_rw` S; `outcome_rw` S; `trust_rw` S |
| `exposure_entry` | `trust_rw` S |
| `exposure_envelope` | no grant beyond the owner |
| `exposure_excess` | `trust_rw` S |
| `exposure_late_success` | `trust_rw` S |
| `exposure_release` | `trust_rw` S |
| `grant_mode_binding` | `execution_rw` S; `trust_rw` SI |
| `grant_spend` | `execution_rw` SI; `noema_migrator` S; `outcome_rw` S; `trust_rw` S |
| `handoff_decision` | no grant beyond the owner |
| `handoff_item` | no grant beyond the owner |
| `handoff_opened` | `outcome_rw` S; `record_append` SI |
| `handoff_setting` | `execution_rw` S; `outcome_rw` S; `record_append` SI; `trust_rw` S |
| `handoff_verified` | `execution_rw` S; `orchestrator_rw` S; `outcome_rw` SI; `record_append` S; `trust_rw` S |
| `idempotency_record` | `execution_rw` SI; `outcome_rw` S; `trust_rw` S |
| `incident` | no grant beyond the owner |
| `investigation` | `orchestrator_rw` SI |
| `kill_switch_scope` | `execution_rw` S; `record_append` SI; `trust_rw` S |
| `memory_observation` | no grant beyond the owner |
| `operator_token_spent` | `record_append` SI |
| `outbox_event` | `execution_rw` SI; `orchestrator_rw` S; `outcome_rw` SI; `trust_rw` SI |
| `outcome_receipt_refusal` | `outcome_rw` SI |
| `outcome_verdict` | `outcome_rw` S; `trust_rw` S |
| `outcome_watch` | `outcome_rw` S; `trust_rw` S |
| `policy_publication` | `execution_rw` S; `trust_rw` SI |
| `post_remedy_watch` | no grant beyond the owner |
| `principal_suspension` | `record_append` SI |
| `record_chain_head` | `record_append` SIU; `record_verify` S |
| `record_event` | `record_append` SI; `record_verify` S |
| `record_verification_result` | `record_verify` SI; `trust_rw` S |
| `record_verification_result_id_seq` | no grant beyond the owner |
| `recovery_request` | `execution_rw` SI; `outcome_rw` S; `trust_rw` S |
| `schema_migration` | no grant beyond the owner |
| `signing_key` | `execution_rw` S; `outcome_rw` S; `record_append` S; `record_verify` S; `trust_rw` S |
| `tenant` | `evidence_rw` S; `execution_rw` S; `orchestrator_rw` S; `outcome_rw` S; `record_verify` S; `trust_rw` S |
| `tenant_class` | `record_append` S |
| `tenant_login` | no grant beyond the owner |
| `tenant_pack_set` | no grant beyond the owner |

### Column privileges
| Table | Role | Privilege | Columns |
|---|---|---|---|
| `admitted_intent` | `outcome_rw` | SELECT | `intent_hash`, `intent_id`, `logical_resolution_epoch`, `subject_ref`, `tenant_id` |
| `decision_grant` | `execution_rw` | UPDATE | `status` |
| `decision_record` | `record_append` | SELECT | `decision_id`, `json`, `outcome`, `tenant_id` |
| `idempotency_record` | `execution_rw` | UPDATE | `attempt`, `external_ref`, `last_grant_id`, `status`, `updated_at` |
| `investigation` | `orchestrator_rw` | UPDATE | `state`, `state_version`, `updated_at` |
| `investigation` | `record_append` | SELECT | `correlation_id`, `investigation_id`, `tenant_id` |
| `kill_switch_scope` | `record_append` | UPDATE | `changed_at`, `changed_by`, `engaged`, `last_engaged_at` |
| `outbox_event` | `orchestrator_rw` | UPDATE | `dispatched_at` |
| `recovery_request` | `trust_rw` | UPDATE | `status` |
| `tenant` | `record_append` | SELECT | `kill_switch`, `tenant_id` |
| `tenant` | `record_append` | UPDATE | `kill_switch` |
| `tenant` | `record_verify` | UPDATE | `kill_switch` |

## 4. Row-security policies
| Table | Policy | Command | Roles | USING / WITH CHECK |
|---|---|---|---|---|
| `admitted_intent` | `admitted_intent_read` | SELECT | `execution_rw,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `admitted_intent` | `admitted_intent_write` | INSERT | `orchestrator_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `approval_packet` | `approval_packet_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `approval_packet` | `approval_packet_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `capability_mode_config` | `capability_mode_config_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `capability_mode_config` | `capability_mode_config_control_plane_write` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `capability_mode_config` | `capability_mode_config_read` | SELECT | `execution_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `capability_mode_config` | `capability_mode_config_trust_count` | SELECT | `record_append` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_answer` | `confirmation_answer_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_answer` | `confirmation_answer_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `confirmation_expiry` | `confirmation_expiry_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_expiry` | `confirmation_expiry_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `confirmation_refusal_noted` | `confirmation_refusal_noted_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_refusal_noted` | `confirmation_refusal_noted_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `confirmation_request` | `confirmation_request_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_request` | `confirmation_request_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `confirmation_resolution` | `confirmation_resolution_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_resolution` | `confirmation_resolution_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `confirmation_spend` | `confirmation_spend_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `confirmation_spend` | `confirmation_spend_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `connector_qualification` | `connector_qualification_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `connector_qualification` | `connector_qualification_provision` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `connector_qualification` | `connector_qualification_read` | SELECT | `execution_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `context_snapshot` | `context_snapshot_evidence_verify` | SELECT | `evidence_verify` | USING `true` |
| `context_snapshot` | `context_snapshot_tenant` | ALL | `trust_rw` | USING `(tenant_id = evidence_login_tenant())` · CHECK `(tenant_id = evidence_login_tenant())` |
| `decision_grant` | `decision_grant_expire` | UPDATE | `migration login` | USING `(tenant_id = decision_login_tenant())` · CHECK `((tenant_id = decision_login_tenant()) AND (status = 'EXPIRED'::text))` |
| `decision_grant` | `decision_grant_read` | SELECT | `execution_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `decision_grant` | `decision_grant_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `decision_grant` | `decision_grant_status` | UPDATE | `execution_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `decision_grant` | `decision_grant_write` | INSERT | `trust_rw` |  · CHECK `((tenant_id = decision_login_tenant()) AND (status = 'ISSUED'::text))` |
| `decision_plan_inputs` | `decision_plan_inputs_execution_read` | SELECT | `execution_rw` | USING `(tenant_id = decision_login_tenant())` |
| `decision_plan_inputs` | `decision_plan_inputs_trust_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `decision_plan_inputs` | `decision_plan_inputs_trust_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `decision_record` | `decision_record_exposure_read` | SELECT | `record_append` | USING `(tenant_id = decision_login_tenant())` |
| `decision_record` | `decision_record_freeze_clearing_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `decision_record` | `decision_record_read` | SELECT | `execution_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `decision_record` | `decision_record_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `decision_record` | `decision_record_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `effect_slot` | `effect_slot_insert_definer` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `effect_slot` | `effect_slot_read` | SELECT | `execution_rw` | USING `(tenant_id = decision_login_tenant())` |
| `effect_slot` | `effect_slot_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `effect_slot` | `effect_slot_update_definer` | UPDATE | `migration login` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `effect_slot_finding` | `effect_slot_finding_insert_definer` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `effect_slot_finding` | `effect_slot_finding_read` | SELECT | `execution_rw,outcome_rw` | USING `(tenant_id = decision_login_tenant())` |
| `effect_slot_finding` | `effect_slot_finding_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `evidence_item` | `evidence_item_definer_read` | SELECT | `migration login` | USING `(tenant_id = evidence_login_tenant())` |
| `evidence_item` | `evidence_item_evidence_verify` | SELECT | `evidence_verify` | USING `true` |
| `evidence_item` | `evidence_item_tenant` | ALL | `evidence_rw,outcome_rw,trust_rw` | USING `(tenant_id = evidence_login_tenant())` · CHECK `(tenant_id = evidence_login_tenant())` |
| `evidence_payload` | `evidence_payload_tenant` | ALL | `evidence_rw,outcome_rw,trust_rw` | USING `(tenant_id = evidence_login_tenant())` · CHECK `(tenant_id = evidence_login_tenant())` |
| `execution_receipt` | `execution_receipt_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `exposure_entry` | `exposure_entry_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_entry` | `exposure_entry_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_entry` | `exposure_entry_reserve` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `exposure_excess` | `exposure_excess_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_excess` | `exposure_excess_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_excess` | `exposure_excess_write` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `exposure_late_success` | `exposure_late_success_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_late_success` | `exposure_late_success_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_late_success` | `exposure_late_success_write` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `exposure_release` | `exposure_release_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_release` | `exposure_release_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `exposure_release` | `exposure_release_write` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `grant_mode_binding` | `grant_mode_binding_read` | SELECT | `execution_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `grant_mode_binding` | `grant_mode_binding_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `grant_spend` | `grant_spend_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `handoff_opened` | `handoff_opened_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `handoff_opened` | `handoff_opened_control_plane_write` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `handoff_opened` | `handoff_opened_outcome_read` | SELECT | `outcome_rw` | USING `(tenant_id = decision_login_tenant())` |
| `handoff_setting` | `handoff_setting_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `handoff_setting` | `handoff_setting_control_plane_write` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `handoff_setting` | `handoff_setting_outcome_read` | SELECT | `outcome_rw` | USING `(tenant_id = decision_login_tenant())` |
| `handoff_setting` | `handoff_setting_read` | SELECT | `execution_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `handoff_verified` | `handoff_verified_owner_read` | SELECT | `record_append` | USING `(tenant_id = decision_login_tenant())` |
| `handoff_verified` | `handoff_verified_read` | SELECT | `execution_rw,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `handoff_verified` | `handoff_verified_write` | INSERT | `outcome_rw` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `idempotency_record` | `idempotency_record_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `incident` | `incident_insert_definer` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `incident` | `incident_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `investigation` | `investigation_console_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `investigation` | `investigation_tenant` | ALL | `orchestrator_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `kill_switch_scope` | `kill_switch_scope_insert_control` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `kill_switch_scope` | `kill_switch_scope_read` | SELECT | `execution_rw` | USING `(tenant_id = decision_login_tenant())` |
| `kill_switch_scope` | `kill_switch_scope_read_control` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `kill_switch_scope` | `kill_switch_scope_read_trust` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `kill_switch_scope` | `kill_switch_scope_update_control` | UPDATE | `record_append` | USING `(tenant_id = admin_login_tenant())` · CHECK `(tenant_id = admin_login_tenant())` |
| `memory_observation` | `memory_observation_insert_own_tenant` | INSERT | `noema_migrator` |  · CHECK `(tenant_id = record_login_tenant('write'::text))` |
| `operator_token_spent` | `operator_token_spent_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `operator_token_spent` | `operator_token_spent_control_plane_write` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `outbox_event` | `outbox_event_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `outcome_receipt_refusal` | `outcome_receipt_refusal_own` | ALL | `outcome_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `outcome_verdict` | `outcome_verdict_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `outcome_watch` | `outcome_watch_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `policy_publication` | `policy_publication_read` | SELECT | `execution_rw,trust_rw` | USING `(tenant_id = policy_login_tenant())` |
| `policy_publication` | `policy_publication_read_definer` | SELECT | `migration login` | USING `(tenant_id = policy_login_tenant())` |
| `policy_publication` | `policy_publication_write` | INSERT | `trust_rw` |  · CHECK `(tenant_id = policy_login_tenant())` |
| `post_remedy_watch` | `post_remedy_watch_close_definer` | UPDATE | `migration login` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `post_remedy_watch` | `post_remedy_watch_insert_definer` | INSERT | `migration login` |  · CHECK `(tenant_id = decision_login_tenant())` |
| `post_remedy_watch` | `post_remedy_watch_read_definer` | SELECT | `migration login` | USING `(tenant_id = decision_login_tenant())` |
| `principal_suspension` | `principal_suspension_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `principal_suspension` | `principal_suspension_control_plane_write` | INSERT | `record_append` |  · CHECK `(tenant_id = admin_login_tenant())` |
| `principal_suspension` | `principal_suspension_trust_read` | SELECT | `record_append` | USING `(tenant_id = decision_login_tenant())` |
| `record_chain_head` | `record_chain_head_tenant` | ALL | `record_append` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `record_chain_head` | `record_chain_head_verify` | SELECT | `record_verify` | USING `true` |
| `record_event` | `record_event_tenant` | ALL | `record_append` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `record_event` | `record_event_verify` | SELECT | `record_verify` | USING `true` |
| `record_verification_result` | `record_verification_result_trust_read` | SELECT | `trust_rw` | USING `(tenant_id = decision_login_tenant())` |
| `record_verification_result` | `record_verification_result_verify_append` | INSERT | `record_verify` |  · CHECK `true` |
| `record_verification_result` | `record_verification_result_verify_read` | SELECT | `record_verify` | USING `true` |
| `recovery_request` | `recovery_request_tenant` | ALL | `evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `tenant` | `tenant_control_plane_apply` | UPDATE | `record_append` | USING `(tenant_id = admin_login_tenant())` · CHECK `(tenant_id = admin_login_tenant())` |
| `tenant` | `tenant_control_plane_read` | SELECT | `record_append` | USING `(tenant_id = admin_login_tenant())` |
| `tenant` | `tenant_own_row` | ALL | `evidence_rw,execution_rw,orchestrator_rw,outcome_rw,trust_rw` | USING `(tenant_id = decision_login_tenant())` · CHECK `(tenant_id = decision_login_tenant())` |
| `tenant` | `tenant_verify_halt` | UPDATE | `record_verify` | USING `true` · CHECK `kill_switch` |
| `tenant` | `tenant_verify_read` | SELECT | `record_verify` | USING `true` |

## 5. Functions in `public`
SD = SECURITY DEFINER. `search_path` is the pinned setting. EXECUTE = roles other than the owner that hold it (`PUBLIC` shown if granted to PUBLIC; every PUBLIC one here is a trigger function, which cannot be called directly). Writes = tables the body INSERTs into, UPDATEs or DELETEs from, by a text match on the body. Tests = test files that name the function.
| Function | Owner | SD | search_path | Volatility | EXECUTE | Writes | Tests |
|---|---|---|---|---|---|---|---|
| `admin_login_tenant()` | record_append | y | pg_catalog, pg_temp | stable | owner only | - | 3 |
| `admitted_intent_tenant_guard()` | migration login | y | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `approval_packet_agrees_with_request()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `bind_tenant_pack(text,text,text,text)` | migration login | y | pg_catalog, pg_temp | volatile | owner only | tenant_pack_set | 9 |
| `capability_mode_apply_t(…)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | capability_mode_config | 13 |
| `capability_mode_config_chain()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `capability_mode_hold_recorded_t(text)` | record_append | y | pg_catalog, pg_temp | stable | trust_rw | - | 1 |
| `capability_mode_kill_switch_t()` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | - | 0 |
| `capability_mode_lock_t(text,text)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | - | 0 |
| `capability_mode_pack_count_t()` | migration login | y | pg_catalog, pg_temp | stable | record_emitter | - | 2 |
| `capability_mode_pack_set_t()` | migration login | y | pg_catalog, pg_temp | stable | record_emitter | - | 2 |
| `capability_mode_tenant_class_t()` | record_append | y | pg_catalog, pg_temp | stable | record_emitter | - | 3 |
| `capability_mode_tier_t(text,text)` | record_append | y | pg_catalog, pg_temp | stable | record_emitter | - | 1 |
| `capability_mode_write_modes_of_login()` | record_append | y | pg_catalog, pg_temp | stable | trust_rw | - | 1 |
| `confirmation_answer_requires_packet()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `confirmation_answer_requires_request()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `confirmation_expiry_requires_expired_request()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `confirmation_request_chain()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `confirmation_spend_requires_allow()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 2 |
| `confirmation_spend_requires_confirmation()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 1 |
| `confirmation_tenant_guard()` | migration login | y | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `connector_qualification_bound()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `connector_qualification_provision(bytea)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | connector_qualification | 6 |
| `context_snapshot_guard()` | migration login | y | pg_catalog, pg_temp | volatile | owner only | - | 2 |
| `correlation_handoff_t(text)` | record_append | y | pg_catalog, pg_temp | stable | orchestrator_rw | - | 1 |
| `decision_grant_guard()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 10 |
| `decision_grant_requires_allow()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 2 |
| `decision_login_tenant()` | migration login | y | pg_catalog, pg_temp | stable | trust_rw,execution_rw,outcome_rw,orchestrator_rw,evidence_rw,record_append,noema_migrator | - | 9 |
| `decision_plan_inputs_requires_allow()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `decision_plan_inputs_shape_ok(jsonb,jsonb,jsonb)` | migration login | - | pg_catalog, pg_temp | immutable | trust_rw | - | 0 |
| `decision_record_tenant_guard()` | migration login | y | pg_catalog, pg_temp | volatile | owner only | - | 3 |
| `dispatch_budget_count(text,text,text)` | record_append | y | pg_catalog, pg_temp | stable | execution_rw | - | 1 |
| `effect_slot_advance(text,integer,text,text)` | migration login | y | pg_catalog, pg_temp | volatile | execution_rw | effect_slot | 9 |
| `effect_slot_guard()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `effect_slot_login_tenant()` | migration login | y | pg_catalog, pg_temp | stable | owner only | - | 2 |
| `effect_slot_outcome_login_tenant()` | migration login | y | pg_catalog, pg_temp | stable | owner only | - | 1 |
| `effect_slot_record_effect_finding(…)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | effect_slot_finding | 3 |
| `effect_slot_record_finding(…)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | - | 3 |
| `effect_slot_release(text,integer,text,text,text)` | migration login | y | pg_catalog, pg_temp | volatile | execution_rw | effect_slot | 7 |
| `effect_slot_reserve(text,text,text,text,text)` | migration login | y | pg_catalog, pg_temp | volatile | execution_rw | effect_slot | 10 |
| `effect_slot_settle(text,integer,text)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | effect_slot | 3 |
| `evidence_login_tenant()` | migration login | y | pg_catalog, pg_temp | stable | evidence_rw,trust_rw,outcome_rw | - | 3 |
| `evidence_row_tenant_guard()` | migration login | y | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `evidence_set_hash_of(text[],text[])` | migration login | - | pg_catalog, pg_temp | immutable | trust_rw | - | 1 |
| `execution_receipt_verify()` | noema_migrator | y | pg_catalog, pg_temp | volatile | owner only | - | 2 |
| `exposure_decision_is_allow(text)` | record_append | y | pg_catalog, pg_temp | stable | migration login | - | 1 |
| `exposure_read(text)` | migration login | y | pg_catalog, pg_temp | stable | trust_rw | - | 13 |
| `exposure_record_late(text)` | migration login | y | pg_catalog, pg_temp | volatile | trust_rw | exposure_late_success | 5 |
| `exposure_record_realised(text,text,text,bigint)` | migration login | y | pg_catalog, pg_temp | volatile | trust_rw | exposure_excess, exposure_late_success | 2 |
| `exposure_release(text,text)` | migration login | y | pg_catalog, pg_temp | volatile | trust_rw | exposure_release | 18 |
| `exposure_release_expired_grant(text,timestamp with time zone)` | migration login | y | pg_catalog, pg_temp | volatile | trust_rw | decision_grant, exposure_release | 3 |
| `exposure_reserve(text,bigint,text)` | migration login | y | pg_catalog, pg_temp | volatile | trust_rw | exposure_entry | 10 |
| `exposure_used_total(text,text)` | migration login | - | pg_catalog, pg_temp | stable | owner only | - | 0 |
| `freeze_clearing_decision_t(text)` | record_append | y | pg_catalog, pg_temp | stable | record_emitter | - | 2 |
| `grant_spend_budget_guard()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `handoff_binding_t(text)` | record_append | y | pg_catalog, pg_temp | stable | outcome_rw | - | 0 |
| `handoff_disposition(text)` | record_append | y | pg_catalog, pg_temp | stable | owner only | - | 1 |
| `handoff_list_t(boolean,bigint,integer)` | record_append | y | pg_catalog, pg_temp | stable | record_emitter | - | 1 |
| `handoff_mode_live(text)` | migration login | - | pg_catalog, pg_temp | immutable | record_append,outcome_rw | - | 1 |
| `handoff_not_openable_t()` | record_append | y | pg_catalog, pg_temp | stable | record_emitter | - | 0 |
| `handoff_one(text,text)` | record_append | y | pg_catalog, pg_temp | stable | owner only | - | 5 |
| `handoff_open_apply_t(text)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | handoff_opened | 3 |
| `handoff_open_lock_t(text)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | - | 2 |
| `handoff_opened_bound()` | record_append | y | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `handoff_setting_apply_t(text)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | handoff_setting | 1 |
| `handoff_setting_bound()` | record_append | y | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `handoff_setting_lock_t(text)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | - | 4 |
| `handoff_verified_bound()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 2 |
| `handoff_waiting_t()` | record_append | y | pg_catalog, pg_temp | stable | record_emitter | - | 0 |
| `idempotency_record_guard()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 2 |
| `incident_guard()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | post_remedy_watch | 1 |
| `incident_open(text,text,text,integer,text,bigint,text)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | incident | 3 |
| `incident_read(text)` | migration login | y | pg_catalog, pg_temp | stable | outcome_rw | - | 4 |
| `investigation_guard()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `investigation_require_session()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `key_register(text,integer,bytea)` | noema_migrator | y | pg_catalog, pg_temp | volatile | owner only | signing_key | 18 |
| `key_retire(text)` | noema_migrator | y | pg_catalog, pg_temp | volatile | owner only | signing_key | 5 |
| `key_revoke(text,timestamp with time zone)` | noema_migrator | y | pg_catalog, pg_temp | volatile | owner only | signing_key | 3 |
| `kill_switch_apply_t(boolean)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | tenant | 2 |
| `kill_switch_scope_apply_t(text,text,boolean)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | kill_switch_scope | 2 |
| `kill_switch_scope_key_fixed()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `memory_observation_is_typed(jsonb)` | noema_migrator | - | pg_catalog, pg_temp | immutable | owner only | - | 1 |
| `memory_observation_record(…)` | noema_migrator | y | pg_catalog, pg_temp | volatile | orchestrator_rw | memory_observation | 2 |
| `operator_token_spend_t(text,text,timestamp with time zone)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | operator_token_spent | 1 |
| `outbox_event_lifecycle()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 0 |
| `outcome_record_verdict(…)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | outcome_verdict, outcome_watch, recovery_request | 7 |
| `outcome_verdict_complete()` | migration login | y | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 2 |
| `outcome_watch_guard()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 1 |
| `policy_login_tenant()` | migration login | y | pg_catalog, pg_temp | stable | trust_rw,execution_rw | - | 1 |
| `policy_publication_guard()` | migration login | y | pg_catalog, pg_temp | volatile | owner only | - | 2 |
| `policy_publication_require_document_hash()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `policy_version_key(text)` | migration login | - | pg_catalog, pg_temp | immutable | trust_rw | - | 10 |
| `post_remedy_watch_close(text,text,text,text,text)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | post_remedy_watch | 6 |
| `post_remedy_watch_event_times()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `post_remedy_watch_guard()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `post_remedy_watch_list_open(integer)` | migration login | y | pg_catalog, pg_temp | stable | outcome_rw | - | 2 |
| `post_remedy_watch_open(text,text,text,integer,text,text)` | migration login | y | pg_catalog, pg_temp | volatile | outcome_rw | post_remedy_watch | 5 |
| `post_remedy_watch_opening_instant()` | migration login | - | pg_catalog, pg_temp | volatile | owner only | - | 0 |
| `post_remedy_watch_payload_times(jsonb)` | migration login | - | pg_catalog, pg_temp | stable | owner only | - | 1 |
| `post_remedy_watch_read(text)` | migration login | y | pg_catalog, pg_temp | stable | outcome_rw | - | 5 |
| `principal_suspend_t(text)` | record_append | y | pg_catalog, pg_temp | volatile | record_emitter | principal_suspension | 3 |
| `principal_suspended_of_login(text)` | record_append | y | pg_catalog, pg_temp | stable | trust_rw | - | 2 |
| `provision_emitter_login(text,text,text)` | record_append | y | pg_catalog, pg_temp | volatile | migration login,noema_migrator | tenant_login | 5 |
| `provision_exposure_envelope(text,text,bigint)` | migration login | y | pg_catalog, pg_temp | volatile | owner only | exposure_envelope | 14 |
| `provision_tenant_login(text,text,text)` | record_append | y | pg_catalog, pg_temp | volatile | migration login | tenant_login | 5 |
| `receipt_insert(…)` | noema_migrator | y | pg_catalog, pg_temp | volatile | execution_rw | execution_receipt | 8 |
| `record_event_lookup(text)` | record_append | y | pg_catalog, pg_temp | stable | noema_migrator | - | 1 |
| `record_event_lookup_by_object(text,text)` | record_append | y | pg_catalog, pg_temp | stable | noema_migrator | - | 0 |
| `record_event_lookup_payload(text)` | record_append | y | pg_catalog, pg_temp | stable | noema_migrator | - | 0 |
| `record_event_verify()` | noema_migrator | y | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `record_insert_t(…)` | record_append | y | pg_catalog, pg_temp | volatile | trust_rw,execution_rw,outcome_rw,evidence_rw,orchestrator_rw,record_emitter | record_chain_head, record_event | 12 |
| `record_lock_head_t()` | record_append | y | pg_catalog, pg_temp | volatile | trust_rw,execution_rw,outcome_rw,evidence_rw,orchestrator_rw,record_emitter | record_chain_head | 16 |
| `record_login_tenant(text)` | record_append | y | pg_catalog, pg_temp | stable | noema_migrator | - | 6 |
| `record_read_chain_t()` | record_append | y | pg_catalog, pg_temp | stable | record_read | - | 12 |
| `recovery_request_verdict_guard()` | migration login | y | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 2 |
| `reject_mutation()` | migration login | - | pg_catalog, pg_temp | volatile | PUBLIC (default) | - | 4 |
| `tenant_class_of_login()` | record_append | y | pg_catalog, pg_temp | stable | trust_rw | - | 2 |
| `tenant_class_set(text,text)` | migration login | y | pg_catalog, pg_temp | volatile | owner only | tenant_class | 10 |
| `tenant_kill_switch_guard()` | noema_migrator | - | pg_catalog, pg_temp | volatile | owner only | - | 1 |
| `tenant_pack_set_of_login()` | migration login | y | pg_catalog, pg_temp | stable | trust_rw | - | 4 |
| `verdict_event_t(text)` | record_append | y | pg_catalog, pg_temp | stable | outcome_rw | - | 0 |

## 6. Triggers
`always` = ENABLE ALWAYS (fires under `session_replication_role = replica`); `origin` = fires only in the default mode.
| Table | Trigger | Function | Fires |
|---|---|---|---|
| `admitted_intent` | `admitted_intent_immutable` | `reject_mutation` | origin |
| `admitted_intent` | `admitted_intent_no_truncate` | `reject_mutation` | origin |
| `admitted_intent` | `admitted_intent_tenant_guard` | `admitted_intent_tenant_guard` | origin |
| `approval_packet` | `approval_packet_agrees_with_request` | `approval_packet_agrees_with_request` | origin |
| `approval_packet` | `approval_packet_immutable` | `reject_mutation` | origin |
| `approval_packet` | `approval_packet_no_truncate` | `reject_mutation` | origin |
| `approval_packet` | `approval_packet_tenant_guard` | `confirmation_tenant_guard` | origin |
| `capability_mode_config` | `capability_mode_config_chain` | `capability_mode_config_chain` | origin |
| `capability_mode_config` | `capability_mode_config_immutable` | `reject_mutation` | origin |
| `capability_mode_config` | `capability_mode_config_no_truncate` | `reject_mutation` | origin |
| `confirmation_answer` | `confirmation_answer_immutable` | `reject_mutation` | origin |
| `confirmation_answer` | `confirmation_answer_no_truncate` | `reject_mutation` | origin |
| `confirmation_answer` | `confirmation_answer_requires_request` | `confirmation_answer_requires_request` | origin |
| `confirmation_answer` | `confirmation_answer_requires_request_packet` | `confirmation_answer_requires_packet` | origin |
| `confirmation_answer` | `confirmation_answer_tenant_guard` | `confirmation_tenant_guard` | origin |
| `confirmation_expiry` | `confirmation_expiry_immutable` | `reject_mutation` | origin |
| `confirmation_expiry` | `confirmation_expiry_no_truncate` | `reject_mutation` | origin |
| `confirmation_expiry` | `confirmation_expiry_requires_expired_request` | `confirmation_expiry_requires_expired_request` | origin |
| `confirmation_expiry` | `confirmation_expiry_tenant_guard` | `confirmation_tenant_guard` | origin |
| `confirmation_refusal_noted` | `confirmation_refusal_noted_immutable` | `reject_mutation` | origin |
| `confirmation_refusal_noted` | `confirmation_refusal_noted_no_truncate` | `reject_mutation` | origin |
| `confirmation_refusal_noted` | `confirmation_refusal_noted_tenant_guard` | `confirmation_tenant_guard` | origin |
| `confirmation_request` | `confirmation_request_chain` | `confirmation_request_chain` | origin |
| `confirmation_request` | `confirmation_request_immutable` | `reject_mutation` | origin |
| `confirmation_request` | `confirmation_request_no_truncate` | `reject_mutation` | origin |
| `confirmation_request` | `confirmation_request_tenant_guard` | `confirmation_tenant_guard` | origin |
| `confirmation_resolution` | `confirmation_resolution_immutable` | `reject_mutation` | origin |
| `confirmation_resolution` | `confirmation_resolution_no_truncate` | `reject_mutation` | origin |
| `confirmation_resolution` | `confirmation_resolution_tenant_guard` | `confirmation_tenant_guard` | origin |
| `confirmation_spend` | `confirmation_spend_immutable` | `reject_mutation` | origin |
| `confirmation_spend` | `confirmation_spend_no_truncate` | `reject_mutation` | origin |
| `confirmation_spend` | `confirmation_spend_requires_allow` | `confirmation_spend_requires_allow` | origin |
| `confirmation_spend` | `confirmation_spend_requires_confirmation` | `confirmation_spend_requires_confirmation` | origin |
| `confirmation_spend` | `confirmation_spend_tenant_guard` | `confirmation_tenant_guard` | origin |
| `connector_qualification` | `connector_qualification_bound` | `connector_qualification_bound` | origin |
| `connector_qualification` | `connector_qualification_immutable` | `reject_mutation` | origin |
| `connector_qualification` | `connector_qualification_no_truncate` | `reject_mutation` | origin |
| `context_snapshot` | `context_snapshot_guard` | `context_snapshot_guard` | origin |
| `context_snapshot` | `context_snapshot_immutable` | `reject_mutation` | origin |
| `context_snapshot` | `context_snapshot_no_truncate` | `reject_mutation` | origin |
| `decision_grant` | `decision_grant_guard` | `decision_grant_guard` | origin |
| `decision_grant` | `decision_grant_no_truncate` | `reject_mutation` | origin |
| `decision_grant` | `decision_grant_requires_allow` | `decision_grant_requires_allow` | origin |
| `decision_plan_inputs` | `decision_plan_inputs_immutable` | `reject_mutation` | origin |
| `decision_plan_inputs` | `decision_plan_inputs_no_truncate` | `reject_mutation` | origin |
| `decision_plan_inputs` | `decision_plan_inputs_requires_allow` | `decision_plan_inputs_requires_allow` | origin |
| `decision_record` | `decision_record_immutable` | `reject_mutation` | origin |
| `decision_record` | `decision_record_no_truncate` | `reject_mutation` | origin |
| `decision_record` | `decision_record_tenant_guard` | `decision_record_tenant_guard` | origin |
| `effect_slot` | `effect_slot_guard_insert` | `effect_slot_guard` | origin |
| `effect_slot` | `effect_slot_guard_update` | `effect_slot_guard` | origin |
| `effect_slot` | `effect_slot_no_delete` | `reject_mutation` | origin |
| `effect_slot` | `effect_slot_no_truncate` | `reject_mutation` | origin |
| `effect_slot_finding` | `effect_slot_finding_no_delete` | `reject_mutation` | origin |
| `effect_slot_finding` | `effect_slot_finding_no_truncate` | `reject_mutation` | origin |
| `effect_slot_finding` | `effect_slot_finding_no_update` | `reject_mutation` | origin |
| `emitter_registry` | `emitter_registry_immutable` | `reject_mutation` | always |
| `emitter_registry` | `emitter_registry_no_truncate` | `reject_mutation` | always |
| `evidence_item` | `evidence_item_immutable` | `reject_mutation` | origin |
| `evidence_item` | `evidence_item_no_truncate` | `reject_mutation` | origin |
| `evidence_item` | `evidence_item_tenant_guard` | `evidence_row_tenant_guard` | origin |
| `evidence_payload` | `evidence_payload_immutable` | `reject_mutation` | origin |
| `evidence_payload` | `evidence_payload_no_truncate` | `reject_mutation` | origin |
| `evidence_payload` | `evidence_payload_tenant_guard` | `evidence_row_tenant_guard` | origin |
| `execution_receipt` | `execution_receipt_immutable` | `reject_mutation` | origin |
| `execution_receipt` | `execution_receipt_no_truncate` | `reject_mutation` | origin |
| `execution_receipt` | `execution_receipt_verify` | `execution_receipt_verify` | always |
| `exposure_entry` | `exposure_entry_immutable` | `reject_mutation` | origin |
| `exposure_entry` | `exposure_entry_no_truncate` | `reject_mutation` | origin |
| `exposure_envelope` | `exposure_envelope_immutable` | `reject_mutation` | origin |
| `exposure_envelope` | `exposure_envelope_no_truncate` | `reject_mutation` | origin |
| `exposure_excess` | `exposure_excess_immutable` | `reject_mutation` | origin |
| `exposure_excess` | `exposure_excess_no_truncate` | `reject_mutation` | origin |
| `exposure_late_success` | `exposure_late_success_immutable` | `reject_mutation` | origin |
| `exposure_late_success` | `exposure_late_success_no_truncate` | `reject_mutation` | origin |
| `exposure_release` | `exposure_release_immutable` | `reject_mutation` | origin |
| `exposure_release` | `exposure_release_no_truncate` | `reject_mutation` | origin |
| `grant_mode_binding` | `grant_mode_binding_immutable` | `reject_mutation` | origin |
| `grant_mode_binding` | `grant_mode_binding_no_truncate` | `reject_mutation` | origin |
| `grant_spend` | `grant_spend_budget` | `grant_spend_budget_guard` | always |
| `grant_spend` | `grant_spend_immutable` | `reject_mutation` | origin |
| `grant_spend` | `grant_spend_no_truncate` | `reject_mutation` | origin |
| `handoff_opened` | `handoff_opened_bound` | `handoff_opened_bound` | always |
| `handoff_opened` | `handoff_opened_immutable` | `reject_mutation` | always |
| `handoff_opened` | `handoff_opened_no_truncate` | `reject_mutation` | always |
| `handoff_setting` | `handoff_setting_bound` | `handoff_setting_bound` | always |
| `handoff_setting` | `handoff_setting_immutable` | `reject_mutation` | always |
| `handoff_setting` | `handoff_setting_no_truncate` | `reject_mutation` | always |
| `handoff_verified` | `handoff_verified_bound` | `handoff_verified_bound` | always |
| `handoff_verified` | `handoff_verified_immutable` | `reject_mutation` | always |
| `handoff_verified` | `handoff_verified_no_truncate` | `reject_mutation` | always |
| `idempotency_record` | `idempotency_record_guard` | `idempotency_record_guard` | origin |
| `idempotency_record` | `idempotency_record_no_truncate` | `reject_mutation` | origin |
| `incident` | `incident_guard` | `incident_guard` | always |
| `incident` | `incident_immutable` | `reject_mutation` | always |
| `incident` | `incident_no_truncate` | `reject_mutation` | always |
| `investigation` | `investigation_guard` | `investigation_guard` | origin |
| `investigation` | `investigation_guard_session` | `investigation_require_session` | origin |
| `investigation` | `investigation_no_delete` | `reject_mutation` | origin |
| `investigation` | `investigation_no_truncate` | `reject_mutation` | origin |
| `kill_switch_scope` | `kill_switch_scope_key_fixed` | `kill_switch_scope_key_fixed` | origin |
| `kill_switch_scope` | `kill_switch_scope_no_delete` | `reject_mutation` | origin |
| `kill_switch_scope` | `kill_switch_scope_no_truncate` | `reject_mutation` | origin |
| `memory_observation` | `memory_observation_immutable` | `reject_mutation` | always |
| `memory_observation` | `memory_observation_no_truncate` | `reject_mutation` | always |
| `operator_token_spent` | `operator_token_spent_immutable` | `reject_mutation` | origin |
| `operator_token_spent` | `operator_token_spent_no_truncate` | `reject_mutation` | origin |
| `outbox_event` | `outbox_event_lifecycle` | `outbox_event_lifecycle` | origin |
| `outcome_receipt_refusal` | `outcome_receipt_refusal_no_delete` | `reject_mutation` | origin |
| `outcome_receipt_refusal` | `outcome_receipt_refusal_no_truncate` | `reject_mutation` | origin |
| `outcome_receipt_refusal` | `outcome_receipt_refusal_no_update` | `reject_mutation` | origin |
| `outcome_verdict` | `outcome_verdict_complete` | `outcome_verdict_complete` | origin |
| `outcome_verdict` | `outcome_verdict_immutable` | `reject_mutation` | origin |
| `outcome_verdict` | `outcome_verdict_no_truncate` | `reject_mutation` | origin |
| `outcome_watch` | `outcome_watch_guard` | `outcome_watch_guard` | origin |
| `outcome_watch` | `outcome_watch_no_truncate` | `reject_mutation` | origin |
| `policy_publication` | `policy_publication_guard` | `policy_publication_guard` | origin |
| `policy_publication` | `policy_publication_guard_document_hash` | `policy_publication_require_document_hash` | origin |
| `policy_publication` | `policy_publication_immutable` | `reject_mutation` | origin |
| `policy_publication` | `policy_publication_no_truncate` | `reject_mutation` | origin |
| `post_remedy_watch` | `post_remedy_watch_event_times` | `post_remedy_watch_event_times` | always |
| `post_remedy_watch` | `post_remedy_watch_guard` | `post_remedy_watch_guard` | always |
| `post_remedy_watch` | `post_remedy_watch_no_delete` | `reject_mutation` | always |
| `post_remedy_watch` | `post_remedy_watch_no_truncate` | `reject_mutation` | always |
| `post_remedy_watch` | `post_remedy_watch_opening_instant` | `post_remedy_watch_opening_instant` | always |
| `principal_suspension` | `principal_suspension_immutable` | `reject_mutation` | origin |
| `principal_suspension` | `principal_suspension_no_truncate` | `reject_mutation` | origin |
| `record_event` | `record_event_immutable` | `reject_mutation` | origin |
| `record_event` | `record_event_no_truncate` | `reject_mutation` | origin |
| `record_event` | `record_event_verify` | `record_event_verify` | always |
| `record_verification_result` | `record_verification_result_no_delete` | `reject_mutation` | origin |
| `record_verification_result` | `record_verification_result_no_truncate` | `reject_mutation` | origin |
| `record_verification_result` | `record_verification_result_no_update` | `reject_mutation` | origin |
| `recovery_request` | `recovery_request_verdict_guard` | `recovery_request_verdict_guard` | origin |
| `signing_key` | `signing_key_guard` | `noema_sig.signing_key_guard` | always |
| `signing_key` | `signing_key_no_truncate` | `reject_mutation` | always |
| `tenant` | `tenant_kill_switch_guard` | `tenant_kill_switch_guard` | always |
| `tenant_class` | `tenant_class_immutable` | `reject_mutation` | origin |
| `tenant_class` | `tenant_class_no_truncate` | `reject_mutation` | origin |
| `tenant_pack_set` | `tenant_pack_set_immutable` | `reject_mutation` | origin |
| `tenant_pack_set` | `tenant_pack_set_no_truncate` | `reject_mutation` | origin |

## 7. Default privileges and extensions
`pg_default_acl` is empty. Extensions in the migrated database: `plpgsql` only; `pgsodium` is not installed in this harness (audit section 7).

## 8. Test files that name each object (lower bound of 'a test names it')
Counts are in sections 2 and 5. Objects that no test file names:
- Tables: `handoff_decision`, `record_verification_result_id_seq`
- Functions: `approval_packet_agrees_with_request`, `capability_mode_config_chain`, `capability_mode_kill_switch_t`, `capability_mode_lock_t`, `confirmation_answer_requires_packet`, `confirmation_answer_requires_request`, `confirmation_expiry_requires_expired_request`, `confirmation_request_chain`, `connector_qualification_bound`, `decision_plan_inputs_shape_ok`, `effect_slot_guard`, `exposure_used_total`, `handoff_binding_t`, `handoff_not_openable_t`, `handoff_setting_bound`, `handoff_waiting_t`, `investigation_guard`, `investigation_require_session`, `kill_switch_scope_key_fixed`, `outbox_event_lifecycle`, `policy_publication_require_document_hash`, `post_remedy_watch_event_times`, `post_remedy_watch_guard`, `post_remedy_watch_opening_instant`, `record_event_lookup_by_object`, `record_event_lookup_payload`, `verdict_event_t`
- Roles: `record_verify_result`
- Triggers: 110 of 141 (classes and the 25 guard triggers are in the audit, section 6.6)

## 9. The migration set
| File | SHA-256 |
|---|---|
| `0001_execution_and_record.sql` | `b6c0a7d751d4b571` |
| `0003_record_read.sql` | `f224dbc937864e21` |
| `0004_tenant_bound_record.sql` | `ad9bef8a33867eb2` |
| `0005_drop_untenanted_record_functions.sql` | `9aac111f8d93cd5c` |
| `0006_record_verify_and_provisioning.sql` | `d639a7f5dddf1911` |
| `0007_outcome_verdict.sql` | `023709eb7382d594` |
| `0008_evidence_tables.sql` | `25202a18c4b362e2` |
| `0010_record_tables_to_migrator.sql` | `a10e010a1a2f2f7a` |
| `0011_provision_emitter_login.sql` | `0fe4016ad4831780` |
| `0012_decision_record.sql` | `f62cd8f6483cd173` |
| `0013_receipt_signature.sql` | `1cedcdf7fbd19f26` |
| `0014_grant_spent_void.sql` | `6554a320b55508d2` |
| `0015_policy_publication.sql` | `c805b1f3c9c7cb0c` |
| `0016_record_function_hardening.sql` | `22e186381ec29a63` |
| `0017_kill_switch_set_only.sql` | `901e13027e5e7b56` |
| `0018_row_security.sql` | `f5cfce496a575d28` |
| `0019_record_event_signature.sql` | `90c2183757b82ede` |
| `0020_context_snapshot.sql` | `3274660bf43869ae` |
| `0021_memory_observation.sql` | `ec92ae4c167daac1` |
| `0023_dispatch_budget.sql` | `243180acf1854e0e` |
| `0024_policy_version_key_not_public.sql` | `f8ff4dabfece7bd6` |
| `0025_investigation.sql` | `3d92817046251409` |
| `0026_admitted_intent.sql` | `e06638add2c2c069` |
| `0027_decision_input_key.sql` | `3981aaf589d9807e` |
| `0028_confirmation_spend.sql` | `833c12e417b55079` |
| `0029_investigation_principal_ref.sql` | `9d68773fcea30fba` |
| `0030_tenant_row_security.sql` | `349804ed48c6ae76` |
| `0031_outbox_lifecycle.sql` | `cd75d9a40eeafedb` |
| `0032_confirmation_request_answer.sql` | `f66f6ea2d842656c` |
| `0033_admitted_intent_epoch.sql` | `104e1db8cda00270` |
| `0034_decision_key_confirmation_state.sql` | `207d81ce12ba46a8` |
| `0035_policy_publication_document_hash.sql` | `7c703f98cdcc34e5` |
| `0036_investigation_session.sql` | `015a70f1b4ce2031` |
| `0037_admitted_intent_epoch_path.sql` | `bc3394bca7572394` |
| `0038_decision_basis_by_outcome.sql` | `28712e26abc8c9e3` |
| `0039_investigation_verified_issuer.sql` | `de113b06df67538b` |
| `0040_decision_early_key.sql` | `3b1ecde73d39cd67` |
| `0041_grant_principal_rate_index.sql` | `634aae7afeaf44a6` |
| `0042_kill_switch_control_plane.sql` | `acc11e78eb315e03` |
| `0043_decision_early_key_escalate_only.sql` | `124da115fd8cadf5` |
| `0044_decision_clarification_index.sql` | `f1d89640b6314f2d` |
| `0045_decision_early_key_clarify.sql` | `b0c6fab160a92f4e` |
| `0046_core_explainer_emitter.sql` | `452c526169f49022` |
| `0047_freeze_clearing_decision_read.sql` | `2d2a1b76e0025840` |
| `0048_outcome_reads_intent_epoch.sql` | `78e1f4767f5fe69a` |
| `0049_effect_slot.sql` | `d633dac7830548df` |
| `0050_connector_qualification.sql` | `1a676f7f9d8c07d3` |
| `0052_exposure_meter.sql` | `65b309d6fbc63619` |
| `0053_approval_packet.sql` | `c5e8a5f09cebd03d` |
| `0054_tenant_pack_set.sql` | `beb33900c3b7cc4d` |
| `0055_kill_switch_scope.sql` | `c737e00023ec8018` |
| `0056_emitter_registry.sql` | `f631ebe8591dfeed` |
| `0058_decision_plan_inputs.sql` | `4add10b89984df8d` |
| `0059_effect_slot_findings_move_unknown.sql` | `7e4e480714d795b4` |
| `0060_effect_slot_xid_cast.sql` | `e091624e23c6c2e2` |
| `0061_exposure_meter_hardening.sql` | `ed5cc0b2d85ed372` |
| `0062_effect_slot_release_any_confirmation.sql` | `ea2390c210106fae` |
| `0063_exposure_unit.sql` | `69b8a1cc15fcdc47` |
| `0064_post_remedy_watch_and_incident.sql` | `c72fc6811fabb1be` |
| `0065_tenant_pack_set_locale.sql` | `ef34ad05a2bf6ec3` |
| `0066_post_remedy_watch_opens_at.sql` | `70e9da23884ee5e9` |
| `0067_post_remedy_watch_closes_at.sql` | `1b24fedf498dd5d3` |
| `0068_exposure_grant_expiry.sql` | `a7959bdbcd033612` |
| `0069_post_remedy_watch_opening_event_is_the_remedys.sql` | `bd11e1a296cc4f3d` |
| `0070_outcome_reads_intent_subject_ref.sql` | `5842f766f2ef2cb7` |
| `0071_approval_packet_hash_in_binding.sql` | `21739c7111c08101` |
| `0072_record_event_v6_signing_label.sql` | `f382b4c21dee9c16` |
| `0073_kill_switch_scope_epoch.sql` | `cc5f1a869de93c71` |
| `0102_outcome_receipt_refusal.sql` | `09edae523c142e57` |
| `0199_record_verification_result.sql` | `f0d6fc29a4561491` |
| `0200_capability_mode_config.sql` | `3702d5626780e159` |
| `0201_grant_mode_binding.sql` | `740de38dfc0524df` |
| `0202_operator_token_spent.sql` | `dcf4025c96ad2530` |
| `0203_tenant_class_and_control_plane_tier.sql` | `d363490f4682ff7e` |
| `0204_control_plane_pack_count.sql` | `5a5cc1b1a902b444` |
| `0205_handoff_opened.sql` | `d7531ff2865e55dd` |
| `0206_handoff_setting.sql` | `8ddd8b595c3e9c9b` |
| `0207_handoff_verified.sql` | `fb92ba472aa56d20` |
| `0208_escalated_verified.sql` | `6ddc32b60af20af4` |
| `0209_handoff_list.sql` | `10de7bedcfc8c20b` |
| `0210_control_plane_pack_set.sql` | `cc794b408063730c` |
| `0211_handoff_not_openable.sql` | `137f59d1f2e45e12` |
| `0213_confirmation_answer_approval_jti.sql` | `e3c54b8db13f9e37` |
| `0214_principal_suspension.sql` | `6fd82c1538b8dcc7` |
| `0215_confirmation_refusal_noted.sql` | `99d926f9da42ba9f` |
| `0216_principal_id_one_format.sql` | `d59f7d0421c44204` |
| `0217_mode_hold_recorded.sql` | `4563b8dd2547f040` |
| `0218_handoff_one_index.sql` | `8e762917ef71ac36` |

The digest above is over the full 64-character hashes; 16 are shown. Recompute with `git ls-tree` and `sha256sum` over `services/core/migrations/*.sql` at the pinned commit.
