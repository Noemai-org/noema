package db_test

// PLT-11: the reviewed lists of the cross-tenant tests (tenant_matrix_test.go, tenant_reach_test.go, tenant_sql_inventory_test.go). Each entry is a review that a person made against
// the migrations and the code; a test fails when the catalog or the tree no longer matches, in either direction, so a list cannot rot or be outrun. All names are SYNTHETIC test data.

// allTenantReaders are the roles that read every tenant's rows ON PURPOSE, by a SELECT-only `true` policy, and only on the tables named: the chain verifier (REC-05: migrations
// 0018 and 0030) and the nightly evidence recompute (EVD-03: migration 0020, evidence_item of 0008). Neither holds a write privilege. Anything else that sees tenant B's row fails.
var allTenantReaders = map[string]map[string]bool{
	"record_verify":   {"tenant": true, "record_event": true, "record_chain_head": true},
	"evidence_verify": {"context_snapshot": true, "evidence_item": true},
}

// ownerRegistry are the registry tables of A920 that the migration login owns and writes as the provisioning role (it is not a runtime login, holds no tenant mapping and is
// used only by cmd/migrate and the operator's provisioning). They carry no row security by that ruling: no runtime role holds a privilege on them (reviewedGrants) and every
// function that touches them is reviewed (reviewedRegistryTouches). The matrix does not attack the migration login on them.
var ownerRegistry = map[string]string{
	"tenant_login":      "login to tenant and power; read by the *_login_tenant() definers by session_user",
	"exposure_envelope": "per-tenant exposure limit; provisioned by the migration login, read through exposure_read() and exposure_reserve()",
	"tenant_pack_set":   "packs bound to a tenant; written by bind_tenant_pack(), read through tenant_pack_set_of_login()",
}

// reviewedGrants: every tenant table, and for each role the privileges it holds (S select, I insert, U update, D delete, T truncate, R references, G trigger). The owner roles
// (noema_migrator, record_append) hold what ownership gives them; they are provisioning and Record-function owners, never a runtime login (A920). Read from the catalog of the
// superuser-migrated database on 22 Dec 2026 and reviewed against the migrations that grant each.
var reviewedGrants = map[string]map[string]string{
	"admitted_intent":         {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "orchestrator_rw": "SI"},
	"approval_packet":         {"trust_rw": "SI"},
	"confirmation_answer":     {"trust_rw": "SI"},
	"confirmation_expiry":     {"trust_rw": "SI"},
	"confirmation_request":    {"trust_rw": "SI"},
	"confirmation_resolution": {"trust_rw": "SI"},
	"confirmation_spend":      {"trust_rw": "SI"},
	"connector_qualification": {"trust_rw": "S", "execution_rw": "S", "record_append": "I"},
	"context_snapshot":        {"trust_rw": "SI", "evidence_verify": "S"},
	"decision_grant":          {"trust_rw": "SI", "execution_rw": "SU", "outcome_rw": "S"},
	"decision_plan_inputs":    {"trust_rw": "SI", "execution_rw": "S"},
	"decision_record":         {"trust_rw": "SI", "execution_rw": "S", "outcome_rw": "S", "record_append": "S"},
	"effect_slot":             {"execution_rw": "S"},
	"effect_slot_finding":     {"execution_rw": "S", "outcome_rw": "S"},
	"evidence_item":           {"trust_rw": "S", "outcome_rw": "S", "evidence_rw": "SI", "evidence_verify": "S"},
	"evidence_payload":        {"trust_rw": "S", "outcome_rw": "S", "evidence_rw": "SI"},
	"execution_receipt":       {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "noema_migrator": "SIUDTRG"},
	"exposure_entry":          {"trust_rw": "S"},
	"exposure_envelope":       {},
	"exposure_excess":         {"trust_rw": "S"},
	"exposure_late_success":   {"trust_rw": "S"},
	"exposure_release":        {"trust_rw": "S"},
	"grant_spend":             {"trust_rw": "S", "execution_rw": "SI", "outcome_rw": "S", "noema_migrator": "S"},
	"idempotency_record":      {"trust_rw": "S", "execution_rw": "SIU", "outcome_rw": "S"},
	"incident":                {},
	"investigation":           {"orchestrator_rw": "SIU"},
	"kill_switch_scope":       {"execution_rw": "S", "record_append": "SIU"},
	"memory_observation":      {"noema_migrator": "SIUDTRG"},
	"outbox_event":            {"trust_rw": "SI", "execution_rw": "SI", "outcome_rw": "SI", "orchestrator_rw": "SU"},
	"outcome_verdict":         {"trust_rw": "S", "outcome_rw": "S"},
	"outcome_watch":           {"trust_rw": "S", "outcome_rw": "S"},
	"policy_publication":      {"trust_rw": "SI", "execution_rw": "S"},
	"post_remedy_watch":       {},
	"record_chain_head":       {"record_verify": "S", "record_append": "SIU", "noema_migrator": "SIUDTRG"},
	"record_event":            {"record_verify": "S", "record_append": "SI", "noema_migrator": "SIUDTRG"},
	"recovery_request":        {"trust_rw": "SU", "execution_rw": "SI", "outcome_rw": "S"},
	"tenant":                  {"trust_rw": "S", "execution_rw": "S", "outcome_rw": "S", "evidence_rw": "S", "orchestrator_rw": "S", "record_verify": "SU", "record_append": "SU"},
	"tenant_login":            {"record_append": "SIUDTRG"},
	"tenant_pack_set":         {},
}

