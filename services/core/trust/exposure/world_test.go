package exposure_test

// TRU-17 (A1113; REQ-TRU-014, REQ-EXE-009, REQ-VER-007; INV-37, INV-11, INV-32, INV-12): the world of the exposure emitters' tests. A real, migrated PostgreSQL, a real signed Record chain,
// Trust's own tenant login (trust_rw) and Outcome's (outcome_rw). The events Outcome writes (POST_REMEDY_WATCH_*, INCIDENT_OPENED) are appended through the chain writer as core-outcome, on
// Outcome's own login: the hand-off to Trust is the Record, never a double. SYNTHETIC data only (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	// unit is a SYNTHETIC pack unit (money.v2 PackUnit): the meter is keyed by (tenant, unit) and the core never assumes a unit is money.
	unit  = "ex.unit.items"
	corr  = "corr_remedy1"
	watch = "prw_synth01"
	slot  = "ex.record|rec_synth1"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

// failingIDs makes the Record's event id source fail on the n-th event id: the append then fails, which is the fault of EC-E16.
type failingIDs struct {
	inner chain.IDSource
	n     int32
	count atomic.Int32
}

func (f *failingIDs) ID(prefix string) (string, error) {
	if prefix == "recev" && f.count.Add(1) == f.n {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

type world struct {
	admin    *pgxpool.Pool
	dsn      string
	trustA   *pgxpool.Pool
	trustB   *pgxpool.Pool
	outA     *pgxpool.Pool
	outB     *pgxpool.Pool
	readA    *pgxpool.Pool // the tenant's own Record read login (record_read): Trust reads the Record through it, never an Outcome table
	readB    *pgxpool.Pool
	signers  map[string]chain.Signer
	gen      *ids.Generator
	appender *chain.Appender
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A'), ($2, 'B')`, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	signers := recordsig.For(t, admin, "exposure", nil, "core-trust", "core-outcome")
	gen := ids.New(clock.System{}, nil)
	return &world{
		admin: admin, dsn: dsn, signers: signers, gen: gen,
		trustA:   testpg.TenantLogin(t, admin, dsn, "trust_rw", tenantA),
		trustB:   testpg.TenantLogin(t, admin, dsn, "trust_rw", tenantB),
		outA:     testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantA),
		outB:     testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantB),
		readA:    testpg.TenantLogin(t, admin, dsn, "record_read", tenantA),
		readB:    testpg.TenantLogin(t, admin, dsn, "record_read", tenantB),
		appender: &chain.Appender{Clock: clock.System{}, IDs: gen, Signers: signers},
	}
}

// meter is Trust's Meter on the tenant's own login; failAppend > 0 makes that numbered append of the meter fail.
func (w *world) meter(pool *pgxpool.Pool, failAppend int32) *exposure.Meter {
	var src chain.IDSource = w.gen
	if failAppend > 0 {
		src = &failingIDs{inner: w.gen, n: failAppend}
	}
	return &exposure.Meter{Pool: pool, Rec: &chain.Appender{Clock: clock.System{}, IDs: src, Signers: w.signers}, RollbackTimeout: 5 * time.Second}
}

// driver is Trust's Driver for the tenant: its own trust_rw login for the meter and the tenant's Record read login for the rows.
func (w *world) driver(tenant string) exposure.Driver {
	if tenant == tenantB {
		return exposure.Driver{Rows: exposure.PoolRows{Pool: w.readB}, Meter: w.meter(w.trustB, 0)}
	}
	return exposure.Driver{Rows: exposure.PoolRows{Pool: w.readA}, Meter: w.meter(w.trustA, 0)}
}

// envelope is what the migrating role provisions: the limit is Founder data, never code.
func (w *world) envelope(t *testing.T, tenant, u string, limit int64) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `SELECT provision_exposure_envelope($1, $2, $3)`, tenant, u, limit); err != nil {
		t.Fatal(err)
	}
}

// allow plants an ALLOW decision of the tenant: a reservation rests on it (0061, 23X07). Trust's recorder writes it in the decision's own transaction.
func (w *world) allow(t *testing.T, tenant, decision string) {
	t.Helper()
	q := fmt.Sprintf(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ('%s', '%s', jsonb_build_object('decision_id', '%s', 'tenant_id', '%s', 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:%064d', '[]', 'k1', 'aa')
		ON CONFLICT DO NOTHING`, decision, tenant, decision, tenant, 1)
	if _, err := w.admin.Exec(ctx(t), q); err != nil {
		t.Fatal(err)
	}
}

// reserved provisions nothing and reserves `magnitude` for a fresh ALLOW decision through the Meter (so the Record holds its EXPOSURE_RESERVED).
func (w *world) reserved(t *testing.T, tenant string, pool *pgxpool.Pool, decision string, magnitude int64) {
	t.Helper()
	w.allow(t, tenant, decision)
	if _, err := w.meter(pool, 0).Reserve(ctx(t), exposure.ReserveRequest{TenantID: tenant, CorrelationID: corr, DecisionID: decision, Unit: unit, Magnitude: magnitude}); err != nil {
		t.Fatal(err)
	}
}

// used is the meter as the tenant's own login reads it, and false when it cannot be read.
func (w *world) used(t *testing.T, pool *pgxpool.Pool) (used, limit int64) {
	t.Helper()
	if err := pool.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_read($1)`, unit).Scan(&used, &limit); err != nil {
		t.Fatal(err)
	}
	return used, limit
}

func (w *world) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// event is one stored Record event as the administrator reads it.
type event struct {
	ID, WrittenBy, Actor, Column, Signed, Type, ObjectRef, Correlation string
	Seq                                                                int64
	Payload                                                            string
}

func (w *world) events(t *testing.T, tenant string, types ...string) []event {
	t.Helper()
	rows, err := w.admin.Query(ctx(t), `SELECT event_id, written_by, actor, schema_version, body->>'schema_version', event_type, object_ref, correlation_id, seq, coalesce(payload::text, '')
		FROM record_event WHERE tenant_id = $1 AND event_type = ANY($2) ORDER BY seq`, tenant, types)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.ID, &e.WrittenBy, &e.Actor, &e.Column, &e.Signed, &e.Type, &e.ObjectRef, &e.Correlation, &e.Seq, &e.Payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// decodeStrict decodes a stored payload into the generated type of the contract: the type refuses a member the contract does not define and a missing one.
func decodeStrict(t *testing.T, payload string, into any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		t.Fatalf("the stored payload %s is not the contract's: %v", payload, err)
	}
}

// verifies runs the chain verifier over the tenant's whole chain under the administrator: every hash and every signature of what the tests wrote.
func (w *world) verifies(t *testing.T, tenant string) {
	t.Helper()
	if _, err := chain.Verify(ctx(t), w.admin, tenant); err != nil {
		t.Fatalf("the chain of %s does not verify: %v", tenant, err)
	}
}

// outcomeAppends writes an event as core-outcome on Outcome's own login of the tenant: what Outcome's writers do in their transaction, through the same chain writer.
func (w *world) outcomeAppends(t *testing.T, pool *pgxpool.Pool, tenant, correlation, eventType, objectRef string, payload any) {
	t.Helper()
	c := ctx(t)
	tx, err := pool.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.appender.Append(c, tx, chain.Event{TenantID: tenant, CorrelationID: correlation, WrittenBy: "core-outcome", Actor: "core-outcome", EventType: eventType, ObjectRef: objectRef, Payload: payload}); err != nil {
		_ = tx.Rollback(c)
		t.Fatalf("Outcome's %s: %v", eventType, err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
}
