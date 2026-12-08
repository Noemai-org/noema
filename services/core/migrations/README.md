# services/core/migrations

Date: 2026-12-06 · Status: 48 numbered slots, 45 files present (0002, 0009 and 0022 have no file); forward-only

## What this is for

Forward-only SQL migrations for the core database (PostgreSQL, the only authoritative store). `embed.go` embeds every `NNNN_name.sql`; `platform/db` (`db.Migrate`) applies them in file-name order, each in its own transaction, and records each in `schema_migration` with a checksum. A file that changed after it was applied, or was removed, makes `Migrate` fail. A migration is never edited after merge; a change is a new file with the next number.

## Tasks and requirements

- PLT-06 – Postgres migrations for every PERD 38.2 entity; tenant_id on every row; per-power roles – Done per tasks.csv. REQ-DATA-001, REQ-SEC-004.
- Each file cites its own task and rulings; see the ledger table in "What is done". Tasks cited there and their tasks.csv status are as listed in each row's task name; not repeated here (statuses change).
- REQ-AUD-001, REQ-EXE-001, REQ-EXE-002, REQ-VER-001, REQ-VER-003, REQ-VER-004 (from the old README).

## What is done

- The numbering ledger, as the files show it. Numbers are claimed on the ledger of noema#183 (an issue named in the file headers and in `platform/db/migration_order_test.go`; the ledger is not stored in this repository). `Migrate` has no gap check and accepts a number that arrives after a higher one; `platform/db` tests prove the catalog is the same in both orders.

| No. | File name part | What it does (from the file header) | Task or ruling cited |
|---|---|---|---|
| 0001 | execution_and_record | Execution tables, outbox, Record tables, per-power roles | PLT-06 slice (cited REQs: REQ-DATA-001, REQ-AUD-001) |
| 0002 | (no file) | Reserved for noema#94; that work landed as 0014. A held copy of the guard is `testdata/0002_grant_spent_void.noema94.sql` | DEBT-01 test |
| 0003 | record_read | `record_read` role and `record_read_chain` | REC-03 |
| 0004 | tenant_bound_record | Login-to-tenant mapping; tenant taken from `session_user` | DEBT-04 |
| 0005 | drop_untenanted_record_functions | Drops the three functions that took a tenant argument | DEBT-04 |
| 0006 | record_verify_and_provisioning | `record_verify` grants; `provision_tenant_login` | DEBT-04, REC-05 |
| 0007 | outcome_verdict | `outcome_verdict`, `outcome_watch`, `outcome_record_verdict` | OUT-01 |
| 0008 | evidence_tables | `evidence_payload`, `evidence_item` | EVD-01 |
| 0009 | (no file) | Gap accepted by `Migrate`; a test comment names `decision_login_tenant()` as migration 0009 but no such file is present | not recorded |
| 0010 | record_tables_to_migrator | Record tables owned by `noema_migrator` | EXE-08 slice A, DEBT-05 |
| 0011 | provision_emitter_login | `provision_emitter_login` | EDG-01, DEBT-07 |
| 0012 | decision_record | `decision_record`; grants require an ALLOW decision | TRU-05 |
| 0013 | receipt_signature | Database-side Ed25519 verification of receipts | EXE-08 slice B, DEBT-01 |
| 0014 | grant_spent_void | Grant moves ISSUED to SPENT, VOID or EXPIRED (renumbered from 0002) | noema#94, REQ-EXE-004 |
| 0015 | policy_publication | Policy versions a tenant has published | TRU-08 |
| 0016 | record_function_hardening | Pins `search_path` on Record definer functions | ruling A6 |
| 0017 | kill_switch_set_only | Only a person clears a tenant kill switch | REC-05 |
| 0018 | row_security | Row-level security (FORCE) on Execution, Outcome and Record tables | ruling A6, REQ-SEC-004 |
| 0019 | record_event_signature | Database-side verification of Record events | REC-08 |
| 0020 | context_snapshot | `context_snapshot` and the `evidence_verify` login grants | EVD-03 |
| 0021 | memory_observation | Operational memory | MEM-01 |
| 0022 | (no file) | Reserved on the ledger "for another" PR per the 0023 header; no file present | not recorded |
| 0023 | dispatch_budget | Dispatch budget enforced by the database | RCV-02, ruling A153 |
| 0024 | policy_version_key_not_public | `policy_version_key(text)` no longer executable by PUBLIC | TRU-08 follow-up, A165 |
| 0025 | investigation | `investigation` table | STM-01 |
| 0026 | admitted_intent | Admitted-intent store | ruling A151, REQ-INT-001 |
| 0027 | decision_input_key | One decision per input tuple | TRU-05 follow-up, A172, A186 |
| 0028 | confirmation_spend | Confirmations an ALLOW may follow; single-use spend | TRU-07 follow-up, A230, A233 |
| 0029 | investigation_principal_ref | Investigation names its principal | STM-01, A243 |
| 0030 | tenant_row_security | Row security on `tenant` | SEC-08, closes DEBT-43 |
| 0031 | outbox_lifecycle | Outbox PENDING to DISPATCHED | PLT-08 |
| 0032 | confirmation_request_answer | Confirmation request and approver answer store | TRU-12 |
| 0033 | admitted_intent_epoch | Logical resolution epoch of an admitted intent | ruling A345 S1 |
| 0034 | decision_key_confirmation_state | Decision key includes confirmation state | TRU-07 follow-up, A366 |
| 0035 | policy_publication_document_hash | Hash of the policy document on the publication row | TRU-02 |
| 0036 | investigation_session | Investigation stores role and authn reference | STM-05, A441 |
| 0037 | admitted_intent_epoch_path | Increment path of the epoch | DEBT-54, A520 |
| 0038 | decision_basis_by_outcome | Basis keys by outcome | TRU-05, A574, A577 |
| 0039 | investigation_verified_issuer | Investigation stores the verified issuer | STM-07, A584 |
| 0040 | decision_early_key | `turn_id` and `principal_id` for early decisions | TRU-10, A663 |
| 0041 | grant_principal_rate_index | Index for the per-principal rate check | TRU-11, A630 |
| 0042 | kill_switch_control_plane | Control-plane kill switch function | EXE-06 |
| 0043 | decision_early_key_escalate_only | Early key limited to ESCALATE and REJECT (name kept, A780) | TRU-10, A709 |
| 0044 | decision_clarification_index | Index for the clarification lookup | AMB-03, A779 |
| 0045 | decision_early_key_clarify | Early key also allows CLARIFY | TRU-10, A795 |
| 0046 | core_explainer_emitter | `core-explainer` emitter identity | CON-01, A787, A798 (renumbered, A809) |
| 0047 | freeze_clearing_decision_read | `freeze_clearing_decision_t` | EXE-06, A799, A802 (renumbered, A809) |
| 0048 | outcome_reads_intent_epoch | Outcome login reads four columns of `admitted_intent` | STM-01 follow-up, A798 |
- Tests live in `platform/db`: `migrate_test.go`, `migration_order_test.go` (upgrade from a database holding 0001 to 0010 and 0017), `tenant_isolation_test.go`, plus a test per migration (`record_read_test.go`, `grant_void_test.go`, `decision_early_key_test.go`, `emitter_provision_test.go`, and others).
- Data-only `testdata/`: `0002_grant_spent_void.noema94.sql`, a held copy of the guard used by `platform/db/sig_test.go`. It is not applied by `Migrate` and has no README.

