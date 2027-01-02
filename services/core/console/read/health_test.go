package read_test

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-12, INV-25, AGENT-21; A1903, A2028): what the console reads for System health, of its own tenant only, on a real PostgreSQL
// with every migration, through the read-only console login. Nothing is zero when it was not read: an empty source gives an empty read, never a count of 0 for the page to show. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

type healthWorld struct {
	t       *testing.T
	admin   *pgxpool.Pool
	clk     *clock.Manual
	console map[string]*read.DB
	raw     map[string]*pgxpool.Pool
	trust   *pgxpool.Pool
}

func newHealthWorld(t *testing.T) *healthWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	w := &healthWorld{t: t, admin: admin, clk: clock.NewManual(time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)), console: map[string]*read.DB{}, raw: map[string]*pgxpool.Pool{}}
	for _, tenant := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tenant); err != nil {
			t.Fatal(err)
		}
		w.raw[tenant] = testpg.TenantLogin(t, admin, dsn, "console_read", tenant)
		d, err := read.New(w.raw[tenant], 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		w.console[tenant] = d
	}
	w.trust = testpg.TenantLogin(t, admin, dsn, "trust_rw", tenantA)
	return w
}

// seed writes the synthetic rows the four reads look at, as the platform/db test does (the signed paths need the signing extension; the read looks at the columns only).
func (w *healthWorld) seed(extraCommands int) {
	t := w.t
	conn, err := w.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(context.Background(), q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	qual := func(tenant, connector, command, tier, from, until string) {
		rec := `{"command":"` + command + `","connector_id":"` + connector + `","qualified_at":"` + from + `","tier":"` + tier + `","valid_until":"` + until + `"}`
		run(`INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256)
			VALUES ($1,$2,$3,$4,$5::timestamptz,$6::timestamptz,convert_to($7,'UTF8'),'sha256:' || encode(sha256(convert_to($7,'UTF8')),'hex'))`, tenant, connector, command, tier, from, until, rec)
	}
	qual(tenantA, "bench-conn", "demo.cap.write", "A", "2026-12-20T08:00:00Z", "2027-01-20T08:00:00Z")
	qual(tenantA, "bench-conn", "demo.cap.other", "B", "2026-11-02T08:00:00Z", "2026-12-02T08:00:00Z")
	qual(tenantB, "other-conn", "demo.cap.write", "C", "2026-12-21T08:00:00Z", "2027-01-21T08:00:00Z")
	for i := 0; i < extraCommands; i++ {
		qual(tenantA, "bench-conn", "demo.cap.extra"+string(rune('a'+i)), "A", "2026-12-20T08:00:00Z", "2027-01-20T08:00:00Z")
	}
	run(`SET session_replication_role = replica`)
	run(`ALTER TABLE execution_receipt DISABLE TRIGGER execution_receipt_verify`)
	run(`ALTER TABLE record_event DISABLE TRIGGER record_event_verify`)
	run(`INSERT INTO execution_receipt (receipt_id, tenant_id, grant_id, attempt, idempotency_key, logical_action, execution_state, raw_status, json, sig_key_id, sig_value, signed_jcs, created_at, dispatched_at)
		VALUES ('rcp_1', $1, 'grt_1', 1, 'k_1', 'demo.cap.write', 'ACKNOWLEDGED', '200', '{}', 'k', 'v', '\x00'::bytea, '2026-12-26T08:41:00Z', '2026-12-26T08:41:00Z'),
		       ('rcp_2', $2, 'grt_2', 1, 'k_2', 'demo.cap.write', 'ACKNOWLEDGED', '200', '{}', 'k', 'v', '\x00'::bytea, '2026-12-26T08:50:00Z', '2026-12-26T08:50:00Z')`, tenantA, tenantB)
	for i, at := range []string{"2026-12-24T10:00:00Z", "2026-12-25T14:02:00Z"} {
		run(`INSERT INTO record_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body, sig_key_id, sig_value, signed_jcs)
			VALUES ($4, $1, $2::bigint, 'p', 'h_' || $4, 'core-orchestrator', 'PROVIDER_FAILOVER', 'o', 'ph', 'cor_1', $3::timestamptz, '1', 'a', '{}', 'k', 'v', '\x00'::bytea)`, tenantA, i+1, at, "evt_a_"+strconv.Itoa(i))
	}
	run(`SET session_replication_role = origin`)
	var id string
	if err := conn.QueryRow(context.Background(), `SELECT key_register('core-execution', 1, decode(repeat('ab', 32), 'hex'))`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	run(`SELECT key_retire($1)`, id)
	if err := conn.QueryRow(context.Background(), `SELECT key_register('core-execution', 2, decode(repeat('cd', 32), 'hex'))`).Scan(&id); err != nil {
		t.Fatal(err)
	}
}

func TestTheHealthReadIsTheLoginsOwnTenantAtTheClocksInstant(t *testing.T) { // REQ-UI-003, INV-12
	w := newHealthWorld(t)
	w.seed(0)
	h, err := w.console[tenantA].Health(ctx(t), w.clk, 50)
	if err != nil {
		t.Fatal(err)
	}
	if !h.AsOf.Equal(w.clk.Now()) {
		t.Errorf("as of %v, want the clock's %v", h.AsOf, w.clk.Now())
	}
	if len(h.Connectors) != 2 || h.Connectors[0].Command != "demo.cap.other" || h.Connectors[1].Command != "demo.cap.write" || h.Connectors[1].Tier != "A" {
		t.Errorf("connectors %+v", h.Connectors)
	}
	if h.Acknowledged == nil || !h.Acknowledged.Equal(time.Date(2026, 12, 26, 8, 41, 0, 0, time.UTC)) {
		t.Errorf("acknowledged %v", h.Acknowledged)
	}
	if h.Failovers == nil || h.Failovers.Total != 2 || !h.Failovers.Latest.Equal(time.Date(2026, 12, 25, 14, 2, 0, 0, time.UTC)) {
		t.Errorf("failovers %+v", h.Failovers)
	}
	if len(h.Keys) != 1 || h.Keys[0].Identity != "core-execution" || h.Keys[0].ActiveSince == nil || h.Keys[0].Retired != 1 || h.Keys[0].Revoked != 0 {
		t.Errorf("keys %+v", h.Keys)
	}
	b, err := w.console[tenantB].Health(ctx(t), w.clk, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Connectors) != 1 || b.Connectors[0].Connector != "other-conn" || b.Failovers != nil || b.Acknowledged == nil || !b.Acknowledged.Equal(time.Date(2026, 12, 26, 8, 50, 0, 0, time.UTC)) {
		t.Errorf("B reads %+v: another tenant's rows leaked, or B's own are missing (B has no failover: nil, never 0)", b)
	}
}

func TestAnEmptySourceIsAnEmptyReadAndNeverAZero(t *testing.T) { // A1903
	w := newHealthWorld(t)
	h, err := w.console[tenantA].Health(ctx(t), w.clk, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Connectors) != 0 || h.Acknowledged != nil || h.Failovers != nil || len(h.Keys) != 0 {
		t.Errorf("nothing stored reads %+v", h)
	}
}

func TestMoreRowsThanTheBoundIsOneUnavailableAndNeverAShortenedList(t *testing.T) { // the console never drops what it cannot show
	w := newHealthWorld(t)
	w.seed(3) // five commands for A
	if _, err := w.console[tenantA].Health(ctx(t), w.clk, 4); !errors.Is(err, read.ErrUnavailable) {
		t.Errorf("five commands with a bound of four: %v", err)
	}
	if h, err := w.console[tenantA].Health(ctx(t), w.clk, 5); err != nil || len(h.Connectors) != 5 {
		t.Errorf("five commands with a bound of five: %d %v", len(h.Connectors), err)
	}
}

func TestTheHealthReadRefusesABadBoundAndAClocklessCall(t *testing.T) {
	w := newHealthWorld(t)
	for _, n := range []int{0, -1} {
		if _, err := w.console[tenantA].Health(ctx(t), w.clk, n); !errors.Is(err, read.ErrBadPage) {
			t.Errorf("bound %d: %v", n, err)
		}
	}
	if _, err := w.console[tenantA].Health(ctx(t), nil, 5); !errors.Is(err, read.ErrBadPage) {
		t.Errorf("no clock: %v", err)
	}
}

func TestALoginThatIsNotAConsoleLoginReadsNoHealthAndTheErrorHoldsNoDriverText(t *testing.T) { // INV-25
	w := newHealthWorld(t)
	d, err := read.New(w.trust, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Health(ctx(t), w.clk, 5)
	if !errors.Is(err, read.ErrUnavailable) || strings.Contains(strings.ToLower(err.Error()), "permission") || strings.Contains(strings.ToLower(err.Error()), "sqlstate") {
		t.Errorf("a trust login: %v", err)
	}
}
