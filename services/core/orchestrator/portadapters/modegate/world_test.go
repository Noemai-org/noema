package modegate_test

// TRU-21 (REQ-TRU-017, REQ-EXE-008, REQ-SEC-004; INV-03, INV-12, INV-17): the production mode gates of Trust and Execution against a real PostgreSQL with every migration, a tenant's own logins, and the
// real mode store that writes the settings. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	corr    = "corr_gate0001"
	capID   = "tst.cap.example_write"
	packRef = "tst@1.0.0"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type logins map[string]*pgxpool.Pool

func (l logins) For(tenant string) (modestore.Beginner, error) {
	p, ok := l[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login")
	}
	return p, nil
}

// caps are the caps the store is told, and the caps the Trust gate reads; the test sets them.
type caps struct {
	c    modes.Caps
	fail string // the capability whose caps cannot be read
}

func (s *caps) Caps(_ context.Context, _, capabilityID string) (modes.Caps, error) {
	if s.fail != "" && s.fail == capabilityID {
		return modes.Caps{}, errors.New("synthetic: the caps could not be read")
	}
	return s.c, nil
}
func (s *caps) Governed(context.Context, string, string) (modes.GovernedBasis, error) {
	return modes.GovernedBasis{Declaring: 1, HandoffDeclared: true, HandoffDestination: true}, nil
}
func (s *caps) SyntheticTenant(context.Context, string) (bool, error) { return true, nil }

// trustCaps adapts the same caps to the Trust gate's source.
type trustCaps struct{ s *caps }

func (c trustCaps) Caps(ctx context.Context, _ pgx.Tx, tenantID, capabilityID string) (modes.Caps, error) {
	return c.s.Caps(ctx, tenantID, capabilityID)
}

type world struct {
	t      *testing.T
	admin  *pgxpool.Pool
	clk    *clock.Manual
	trust  map[string]*pgxpool.Pool
	exec   map[string]*pgxpool.Pool
	caps   *caps
	store  *modestore.Store
	tgate  *modegate.TrustGate
	egate  map[string]*modegate.ExecutionGate
	admins logins
	grants int
}

// newWorld is a world of SYNTHETIC tenants: the key custody is not asked of a synthetic tenant (A1894), so the mode tests that follow do not depend on it. newRealWorld is the same with REAL tenants.
func newWorld(t *testing.T) *world { return newWorldOf(t, "SYNTHETIC") }

func newRealWorld(t *testing.T) *world { return newWorldOf(t, "REAL") }

func newWorldOf(t *testing.T, class string) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	gen := ids.New(clk, nil)
	w := &world{t: t, admin: admin, clk: clk, trust: map[string]*pgxpool.Pool{}, exec: map[string]*pgxpool.Pool{}, caps: &caps{c: modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}}, egate: map[string]*modegate.ExecutionGate{}}
	admins := logins{}
	w.admins = admins
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx(t), `SELECT tenant_class_set($1, $2)`, id, class); err != nil {
			t.Fatal(err)
		}
		admins[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		w.trust[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
		w.exec[id] = testpg.TenantLogin(t, admin, dsn, "execution_rw", id)
		g, err := modegate.NewExecutionGate(w.exec[id], clk)
		if err != nil {
			t.Fatal(err)
		}
		w.egate[id] = g
	}
	w.store = &modestore.Store{RealStanding: true, AssistedOpen: true, Logins: admins, Appender: &chain.Appender{Clock: clk, IDs: gen, Signers: recordsig.All(t, admin, "modegate", nil)}, Sources: w.caps, Clock: clk, Timeout: 5 * time.Second}
	tg, err := modegate.NewTrustGate(trustCaps{w.caps}, clk)
	if err != nil {
		t.Fatal(err)
	}
	w.tgate = tg
	return w
}

func op(tenant string, a modes.Assurance) modes.Operator {
	return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{modes.PermissionModeChange}, Assurance: a, TokenID: fmt.Sprintf("jti_op_%d", tokens.Add(1))}
}

// tokens numbers the once-only ids of the verified tokens the operator signs in with.
var tokens atomic.Int64

// set is one operator action, as a strong login.
func (w *world) set(tenant string, expected int64, read bool, write modes.WriteMode) modestore.Result {
	w.t.Helper()
	res, err := w.store.Set(ctx(w.t), corr, op(tenant, modes.AssuranceStepUp), modes.Request{CapabilityID: capID, ExpectedVersion: expected, ReadEnabled: read, WriteMode: write})
	if err != nil {
		w.t.Fatal(err)
	}
	return res
}

// lower is a lowering as a session-strength login.
func (w *world) lower(tenant string, read bool, write modes.WriteMode) {
	w.t.Helper()
	if _, err := w.store.Set(ctx(w.t), corr, op(tenant, modes.AssuranceSession), modes.Request{CapabilityID: capID, ExpectedVersion: 0, ReadEnabled: read, WriteMode: write}); err != nil {
		w.t.Fatal(err)
	}
}

// grant inserts a synthetic ALLOW decision and an ISSUED grant of the tenant (the table the binding refers to) and returns the grant's id. The gates read the binding, not the grant's content.
func (w *world) grant(tenant string) string {
	w.t.Helper()
	w.grants++
	suffix := string(rune('A' + w.grants))
	id, dec := "grt_G"+suffix, "dec_G"+suffix
	if _, err := w.admin.Exec(ctx(w.t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1::text, $2::text, jsonb_build_object('decision_id', $1::text, 'tenant_id', $2::text, 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || `+testpg.BoundFieldsSQL+`,
		        'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa')`, dec, tenant); err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(w.t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1::text, $2::text, $3::text, 'n_' || $1::text, jsonb_build_object('decision_id', $3::text, 'tenant_id', $2::text, 'capability_id', $4::text, 'target_ref', 'tgt_' || $1::text, 'correlation_id', 'cor_' || $1::text) || `+testpg.GrantBoundSQL+`,
		        'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`, id, tenant, dec, capID); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// authorize runs the Trust gate in a transaction of the tenant's own trust login and commits it on success.
func (w *world) authorize(tenant string, step recorder.ModeStep) (modes.Binding, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	b, aerr := w.tgate.Authorize(ctx(w.t), tx, step)
	_ = tx.Rollback(ctx(w.t))
	return b, aerr
}

func (w *world) bind(tenant, grantID string, b modes.Binding) error {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.tgate.Bind(ctx(w.t), tx, tenant, grantID, b); err != nil {
		_ = tx.Rollback(ctx(w.t))
		return err
	}
	return tx.Commit(ctx(w.t))
}

// choose records where the tenant's handoffs go, for one capability or, with none, for all of them.
func (w *world) choose(tenant, capability string, version int64) {
	w.t.Helper()
	r, err := settings.Parse(fmt.Appendf(nil, `{"schema_version":"1.0","capability_id":%q,"expected_version":%d,"destination":"CONSOLE_ONLY","label":"SYNTHETIC"}`, capability, version))
	if err != nil {
		w.t.Fatal(err)
	}
	w.inTx(w.admins[tenant], func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: w.store.Appender}).Set(ctx(w.t), tx, tenant, "operator:op_synthetic_1", corr, r)
		return err
	})
}

// inTx commits what f does on the login.
func (w *world) inTx(p *pgxpool.Pool, f func(pgx.Tx) error) {
	w.t.Helper()
	if err := pgx.BeginFunc(ctx(w.t), p, f); err != nil {
		w.t.Fatal(err)
	}
}
