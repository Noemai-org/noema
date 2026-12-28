# Schema security audit at migration 0218

**27 Dec 2026 (Core Engineer 1, C1), for the Security Reviewer.** Status: draft until SR reads it. As-built, not authority: the SoT, the PERD and the rulings decide. SYNTHETIC test database only. Answers F-001 of the Codex report, confirmed by C1 and SR: the row-security notes in this folder were dated migrations 0001 to 0014, and `main` was at 0218.

## 1. What this replaces, and what it does not

This document and its [generated inventory](schema-security-inventory-0218.md) supersede, for the question "who can reach what in the database", the notes dated at 0001 to 0014:

| Older note | Dated | What it keeps being good for |
|---|---|---|
| [`record-paths-audit.md`](record-paths-audit.md) | 6 Nov 2026, migrations 0001 to 0014 | The reasoning of ruling A20 and the first list of paths. Its role table is replaced by section 5 below. |
| [`decision-tables-row-security-audit.md`](decision-tables-row-security-audit.md) | 6 Nov 2026, migration 0012 | How the two decision tables were first audited, and the `outcome_record_verdict` search-path gap it found. |
| [`decision-tables-row-security-audit-delta-exposure-release-expired-grant.md`](decision-tables-row-security-audit-delta-exposure-release-expired-grant.md) | 11 Dec 2026 | A delta note, kept as it is. |

They stay in the repository as historical evidence and are not edited, except for one banner line at the top of each that points here. `record-provenance-audit.md` is about what the stored Record carries, not about roles, and is not superseded.

## 2. Pin

