package delivery_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA   = "ten_aa"
	tenantB   = "ten_bb"
	operator  = "operator:op_synthetic_1"
	console   = `"destination":"CONSOLE_ONLY","label":"Operator console"`
	connector = `"destination":"CONNECTOR","connector_id":"synthetic_channel","channel_ref":"ops","label":"Operations desk (SYNTHETIC)"`
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// failingIDs refuses Record event ids while fail is set, so that an append fails (EC-E16).
type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

type world struct {
	t      *testing.T
	admin  *pgxpool.Pool
	clk    *clock.Manual
	ids    *failingIDs
	rec    *chain.Appender
	logins map[string]*pgxpool.Pool // "<emitter> <tenant>"
	mu     sync.Mutex
	n      int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, ids: &failingIDs{inner: ids.New(clk, nil)}, logins: map[string]*pgxpool.Pool{}}
	w.rec = &chain.Appender{Clock: clk, IDs: w.ids, Signers: recordsig.For(t, admin, "handoff-delivery", nil, "admin", "core-trust", "core-execution", "core-outcome", "core-workflows")}
	for _, id := range []string{tenantA, tenantB} {
		w.exec(`INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id)
		w.logins["admin "+id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		for emitter, power := range map[string]string{"core-trust": "trust_rw", "core-execution": "execution_rw", "core-outcome": "outcome_rw", "core-workflows": "orchestrator_rw"} {
			w.logins[emitter+" "+id] = testpg.TenantLogin(t, admin, dsn, power, id)
		}
	}
	return w
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), q, args...); err != nil {
		w.t.Fatalf("%v\n%s", err, q)
	}
}

func (w *world) count(q string, args ...any) (n int) {
	w.t.Helper()
	if err := w.admin.QueryRow(ctx(w.t), q, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) tx(p *pgxpool.Pool, f func(pgx.Tx) error) error {
	c := ctx(w.t)
	tx, err := p.Begin(c)
	if err != nil {
		return err
	}
	defer tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit(c)
}

// say puts one event on the tenant's Record as its emitter.
func (w *world) say(tenant, emitter, correlation, eventType, objectRef string, payload map[string]any) string {
	w.t.Helper()
	version, ok := contracts.EventMinor(eventType)
	if !ok {
		w.t.Fatalf("the contract's table lists no version for %s", eventType)
	}
	var id string
	reason, _ := payload["reason"].(string)
	if err := w.tx(w.logins[emitter+" "+tenant], func(tx pgx.Tx) error {
		st, err := w.rec.Append(ctx(w.t), tx, chain.Event{TenantID: tenant, CorrelationID: correlation, WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: objectRef, SchemaVersion: version, Reason: reason, Payload: payload})
		id = st.EventID
		return err
	}); err != nil {
		w.t.Fatalf("%s: %v", eventType, err)
	}
	return id
}

// setting makes one version of the tenant's default setting and returns its version.
func (w *world) setting(tenant, choice string, expected int64) int64 {
	w.t.Helper()
	r, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":"","expected_version":%d,%s}`, expected, choice)))
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.tx(w.logins["admin "+tenant], func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: w.rec}).Set(ctx(w.t), tx, tenant, operator, "corr_setting0001", r)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
	return expected + 1
}

// escalating is an investigation that waits for its handoff: Trust's ESCALATE bound to a version of the default setting (0 for none) in a mode (empty for none).
func (w *world) escalating(tenant, suffix string, version int64, mode string) string {
	w.t.Helper()
	w.exec(`WITH off AS (SELECT set_config('session_replication_role', 'replica', true)) INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		SELECT $1, 'inv_' || $2, 'recev_' || $2, 'corr_' || $2, 'RECEIVED', 0, 'usr_100', 'ops', 'ses_' || $2 FROM off`, tenant, suffix)
	w.state(tenant, suffix, "ESCALATING")
	p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE"}
	if version > 0 {
		p["handoff_setting"] = map[string]any{"capability_id": "", "config_version": version}
	}
	if mode != "" {
		p["mode"] = mode
	}
	w.say(tenant, "core-trust", "corr_"+suffix, "DECISION_MADE", "dec_"+suffix, p)
	return "hof_" + suffix
}

func (w *world) state(tenant, suffix, state string) {
	w.t.Helper()
	w.exec(`UPDATE investigation SET state = $3, state_version = state_version + 1 WHERE tenant_id = $1 AND investigation_id = 'inv_' || $2`, tenant, suffix, state)
}

// granted is what Trust writes for one delivery step of the handoff: its ALLOW that names the disposition, and the grant.
func (w *world) granted(tenant, suffix string) (decision, grant string) {
	w.t.Helper()
	w.mu.Lock()
	w.n++
	n := w.n
	w.mu.Unlock()
	decision, grant = fmt.Sprintf("dec_%sstep%d", suffix, n), fmt.Sprintf("grt_%s%d", suffix, n)
	w.say(tenant, "core-trust", "corr_"+suffix, "DECISION_MADE", decision, map[string]any{"decision_id": decision, "decision_outcome": "ALLOW", "disposition_decision_id": "dec_" + suffix})
	w.say(tenant, "core-trust", "corr_"+suffix, "GRANT_ISSUED", grant, map[string]any{"grant_id": grant, "decision_id": decision, "capability_id": "syn.cap.deliver", "plan_step": 1,
		"expires_at": w.clk.Now().Add(time.Minute).Format("2006-01-02T15:04:05.000Z")})
	return decision, grant
}