// reviewedTenantArgDefiners: SECURITY DEFINER functions that take a tenant argument, who can execute them, why a login of another tenant is refused, and the test that shows it.
var reviewedTenantArgDefiners = map[string]tenantArgDefiner{
	"bind_tenant_pack":            {executors: "", guard: "provisioning data written by the migration login; no runtime role can execute it (migration 0054)"},
	"outcome_record_verdict":      {executors: "outcome_rw", guard: "p_tenant is ignored for the write: the tenant is the login's (record_login_tenant) and the FORCE policy of outcome_verdict refuses another (migration 0007, 0018)", test: "outcome/store/tenant_binding_test.go: TestAnOutcomeLoginCannotRecordAVerdictForAnotherTenant"},
	"provision_emitter_login":     {executors: "noema_migrator,record_append", guard: "provisioning; executable by the migrating role only (migration 0011, 0046, 0056)"},
	"provision_exposure_envelope": {executors: "", guard: "provisioning; no runtime role can execute it (migration 0052)"},
	"provision_tenant_login":      {executors: "record_append", guard: "provisioning; executable by the migrating role only (migration 0006, 0016)"},
	"receipt_insert":              {executors: "execution_rw,noema_migrator", guard: "the receipt's tenant must be the login's tenant: the FORCE policy of execution_receipt refuses another, and the signature binds the receipt (migration 0013, 0018)", test: "platform/db/rls_tables_test.go: TestATenantAExecutionLoginCannotStoreAGenuineReceiptOfTenantB"},
}

// reviewedRegistryTouches: every function whose body names tenant_login, exposure_envelope or tenant_pack_set.
var reviewedRegistryTouches = map[string]registryTouch{
	"admin_login_tenant":               {how: "session_user", executors: "record_append"},
	"admitted_intent_tenant_guard":     {how: "session_user"},
	"bind_tenant_pack":                 {how: "provisioning"},
	"confirmation_tenant_guard":        {how: "session_user"},
	"context_snapshot_guard":           {how: "session_user"},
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
	"tenant_pack_set_of_login":         {how: "login_tenant", executors: "trust_rw"},
}

