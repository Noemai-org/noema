package db_test

import (
	"os"
	"strconv"
	"strings"
)

// PLT-11: the reviewed lists of the cross-tenant tests (tenant_matrix_test.go, tenant_reach_test.go, tenant_sql_inventory_test.go). Each entry is a review that a person made against
// the migrations and the code; a test fails when the catalog or the tree no longer matches, in either direction, so a list cannot rot or be outrun. All names are SYNTHETIC test data.

// allTenantReaders are the roles that read every tenant's rows ON PURPOSE, by a SELECT-only `true` policy, and only on the tables named: the chain verifier (REC-05: migrations
// 0018 and 0030) and the nightly evidence recompute (EVD-03: migration 0020, evidence_item of 0008). Both hold SELECT only (TestEveryAllTenantReaderHoldsSelectOnly), with one reviewed exception: the chain verifier's set-only halt of the kill switch (reviewedReaderWrites; migrations 0006, 0017, 0030). The verifier's result INSERT moved to record_verify_result (migration 0228, A2240). Anything else that sees tenant B's row fails.
var allTenantReaders = map[string]map[string]bool{
	"record_verify":   {"tenant": true, "record_event": true, "record_chain_head": true, "record_verification_result": true},
	"evidence_verify": {"context_snapshot": true, "evidence_item": true},
}

// ownerRegistry are the registry tables of A920 that the migration login owns and writes as the provisioning role (it is not a runtime login, holds no tenant mapping and is
// used only by cmd/migrate and the operator's provisioning). They carry no row security by that ruling: no runtime role holds a privilege on them (reviewedGrants) and every
// function that touches them is reviewed (reviewedRegistryTouches). The matrix does not attack the migration login on them.
var ownerRegistry = map[string]string{
	"tenant_class":        "whether a tenant is real or synthetic; written by tenant_class_set(), read through capability_mode_tenant_class_t() (migration 0203)",
	"tenant_login":        "login to tenant and power; read by the *_login_tenant() definers by session_user",
	"exposure_envelope":   "per-tenant exposure limit; provisioned by the migration login, read through exposure_read() and exposure_reserve()",
	"tenant_pack_set":     "packs bound to a tenant; written by bind_tenant_pack(), read through tenant_pack_set_of_login()",
	"account":             "the enterprise team's accounts (migration 0241, OD-P-402): read and written only by the accounts_* functions, executable by accounts_rw alone",
	"account_session":     "sessions of those accounts, by the token's hash (migration 0241)",
	"account_failure":     "failed sign-ins for the lockout window (migration 0241)",
	"account_proof_spent": "fresh sign-in proofs used once (migration 0241)",
	"account_reset":       "recovery links by the token's hash; a decoy row has the tenant _decoy (migration 0241)",
	"account_invite":      "invitations by the link's hash (migration 0241)",
	"account_totp":        "the sealed second-factor secret of an account (R55) (migration 0241)",
	"account_totp_used":   "second-factor codes used once (migration 0241)",
	"account_reset_code":  "emailed recovery codes by account (hash only) (migration 0241)",
	"account_role_audit":  "the audit of roles changes (migration 0241)",
}

