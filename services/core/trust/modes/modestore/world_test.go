package modestore_test

// TRU-21 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT v1.18 §39): the test world of the mode store. A real PostgreSQL with every migration, one admin emitter login per tenant (migration 0011) and the
// per-power logins that read the setting. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	corr    = "corr_mode0001" // SYNTHETIC
	capID   = "tst.cap.example_write"
	capID2  = "tst.cap.other_write"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// failingIDs fails the Record event IDs while fail is set, so that the append of the event fails (EC-E16).
type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail && prefix == "recev" {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

func (f *failingIDs) set(v bool) { f.mu.Lock(); f.fail = v; f.mu.Unlock() }

type logins map[string]*pgxpool.Pool

func (l logins) For(tenant string) (modestore.Beginner, error) {
	p, ok := l[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login for this tenant")
	}
	return p, nil
}

// sources are the caps, the evidence and the tenant class the composition would give. Each is settable, and each can fail.
type sources struct {
	mu        sync.Mutex
	caps      modes.Caps
	basis     modes.GovernedBasis
	synthetic map[string]bool
	err       error
}

func (s *sources) Caps(context.Context, string, string) (modes.Caps, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.caps, s.err
}

func (s *sources) Governed(context.Context, string, string) (modes.GovernedBasis, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.basis, s.err
}

func (s *sources) SyntheticTenant(_ context.Context, tenant string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.synthetic[tenant], s.err
}

type world struct {
	t      *testing.T
	admin  *pgxpool.Pool
	clk    *clock.Manual
	fail   *failingIDs
	admins logins
	trust  map[string]*pgxpool.Pool
	exec   map[string]*pgxpool.Pool
	src    *sources
	store  *modestore.Store
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	gen := ids.New(clk, nil)
	w := &world{t: t, admin: admin, clk: clk, fail: &failingIDs{inner: gen}, admins: logins{}, trust: map[string]*pgxpool.Pool{}, exec: map[string]*pgxpool.Pool{}}
	w.src = &sources{caps: modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}, basis: modes.GovernedBasis{Declaring: 1, HandoffDeclared: true, HandoffDestination: true}, synthetic: map[string]bool{tenantA: true, tenantB: true}}
	sign := recordsig.All(t, admin, "modestore", nil)
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.admins[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		w.trust[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
		w.exec[id] = testpg.TenantLogin(t, admin, dsn, "execution_rw", id)
	}
	w.store = &modestore.Store{RealStanding: true, Logins: w.admins, Appender: &chain.Appender{Clock: clk, IDs: w.fail, Signers: sign}, Sources: w.src, Clock: clk, Timeout: 5 * time.Second, AssistedOpen: true}
	return w
}

func op(tenant string, a modes.Assurance, perms ...string) modes.Operator {
	return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: perms, Assurance: a, TokenID: nextToken()}
}

var tokens atomic.Int64

// nextToken is a verified token's once-only id: a new one for each operator action, as a person's sign-in gives.
func nextToken() string { return fmt.Sprintf("jti_op_%d", tokens.Add(1)) }

func strong(tenant string) modes.Operator {
	return op(tenant, modes.AssuranceStepUp, modes.PermissionModeChange)
}

func req(capability string, expected int64, read bool, w modes.WriteMode) modes.Request {
	return modes.Request{CapabilityID: capability, ExpectedVersion: expected, ReadEnabled: read, WriteMode: w}
}

type row struct {
	Version int64
	Read    bool
	Write   string
	By      string
}

// rows are the versions of a capability of a tenant, read as the administrator (the owner reads through the same policies, FORCE).
func (w *world) rows(tenant, capability string) []row {
	w.t.Helper()
	tx, err := w.admin.Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx(w.t)) //nolint:errcheck // a read
	return readRows(w.t, tx, tenant, capability)
}

func readRows(t *testing.T, q pgx.Tx, tenant, capability string) []row {
	t.Helper()
	rs, err := q.Query(ctx(t), `SELECT config_version, read_enabled, write_mode, changed_by FROM capability_mode_config WHERE tenant_id = $1 AND capability_id = $2 ORDER BY config_version`, tenant, capability)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.Version, &r.Read, &r.Write, &r.By); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

type stored struct {
	Seq       int64
	Tenant    string
	WrittenBy string
	Actor     string
	EventType string
	Payload   map[string]any
	Raw       string
}

// events are the tenant's Record events of a type in chain order, read as the administrator.
func (w *world) events(tenant, eventType string) []stored {
	w.t.Helper()
	rs, err := w.admin.Query(ctx(w.t), `SELECT seq, tenant_id, written_by, actor, event_type, payload::text FROM record_event WHERE tenant_id = $1 AND event_type = $2 ORDER BY seq`, tenant, eventType)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rs.Close()
	var out []stored
	for rs.Next() {
		var s stored
		if err := rs.Scan(&s.Seq, &s.Tenant, &s.WrittenBy, &s.Actor, &s.EventType, &s.Raw); err != nil {
			w.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(s.Raw), &s.Payload); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (w *world) killSwitch(tenant string, on bool) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), `UPDATE tenant SET kill_switch = $2 WHERE tenant_id = $1`, tenant, on); err != nil {
		w.t.Fatal(err)
	}
}
