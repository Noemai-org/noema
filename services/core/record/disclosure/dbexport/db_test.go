package dbexport_test

// REC-15, the DB export against PostgreSQL (REQ-AUD-004, REQ-SEC-004; INV-21, INV-11, INV-12, AGENT-13; rulings A20 and A1025; SYNTHETIC). The tenant binding of the record_read login and the
// row security of the Record are the database's, so another tenant's rows are never read, whatever the caller asks for. CI only: these tests need pgsodium, as the Record's signing does.
// The setup follows record/export's tests.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/disclosure"
	"github.com/Noemai-org/noema/services/core/record/disclosure/dbexport"
)

func TestMain(m *testing.M) { testpg.Main(m) }

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

type world struct {
	admin   *pgxpool.Pool
	dsn     string
	readers map[string]*pgxpool.Pool
	writers map[string]*pgxpool.Pool
	clk     *clock.Manual
	app     *chain.Appender
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := &world{admin: admin, dsn: dsn, readers: map[string]*pgxpool.Pool{}, writers: map[string]*pgxpool.Pool{}}
	for _, id := range []string{"ten_synth01", "ten_synth02"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
		w.readers[id] = testpg.TenantLogin(t, admin, dsn, "record_read", id)
	}
	w.clk = clock.NewManual(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	w.app = &chain.Appender{Clock: w.clk, IDs: ids.New(w.clk, zeros{}), Signers: recordsig.All(t, admin, "dbexport", nil)}
	return w
}

// append writes a story of events for a tenant as the core-trust emitter would (trust_rw login of that tenant).
func (w *world) append(t *testing.T, tenant string, events []spec) {
	t.Helper()
	pool := w.writer(t, tenant)
	for i, e := range events {
		w.clk.Advance(time.Second)
		tx, err := pool.Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-trust", Actor: "core-trust", EventType: e.typ,
			ObjectRef: fmt.Sprintf("dec_synth%04d", i+1), Payload: e.payload}); err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatalf("append %s: %v", e.typ, err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
}

// writer returns the tenant's trust_rw login, created once: the role of a login exists once per tenant.
func (w *world) writer(t *testing.T, tenant string) *pgxpool.Pool {
	t.Helper()
	if p, ok := w.writers[tenant]; ok {
		return p
	}
	p := testpg.TenantLogin(t, w.admin, w.dsn, "trust_rw", tenant)
	w.writers[tenant] = p
	return p
}

func (w *world) tamper(t *testing.T, sql string) {
	t.Helper()
	conn, err := w.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if tag, err := conn.Exec(ctx(t), sql); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("tamper %q: %v (%d rows)", sql, err, tag.RowsAffected())
	}
}

const (
	dbA = "ten_synth01"
	dbB = "ten_synth02"
)

// dbStory is the story without digit runs: the end-of-test scan of the Record refuses a payload string with a run of more than four digits.
func dbStory(canary string) []spec {
	return []spec{
		{"SESSION_VALIDATED", map[string]any{"channel": "TEXT"}},
		{"INPUT_RECEIVED", map[string]any{"request_id": "req_synth01", "text_note": canary + " customer words"}},
		{"DECISION_MADE", map[string]any{"decision_id": "dec_synth01", "decision_outcome": "REJECT", "policy_version": "fin.policy@3.1", "reason_codes": []any{"EVIDENCE_STALE"}, "note": canary + " note"}},
		{"VERDICT", map[string]any{"verdict": "FAILED", "verdict_id": "ver_synth01"}},
	}
}