func (w *world) store(tenant string) *delivery.Store {
	return &delivery.Store{Pool: w.logins["core-workflows "+tenant], Rec: w.rec, RollbackTimeout: 5 * time.Second}
}

// target stands in for Trust, Execution and Outcome: it writes on the Record what each of them writes and counts the messages that leave. A grant is spent once.
type target struct {
	w       *world
	mu      sync.Mutex
	sent    map[string]int // by grant
	spent   map[string]bool
	asked   int
	void    string // the reason Execution refuses with, before it sends
	crash   bool   // Execution dies after the send, before the receipt
	lost    bool   // Execution holds no attempt of the grant that waits for a receipt
	late    bool   // another writer stored the receipt while this one looked for it
	verdict string // what Outcome finds; empty while the settle window is open
	ended   delivery.Status
	err     error
	during  func(delivery.Handoff) // what happens elsewhere while Trust decides
}

func (x *target) Ask(_ context.Context, h delivery.Handoff) (delivery.Answer, error) {
	x.mu.Lock()
	x.asked++
	ended, err := x.ended, x.err
	x.mu.Unlock()
	if x.during != nil {
		x.during(h)
	}
	if err != nil || ended != "" {
		return delivery.Answer{Ended: ended}, err
	}
	d, g := x.w.granted(h.TenantID, h.Ref[4:])
	return delivery.Answer{DecisionID: d, GrantID: g}, nil
}

func (x *target) suffix(grant string) string {
	x.w.t.Helper()
	var corr string
	if err := x.w.admin.QueryRow(ctx(x.w.t), `SELECT correlation_id FROM record_event WHERE event_type = 'GRANT_ISSUED' AND object_ref = $1`, grant).Scan(&corr); err != nil {
		x.w.t.Fatal(err)
	}
	return corr
}

func (x *target) Execute(_ context.Context, tenant, grant string) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	corr := x.suffix(grant)
	switch {
	case x.spent[grant]:
		return nil
	case x.void != "":
		x.w.say(tenant, "core-execution", corr, "GRANT_VOIDED", grant, map[string]any{"grant_id": grant, "reason": x.void, "from_status": "ISSUED", "to_status": "VOID"})
		return nil
	}
	x.spent[grant] = true
	x.w.say(tenant, "core-execution", corr, "GRANT_SPENT", grant, map[string]any{"grant_id": grant, "attempt": 1})
	x.sent[grant]++
	if x.crash {
		return errors.New("synthetic: the process died")
	}
	x.w.say(tenant, "core-execution", corr, "RECEIPT", grant, map[string]any{"receipt_id": "rcp_" + grant[4:], "grant_id": grant, "state": "DISPATCHED"})
	return nil
}

func (x *target) RecoverGrant(_ context.Context, tenant, grant string) (int, error) {
	if x.lost {
		return 0, x.err
	}
	x.w.say(tenant, "core-execution", x.suffix(grant), "RECEIPT", grant, map[string]any{"receipt_id": "rcp_" + grant[4:], "grant_id": grant, "state": "OUTCOME_UNKNOWN"})
	if x.late {
		return 0, nil
	}
	return 1, nil
}

func (x *target) Verify(_ context.Context, h delivery.Handoff) error {
	if x.verdict != "" {
		x.w.say(h.TenantID, "core-outcome", h.CorrelationID, "VERDICT", "ver_"+h.GrantID[4:], map[string]any{"verdict": map[string]any{"receipt_id": h.ReceiptID, "verdict": x.verdict}})
	}
	return nil
}

func (x *target) messages() (n int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, c := range x.sent {
		n += c
	}
	return n
}

func (w *world) target() *target {
	return &target{w: w, sent: map[string]int{}, spent: map[string]bool{}}
}

func (w *world) courier(tenant string, x *target) *delivery.Courier {
	return &delivery.Courier{Store: w.store(tenant), Trust: x, Execution: x, Outcome: x, Clock: w.clk}
}

func round(t *testing.T, c *delivery.Courier, tenant string) delivery.Report {
	t.Helper()
	rep, err := c.SweepDue(ctx(t), tenant, 10)
	if err != nil {
		t.Fatalf("round: %v", err)
	}
	return rep
}

func (w *world) alerts(ref string) (status string, events int) {
	w.t.Helper()
	err := w.admin.QueryRow(ctx(w.t), `SELECT status FROM handoff_alert WHERE handoff_ref = $1`, ref).Scan(&status)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		w.t.Fatal(err)
	}
	return status, w.count(`SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED' AND object_ref = $1`, ref)
}