// reviewedGrants: every tenant table, and for each role the privileges it holds (S select, I insert, U update, D delete, T truncate, R references, G trigger). The owner roles
// (noema_migrator, record_append) hold what ownership gives them; they are provisioning and Record-function owners, never a runtime login (A920). Read from the catalog of the
// superuser-migrated database on 22 Dec 2026 and reviewed against the migrations that grant each.
var reviewedGrants = map[string]map[string]string{
	"admitted_intent":            {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "orchestrator_rw": "SI", "record_append": "S"},
	"agent_request_nonce":        {},
	"approval_packet":            {"trust_rw": "SI", "record_append": "S"},
	"capability_mode_config":     {"trust_rw": "S", "execution_rw": "S", "record_append": "SI"},
	"confirmation_answer":        {"trust_rw": "SI", "record_append": "S"},
	"confirmation_expiry":        {"trust_rw": "SI", "record_append": "S"},
	"confirmation_refusal_noted": {"trust_rw": "SI"},
	"confirmation_request":       {"trust_rw": "SI", "record_append": "S"},
	"confirmation_resolution":    {"trust_rw": "SI"},
	"confirmation_spend":         {"trust_rw": "SI"},
	"connector_qualification":    {"trust_rw": "S", "execution_rw": "S", "record_append": "SI"},
	"context_snapshot":           {"trust_rw": "SI", "evidence_verify": "S"},
	"decision_grant":             {"trust_rw": "SI", "execution_rw": "SU", "outcome_rw": "S", "record_append": "S"},
	"decision_plan_inputs":       {"trust_rw": "SI", "execution_rw": "S", "record_append": "S"},
	"decision_record":            {"trust_rw": "SI", "execution_rw": "S", "outcome_rw": "S", "record_append": "S"},
	"effect_slot":                {"execution_rw": "S"},
	"effect_slot_finding":        {"execution_rw": "S", "outcome_rw": "S"},
	"evidence_item":              {"trust_rw": "S", "outcome_rw": "S", "evidence_rw": "SI", "evidence_verify": "S"},
	"evidence_payload":           {"trust_rw": "S", "outcome_rw": "S", "evidence_rw": "SI"},
	"execution_receipt":          {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "noema_migrator": "SIUDTRG", "record_append": "S"},
	"exposure_entry":             {"trust_rw": "S", "record_append": "S"},
	"exposure_envelope":          {"record_append": "S"},
	"exposure_excess":            {"trust_rw": "S"},
	"exposure_late_success":      {"trust_rw": "S"},
	"exposure_release":           {"trust_rw": "S", "record_append": "S"},
	"grant_mode_binding":         {"trust_rw": "SI", "execution_rw": "S", "record_append": "S"},
	"grant_spend":                {"trust_rw": "S", "execution_rw": "SI", "outcome_rw": "S", "noema_migrator": "S"},
	"handoff_opened":             {"outcome_rw": "S", "record_append": "SI"},
	"handoff_setting":            {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "record_append": "SI"},
	"handoff_verified":           {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "SI", "orchestrator_rw": "S", "record_append": "S"},
	"idempotency_record":         {"trust_rw": "S", "execution_rw": "SIU", "outcome_rw": "S"},
	"inbound_event":              {"orchestrator_rw": "SIU"}, // 0225: UPDATE of disposition and settled_at alone
	"incident":                   {},
	"investigation":              {"orchestrator_rw": "SIU", "record_append": "S"},
	"kill_switch_scope":          {"trust_rw": "S", "execution_rw": "S", "record_append": "SIU"},
	"memory_observation":         {"noema_migrator": "SIUDTRG"},
	"operator_token_spent":       {"record_append": "SI"},
	"outbox_event":               {"trust_rw": "SI", "execution_rw": "SI", "outcome_rw": "SI", "orchestrator_rw": "SU"},
	"outcome_receipt_refusal":    {"outcome_rw": "SI"},
	"outcome_verdict":            {"trust_rw": "S", "outcome_rw": "S", "record_append": "S"},
	"outcome_watch":              {"trust_rw": "S", "outcome_rw": "S"},
	"policy_publication":         {"trust_rw": "S", "execution_rw": "S", "record_append": "SI"}, // 0222: only the control plane publishes (A1963)
	"principal_suspension":       {"record_append": "SI"},
	"post_remedy_watch":          {},
	"record_chain_head":          {"record_verify": "S", "record_append": "SIU", "noema_migrator": "SIUDTRG"},
	"record_event":               {"record_verify": "S", "record_append": "SI", "noema_migrator": "SIUDTRG"},
	"record_verification_result": {"record_verify": "S", "record_verify_result": "I", "trust_rw": "S"},
	"recovery_request":           {"trust_rw": "SU", "execution_rw": "SI", "outcome_rw": "S"},
	"refusal_limit_setting":      {"record_append": "SI"},
	"refusal_window":             {"record_append": "SIUD"}, // 0226: the owner of the functions alone; Trust counts through them
	"tenant":                     {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "evidence_rw": "S", "orchestrator_rw": "S", "record_verify": "SU", "record_append": "SU"},
	"tenant_class":               {"record_append": "S"},
	"account":                    {},
	"account_session":            {},
	"account_failure":            {},
	"account_proof_spent":        {},
	"account_reset":              {},
	"account_invite":             {},
	"account_totp":               {},
	"account_totp_used":          {},
	"account_role_audit":         {},
	"account_reset_code":         {},
	"tenant_login":               {"record_append": "SIUDTRG"},
	"tenant_pack_set":            {"record_append": "S"}, // the console's dashboard reads which packs a tenant runs (UI-08 CONSOLE-5, migration 0235)
	"wait_time":                  {"orchestrator_rw": "SI"},
	"wait_trigger":               {"orchestrator_rw": "SI"},
}

