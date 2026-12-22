package db_test

// PLT-11: the reviewed exceptions of the cross-tenant matrix (tenant_matrix_test.go). Each entry names its reason; an entry that no longer holds fails the matrix.

// allTenantReaders are the roles that read every tenant's rows ON PURPOSE, by a SELECT-only `true` policy, and only on the tables named: the chain verifier (REC-05) and the
// nightly evidence recompute (EVD-03). Anything else that sees tenant B's row is a failure.
var allTenantReaders = map[string]map[string]bool{}

// ownerRegistry are the registry tables of A920 that the migration login owns and writes as the provisioning role. They hold no row security by that ruling (no runtime role holds a
// privilege on them); the matrix does not attack the migration login on them, and tenant_registry_test.go proves the runtime side.
var ownerRegistry = map[string]string{}

// reviewedGrants: every tenant table, and for each role the privileges it holds (S select, I insert, U update, D delete, T truncate, R references, G trigger). Empty first (red).
var reviewedGrants = map[string]map[string]string{}

// reviewedTenantArgDefiners: SECURITY DEFINER functions that take a tenant argument.
var reviewedTenantArgDefiners = map[string]tenantArgDefiner{}

// reviewedRegistryTouches: functions whose body names tenant_login, exposure_envelope or tenant_pack_set.
var reviewedRegistryTouches = map[string]registryTouch{}

// reviewedTenantSQL: file (relative to services/core) -> the tenant tables its SQL names and its count of statements with no tenant_id predicate.
var reviewedTenantSQL = map[string]sqlInventoryEntry{}

// reviewedSessionStatements: file -> literals that alter a session and were reviewed (none expected).
var reviewedSessionStatements = map[string]string{}

// reviewedPoolOpeners: the only non-test files that open a database connection, and the login each connects as.
var reviewedPoolOpeners = map[string]string{}
