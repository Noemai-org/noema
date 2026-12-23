package main

// OBS-06c (Architect ruling A1844; OD-P-243): the scheduled Record observer is not an access to the Record. A background read by the observer writes no RECORD_ACCESSED line to the access
// log (REQ-AUD-003: reads are logged in the access log, not the chain, and the G1 gate counts those lines), appends no event of any kind, and issues nothing but SELECTs inside a read-only
// transaction. REQ-AUD-003, REQ-OBS-001, REQ-AUD-006, DEBT-02 criterion 2, INV-04, AGENT-13, AGENT-21. Real PostgreSQL, the production startRecordObserver and recordsReader, no mock library.
// All data is SYNTHETIC. NON-BLOCKING by ruling: it pins what the code does today so that SR can confirm it; it changes no non-test code.

import (
	"context"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

const accessLine = "RECORD_ACCESSED"

// lineLog is a real slog handler that keeps every message written to it.
type lineLog struct {
	mu   sync.Mutex
	msgs []string
}

func (l *lineLog) Enabled(context.Context, slog.Level) bool { return true }
func (l *lineLog) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.msgs = append(l.msgs, r.Message)
	return nil
}
func (l *lineLog) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *lineLog) WithGroup(string) slog.Handler      { return l }
func (l *lineLog) count(msg string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, m := range l.msgs {
		if m == msg {
			n++
		}
	}
	return n
}

// stmtLog sits between the observer and the real pool and keeps every statement the observer sends and every transaction end, so that "read only" is observed and not assumed.
type stmtLog struct {
	mu    sync.Mutex
	sql   []string
	opts  []pgx.TxOptions
	ended []string
	pool  reconstruct.TxBeginner
}

func (s *stmtLog) For(string) (reconstruct.TxBeginner, error) { return s, nil }
func (s *stmtLog) BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	tx, err := s.pool.BeginTx(ctx, o)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.opts = append(s.opts, o)
	s.mu.Unlock()
	return &loggedTx{Tx: tx, s: s}, nil
}

type loggedTx struct {
	pgx.Tx
	s *stmtLog
}

func (t *loggedTx) note(q string) {
	t.s.mu.Lock()
	t.s.sql = append(t.s.sql, strings.ToUpper(strings.Join(strings.Fields(q), " ")))
	t.s.mu.Unlock()
}
func (t *loggedTx) Query(ctx context.Context, q string, a ...any) (pgx.Rows, error) {
	t.note(q)
	return t.Tx.Query(ctx, q, a...)
}
func (t *loggedTx) QueryRow(ctx context.Context, q string, a ...any) pgx.Row {
	t.note(q)
	return t.Tx.QueryRow(ctx, q, a...)
}
func (t *loggedTx) Exec(ctx context.Context, q string, a ...any) (pgconn.CommandTag, error) {
	t.note(q)
	return t.Tx.Exec(ctx, q, a...)
}
func (t *loggedTx) Commit(ctx context.Context) error {
	t.s.mu.Lock()
	t.s.ended = append(t.s.ended, "COMMIT")
	t.s.mu.Unlock()
	return t.Tx.Commit(ctx)
}

// A1844, REQ-AUD-003, DEBT-02 criterion 2: an observer pass over a tenant chain that holds SIGNATURE_INVALID events counts them and writes NO RECORD_ACCESSED line and no Record event, and the chain
// before and after the pass is identical and still verifies.
func TestOBS06cTheRecordObserverWritesNoRecordAccessedLineAndNoEvent(t *testing.T) {
	r := newRCVRig(t)
	ctx := rcvCtx(t)
	gid, _, err := r.rcvIssue(ctx, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		ev := controller.Event{Type: "SECURITY_EVENT", Kind: "SIGNATURE_INVALID", GrantID: gid, Detail: controller.CauseSignatureNotVerified,
			Payload: map[string]any{"cause": controller.CauseSignatureNotVerified, "receipt_id": "rcpt_synthetic0" + string(rune('0'+i)), "attempt": i}}
		if err := controllerEvents(t, r.ctl).Append(ctx, rcvTenant, ev); err != nil {
			t.Fatal(err)
		}
	}
	read := func() []chain.Row {
		rows, err := chain.ReadChain(ctx, r.pools["record_read"])
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := read()
	sigs := 0
	for _, row := range before {
		if row.EventType == "SECURITY_EVENT" && strings.Contains(row.Body, `"SIGNATURE_INVALID"`) {
			sigs++
		}
	}
	if sigs != 2 {
		t.Fatalf("the Record holds %d SIGNATURE_INVALID events; want 2", sigs)
	}
	totalBefore := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1`, rcvTenant)

	o, err := newObsMetrics(clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	access := &lineLog{}
	spy := &stmtLog{pool: r.pools["record_read"]}
	comps := Components{Records: spy, ServedTenants: []string{rcvTenant}, AccessLog: slog.New(access)}
	env := Env{Getenv: func(k string) string { return map[string]string{EnvMetricsObserveInterval: "3600000"}[k] }}
	stop, err := startRecordObserver(ctx, env, o, comps, slog.New(access))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := o.std.Counter(gateSignatureInvalid)
	deadline := time.Now().Add(30 * time.Second)
	for c.Value() != 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	if c.Value() != 2 {
		t.Fatalf("the observer counted %d; want 2 (it must have read the chain for this test to mean anything)", c.Value())
	}

	if n := access.count(accessLine); n != 0 {
		t.Fatalf("the observer wrote %d %s lines to the access log; want 0", n, accessLine)
	}
	// Control: this log does hear the real access path, so the zero above is not a log that cannot hear.
	if err := (reconstruct.LogSink{Log: slog.New(access)}).LogAccess(ctx, reconstruct.AccessEntry{TenantID: rcvTenant, Outcome: "SERVED"}); err != nil {
		t.Fatal(err)
	}
	if n := access.count(accessLine); n != 1 {
		t.Fatalf("control: the real access path wrote %d lines; want 1", n)
	}

	if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2`, rcvTenant, accessLine); n != 0 {
		t.Fatalf("the Record holds %d %s events; want 0", n, accessLine)
	}
	if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1`, rcvTenant); n != totalBefore {
		t.Fatalf("the Record holds %d events after the pass, %d before: the observer appended", n, totalBefore)
	}
	after := read()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("the chain changed across the observer pass: %d rows before, %d after", len(before), len(after))
	}
	if _, err := chain.VerifyRows(rcvTenant, after); err != nil {
		t.Fatalf("the chain no longer verifies: %v", err)
	}

	// Read only, observed: at least one transaction, every one REPEATABLE READ and read only, nothing sent but SELECTs, nothing committed.
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if len(spy.opts) == 0 || len(spy.sql) == 0 {
		t.Fatalf("the observer made %d transactions and %d statements; want at least one of each", len(spy.opts), len(spy.sql))
	}
	for _, o := range spy.opts {
		if o.IsoLevel != pgx.RepeatableRead || o.AccessMode != pgx.ReadOnly {
			t.Errorf("transaction options %+v; want REPEATABLE READ and read only", o)
		}
	}
	for _, q := range spy.sql {
		if !strings.HasPrefix(q, "SELECT ") || strings.Contains(q, "INSERT") || strings.Contains(q, "UPDATE ") || strings.Contains(q, "DELETE ") {
			t.Errorf("the observer sent a statement that is not a plain SELECT: %.60s", q)
		}
	}
	if len(spy.ended) != 0 {
		t.Errorf("the observer ended a transaction with %v; a read-only read is rolled back", spy.ended)
	}
}