// reviewedTenantSQL: file (relative to services/core) -> the tenant tables its SQL names, its count of statements with no tenant_id predicate (they rely on the login's row security
// alone) and the class of the pool it runs on. login: a pool handed in by the composition root, one per tenant, built from that tenant's own DSN file; verify: an all-tenant READ-ONLY
// verification login (record_verify, evidence_verify); test-support: a non-test file that only tests import.
var reviewedTenantSQL = map[string]sqlInventoryEntry{
	"cmd/core/compose_approval_packet.go":                            {tables: "approval_packet", unfiltered: 0, pool: "login"},
	"cmd/core/compose_governed_outcome_build.go":                     {tables: "decision_grant,decision_plan_inputs", unfiltered: 0, pool: "login"},
	"cmd/core/compose_intentsource.go":                               {tables: "admitted_intent,decision_record", unfiltered: 0, pool: "login"},
	"cmd/core/compose_packroute_decisions.go":                        {tables: "admitted_intent", unfiltered: 0, pool: "login"},
	"cmd/core/compose_planinputs.go":                                 {tables: "admitted_intent,decision_plan_inputs,decision_record", unfiltered: 0, pool: "login"},
	"cmd/core/compose_planner.go":                                    {tables: "admitted_intent", unfiltered: 0, pool: "login"},
	"cmd/core/compose_slaphase.go":                                   {tables: "decision_plan_inputs", unfiltered: 0, pool: "login"},
	"cmd/core/payloadreader.go":                                      {tables: "evidence_payload", unfiltered: 0, pool: "login"},
	"cmd/policypublish/publish.go":                                   {tables: "policy_publication", unfiltered: 0, pool: "login"},
	"evidence/layer/builder.go":                                      {tables: "evidence_item,evidence_payload", unfiltered: 0, pool: "login"},
	"evidence/snapshot/recompute.go":                                 {tables: "context_snapshot,evidence_item", unfiltered: 0, pool: "verify"},
	"evidence/snapshot/seal.go":                                      {tables: "context_snapshot,evidence_item", unfiltered: 0, pool: "login"},
	"execution/connector/qualstore/reader.go":                        {tables: "connector_qualification", unfiltered: 0, pool: "login"},
	"execution/ledger/binder.go":                                     {tables: "decision_record,effect_slot,effect_slot_finding,policy_publication", unfiltered: 0, pool: "login"},
	"execution/ledger/complete.go":                                   {tables: "decision_grant,execution_receipt,grant_spend,idempotency_record,outbox_event,recovery_request", unfiltered: 0, pool: "login"},
	"execution/ledger/ledger.go":                                     {tables: "decision_grant,tenant", unfiltered: 0, pool: "login"},
	"execution/ledger/spend.go":                                      {tables: "decision_grant,grant_spend,idempotency_record,kill_switch_scope,policy_publication,tenant", unfiltered: 0, pool: "login"},
	"execution/slotsettle/settle.go":                                 {tables: "effect_slot,effect_slot_finding", unfiltered: 3, pool: "login"},
	"explanation/factsource/rowreader/read.go":                       {tables: "admitted_intent,context_snapshot,decision_grant,decision_record,execution_receipt,outcome_verdict", unfiltered: 0, pool: "login"},
	"internal/sigfixture/sigfixture.go":                              {tables: "tenant_login", unfiltered: 0, pool: "test-support"},
	"internal/testpg/packet.go":                                      {tables: "approval_packet,confirmation_request", unfiltered: 0, pool: "test-support"},
	"internal/testpg/scan.go":                                        {tables: "record_event", unfiltered: 1, pool: "test-support"},
	"internal/testpg/testpg.go":                                      {tables: "tenant_login", unfiltered: 0, pool: "test-support"},
	"orchestrator/investigations/bycorrelation.go":                   {tables: "investigation", unfiltered: 0, pool: "login"},
	"orchestrator/investigations/store.go":                           {tables: "investigation", unfiltered: 0, pool: "login"},
	"orchestrator/lapse/pgread/pgread.go":                            {tables: "investigation", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/recoverypg/reader.go":                 {tables: "investigation", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/evidence_sealed.go":             {tables: "admitted_intent,context_snapshot,evidence_item", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/freeze_row.go":                  {tables: "context_snapshot,decision_record", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/intakesources/admissions.go":    {tables: "admitted_intent", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/intakesources/facts.go":         {tables: "admitted_intent", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/intakesources/payloads.go":      {tables: "evidence_payload", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/intakesources/snapshotitems.go": {tables: "context_snapshot,evidence_item", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/intents.go":                     {tables: "admitted_intent", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/killswitch.go":                  {tables: "tenant", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/rates.go":                       {tables: "decision_grant", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/reconciler/store.go":            {tables: "context_snapshot,evidence_item", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trust/routescopes.go":                 {tables: "context_snapshot", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trustpg/decisions.go":                 {tables: "admitted_intent,decision_grant,decision_record", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trustpg/dispositions.go":              {tables: "decision_record", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trustpg/records.go":                   {tables: "admitted_intent,decision_grant,decision_record", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trustpg2/clarifications.go":           {tables: "decision_record", unfiltered: 0, pool: "login"},
	"orchestrator/portadapters/trustpg2/requests.go":                 {tables: "confirmation_answer,confirmation_expiry,confirmation_request", unfiltered: 0, pool: "login"},
	"outcome/postremedy/close.go":                                    {tables: "effect_slot_finding", unfiltered: 0, pool: "login"},
	"outcome/store/reader.go":                                        {tables: "admitted_intent,decision_grant,decision_record,execution_receipt", unfiltered: 0, pool: "login"},
	"outcome/store/store.go":                                         {tables: "decision_grant,execution_receipt,outbox_event,outcome_verdict", unfiltered: 0, pool: "login"},
	"outcome/store/verdicts.go":                                      {tables: "outcome_verdict", unfiltered: 0, pool: "login"},
	"platform/outbox/dispatcher.go":                                  {tables: "outbox_event", unfiltered: 0, pool: "login"},
	"platform/outbox/event.go":                                       {tables: "outbox_event", unfiltered: 0, pool: "login"},
	"record/bundle/export.go":                                        {tables: "record_chain_head,record_event", unfiltered: 0, pool: "verify"},
	"record/chain/verify.go":                                         {tables: "record_event", unfiltered: 0, pool: "login"},
	"record/verify/signatures.go":                                    {tables: "record_event", unfiltered: 0, pool: "verify"},
	"record/verify/verify.go":                                        {tables: "record_chain_head,record_event,tenant", unfiltered: 0, pool: "verify"},
	"trust/exposure/expiry.go":                                       {tables: "decision_grant,exposure_entry,exposure_release,grant_spend", unfiltered: 0, pool: "login"},
	"trust/exposure/meter.go":                                        {tables: "exposure_entry,exposure_release", unfiltered: 1, pool: "login"},
	"trust/policystore/published.go":                                 {tables: "policy_publication", unfiltered: 0, pool: "login"},
	"trust/policystore/store.go":                                     {tables: "policy_publication", unfiltered: 0, pool: "login"},
	"trust/recorder/confirmation.go":                                 {tables: "confirmation_resolution", unfiltered: 0, pool: "login"},
	"trust/recorder/confirmrequest.go":                               {tables: "confirmation_request", unfiltered: 0, pool: "login"},
	"trust/recorder/inputkey.go":                                     {tables: "confirmation_request,confirmation_resolution,confirmation_spend,decision_grant,decision_record", unfiltered: 0, pool: "login"},
	"trust/recorder/packet.go":                                       {tables: "approval_packet", unfiltered: 0, pool: "login"},
	"trust/recorder/recorder.go":                                     {tables: "confirmation_answer,confirmation_request,confirmation_resolution,confirmation_spend,decision_grant,decision_plan_inputs,decision_record,tenant", unfiltered: 0, pool: "login"},
	"understanding/intentstore/store.go":                             {tables: "admitted_intent", unfiltered: 0, pool: "login"},
}

// reviewedSessionStatements: file -> the exact literals that alter a session or a database setting and were reviewed.
var reviewedSessionStatements = map[string][]string{
	"internal/testpg/testpg.go": {"SET pgsodium.enable_event_trigger = 'off'"},
}

// reviewedPoolOpeners: the only non-test files that open a database connection, and the login each connects as.
var reviewedPoolOpeners = map[string]string{
	"platform/db/db.go":         "Open and OpenAsRole: the DSN names the login; OpenAsRole's SET ROLE moves to a group role and session_user stays the login",
	"cmd/core/recordpools.go":   "loginPools: one pool per tenant, from the DSN file of that tenant's own login (trust, execution, outcome, evidence, orchestrator, record_read)",
	"cmd/ops/main.go":           "one pool per tenant, that tenant's admin emitter login (A699)",
	"cmd/policypublish/main.go": "the tenant's Trust login (the only login the database lets publish)",
	"cmd/tenantinit/main.go":    "the operator's login that may call key_register (migration 0013)",
	"cmd/migrate/main.go":       "the migration login (noema_migration_login, a member of noema_migrator)",
	"cmd/record-verify/job.go":  "the all-tenant read-only verification login (record_verify)",
	"internal/testpg/testpg.go": "test support: the superuser of the throwaway server and the logins it creates",
	"internal/testpg/scan.go":   "test support: the superuser of the throwaway server",
}
