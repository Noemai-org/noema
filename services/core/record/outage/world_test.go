package outage_test

// SEC-24 (A2133, A2139, A2018; REQ-AUD-001, REQ-SEC-001, REQ-SEC-004; INV-07). The world of the tests: a real PostgreSQL with every migration, a real signed chain, one tenant's orchestrator login and a
// manual clock. Nothing of the database or the Record is faked. The signers are SYNTHETIC keys made by recordsig (AGENT-25); the failing signer is a signer that fails, which is the fault.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/outage"
)

const emitter = "core-workflows" // the Record emitter of the orchestrator login, the one login the signing-outage functions are granted to (A2390a, INV-29)

var t0 = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC) // SYNTHETIC

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

// flaky is a signer that fails while down is set and signs with the real synthetic key otherwise; lie makes it answer a signature that is not one.
type flaky struct {
	real chain.Signer
	down atomic.Bool
	lie  atomic.Bool
}

var errKeyService = errors.New("the key service is unavailable") // SYNTHETIC provider text: it must never reach the Record

func (f *flaky) SignRecordEvent(ctx context.Context, body map[string]any) (string, string, []byte, error) {
	if f.down.Load() {
		return "", "", nil, errKeyService
	}
	k, sig, jcs, err := f.real.SignRecordEvent(ctx, body)
	if err == nil && f.lie.Load() {
		sig = "00" + sig[2:]
	}
	return k, sig, jcs, err
}

// jumpClock is a SYNTHETIC clock that a test can move in either direction: the clock jumps of the fault list.
type jumpClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *jumpClock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *jumpClock) Set(t time.Time)         { c.mu.Lock(); c.now = t.UTC(); c.mu.Unlock() }
func (c *jumpClock) Advance(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }
func (c *jumpClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- c.Now().Add(d)
	return ch
}

var _ clock.Clock = (*jumpClock)(nil)

type world struct {
	admin  *pgxpool.Pool
	dsn    string
	signer *flaky
	clk    *jumpClock
	gen    *ids.Generator
}

type tenantWorld struct {
	w      *world
	id     string
	exec   *pgxpool.Pool
	reader *pgxpool.Pool
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	real := recordsig.For(t, admin, "outage", nil, emitter)[emitter]
	clk := &jumpClock{now: t0}
	return &world{admin: admin, dsn: dsn, signer: &flaky{real: real}, clk: clk, gen: ids.New(clk, nil)}
}

func (w *world) tenant(t *testing.T, id string) *tenantWorld {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
		t.Fatal(err)
	}
	return &tenantWorld{w: w, id: id, exec: testpg.TenantLogin(t, w.admin, w.dsn, "orchestrator_rw", id), reader: testpg.TenantLogin(t, w.admin, w.dsn, "record_read", id)}
}

// appender is the chain writer with the world's failing signer. withOutage hooks a Tracker's port in, as the composition does for every writer but the tracker's own.
func (tn *tenantWorld) appender(port signoutage.Port) *chain.Appender {
	return &chain.Appender{Clock: tn.w.clk, IDs: tn.w.gen, Signers: map[string]chain.Signer{emitter: tn.w.signer}, Outage: port}
}

func (tn *tenantWorld) tracker() *outage.Tracker {
	return &outage.Tracker{Pool: tn.exec, Clock: tn.w.clk, IDs: tn.w.gen, Rec: tn.appender(nil), WrittenBy: emitter, Timeout: 10 * time.Second}
}

// events are the SIGNING_OUTAGE_RECOVERED rows of the tenant's chain, read through the one read path.
func (tn *tenantWorld) events(t *testing.T) []chain.Row {
	t.Helper()
	rows, err := chain.ReadChain(ctx(t), tn.reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chain.VerifyRows(tn.id, rows); err != nil {
		t.Fatalf("the chain does not verify: %v", err)
	}
	var out []chain.Row
	for _, r := range rows {
		if r.EventType == outage.EventType {
			out = append(out, r)
		}
	}
	return out
}

func (tn *tenantWorld) rows(t *testing.T) int {
	t.Helper()
	var n int
	if err := tn.w.admin.QueryRow(ctx(t), `SELECT count(*) FROM signing_outage WHERE tenant_id = $1`, tn.id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func refuse(t *testing.T, tr *outage.Tracker, tenant string, n int, c signoutage.Class) {
	t.Helper()
	for i := 0; i < n; i++ {
		if err := tr.Refused(ctx(t), tenant, c); err != nil {
			t.Fatalf("Refused %s: %v", c, err)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// appendEvent is an ordinary Record event (an operator-neutral one) for the appender tests.
func appendEvent() chain.Event {
	return chain.Event{TenantID: tenantA, CorrelationID: "corr_synth0001", WrittenBy: emitter, Actor: emitter, EventType: "GRANT_SPENT", ObjectRef: "grt_synth0001"}
}