func TestADatabaseExportOfARangeVerifiesOffline(t *testing.T) { // REQ-AUD-004, INV-21, A1025
	w := newWorld(t)
	w.append(t, dbA, dbStory("CANARY-AAA"))
	doc, out, err := dbexport.Range(ctx(t), w.readers[dbA], dbexport.Session{TenantID: dbA}, 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	res, err := disclosure.Verify(out)
	if err != nil || res.From != 2 || res.To != 4 || res.Events != 3 || res.TenantID != dbA {
		t.Fatalf("%+v %v", res, err)
	}
	if len(doc.Events) != 3 || strings.Contains(string(out), "CANARY-AAA") || !strings.Contains(string(out), `"decision_outcome":"REJECT"`) {
		t.Fatalf("document %s", out)
	}
	rows, err := chain.ReadChain(ctx(t), w.readers[dbA])
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range doc.Events {
		if r := rows[i+1]; e.Hash != r.Hash || e.PayloadHash != r.PayloadHash || e.PrevHash != r.PrevHash {
			t.Errorf("event %d: the hashes are not the stored ones", e.Seq)
		}
	}
}

func TestAnotherTenantsRowsNeverAppear(t *testing.T) { // INV-12, REQ-SEC-004: the database binds the tenant, row security is the second lock
	w := newWorld(t)
	w.append(t, dbA, dbStory("CANARY-AAA"))
	w.append(t, dbB, dbStory("CANARY-BBB"))
	_, out, err := dbexport.Range(ctx(t), w.readers[dbA], dbexport.Session{TenantID: dbA}, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), dbB) || strings.Contains(string(out), "CANARY-BBB") || !strings.Contains(string(out), dbA) {
		t.Fatalf("the document is not the session tenant's alone: %s", out)
	}
	// Tenant B's login with tenant A's session is a mismatch, and tenant A's rows are not read through it.
	doc, out, err := dbexport.Range(ctx(t), w.readers[dbB], dbexport.Session{TenantID: dbA}, 1, 4)
	if !errors.Is(err, dbexport.ErrTenantMismatch) || len(doc.Events) != 0 || out != nil {
		t.Fatalf("got %v", err)
	}
}

func TestAChainThatDoesNotVerifyIsRefusedBeforeAnyCut(t *testing.T) { // INV-11, A1025
	cases := map[string]string{
		"an edited hashed body outside the range": `UPDATE record_event SET body = jsonb_set(body, '{object_ref}', '"dec_forged01"') WHERE tenant_id = 'ten_synth01' AND seq = 4`,
		"an edited payload inside the range":      `UPDATE record_event SET payload = '{"decision_outcome": "ALLOW"}' WHERE tenant_id = 'ten_synth01' AND seq = 3`,
		"a deleted event":                         `DELETE FROM record_event WHERE tenant_id = 'ten_synth01' AND seq = 1`,
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.append(t, dbA, dbStory("CANARY-AAA"))
			if _, _, err := dbexport.Range(ctx(t), w.readers[dbA], dbexport.Session{TenantID: dbA}, 2, 3); err != nil {
				t.Fatalf("a clean chain does not export: %v", err)
			}
			w.tamper(t, sql)
			doc, out, err := dbexport.Range(ctx(t), w.readers[dbA], dbexport.Session{TenantID: dbA}, 2, 3)
			var be *chain.BreakError
			if !errors.Is(err, dbexport.ErrIntegrity) || !errors.As(err, &be) || len(doc.Events) != 0 || out != nil {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestOnlyARecordReadLoginMayExport(t *testing.T) { // ruling A20: audit reads only through the tenant-bound Record read function
	w := newWorld(t)
	w.append(t, dbA, dbStory("CANARY-AAA"))
	if _, _, err := dbexport.Range(ctx(t), nil, dbexport.Session{TenantID: dbA}, 1, 2); !errors.Is(err, dbexport.ErrNoConnection) {
		t.Fatalf("nil connection: %v", err)
	}
	// The superuser of the test cluster stands for the migrator or the owner: the login is not mapped to a tenant and the database refuses it.
	if _, out, err := dbexport.Range(ctx(t), w.admin, dbexport.Session{TenantID: dbA}, 1, 2); err == nil || out != nil || errors.Is(err, dbexport.ErrIntegrity) || !strings.Contains(err.Error(), "42501") {
		t.Fatalf("the superuser connection: %v", err)
	}
	// A writer's login is not the read path either.
	wr := w.writer(t, dbA)
	if _, out, err := dbexport.Range(ctx(t), wr, dbexport.Session{TenantID: dbA}, 1, 2); err == nil || out != nil || !strings.Contains(err.Error(), "42501") {
		t.Fatalf("a writer's login: %v", err)
	}
}

func TestTheDatabaseExportIsReadOnly(t *testing.T) { // INV-11: the export appends no event and changes no row
	w := newWorld(t)
	w.append(t, dbA, dbStory("CANARY-AAA"))
	var before, after string
	q := `SELECT count(*)::text || ':' || max(hash) FROM record_event WHERE tenant_id = 'ten_synth01'`
	if err := w.admin.QueryRow(context.Background(), q).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, _, err := dbexport.Range(ctx(t), w.readers[dbA], dbexport.Session{TenantID: dbA}, 1, 4); err != nil {
		t.Fatal(err)
	}
	if err := w.admin.QueryRow(context.Background(), q).Scan(&after); err != nil || before != after {
		t.Fatalf("the Record changed: %q to %q (%v)", before, after, err)
	}
}