- Repository `noema`, `main` at `591cd4875f0d63cf95887cb25cd25c29397fad9c` (27 Dec 2026, after noema#1895).
- 88 migration files in `services/core/migrations/`, highest `0218_handoff_one_index.sql`. Digest of the set: `64b998f12e05def716cc522291d511415fa7016270ff73086009816d3b651d7d`. To recompute it: from `services/core/migrations`, `LC_ALL=C sha256sum *.sql | LC_ALL=C sort -k2 | head -c -1 | sha256sum`. The per-file hashes are in section 9 of the inventory.
- Migrations that are not on `main` (0219 to 0227 in open pull requests) are not part of this audit. Section 8 lists what they will change.

## 3. What I read, what I ran, what I could not run

**Read**
- The catalog the migrations produce (Appendix A). I did not read all 88 migration files line by line for this audit; the catalog is the evidence.
- Migration files only where a finding needed the source: `0067_post_remedy_watch_closes_at.sql` (it creates `record_event_lookup_by_object` and `_payload`), `0011`, `0042` and `0056` (the admin emitter), and the files of section 8 in their pull requests. `deploy/compose/postgres/init.sh` against `services/core/internal/testpg/testpg.go` (the roles).
- The guard tests of `services/core/platform/db`: `record_paths_test.go`, `definer_search_path_test.go`, `tenant_matrix_test.go`, `tenant_matrix_spec_test.go`, `tenant_role_coverage_test.go`, `tenant_isolation_test.go`, `tenant_reach_test.go`, `tenant_session_state_test.go`, `tenant_row_security_test.go`, `tenant_sql_inventory_test.go`, `acl_matrix_test.go`, `tenant_class_test.go`.
- The notes in this folder, and the references in them to tests and files.

**Ran**
1. Every migration applied in order by the repository's own non-superuser harness (`exposureNonSuperMigrated` in `platform/db/exposure_nonsuper_test.go`): a login that is a member of `noema_migrator` and nothing more, as a deployment migrates. The CI harness migrates as a superuser, which bypasses row security and so cannot show a role fault. The catalogs were then read as the cluster superuser with the queries of Appendix A. The probe was a throwaway test, local PostgreSQL 16, not committed.
2. `go test -count=1 -v ./platform/db/` on `main` at the pinned commit: **348 passed, 61 failed, 0 skipped.** All 61 failures are `schema "pgsodium" does not exist` (checked one by one, subtests included): they are the Record-append paths that verify a signature and need the extension, which this machine does not have. CI is the authority for those. The guard tests named in section 6.7 all passed.
3. A text match of every table, function, role and trigger name against the 2,107 test files in the repository (`*_test.go`, `test_*.py`, `testdata/`).
4. A second match for the functions that other roles may execute: does a test file that names the function also contain an EXECUTE assertion (`has_function_privilege`, `assertFunctionACL`, `executors(`, `EXECUTE`)?
5. An existence check of every test name and file path that the notes in this folder cite.

**Could not run**
- The 61 `pgsodium` tests above, and any path that signs or verifies a Record event.
- `init.sh` itself and the Compose stack: I compared the text of `init.sh` with the harness's role setup and did not run `init.sh`.
- A production or staging database. This audit is of what the migrations produce.
- Tests in packages other than `platform/db`.
- Execution coverage of each function: the harness drops each test database, which discards its statistics, so "a test runs this function" could not be measured. Sections 6.4 to 6.6 use "a test names it", which is a lower bound.
- Migrations 0219 to 0227 and anything in `docs` (the SEC-17 documents).

## 4. The live surface at 0218

| | Count | Notes |
|---|---|---|
| Objects in `public` | 56 | 53 tables, 2 views (`handoff_decision`, `handoff_item`, no grant to any role), 1 sequence |
| Tables with row security enabled | 46 | **All 46 forced, all with at least one policy** |
| Tables without row security | 7 | The 4 reviewed registries that carry a `tenant_id` (`exposure_envelope`, `tenant_class`, `tenant_login`, `tenant_pack_set`; no runtime role holds a privilege on them) and 3 with no tenant data (`emitter_registry`, `schema_migration`, `signing_key`). All 7 are on a reviewed list in `tenant_isolation_test.go` |
| Policies | 114 | None for PUBLIC. 6 are SELECT with `true`: `record_verify` on `tenant`, `record_event`, `record_chain_head`, `record_verification_result`; `evidence_verify` on `context_snapshot`, `evidence_item`. They match `allTenantReaders` in `tenant_matrix_spec_test.go`. 23 policies are `TO CURRENT_USER` and so bound to the migration login by name |
| Functions | 121 | **86 SECURITY DEFINER, every one with its `search_path` pinned** to `pg_catalog, pg_temp` (or `pg_catalog, public, pg_temp`); the other 35 also set one |
| Definer owners | | 41 `record_append`, 38 the migration login, 7 `noema_migrator` |
| Functions executable by PUBLIC | 16 | All trigger functions, which cannot be called directly |
| Table privileges to PUBLIC | 0 | |
| Triggers | 141 | 27 `ENABLE ALWAYS`, 114 fire only in the default mode (section 7, item 8) |
| Roles other than the superuser | 11 | None is a superuser, none bypasses row security, none can create roles or databases; the only login is `evidence_verify` (the harness), and one membership: `noema_migrator` in `record_append` with admin option |

The full tables are in the [inventory](schema-security-inventory-0218.md): roles, schemas, every table and who holds what, column privileges, every policy, every function with owner, search path, EXECUTE grantees and the tables its body writes, and every trigger.

## 5. The Record paths now (replaces the role table of `record-paths-audit.md`)

Ruling A20: audit reads the Record through read functions only; neither audit nor an operator has a path to a Record writer. At 0218:

| Role | `record_event` | `record_chain_head` | `tenant_login` | Record functions it may execute |
|---|---|---|---|---|
| `record_read` (audit) | nothing | nothing | nothing | `record_read_chain_t` |
| `record_verify` (chain verifier) | SELECT, all tenants (policy `true`) | SELECT, all tenants | nothing | none. It also holds INSERT and SELECT on `record_verification_result` (0199); noema#1881 removes the INSERT |
| `trust_rw`, `execution_rw`, `outcome_rw`, `evidence_rw`, `orchestrator_rw`, `record_emitter` | nothing | nothing | nothing | `record_insert_t`, `record_lock_head_t` (all six); the readers below, each for its own power |
| `record_append` (owner; no login is a member) | SELECT, INSERT | SELECT, INSERT, UPDATE | owner | all of them, including `provision_tenant_login` and `provision_emitter_login` |
| `noema_migrator` and its login | nothing | nothing | nothing | `record_login_tenant`, `provision_emitter_login`, `record_event_lookup`, `record_event_lookup_by_object`, `record_event_lookup_payload`, `decision_login_tenant`. The lookups take the tenant from the calling login, and the migration login has none |

The old table still holds in what it says. What it did not have, because the functions did not exist, are the other Record **readers**: 14 functions on `main` read `record_event` (the inventory lists them by the `Writes` and `Tests` columns and their owners): `capability_mode_hold_recorded_t` (Trust), `dispatch_budget_count` (Execution), `verdict_event_t` (Outcome), `handoff_open_apply_t` and `handoff_setting_apply_t` (the emitters), `handoff_disposition`, `handoff_one`, `handoff_opened_bound`, `handoff_setting_bound`, `record_event_lookup*` (three), `record_insert_t`, and `record_read_chain_t`. Each takes its tenant from the login and not from an argument. Only two of them, `record_insert_t` and `record_read_chain_t`, have their executors pinned by `record_paths_test.go`.

The only functions whose body writes `record_event` or `record_chain_head` are `record_insert_t` and `record_lock_head_t`. Both are executable by the six power and emitter roles and by no audit or verifier role. `TestNoAuditOrVerifierRoleCanExecuteARecordWriter` pins exactly that.

## 6. The comparison with the tests

### 6.1 How the guard tests are built
Most of the tenant guards start from the catalog and fail in both directions, so a new table or grant is caught without anyone remembering it: `TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt` (every table with a `tenant_id`, in both the superuser and the non-superuser shapes), `TestEveryRoleHoldingAPrivilegeOnATenantTableIsExercisedByTheMatrix`, `TestEveryTenantTableHasOnlyTheReviewedGrants`, `TestEverySecurityDefinerFunctionPinsItsSearchPathToCatalogAndTemp`. Their reviewed lists (`tenant_matrix_spec_test.go`, `tenant_isolation_test.go`) were read from the catalog on 22 Dec 2026. All of these passed on `main` in my run. The weaker kind pins a hand-written list; section 6.7 names where it has fallen behind.

### 6.2 Tables and views
Every one of the 56 objects is named by at least one test file, except the view `handoff_decision` (used only inside definer functions; `handoff_item`, which reads it, is named) and the sequence `record_verification_result_id_seq`. Neither carries a grant.

### 6.3 Roles
Every role in the catalog is named by a test. The role `record_verify_result`, which noema#1881 adds, is on no test yet (they come with that pull request). Roles that `init.sh` creates and the harness does not (`noema_migration_login`, `noema_core`, `temporal`, `noema_verify`) hold no grant from any migration on `main`: a migration cannot grant to a role that is absent in the harness, and none of them appears in any ACL of the migrated database.

### 6.4 Functions: 27 of 121 are named by no test
Trigger functions (named only through the table they guard): `approval_packet_agrees_with_request`, `capability_mode_config_chain`, `confirmation_answer_requires_packet`, `confirmation_answer_requires_request`, `confirmation_expiry_requires_expired_request`, `confirmation_request_chain`, `connector_qualification_bound`, `effect_slot_guard`, `handoff_not_openable_t`, `handoff_setting_bound`, `investigation_guard`, `investigation_require_session`, `kill_switch_scope_key_fixed`, `outbox_event_lifecycle`, `policy_publication_require_document_hash`, `post_remedy_watch_event_times`, `post_remedy_watch_guard`, `post_remedy_watch_opening_instant`. Callable definers and helpers: `capability_mode_kill_switch_t`, `capability_mode_lock_t`, `decision_plan_inputs_shape_ok`, `exposure_used_total`, `handoff_binding_t`, `handoff_waiting_t`, `record_event_lookup_by_object`, `record_event_lookup_payload`, `verdict_event_t`.

"No test names it" does not mean no test runs it: several are reached through their table's tests (the effect slot, the watch and the confirmation tables each have a suite). What it does mean is that none of them has a test that would fail if its body or its grant changed.

### 6.5 Definer functions with a grant and no test that asserts who may execute them (15)
Callable by a role other than the owner, and not named in any test file that contains an EXECUTE assertion: `capability_mode_apply_t`, `capability_mode_kill_switch_t`, `capability_mode_lock_t`, `capability_mode_tier_t` (`record_emitter`); `capability_mode_hold_recorded_t` (`trust_rw`); `correlation_handoff_t`, (`orchestrator_rw`); `effect_slot_record_finding`, `effect_slot_settle`, `handoff_binding_t`, `verdict_event_t` (`outcome_rw`); `handoff_list_t`, `handoff_not_openable_t`, `handoff_waiting_t` (`record_emitter`); `record_event_lookup_by_object`, `record_event_lookup_payload` (the migration login). The first four are the modes migrations that `acl_matrix_test.go` was written for; it covers three other functions of them and not these.

### 6.6 Triggers: 110 of 141 are named by no test
85 are `reject_mutation` triggers (`*_immutable`, `*_no_delete`, `*_no_update`, `*_no_truncate`); 45 of those are TRUNCATE triggers, which the catalog-driven matrix attacks for every tenant table. The other 25 run a guard function and are named by no test: `approval_packet_agrees_with_request`, `approval_packet_tenant_guard`, `capability_mode_config_chain`, `confirmation_answer_requires_request`, `confirmation_answer_requires_request_packet`, `confirmation_answer_tenant_guard`, `confirmation_expiry_requires_expired_request`, `confirmation_expiry_tenant_guard`, `confirmation_request_chain`, `confirmation_request_tenant_guard`, `connector_qualification_bound`, `effect_slot_guard_insert`, `effect_slot_guard_update`, `evidence_item_tenant_guard`, `evidence_payload_tenant_guard`, `grant_spend_budget`, `handoff_setting_bound`, `investigation_guard`, `investigation_guard_session`, `kill_switch_scope_key_fixed`, `outbox_event_lifecycle`, `post_remedy_watch_event_times`, `post_remedy_watch_guard`, `post_remedy_watch_opening_instant`, `signing_key_guard`.

### 6.7 Claims that no longer match the schema, or never matched
1. **Dated at 0001 to 0014:** `docs/security/README.md` lines 32 and 39 and the heading of `record-paths-audit.md`, and the comment of `record_paths_test.go:104` ("migrations 0001 to 0014"). The test passes and its claim is true of the five functions it lists; the comment says it covers the Record functions, which are now 14 (section 5).
2. **A20's wording against the admin emitter.** "Neither audit nor an operator has a path to a Record writer" is true of every role `TestThereIsNoOperatorRoleInTheDatabase` can name. It is not the whole picture: a tenant's admin emitter login is a member of `record_emitter` and writes the Record as emitter `admin` through `record_insert_t`, for its own tenant, signed (migrations 0011, 0042 and 0056). That is by design and the database lets it write nothing else, but A20's sentence needs that qualifier in the next ruling or note that restates it. For the Founders or the Architect.
3. **Test names cited in the notes that are not on `main`:** `threat-model.md` and `threat-to-test-map.md` cite `TestARepeatReturnsTheOriginalAndIsNotEvaluatedAgain`, `TestAnAdmittedProposalIsStoredWithItsSubjectsEpoch`, `TestTheHighestVersionSignsAndEitherVerifiesDuringARotation`, `TestA1743ACoreThatRequiresAClientCertificateRefusesAConnectionWithoutOne`, `TestFacadeHopRefusesAConnectionWithoutAClientCertificate`, `TestAnErrorNeverHoldsTheSecret`; `data-flow.md` cites `TestA1743TheHopIsMutualTLSOnly` and `deploy/compose/bench-agent-ingress.yml`. I did not check whether an open pull request carries them. (`data-flow.md` marks unbuilt arrows as dashed; the test names carry no such mark.)
4. **`record_verify` and "no write".** The old table says the verifier writes nothing. Since 0199 it holds INSERT on `record_verification_result` (the six policies of section 4 and `verificationAppends` in `tenant_isolation_test.go` say so). noema#1881 moves that INSERT to a separate role.
5. **The `docs` repository's SEC-17 notes** still say what `README.md` records (status cells "Not started", HMAC wording). Not touched here.

## 7. Findings

| # | Finding | Where | Proposed owner and next step |
|---|---|---|---|
| 1 | 15 callable definer functions have no test that fixes who may execute them (6.5) | `capability_mode_*`, `handoff_*`, `effect_slot_*`, `verdict_event_t`, `record_event_lookup*`, `correlation_handoff_t` | A catalog-driven EXECUTE matrix test (a test file, no migration): for every definer function, the executors equal a reviewed list. The author of each function adds its row. A new test file needs no new dependency |
| 2 | 25 guard triggers named by no test (6.6) | list in 6.6 | The owner of each table checks that a failing-first case exists for the guard; add it if not. A per-trigger execution count would settle it (could not run here) |
| 3 | The paths test and three notes are dated 0001 to 0014 (6.7, item 1) | `record_paths_test.go:104` and the notes | The notes are fixed by this pull request. The test comment is a one-line code change for the next pull request that touches the file (not made here: no code in this pull request) |
| 4 | A20's sentence about operators (6.7, item 2) | ruling A20 | Founders or the Architect: add the admin emitter qualifier when A20 is next restated |
| 5 | The threat map cites 6 tests and 1 file that are not on `main` (6.7, item 3) | `threat-model.md`, `threat-to-test-map.md`, `data-flow.md` | SEC-23's owner marks them "open pull request" or corrects them, when the BEN-39 stack merges (the status file already says so) |
| 6 | A role fault cannot show under the superuser harness. Two migrations in open pull requests showed it on 27 Dec 2026: 0221's backfill updates no rows as the migration login, and #1908's copy of 0219 refuses every claim | the 38 definers owned by the migration login, and the 23 policies bound to it by name | The migration review checklist now requires a test in the non-superuser shape for every new definer function, policy, backfill or grant. The 23 `TO CURRENT_USER` policies mean a different login running a later migration gets none of them: keep one migration login |
| 7 | `handoff_decision` and `record_verification_result_id_seq` are named by no test (6.2) | | None needed for the sequence. The view has no grant to any role; the checklist covers a new one |
| 8 | 114 triggers fire only when `session_replication_role` is the default; 27 are `ENABLE ALWAYS` | `reject_mutation` immutability triggers among them | Not a defect by itself: only a superuser can change that setting, no service login is a superuser (tested, and `init.sh` creates every login `NOSUPERUSER`), and the superuser is the operator's own credential. Recorded as a limit. A migration that adds an immutability trigger should say which kind it is |

Nothing here is a vulnerability I could demonstrate. The row-security, search-path and PUBLIC-grant properties hold at 0218 on the evidence of sections 3 and 4.

## 8. Known changes in open pull requests (not in the pin)

These are the reviewed deltas that the pull requests below must carry into the delta log (section 9) when they merge. Verdicts are my independent migration reads of 27 Dec 2026, in the comments of those pull requests.

| Migration | Pull request | What changes in roles, grants, row security or definers |
|---|---|---|
| 0219 `record_verification_result_writer` | #1881 | New role `record_verify_result` (created in `init.sh`); `record_verify` loses INSERT on `record_verification_result`; a new INSERT policy for the new role |
| 0219 `agent_request_nonce` | #1902 (#1908 carries an older copy that refuses every claim) | New table `agent_request_nonce`, forced row security, two policies `TO CURRENT_USER`; new definer `edge_login_tenant`; new definer `agent_request_nonce_claim_t`, EXECUTE for `record_emitter` |
| 0220 | #1830 | New definer `kill_switch_scope_engage_t` (EXECUTE `execution_rw`); three new policies on `kill_switch_scope` for `record_append` |
| 0221 | #1830 | New column and trigger on `tenant`; `kill_switch_scope_apply_t` replaced. Re-read READY at head `4ca2d953c` on 28 Dec 2026 (the first version's backfill updated no rows; the new SQL lifts and restores FORCE inside the file) |
| 0222 | #1830 | Trust loses INSERT on `policy_publication`; `record_append` gains it; two new definers (`policy_publish_t`, `policy_active_t`, EXECUTE `record_emitter`); the guard trigger now requires the admin emitter |
| 0223 | #1830 | New definer `record_read_freezes_t` (EXECUTE `record_read`) |
| 0224 | #1830 | One unique index; no role change |
| 0225 | #1830 | Three new tables (`inbound_event`, `wait_trigger`, `wait_time`) for `orchestrator_rw`, forced row security |
| 0226 | #1846 | Two new tables; three definers executable by `record_emitter` (`refusal_limit_set_t`) and `trust_rw` (`refusal_count_t`, `refusal_window_close_t`); policies for `record_append` |
| 0227 | #1846 | One CHECK replaced; no role change |

## 9. The rule that keeps this current

The rule and the checklist are in [`migration-review-checklist.md`](migration-review-checklist.md); the log of reviewed deltas is [`schema-security-audit-deltas.md`](schema-security-audit-deltas.md). In one sentence: **a migration that changes a role, a grant, row-security state or a SECURITY DEFINER function carries a reviewed entry in the delta log, in the same pull request.** This audit is regenerated at a new pin when the log is long, or when SR asks.

## 10. What this audit does not claim

It does not claim that the system is secure, compliant or certified. It is a list of what the migrations produce and of what the tests do and do not name. A name match is not coverage. Anything in section 3 under "Could not run" is open.

## Appendix A. The queries

Run as the cluster superuser against the database the non-superuser harness migrated. Owners of objects the migration login created are reported as `migration login`.

```sql
-- tables, views, sequences
SELECT c.relname, c.relkind, pg_get_userbyid(c.relowner), c.relrowsecurity, c.relforcerowsecurity,
       EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped),
       (SELECT count(*) FROM pg_policy p WHERE p.polrelid = c.oid)
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public' AND c.relkind IN ('r','p','v','m','S','f');

-- policies
SELECT tablename, policyname, cmd, roles, qual, with_check FROM pg_policies WHERE schemaname = 'public';

-- table privileges (explicit grants other than the owner's)
SELECT c.relname, CASE a.grantee WHEN 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END, a.privilege_type
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace, LATERAL aclexplode(c.relacl) a
WHERE n.nspname = 'public' AND c.relkind IN ('r','p','v','m','S') AND a.grantee <> c.relowner;

-- column privileges
SELECT c.relname, a.attname, x.grantee, x.privilege_type
FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace, LATERAL aclexplode(a.attacl) x
WHERE n.nspname = 'public' AND a.attacl IS NOT NULL AND NOT a.attisdropped;

-- roles and memberships
SELECT rolname, rolsuper, rolcanlogin, rolbypassrls, rolcreaterole, rolcreatedb FROM pg_roles WHERE rolname !~ '^pg_';
SELECT g.rolname, m.rolname, am.admin_option FROM pg_auth_members am JOIN pg_roles g ON g.oid = am.roleid JOIN pg_roles m ON m.oid = am.member;

-- functions (owner, definer, settings, volatility, EXECUTE grantees; proacl NULL means PUBLIC by default)
SELECT p.oid::regprocedure, pg_get_userbyid(p.proowner), p.prosecdef, p.proconfig, p.provolatile, p.proacl IS NULL,
       (SELECT string_agg(CASE x.grantee WHEN 0 THEN 'PUBLIC' ELSE pg_get_userbyid(x.grantee) END, ',')
          FROM aclexplode(p.proacl) x WHERE x.privilege_type = 'EXECUTE' AND x.grantee <> p.proowner)
FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname = 'public' AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e');

-- triggers
SELECT c.relname, t.tgname, t.tgfoid::regprocedure, t.tgenabled FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND NOT t.tgisinternal;

-- schemas, default privileges, extensions
SELECT nspname, pg_get_userbyid(nspowner), nspacl FROM pg_namespace WHERE nspname !~ '^pg_' AND nspname <> 'information_schema';
SELECT * FROM pg_default_acl;
SELECT extname, extversion FROM pg_extension;
```

The "Writes" column of the inventory is a text match on `prosrc` for `INSERT INTO`, `UPDATE` or `DELETE FROM` followed by a table name. The "Tests" column is the number of test files that contain the name as a whole word.
