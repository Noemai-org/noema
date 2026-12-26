package db_test

// A1781 (DEC-2026-12-22-rulings-a1765-a1777; A1518 "replay and idempotency", DEC-2026-12-19-rulings-a1518-a1521; REQ-AUD-001, REQ-SEC-004, INV-12): the replay lookup
// of a signed agent proposal is bounded by the replay retention. A second arrival of the same signature is found only among the tenant's own PROPOSAL_RECEIVED events
// that were accepted at or after the instant the caller names (the start of the retention span, measured from the first acceptance, A1518), through one tenant-bound
// read function and its own named index, never by reading the tenant's whole chain. The retention value itself is the enterprise's setting (replay_retention_s); this
// migration holds no value. All data is SYNTHETIC.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Two SYNTHETIC signature hashes, each a sha256: content hash of 64 hex digits.
var (
	replaySigA = "sha256:" + strings.Repeat("a1", 32)
	replaySigB = "sha256:" + strings.Repeat("b2", 32)
)

const (
	findReplaySig = `SELECT event_id, correlation_id, payload FROM record_find_proposal_signature_t($1, $2)`
	lookupFn      = "record_find_proposal_signature_t"
)

type replayWorld struct {
	admin   *pgxpool.Pool
	dsn     string
	clk     *clock.Manual
	app     *chain.Appender
	writers map[string]*pgxpool.Pool
}

func newReplayWorld(t *testing.T) *replayWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_synth01", "ten_synth02"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	clk := clock.NewManual(time.Date(2026, 10, 1, 9, 40, 0, 0, time.UTC)) // SYNTHETIC
	return &replayWorld{admin: admin, dsn: dsn, clk: clk, writers: map[string]*pgxpool.Pool{},
		app: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "a1781", nil)}}
}

// receive appends one PROPOSAL_RECEIVED (record-event v6) to the tenant's chain at the clock's instant, as the edge writes it, and returns its event ID.
func (w *replayWorld) receive(t *testing.T, tenant, corr, signature string) string {
	t.Helper()
	return w.appendV6(t, "PROPOSAL_RECEIVED", tenant, corr, signature)
}