// reviewedTenantArgDefiners: SECURITY DEFINER functions that take a tenant argument, who can execute them, why a login of another tenant is refused, and the test that shows it.
var reviewedTenantArgDefiners = map[string]tenantArgDefiner{
	"bind_tenant_pack":            {executors: "", guard: "provisioning data written by the migration login; no runtime role can execute it (migration 0054)"},
	"console_shell_t":             {executors: "record_append", guard: "takes no tenant (o_tenant_id is a result): the tenant is console_login_tenant(), the mapping of the connecting login by session_user, and a login with none is refused inside (42501) (migration 0230)", test: "platform/db/console_read_test.go: TestEachLoginSeesOnlyItsOwnTenant"},
	"handoff_one":                 {executors: "record_append", guard: "only its owner can execute it, inside functions that take the tenant from the login (migration 0205)"},
	"handoff_open_lock_t":         {executors: "record_append,record_emitter", guard: "takes no tenant (o_tenant_id is a result): the tenant is admin_login_tenant(), and a login with none is refused (migration 0205)", test: "orchestrator/handoff/openstore/store_test.go: TestWhatCannotBeOpened"},
	"handoff_setting_lock_t":      {executors: "record_append,record_emitter", guard: "takes no tenant (o_tenant_id is a result): the tenant is admin_login_tenant(), and a login with none is refused (migration 0206)", test: "orchestrator/handoff/settings/settings_test.go: TestARefusedChangeWritesNothing"},
	"outcome_record_verdict":      {executors: "outcome_rw", guard: "p_tenant is ignored for the write: the tenant is the login's (record_login_tenant) and the FORCE policy of outcome_verdict refuses another (migration 0007, 0018)", test: "outcome/store/tenant_binding_test.go: TestAnOutcomeLoginCannotRecordAVerdictForAnotherTenant"},
	"policy_publish_t":            {executors: "record_append,record_emitter", guard: "p_tenant must be the tenant of the admin emitter login (admin_login_tenant), or 42501; the FORCE policy and policy_publication_guard refuse another too (migration 0222)", test: "platform/db/authorisation_matrix_test.go: TestADV14TheOperatorsLoginPublishesAndSwitchesForItsOwnTenantOnly"},
	"provision_emitter_login":     {executors: "noema_migrator,record_append", guard: "provisioning; executable by the migrating role only (migration 0011, 0046, 0056)"},
	"provision_exposure_envelope": {executors: "", guard: "provisioning; no runtime role can execute it (migration 0052)"},
	"provision_tenant_login":      {executors: "record_append", guard: "provisioning; executable by the migrating role only (migration 0006, 0016)"},
	"tenant_class_set":            {executors: "", guard: "provisioning; executable by the migrating login only (GRANT EXECUTE TO CURRENT_USER, migration 0203): no runtime role can execute it, the class is never an operator's to set, and tenant_class_test.go proves a second set fails"},
	"receipt_insert":              {executors: "execution_rw,noema_migrator", guard: "the receipt's tenant must be the login's tenant: the FORCE policy of execution_receipt refuses another, and the signature binds the receipt (migration 0013, 0018)", test: "platform/db/rls_tables_test.go: TestATenantAExecutionLoginCannotStoreAGenuineReceiptOfTenantB"},
	"refusal_window_bounds":       {executors: "record_append", guard: "no login may call it: only the owner of refusal_count_t and refusal_window_close_t, which pass the tenant of the Trust login (decision_login_tenant); the FORCE policies admit no other tenant (migration 0226)", test: "platform/db/refusal_limit_test.go: TestA2156TheTablesOfTheLimitHaveTheExactPrivileges"},
	"accounts_by_email":           {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestNoFunctionListsAccounts"},
	"accounts_by_id":              {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestNoFunctionListsAccounts"},
	"accounts_session_by_id":      {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestReplacePasswordEndsSessionsAndClearsFailuresTogether"},
	"accounts_session_live":       {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: it lists the sessions of the one account whose ID it is given (the key), never another account's; the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestReplacePasswordEndsSessionsAndClearsFailuresTogether"},
	"accounts_session_by_token":   {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestReplacePasswordEndsSessionsAndClearsFailuresTogether"},
	"accounts_create":             {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestByEmailFindsOneAccountByDigest"},
	"accounts_invite_take":        {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestAnInvitationIsSingleUseAndSignOutEndsOneSession"},
	"accounts_invite_put":         {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestAnInvitationIsSingleUseAndSignOutEndsOneSession"},
	"accounts_proof_spend":        {executors: "", guard: "the only executor, accounts_rw (not in grantRoles, proven by TestAccountsRWReachesTheFunctionsAndNothingElse), is not a tenant login and is given no tenant to read: a lookup returns the one row of its key (an address digest, an account, a session or a token hash); the service takes the tenant from the authenticated session (INV-12)", test: "accounts/pgstore/pgstore_test.go: TestAProofIsSpentOnceUnderConcurrency"},
}

// reviewedRegistryTouches: every function whose body names tenant_login, exposure_envelope, tenant_pack_set or tenant_class.
var reviewedRegistryTouches = map[string]registryTouch{
	"admin_login_tenant":               {how: "session_user", executors: "record_append"},
	"admitted_intent_tenant_guard":     {how: "session_user"},
	"bind_tenant_pack":                 {how: "provisioning"},
	"capability_mode_pack_count_t":     {how: "login_tenant", executors: "record_emitter"},
	"capability_mode_pack_set_t":       {how: "login_tenant", executors: "record_emitter"},
	"console_login_tenant":             {how: "session_user", executors: "record_append"},
	"console_shell_t":                  {how: "login_tenant", executors: "record_append"},
	"console_exposure_limits_t":        {how: "login_tenant", executors: "record_append"},
	"console_versions_t":               {how: "login_tenant", executors: "record_append"},
	"capability_mode_tenant_class_t":   {how: "login_tenant", executors: "record_append,record_emitter"},
	"confirmation_tenant_guard":        {how: "session_user"},
	"context_snapshot_guard":           {how: "session_user"},
	"edge_login_tenant":                {how: "session_user"}, // 0219: no runtime role executes it; only the claim calls it, as its owner
	"decision_login_tenant":            {how: "session_user", executors: "evidence_rw,execution_rw,noema_migrator,orchestrator_rw,outcome_rw,record_append,trust_rw"},
	"decision_record_tenant_guard":     {how: "session_user"},
	"effect_slot_login_tenant":         {how: "session_user"},
	"effect_slot_outcome_login_tenant": {how: "session_user"},
	"evidence_login_tenant":            {how: "session_user", executors: "evidence_rw,outcome_rw,trust_rw"},
	"evidence_row_tenant_guard":        {how: "session_user"},
	"exposure_read":                    {how: "login_tenant", executors: "trust_rw"},
	"exposure_record_late":             {how: "login_tenant", executors: "trust_rw"},
	"exposure_record_realised":         {how: "login_tenant", executors: "trust_rw"},
	"exposure_release":                 {how: "login_tenant", executors: "trust_rw"},
	"exposure_release_expired_grant":   {how: "login_tenant", executors: "trust_rw"},
	"exposure_reserve":                 {how: "login_tenant", executors: "trust_rw"},
	"policy_login_tenant":              {how: "session_user", executors: "execution_rw,trust_rw"},
	"policy_publication_guard":         {how: "session_user"},
	"provision_emitter_login":          {how: "provisioning", executors: "noema_migrator,record_append"},
	"provision_exposure_envelope":      {how: "provisioning"},
	"provision_tenant_login":           {how: "provisioning", executors: "record_append"},
	"record_insert_t":                  {how: "session_user", executors: "evidence_rw,execution_rw,orchestrator_rw,outcome_rw,record_append,record_emitter,trust_rw"},
	"record_login_tenant":              {how: "session_user", executors: "noema_migrator,record_append"},
	"tenant_class_of_login":            {how: "login_tenant", executors: "record_append,trust_rw"},
	"tenant_class_set":                 {how: "provisioning"},
	"tenant_pack_set_of_login":         {how: "login_tenant", executors: "trust_rw"},
}

// reviewedTenantSQL is read from testdata/tenant_sql_inventory.txt: file (relative to services/core) -> the tenant tables its SQL names, its count of statements with no tenant_id
// predicate (they rely on the login's row security alone) and the class of the pool it runs on.
var reviewedTenantSQL = readTenantSQLInventory()

// reviewedSessionStatements: file -> the exact literals that alter a session or a database setting and were reviewed.
var reviewedSessionStatements = map[string][]string{
	"internal/testpg/testpg.go": {"SET pgsodium.enable_event_trigger = 'off'"},
	// UI-08 CONSOLE-5, test support only (tests import it, no production code does): Seed runs as the administrator of a throwaway test database, never a tenant's or the migration's login. It switches
	// off the triggers and foreign keys for the length of the seeding (the rows are SYNTHETIC and carry only the columns the console functions read) and switches the receipt trigger back on, ALWAYS, before it returns.
	"internal/testpg/consoleseed/consoleseed.go": {"SET session_replication_role = replica", "ALTER TABLE execution_receipt DISABLE TRIGGER execution_receipt_verify"},
	// test support, by the superuser of a throwaway database: PublishPolicyAt gives a publication a time of the test's own. No runtime login may make this setting (tenant_session_state_test.go).
	"internal/testpg/policy.go": {"SET LOCAL session_replication_role = replica"},
}

// reviewedPoolOpeners: the only non-test files that open a database connection, and the login each connects as.
var reviewedPoolOpeners = map[string]string{
	"cmd/core/compose_accounts.go":      "the accounts service: one pool from the DSN file of the accounts_rw login, which holds no table privilege and reaches only the SECURITY DEFINER accounts_* functions of migration 0241 (OD-P-419)",
	"platform/db/db.go":                 "Open and OpenAsRole: the DSN names the login; OpenAsRole's SET ROLE moves to a group role and session_user stays the login",
	"cmd/core/recordpools.go":           "loginPools: one pool per tenant, from the DSN file of that tenant's own login (trust, execution, outcome, evidence, orchestrator, record_read)",
	"cmd/ops/main.go":                   "one pool per tenant, that tenant's admin emitter login (A699)",
	"cmd/policypublish/main.go":         "the tenant's Trust login (the only login the database lets publish)",
	"cmd/tenantinit/main.go":            "the operator's login that may call key_register (migration 0013)",
	"cmd/modeinit/main.go":              "the one tenant's admin emitter login, from a DSN file (mode 0400, a regular file the process owns, read by the checked secret reader); no other tenant's login and no admin or migration pool (TRU-22; the same authority as cmd/ops)",
	"cmd/memoryrecorder/main.go":        "bench only: the bench tenant's own orchestrator login, from a DSN file; the tenant is the login's (memory_observation_record, migration 0021)",
	"cmd/migrate/main.go":               "the migration login (noema_migration_login, a member of noema_migrator)",
	"cmd/record-verify/job.go":          "the all-tenant read-only verification login (record_verify)",
	"internal/testpg/testpg.go":         "test support: the superuser of the throwaway server and the logins it creates",
	"internal/testpg/scan.go":           "test support: the superuser of the throwaway server",
	"cmd/record-anchor/pg.go":           "the restricted all-tenant verification login (record_verify): refused unless it is not a superuser, is a member of record_verify and holds no write privilege on the Record tables (preflight, OD-06); it also appends the stored verification result (migration 0199)",
	"cmd/record-anchor/resultwriter.go": "the verification-result writer's own login (record_verify_result, A2240): refused unless it is not a superuser, is a member of record_verify_result and of no other role, and holds INSERT on the result table and no other privilege on any Record table; it appends the stored verification result (migration 0228)",
	"console/read/read.go":              "the console's own login (console_read, UI-08): read-only by setting, holds no table privilege and executes console_shell_t() and nothing else (migration 0230); the database maps the login to one tenant",
}

func readTenantSQLInventory() map[string]sqlInventoryEntry {
	raw, err := os.ReadFile("testdata/tenant_sql_inventory.txt")
	if err != nil {
		panic("tenant_sql_inventory.txt: " + err.Error())
	}
	out := map[string]sqlInventoryEntry{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		if len(f) != 4 {
			panic("tenant_sql_inventory.txt: want 4 fields: " + line)
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			panic("tenant_sql_inventory.txt: " + line)
		}
		if _, dup := out[f[0]]; dup {
			panic("tenant_sql_inventory.txt: duplicate " + f[0])
		}
		out[f[0]] = sqlInventoryEntry{tables: f[1], unfiltered: n, pool: f[3]}
	}
	return out
}