## What is not done

- Tables the old README listed as not built (`principal_ref`, `session`, `intent_object`, `plan`) are still not found in any migration.
- Foreign keys from `decision_grant` to `plan` do not exist.
- The ledger itself (noema#183) is outside this repository; this README cannot confirm which numbers are free.

## Blockers and constraints

- No migration after 0001 creates a role (`TestNoMigrationAfter0001CreatesARole`): the migrating role is NOCREATEROLE and `deploy/compose/postgres/init.sh` creates every role. Forward-only, never edited after merge, never renamed (AGENTS.md section 7; A780). `tenant_id` on every row, `NOT NULL` by default, no `ON DELETE CASCADE`, `timestamptz`, money as integer minor units.
- Every new tenant table must pass `TestEveryTenantTable...` (AGENTS.md section 15, lesson of 2026-12-05). Migrations get an independent read (A685); Tier 1 includes migrations and key or identity paths (AGENTS.md section 11). The later PR to merge renumbers on a clash (A34); content unchanged.
- No industry or country term in migrations (INV-14). Noema code never reads the Temporal database.

## What it needs

- PostgreSQL with the `pgsodium` extension for the signature migrations (0013, 0019; the CI database has it); `deploy/compose/postgres/init.sh` to create roles first; a Steward-assigned number from the ledger for any new file.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| platform/db | `db.Migrate` applies the files and holds the tests | [services/core/platform/db](../platform/db) |
| record/chain | Record functions used from Go | [services/core/record/chain](../record/chain) |
| orchestrator/investigations | tables 0025, 0029, 0036, 0039 | [services/core/orchestrator/investigations](../orchestrator/investigations) |
| deploy/compose | role creation and the database | [deploy/compose](../../../deploy/compose) |
| embed.go | embeds the SQL | [services/core/migrations/embed.go](embed.go) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./platform/db/...` (starts a throwaway PostgreSQL via `internal/testpg`, or uses `NOEMA_TEST_DATABASE_URL`); before pushing a migration also `go test -run TestEveryTenantTable ./platform/db`. `make test` runs everything.

## Sources and gaps

- Read: old README (all), file listing, first lines of every file without an entry in the old README, `embed.go`, `platform/db` test names, git log.
- Not recorded: why 0009 has no file (the old README says "the gap at 0009 is accepted"); who holds 0022.
- Contradiction fixed: the old README said row-level security is not used; migrations 0018 and 0030 use it. Many migrations (0013 to 0016, 0018 to 0037, 0039, 0041) had no entry in the old README; the ledger table adds one line each from the file headers, not a full description.

## Earlier notes (kept from earlier sessions)

Forward-only SQL migrations, never edited after merge (AGENTS.md section 7, PERD §38; task PLT-06). The files are embedded by `embed.go` and applied by `platform/db` (`db.Migrate`): in file-name order, each in its own transaction, recorded in `schema_migration` with a checksum. A file that changed after it was applied, or was removed, makes `Migrate` fail.

**Implements.** REQ-DATA-001, REQ-AUD-001, REQ-EXE-001, REQ-EXE-002, REQ-VER-001, REQ-VER-003, REQ-VER-004.

### What is built

`0001_execution_and_record.sql`, the slice of PERD §38.2 that the first end-to-end case needs:

| Table | Mutability |
|---|---|
| `tenant` | mutable (the kill switch); written by the administrator role only |
| `decision_grant` | the contract object never changes; only `status` moves, once, to a final state (trigger); `execution_rw` holds `UPDATE (status)` and nothing else |
| `grant_spend` | insert-only; unique on `grant_id` and on `nonce` (single use, INV-30) |
| `idempotency_record` | mutable `attempt`, `status`, `external_ref`; key, action and parameters never change; the attempt only moves forward |
| `execution_receipt` | insert-only; unique on (`grant_id`, `attempt`) |
| `recovery_request` | `execution_rw` inserts, `trust_rw` updates `status`; unique per grant |
| `outbox_event` | `orchestrator_rw` marks it dispatched |
| `record_event`, `record_chain_head` | `record_event.schema_version` is "3.0" (`record-event.v3`; `written_by` is an emitter and `actor` a principal, PERD v1.17 §32.1); owned by `record_append`; no power holds any privilege; reached only through `record_lock_head_t` and `record_insert_t` (writes) and `record_read_chain_t` (reads), which take the tenant from the login (0004) |

`0003_record_read.sql` (REC-03, approved escalation E1 of 1 Nov 2026): the role `record_read` (NOLOGIN) and the function `record_read_chain(tenant)`, owned by `record_append`. `EXECUTE` is revoked from PUBLIC and granted only to `record_read`, which holds nothing else on the Record. It is numbered `0003` because noema#94 holds `0002`. `Migrate` has no gap check: it applies every unapplied file in name order, so a database migrated to `0003` takes a later `0002` after it. `platform/db/record_read_test.go` proves that both orders give the same privileges.

`0004_tenant_bound_record.sql` and `0005_drop_untenanted_record_functions.sql` (DEBT-04 option A): the `tenant_login` table maps each LOGIN role to one tenant and one power; `record_lock_head_t()`, `record_insert_t(...)` and `record_read_chain_t()` find the tenant with `session_user`, which a caller cannot change (not by `SET ROLE`, and only a superuser by `SET SESSION AUTHORIZATION`); `record_insert_t` also refuses an event whose body names another tenant. `0005` drops the three functions that took the tenant as an argument. A deployment creates one LOGIN role per tenant and power (for example `execution_rw__ten_aa`, a member of `execution_rw`) and one `tenant_login` row for it.

`0006_record_verify_and_provisioning.sql` (DEBT-04 option A, slice 3): grants the group role `record_verify` SELECT on the Record, the chain heads and the tenant list, and UPDATE on `tenant.kill_switch` only (the verification job, REC-05); and adds `provision_tenant_login(login, power, tenant)`, callable only by the migrating role, which maps an existing login to a tenant after checking that it can log in and belongs to its power's group.

**No migration after 0001 creates a role** (`TestNoMigrationAfter0001CreatesARole`): the migrating role (`noema_migration_login` in Compose) is NOCREATEROLE. `deploy/compose/postgres/init.sh` creates every role, and a migration that needs one checks that it exists and stops with a message that says where to create it. 0001 predates the rule; its guarded creation does nothing when `init.sh` has run first. A database that was initialised before this rule needs the roles created by hand once (initdb scripts run only on an empty volume).

Per-power roles (NOLOGIN): `trust_rw`, `execution_rw`, `outcome_rw`, `record_append`, `evidence_rw`, `orchestrator_rw` (0001) and `record_read` (0003). The deployment maps its login roles to them. The migrating role must be a superuser or able to hand objects to `record_append`.

`0007_outcome_verdict.sql` (OUT-01). Numbering: `0002` is reserved for noema#94, `0003` is the `record_read` migration and `0004` to `0006` are DEBT-04's (noema#145); OUT-01 took `0007` so that no two migrations share a number. The migrator applies by name and accepts a gap (tested on a fresh database and on an upgrade where `0002` arrives after `0007`).

| Object | Rule |
|---|---|
| `outcome_verdict` | insert-only; one verdict per `(tenant_id, verification_id)` (a redelivery of `outcome.verify` finds it); ACHIEVED needs a true predicate and at least one evidence read; NOT_ACHIEVED needs a false one (outcome-verdict.v1) |
| `outcome_watch` | one per PENDING_EXTERNAL verdict, with a deadline at or after its first check; never deleted; only `status` and `next_check_at` may change (OUT-03) |
| `recovery_request` | now from a void grant **or** a non-ACHIEVED verdict, exactly one (`grant_id` XOR `verdict_id`); privileges unchanged: Execution cannot forge a verdict-sourced request (a guard trigger and the unique `verdict_id` refuse it) |
| `outcome_record_verdict(...)` | the only write path for the three tables above; it refuses a call from a login that also holds another per-power role (it checks `session_user`, so `SET ROLE outcome_rw` from a superuser or a multi-power login is refused); it refuses a verdict whose correlation is not the receipt's grant's or whose signed document disagrees with its columns on any field both hold (ids, verdict, evidence reads, predicate result, instant, signature); `SECURITY DEFINER`; `EXECUTE` for `outcome_rw` alone; `outcome_rw` has no INSERT, UPDATE or DELETE on them |
| deferred constraint trigger | at commit, for every inserter: a verdict has a recovery request exactly when it is not ACHIEVED, and a watch exactly when it is PENDING_EXTERNAL |

**Deployment rule.** Outcome's login holds the `outcome_rw` power and no other per-power role, and connects as that login (then `SET ROLE outcome_rw`). `outcome_record_verdict` authenticates the calling login this way; a superuser or a login that also holds `trust_rw`, `execution_rw`, `evidence_rw` or `orchestrator_rw` is refused with `42501`.

**Known limit (accepted, DEBT-03; until REC-08, REQ-AUD-006).** Anyone holding Outcome's own login credential can call `outcome_record_verdict`. The function bounds what is written (a well-formed verdict with its request, watch and events), not who wrote it. Signed Record events close this: the database will refuse an event whose signature does not verify against Outcome's trusted public key.

`0012_decision_record.sql` (TRU-05, numbered 0012 by Founder decision D12 of 7 Nov 2026; if merge order changes the later PR renumbers, ruling A34; main has 0010 and 0011, the gap at 0009 is accepted by `Migrate`; it was 0008 on 4 Nov and 0009 after noema#167 took 0008): the `decision_record` table (PERD §38.2: insert-only; the signed document must agree with the outcome, decision ID and tenant columns, by a CHECK, a Trust login writes only for the tenant it is mapped to in `tenant_login` (a trigger on `session_user`, like the Record and noema#167), Trust, Execution and Outcome logins read only their own tenant's rows (row-level security on the same mapping; the owner and the administrator are not subject to it), and a grant's signed document must name the decision and tenant of its columns; `trust_rw` inserts and selects, `execution_rw` and `outcome_rw` select, nobody updates, deletes or truncates, enforced by triggers even for the owner) and the trigger `decision_grant_requires_allow`: a `decision_grant` row is refused unless a `decision_record` of the same tenant and decision ID exists with outcome ALLOW (REQ-TRU-008: grants where the decision is not ALLOW: 0; the Record comes first). Ruling of 8 Nov 2026 on noema#329 adds four rules enforced in the database: a record's document must carry `intent_id`, `correlation_id`, `policy_version`, `intent_hash`, `issued_at` and `expires_at` (a CHECK, `decision_record_bound_fields`; `expires_at` after `issued_at`), and a grant must carry its record's `intent_hash` and `policy_version` and must not expire after the record (by its document and by its `expires_at` column). Tests that insert a record or a grant directly append `testpg.BoundFieldsSQL` and `testpg.GrantBoundSQL` (`internal/testpg`). Tests that insert grants directly now insert the decision first (`platform/db`, `execution/ledger`, `execution/e2e`).

### Not built (reconciled 2026-12-06)

The old list ("principal_ref, session, investigation, intent_object, decision_record, plan, context_snapshot...") is partly out of date: `decision_record`, `investigation`, `context_snapshot` and `admitted_intent` now exist (0012, 0025, 0020, 0026). Not found as tables in any migration: `principal_ref`, `session`, `intent_object`, `plan`. Row-level security is used (0018, 0030 and per-table policies in later files); the guard test is `platform/db/tenant_isolation_test.go` (`TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`).

### Tests

`go test ./platform/db/...` from `services/core/`. They start a throwaway PostgreSQL server (`internal/testpg`), or use `NOEMA_TEST_DATABASE_URL` if it is set.

`0008_evidence_tables.sql` (EVD-01 slice 2a): `evidence_payload` and `evidence_item` (PERD 38.2, SoT 43.5), insert-only by trigger, an item pointing at a payload of its own tenant by a composite key; `evidence_rw` writes (a trigger binds each write to the tenant and power of the login, `session_user`), `trust_rw` and `outcome_rw` read; row-level security limits every read and write to the login's own tenant. Numbered 0008 because 0007 is the Outcome verdict migration (OUT-01); migrations apply by name, so the gap is harmless.

`0010_record_tables_to_migrator.sql` (EXE-08 slice A, closes DEBT-05): `record_event` and `record_chain_head` are owned by `noema_migrator` instead of `record_append`; `record_append` keeps INSERT and SELECT on the event table and SELECT, INSERT and UPDATE on the head table as grants its definer functions need; `record_append` loses `CREATE` on `public`. The role `noema_migrator` is created by `init.sh` (checked, never created, by the migration). A later migration that must hand a function to `record_append` grants `CREATE ON SCHEMA public` to it at its start and revokes it at its end, in the same transaction. Numbers 0008 and 0009 are taken by open pull requests (noema#167, noema#168).

`0011_provision_emitter_login.sql` (EDG-01, DEBT-07): `provision_emitter_login(login, tenant, emitter)` binds a login in the group `record_emitter` to one emitter that is not a power (`tenant_login.power = 'record_emitter'`, `emitter` set). Callable only by the migrating role. It refuses a role that cannot log in, one that is not in `record_emitter` or is also in any power, read or verify group, an emitter outside the shape `^[a-z][a-z0-9-]*$`, and the identity of a power. An emitter with no login (model-service, the adapters; OD-P-73) cannot be written.


`0017_kill_switch_set_only.sql` (REC-05, Founder decision D5 of 7 Nov 2026; number 0017 by the merge order of 8 Nov 2026): a `BEFORE UPDATE OF kill_switch` trigger on `tenant` (`ENABLE ALWAYS`) refuses a true to false change by every login that is not a superuser, whatever its role and whatever it has been granted (review F1 on noema#265). The verifier sets the switch, only a person clears it; EXE-06 adds the control plane's ops login to the rule in its own migration (ruling A71). A superuser can still clear: it is the operator's own credential, no service login is a superuser (tested), and that only a person holds it is an operating rule. The Go verifier is unchanged.

`0038_decision_basis_by_outcome.sql` (TRU-05; rulings A574 and A577, interim; INV-03, INV-17, INV-21, INV-25): the basis of a Decision Record is three required keys (`evidence_snapshot_id`, `policy_version`, `evidence_freshness`), null for an outcome reached before the evaluation (REJECT, CLARIFY, WAIT, ESCALATE, UNKNOWN) and non-null for ALLOW and CONFIRM; no outcome omits a key. `decision_record_bound_fields` is recreated without its policy-version clause, `decision_record_basis_by_outcome` is the new CHECK, and the two input-tuple unique indexes (0027, 0034) are rebuilt over `COALESCE` so a null basis is still one decision per input tuple (A186). The immutability triggers and grants are untouched, and no row is written. The Writer does not yet record an early outcome (A578).

`0040_decision_early_key.sql` (TRU-10; rulings A663, A581 and A590, interim; INV-03, INV-17, INV-21, INV-25): `decision_record` gains `turn_id` and `principal_id`, both NULL for every decision but an early one (an ESCALATE reached before the evidence and the policy were evaluated, recorded with its basis null, 0038): the turn is the client's request ID (a lower-case UUID) and the principal is the verified one. One CHECK (`decision_record_early_key_shape`) keeps them a pair, well formed, off ALLOW and CONFIRM and only with a null snapshot; `decision_record_input_state_key` and `decision_record_input_confirmed_key` are rebuilt over them with COALESCE (state key first, so a double violation is still reported against it), as 0038 did for the basis, so a new turn is a new input and a decision with neither is keyed as before. No contract change: the columns are not members of the signed document.

`0042_kill_switch_control_plane.sql` (EXE-06; REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; ruling A71, A633 and A666, interim, relayed, not yet committed): the control plane sets and clears a tenant's kill switch through the tenant's admin emitter login (migration 0011, the emitter `admin`). `kill_switch_apply_t(on boolean) RETURNS boolean` (SECURITY DEFINER, owner `record_append`, EXECUTE for `record_emitter`) changes the switch of the calling login's own tenant, takes no tenant argument and returns the previous state; `admin_login_tenant()` names the tenant of an admin emitter login by `session_user`; `tenant_kill_switch_guard` (0017) gains one way through for a clear (a definer-owned statement of `record_append` on behalf of that tenant's admin login), and a superuser still clears; `tenant` gets two policies for `record_append` (SELECT and UPDATE) matching the admin login's own tenant. No role is created, no login has a new privilege on `tenant`, and no row is written. `execution/controlplane` appends the Record events in the same transaction.

`0043_decision_early_key_escalate_only.sql` (TRU-10; ruling A709, interim, relayed; PERD REQ-TRU-010; INV-03, INV-17, INV-21, INV-25): the CHECK `decision_record_early_key_shape` of 0040 is replaced by one of the same shape in which a decision that names a turn and a principal must be an `ESCALATE` or a `REJECT` (was: any outcome but ALLOW and CONFIRM; A680 records a T1 to T9 refusal as a REJECT keyed by the turn). The database now refuses a turn on CLARIFY, WAIT and UNKNOWN too. No index, row or trigger changes; the new CHECK is validated against every existing row. Tests: `platform/db/decision_early_key_test.go`. **File name (A780, interim, relayed):** the name keeps `escalate_only`, which is the name of A709's first reading; the CHECK allows exactly `ESCALATE` and `REJECT` (A680, A761). A migration is never edited or renamed after it is merged and the name is no part of the schema, so the name stays and this note is the record.
`0044_decision_clarification_index.sql` (AMB-03; ruling A779, interim, relayed; REQ-AMB-005, REQ-TRU-003; INV-12): the named index `decision_record_clarification_idx` on `(tenant_id, json -> 'clarification' ->> 'clarification_id')`, partial on `outcome = 'CLARIFY'`, for the lookup of a question by the id inside its Decision Record (`trustpg2.Clarifications.ByID`). Not unique: it adds a lookup and no write rule, and the reader refuses an id that two records carry. It changes no table, role, grant, policy or trigger, and Voice reads the same record. The number is the next free after 0043 (#1021); the later PR to merge renumbers (A34).

`0045_decision_early_key_clarify.sql` (TRU-10; ruling A795 item 1, interim, relayed; PERD REQ-TRU-010, REQ-AMB-001; INV-03, INV-17, INV-21, INV-25): the CHECK `decision_record_early_key_shape` of 0043 is replaced by one that is byte-identical except that a decision that names a turn and a principal may be an `ESCALATE`, a `REJECT` or a `CLARIFY` (an early CLARIFY asks for a missing slot before evidence is read, A563). WAIT, UNKNOWN, ALLOW and CONFIRM still cannot name a turn; the pair, the UUID and `usr_` forms, the null snapshot and the fail-closed `coalesce` are unchanged. The new CHECK is wider, so every existing row still passes. Each migration file runs in one transaction (`platform/db/db.go`, `applyOne`), so the DROP and the ADD commit together. The number 0045 is the next free one after #1084's 0044; renumber at merge if another PR takes it, content unchanged. Voice's independent read (A796 condition 3).

`0046_core_explainer_emitter.sql` (CON-01; ruling A787 and A798, interim; Tier 1): `core-explainer` joins `noema_sig.signing_identity` (so a signing key of that identity can be registered and its events verified) and the closed list of `provision_emitter_login` (so its per-tenant login is bound with power `record_emitter` and emitter `core-explainer`). The function is dropped and recreated as in 0011, with the same owner and grants. No row changes; the key and the login files are provisioned from the names in `record/chain/README.md`.

`0047_freeze_clearing_decision_read.sql` (EXE-06; ruling A799 and A802, interim; Tier 1): one SECURITY DEFINER function, `freeze_clearing_decision_t(decision_id)`, for the tenant's admin emitter login: the decision's outcome, correlation and `freeze_event_id` of that login's own tenant, and nothing else. A column grant and a tenant-matching SELECT policy on `decision_record` for `record_append`, the owner. No other login gains a read. (0046 is the core-explainer emitter, #1098.)

`0048_outcome_reads_intent_epoch.sql` (STM-01 follow-up; ruling A798, interim, relayed; A740, A776; REQ-VER-001, REQ-SEC-004; INV-04, INV-12, INV-19, INV-21; the number is a claim, 0044 being noema#1084's: the later pull request renumbers, A34, and `Migrate` accepts a gap): `outcome_rw` gets SELECT on four columns of `admitted_intent` (`tenant_id`, `intent_id`, `intent_hash`, `logical_resolution_epoch`) and nothing else of it (not the document, the correlation id or the subject reference; no write), and the row policy `admitted_intent_read` is widened to that login, so the outcome reader gives the epoch stored with the decision's intent instead of the core reading the case list live at verification time. The table-level privileges 0026 pinned are unchanged (a column-level grant). Verified in CI (needs pgsodium): `TestTheOutcomeLoginReadsOnlyTheEpochColumnsOfAnAdmittedIntent`. Independent migration read: Tier 1 (Voice's, A780).

`0049_effect_slot.sql` (EXE-14 slice 1; REQ-EXE-009; INV-31, INV-37, INV-12, AGENT-08; ruling A851, A859, A860; P0, SR reads the schema; the number is a claim, ruling A34): the `effect_slot` table, one row per `(tenant_id, slot_key, slot_epoch)` (exactly that unique key; `capability_id` and `logical_key` are attributes, never key). The holder is `(capability_id, logical_key)`: a retry of the same logical write keeps its slot under a new grant while it is RESERVED; any other holder, another capability on the same original included, gets REMEDY_SLOT_TAKEN. States RESERVED, DISPATCHED, APPLIED, UNKNOWN, RELEASED; APPLIED is final; an unknown outcome keeps the slot held. Absence comes from an Outcome finding (A888): `effect_slot_finding`, written only by `effect_slot_record_finding` (EXECUTE for `outcome_rw`; a finding from the future, from before the slot's last transition, with no read reference, or for a slot that was never dispatched, is APPLIED or is released is refused). A slot is released only by `effect_slot_release(slot, epoch, grant, decision, finding)` inside the spend transaction of a new grant (the `grant_spend` row's xmin is the current transaction; a savepoint spend is refused), on an ALLOW decision that is not the holder's own, a grant of that decision that is not the slot's last grant, a finding of this slot and a decision recorded after the finding; DISPATCHED and UNKNOWN are releasable, RESERVED and APPLIED are not; the release has no timestamp argument and stores the decision, grant and finding (a RELEASED row without all three is refused by the table); a slot that is already released is never released again and its evidence never changes; the next epoch can then be reserved by any holder. `effect_slot_reserve` returns `result`: RESERVED, VERIFY_BY_KEY (same key, DISPATCHED or UNKNOWN), ALREADY_CORRECTED (same key, APPLIED) or REMEDY_SLOT_TAKEN (any other key). The only writers are `effect_slot_reserve`, `effect_slot_advance` and `effect_slot_release` (SECURITY DEFINER, EXECUTE for `execution_rw` alone, the tenant taken from the login's `tenant_login` row with power `execution`) and `effect_slot_record_finding` (EXECUTE for `outcome_rw` alone, power `outcome`); `execution_rw` holds SELECT only, row security scopes it to the login's tenant (FORCE), and no row is deleted, truncated or re-keyed (triggers, even for the owner). Under REPEATABLE READ or SERIALIZABLE a conflict whose winner the snapshot cannot see is a serialization failure (40001). Slice 2 calls the reservation inside the spend transaction and appends EFFECT_SLOT_RESERVED and EFFECT_SLOT_RELEASED (record-event.v4, CON-10). Tests: `platform/db/effect_slot_test.go` (a concurrent property test among them). `effect_slot_reserve` refuses a call unless the decision is a recorded ALLOW decision of the tenant, the grant is that decision's and its `grant_spend` row is this transaction's own (Codex P2 on #1181). Ruling A921: `effect_slot_release` also requires the releasing decision's `evidence_finding_ref` (decision-record.v3, read from the stored signed document) to equal the finding stored with the release, and the releasing grant's `slot_key` (decision-grant.v2, read from the stored document) to equal the slot's key; the finding is bound to one key and epoch, so another slot's or another epoch's grant, decision or finding releases nothing; a document without the member is refused (fail closed). VERIFY_BY_KEY stays an internal typed result, not a contract error code; a spend inside a savepoint is refused (tests). Ruling A944 (amends A921): the release also compares the releasing grant's `slot_epoch` (read from the stored grant document; missing fails closed); `effect_slot_reserve` requires the grant's `slot_key` to equal the slot key; `effect_slot_advance(slot, epoch, to, grant)` allows only RESERVED to DISPATCHED and DISPATCHED to APPLIED or UNKNOWN, and only for the holding grant (the slot's last grant).

`0052_exposure_meter.sql` (TRU-17 slice 2, 5 Dec 2026; REQ-TRU-014, REQ-SEC-004, REQ-AUD-001; INV-31, INV-32, INV-12; AGENT-16; the number is TRU-17's claim, 0053 being CON-12's and 0054 TRU-19's: the later pull request renumbers, A34): the per-tenant exposure meter, read and updated in the database inside the spend transaction and never cached. `exposure_envelope` holds the limit of one tenant and currency (provisioned by the migrating role through `provision_exposure_envelope()`; the number is Founder data, never code); `exposure_entry` holds one insert-only row per reserved decision, and the meter's `used` is the sum of its entries. `exposure_reserve(currency, amount, decision)` is the only writer of an entry and is callable by `trust_rw` alone: under an advisory lock on the tenant and currency it refuses a reservation past the limit (SQLSTATE `23X01`; exactly the limit is allowed), a missing envelope (`23X02`: an unreadable meter is not eligible), and a malformed amount or currency (`23514`); a replay of the same decision counts once, and a replay with another amount or currency is refused (`23505`). The tenant is the login's (`decision_login_tenant()`), never an argument. `exposure_read(currency)` (`SECURITY DEFINER`, filtered on the tenant of `session_user`) gives the caller's own row or none. No table is ever updated, deleted or truncated. `exposure_envelope` is a registry like `tenant_login` (A920, 6 Dec 2026): no row security and no privilege for any power role, because the migrating role is not a superuser in the deployment and a forced policy admitted no provisioning insert (C2's P1 on noema#1184); the entry, release and late-success tables keep forced row security on the login's tenant. `EXPOSURE_RECORDED` needs the record-event version of REC-16 and REC-17 and is not written here. A893 (DEC-2026-12-05-architect-rulings-a882-a907): `exposure_release(decision, reason)` gives room back for `WATCH_CLOSED` (the late-arrival watch closed with no late success) or `REMEDY_UNDONE` (CORRECTION_CONFIRMED) and `exposure_record_late(decision)` records a late success, after which the room stays taken until the remedy is undone; both are rows beside the insert-only reservation (`exposure_release`, `exposure_late_success`), counted once, per tenant, for Trust alone. The Record events EXPOSURE_RELEASED and EXPOSURE_RECORDED are appended by Trust's recorder over record-event.v4 and are not written here.

`0054_tenant_pack_set.sql` (TRU-19, N16, 5 Dec 2026; REQ-TRU-016, REQ-SEC-004, REQ-AUD-001; INV-14, INV-16; the number is a claim, 0052 and 0053 being TRU-17's and CON-12's: the later pull request renumbers, A34): the `tenant_pack_set` table, one row per pack a tenant is bound to, keyed by `pack_ref` (`<vertical>@<version>`) with the manifest hash that was verified at binding. A tenant has several rows (two packs run in one tenant) and at most one version of a vertical (unique on tenant and vertical). Written only by `bind_tenant_pack(tenant, pack_ref, manifest_sha256)`, which only the migrating role may call (EXECUTE revoked from PUBLIC); `bound_by` is the calling login (`session_user`). Insert-only for every role. A registry table like `tenant_login` (A920, 6 Dec 2026): no row security and no privilege for any power role, because the migrating role is not a superuser in the deployment and a provisioning write for any tenant cannot be bound to a login's tenant (SR's P1 on noema#1188: the forced policy refused the owner's insert). `trust_rw` alone reads, through `tenant_pack_set_of_login()` (`SECURITY DEFINER`, no tenant argument, filtered on the tenant of `session_user`). `trust/packset` checks that every bound pack is verified and fails the load when one is not.

`0056_emitter_registry.sql` (REC-17; REQ-AUD-008; number by A902; Tier 1; independent read EL, A906): the table `emitter_registry` (`emitter`, `login_power`, `holds_signing_key`, `basis`, `registered_at`) holds the emitters the database accepts, and `noema_sig.signing_identity` and `provision_emitter_login` read it instead of the lists written into their bodies. It seeds exactly what was accepted before. `tenant_login.emitter` references it. It has no `tenant_id` (an emitter name is platform-wide, as `signing_key` is). Owned by `noema_migrator`; append-only by triggers; no power or runtime login holds any privilege; `record_append` holds SELECT. Adding an emitter is an `INSERT` by the migration role, then `provision_emitter_login` and, if it signs, `key_register`. The core's own closed set (`record/chain/actors.json`) and the contract enum are unchanged. A later migration must add an emitter as a row and must not restore a list in either function.

`0060_effect_slot_xid_cast.sql` (EXE-14 fix; REQ-EXE-009, REQ-SEC-004; INV-31, INV-37, AGENT-08; ruling A1006, A920; the number is a claim, ruling A34; P0, SR reads the schema): `effect_slot_reserve` and `effect_slot_release` compared `grant_spend.xmin` with `pg_current_xact_id()::text::xid`, which raises "value out of range for type xid" once the transaction counter passes 2^32 - 1 (every reserve and release then refuses). The migration reads each function's stored definition, replaces that cast by `pg_catalog.pg_current_xact_id()::pg_catalog.xid` (the low 32 bits, no error) and replaces the function in place: signature, owner, grants, SECURITY DEFINER and search_path unchanged, nothing else in the body changes. It refuses to finish unless both functions hold the direct cast and no text cast. It patches the stored text, not a copy of a body, so it is correct after 0059 (noema#1380, which re-creates `effect_slot_release`) in either merge order. 0049 is not edited.