// appendV6 appends one record-event v6 event of eventType whose payload carries the signature hash.
func (w *replayWorld) appendV6(t *testing.T, eventType, tenant, corr, signature string) string {
	t.Helper()
	p, ok := w.writers[tenant]
	if !ok {
		p = testpg.EmitterLogin(t, w.admin, w.dsn, tenant, "core-edge")
		w.writers[tenant] = p
	}
	tx, err := p.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	st, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-edge", Actor: "end_user:usr_SYN01",
		EventType: eventType, ObjectRef: "prp_syn" + strings.TrimPrefix(corr, "corr_"), SchemaVersion: chain.SchemaVersionV6,
		Payload: map[string]any{"proposal_id": "prp_syn" + strings.TrimPrefix(corr, "corr_"), "signature_sha256": signature}})
	if err != nil {
		t.Fatalf("append %s: %v", eventType, err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return st.EventID
}

// find calls the lookup as the tenant's record_read login and returns the event IDs it gives.
func findReplay(t *testing.T, reader *pgxpool.Pool, signature string, since time.Time) []string {
	t.Helper()
	rows, err := reader.Query(ctx(t), findReplaySig, signature, since)
	if err != nil {
		t.Fatalf("%s: %v", lookupFn, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, corr, payload string
		if err := rows.Scan(&id, &corr, &payload); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(payload, signature) {
			t.Errorf("the lookup gave %s with a payload that does not hold the signature", id)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// The lookup finds the first acceptance of a signature inside the span, and nothing before the span's start, in another tenant, or of another event type.
func TestTheReplayLookupIsBoundedByTheRetentionSpanAndTheTenant(t *testing.T) {
	w := newReplayWorld(t)
	early := w.receive(t, "ten_synth01", "corr_synrp1", replaySigA) // accepted at 09:40:00 plus one tick
	w.clk.Advance(10 * time.Minute)
	spanStart := w.clk.Now()
	w.clk.Advance(time.Second)
	w.appendV6(t, "PROPOSAL_DEDUPLICATED", "ten_synth01", "corr_synrp5", replaySigA) // another event type with the same hash: never a first acceptance
	w.clk.Advance(time.Second)
	inside := w.receive(t, "ten_synth01", "corr_synrp2", replaySigA)
	w.clk.Advance(time.Second)
	second := w.receive(t, "ten_synth01", "corr_synrp3", replaySigA)
	w.receive(t, "ten_synth02", "corr_synrp4", replaySigB) // another tenant's signature
	reader := testpg.TenantLogin(t, w.admin, w.dsn, "record_read", "ten_synth01")

	if got := findReplay(t, reader, replaySigA, spanStart); !slices.Equal(got, []string{inside}) {
		t.Errorf("inside the span: got %v, want only the first acceptance inside it %v (not %s before the span, not the later %s)", got, []string{inside}, early, second)
	}
	if got := findReplay(t, reader, replaySigA, spanStart.Add(-time.Hour)); !slices.Equal(got, []string{early}) {
		t.Errorf("a span that covers the first event: got %v, want %v", got, []string{early})
	}
	if got := findReplay(t, reader, replaySigA, w.clk.Now().Add(time.Second)); len(got) != 0 {
		t.Errorf("a span that starts after every acceptance: got %v, want none", got)
	}
	if got := findReplay(t, reader, replaySigB, spanStart.Add(-time.Hour)); len(got) != 0 {
		t.Errorf("ten_synth01's reader found ten_synth02's signature: %v (INV-12, REQ-SEC-004)", got)
	}
	if got := findReplay(t, reader, "sha256:"+strings.Repeat("0", 64), spanStart.Add(-time.Hour)); len(got) != 0 {
		t.Errorf("an unknown signature: got %v", got)
	}
}

// No span is no lookup: a missing start is refused, never read as "the whole chain" (A1518: the lookup is retention-bounded).
func TestTheReplayLookupRefusesAMissingSpanStartAndAnEmptySignature(t *testing.T) {
	w := newReplayWorld(t)
	w.receive(t, "ten_synth01", "corr_synrp1", replaySigA)
	reader := testpg.TenantLogin(t, w.admin, w.dsn, "record_read", "ten_synth01")
	for name, args := range map[string][]any{"no start": {replaySigA, nil}, "no signature": {nil, time.Unix(0, 0)}, "empty signature": {"", time.Unix(0, 0)}} {
		rows, err := reader.Query(ctx(t), findReplaySig, args...)
		if err == nil {
			n := 0
			for rows.Next() {
				n++
			}
			err = rows.Err()
			rows.Close()
			if err == nil {
				t.Errorf("%s: the lookup answered %d rows instead of refusing", name, n)
				continue
			}
		}
		wantCode(t, err, "22004", name) // null_value_not_allowed
	}
}

// Only record_read calls the lookup (and record_append, which owns it); every power, the edge's emitter login and a later role are refused.
func TestExactlyRecordReadCallsTheReplayLookup(t *testing.T) {
	pool := migrated(t)
	if got := executors(t, lookupFn); !slices.Equal(got, []string{"record_append", "record_read"}) {
		t.Errorf("%s: executable by %v, want exactly [record_append record_read]", lookupFn, got)
	}
	var definer bool
	var cfg []string
	if err := pool.QueryRow(ctx(t), `SELECT prosecdef, proconfig FROM pg_proc WHERE pronamespace = 'public'::regnamespace AND proname = $1`, lookupFn).Scan(&definer, &cfg); err != nil {
		t.Fatal(err)
	}
	if !definer || !slices.Contains(cfg, "search_path=pg_catalog, pg_temp") {
		t.Errorf("%s: SECURITY DEFINER %v, config %v; want a definer with search_path pinned to pg_catalog, pg_temp (ruling A6)", lookupFn, definer, cfg)
	}
	var args string
	if err := pool.QueryRow(ctx(t), `SELECT pg_get_function_identity_arguments(p.oid) FROM pg_proc p WHERE pronamespace = 'public'::regnamespace AND proname = $1`, lookupFn).Scan(&args); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(args, "tenant") {
		t.Errorf("%s(%s) takes a tenant from the caller (DEBT-04)", lookupFn, args)
	}
}

// The lookup's query path has its own named partial index, tenant first, then the signature, then seq (AGENTS section 7), and the planner uses it for the function's
// own query, order and limit included, not the (tenant_id, seq) key that would walk the whole chain. It is an index and nothing else: no uniqueness, so it adds no write rule to the Record.
func TestTheReplayLookupHasItsNamedPartialIndex(t *testing.T) {
	pool := migrated(t)
	var def string
	if err := pool.QueryRow(ctx(t), `SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename = 'record_event' AND indexname = 'record_event_proposal_signature_idx'`).Scan(&def); err != nil {
		t.Fatalf("record_event_proposal_signature_idx is not there: %v", err)
	}
	cols := def[strings.Index(def, "USING btree"):]
	ti, si, qi := strings.Index(cols, "tenant_id"), strings.Index(cols, "signature_sha256"), strings.Index(cols, "seq)")
	if ti < 0 || si < ti || qi < si {
		t.Errorf("the index %q is not (tenant_id, signature, seq) in that order", def)
	}
	if !strings.Contains(def, "PROPOSAL_RECEIVED") || strings.Contains(def, "UNIQUE") {
		t.Errorf("the index %q must be partial on PROPOSAL_RECEIVED and not unique", def)
	}
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx(t), `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	rows, err := tx.Query(ctx(t), `EXPLAIN SELECT e.event_id FROM public.record_event e WHERE e.tenant_id = 'ten_synth01' AND e.event_type = 'PROPOSAL_RECEIVED'
		AND (e.payload ->> 'signature_sha256') = '`+replaySigA+`' AND e.at >= '2026-10-01T00:00:00Z' ORDER BY e.seq LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.String(), "record_event_proposal_signature_idx") || strings.Contains(plan.String(), "record_event_tenant_seq_key") {
		t.Errorf("the lookup's predicate cannot use the index:\n%s", plan.String())
	}
}
