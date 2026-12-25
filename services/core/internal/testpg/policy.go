package testpg

// policy.go publishes a policy version the way the operations path does (SEC-04, A1963): only the tenant's admin emitter login may, through policy_publish_t (migration 0124). A test that needs
// an active version asks for it here instead of holding a login that a runtime process could hold. All data is SYNTHETIC.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// operators holds one admin login per database and tenant: a test publishes more than once and a login is created once.
var (
	operatorsMu sync.Mutex
	operators   = map[string]*pgxpool.Pool{}
)

// OperatorLogin is the tenant's admin emitter login in the database of admin, created at the first call and dropped when the test ends.
func OperatorLogin(t testing.TB, admin *pgxpool.Pool, tenant string) *pgxpool.Pool {
	t.Helper()
	dsn := admin.Config().ConnString()
	key := dsn + "|" + tenant
	operatorsMu.Lock()
	defer operatorsMu.Unlock()
	if p, ok := operators[key]; ok {
		return p
	}
	p := login(t, admin, dsn, "record_emitter", tenant, "admin", "p") // its own login: a test may hold another admin login of the tenant (the kill switch, a qualification)
	operators[key] = p
	t.Cleanup(func() {
		operatorsMu.Lock()
		defer operatorsMu.Unlock()
		delete(operators, key)
	})
	return p
}

// PublishPolicy publishes one version as the tenant's admin login; the database decides whether it may. It writes no Record event: a test that asserts POLICY_PUBLISHED uses policystore.Publish.
func PublishPolicy(t testing.TB, admin *pgxpool.Pool, tenant, policyID, version, documentHash string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := OperatorLogin(t, admin, tenant).Exec(ctx, `SELECT policy_publish_t($1, $2, $3, $4)`, tenant, policyID, version, documentHash)
	return err
}

// PublishPolicyAt is PublishPolicy with a publication time of the test's own and, when documentHash is nil, no hash (a row from before migration 0035). A row is insert-only and the database sets
// both, so the administrator rewrites them in a session of its own with the table's triggers off for that transaction only.
func PublishPolicyAt(t testing.TB, admin *pgxpool.Pool, tenant, policyID, version string, documentHash *string, at time.Time) error {
	t.Helper()
	hash := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	if documentHash != nil {
		hash = *documentHash
	}
	if err := PublishPolicy(t, admin, tenant, policyID, version, hash); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE policy_publication SET published_at = $1, document_hash = $2 WHERE tenant_id = $3 AND policy_id = $4 AND version = $5`, at, documentHash, tenant, policyID, version); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
