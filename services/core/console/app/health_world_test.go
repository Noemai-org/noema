package app

// UI-08 console slice 6 (REQ-UI-003, REQ-AUD-003; A1903): the rows the System health screen reads, and the browser harness's hand on them. The qualification is written with its true bytes so its own trigger
// holds; the failover is appended to the Record by the interpreter's own recorder, signed; a receipt is a row with the signature check switched off for that one insert and on again (the signed path needs a
// recorded spend, and the screen reads only its tenant, state and time). The tables are immutable, so a row stays: a browser spec tells its own rows apart by their labels. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

func (w *world) qualify(t *testing.T, tenant, connector, command, tier, from, until string) {
	t.Helper()
	rec := `{"command":"` + command + `","connector_id":"` + connector + `","qualified_at":"` + from + `","tier":"` + tier + `","valid_until":"` + until + `"}`
	if _, err := w.admin.Exec(context.Background(), `INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256)
		VALUES ($1,$2,$3,$4,$5::timestamptz,$6::timestamptz,convert_to($7,'UTF8'),'sha256:' || encode(sha256(convert_to($7,'UTF8')),'hex'))`, tenant, connector, command, tier, from, until, rec); err != nil {
		t.Fatal(err)
	}
}

var (
	orchMu     sync.Mutex
	orchLogins = map[string]*pgxpool.Pool{}
)

// orchestratorLogin is the tenant's own orchestrator login, made once for a database.
func (w *world) orchestratorLogin(t *testing.T, tenant string) *pgxpool.Pool {
	t.Helper()
	orchMu.Lock()
	defer orchMu.Unlock()
	k := w.baseDSN + "|" + tenant
	if p, ok := orchLogins[k]; ok {
		return p
	}
	p := testpg.TenantLogin(t, w.admin, w.baseDSN, "orchestrator_rw", tenant)
	orchLogins[k] = p
	return p
}

// failover appends one PROVIDER_FAILOVER of the tenant through the interpreter's own recorder, as the orchestrator's login does.
func (w *world) failover(t *testing.T, tenant, corr string) {
	t.Helper()
	pool := w.orchestratorLogin(t, tenant)
	r := &interpreter.RecordRecorder{Pool: pool, Appender: w.appender(t), Timeout: 10 * time.Second}
	s := interpreter.Subject{TenantID: tenant, Actor: chain.StoredKind(chain.KindEndUser) + ":usr_synth1", CorrelationID: corr}
	if err := r.Failover(context.Background(), s, understanding.Failover{FromProvider: "alpha", ToProvider: "beta", Reason: "TIMEOUT"}); err != nil {
		t.Fatalf("failover: %v", err)
	}
}

// verification plants one stored result of the verifier for the tenant, the way the verifier's own writer would (an insert of one row; the table is append-only, so the newest by id is the one the page reads).
// It reports false for a state it does not know.
func (w *world) verification(t *testing.T, tenant, state string) bool {
	t.Helper()
	var q string
	switch state {
	case "clean":
		q = `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
			VALUES ($1, now() - interval '1 hour', 'OK', 42, 'OK', 2, 0, 5, now() - interval '3 hours')`
	case "break":
		q = `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings)
			VALUES ($1, now() - interval '5 minutes', 'BREAK', 9, 'FINDINGS', 1, 1)`
	default:
		return false
	}
	if _, err := w.admin.Exec(context.Background(), q, tenant); err != nil {
		t.Fatal(err)
	}
	return true
}

// acknowledge plants one ACKNOWLEDGED receipt of the tenant at a time. The signature check of the receipt table is off for this one statement and on again after it.
func (w *world) acknowledge(t *testing.T, tenant, id, at string) {
	t.Helper()
	ctx := context.Background()
	conn, err := w.admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	for _, q := range []string{`ALTER TABLE execution_receipt DISABLE TRIGGER execution_receipt_verify`, `SET session_replication_role = replica`} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	_, ierr := conn.Exec(ctx, `INSERT INTO execution_receipt (receipt_id, tenant_id, grant_id, attempt, idempotency_key, logical_action, execution_state, raw_status, json, sig_key_id, sig_value, signed_jcs, created_at, dispatched_at)
		VALUES ($1, $2, 'grt_' || $1, 1, 'k_' || $1, 'demo.cap.write', 'ACKNOWLEDGED', '200', '{}', 'k', 'v', '\x00'::bytea, $3::timestamptz, $3::timestamptz)`, id, tenant, at)
	for _, q := range []string{`SET session_replication_role = origin`, `ALTER TABLE execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if ierr != nil {
		t.Fatal(ierr)
	}
}

// healthControl gives the browser specs their hand on the System health rows, on the harness's control port:
//
//	POST /health-seed?what=connector&state=qualified|expired   one qualification record of its own connector (label bench-c<k>, command demo.cap.h<k>)
//	POST /health-seed?what=failover                              one signed PROVIDER_FAILOVER of the tenant
//	POST /health-seed?what=acknowledged                          one acknowledged receipt at the harness's clock
//	POST /health-seed?what=verification&state=clean|break       one stored verification result of the tenant: clean is 42 events, no break, two anchors that match; break is a break and one anchor finding
func healthControl(mux *http.ServeMux, t *testing.T, w *world) {
	var mu sync.Mutex
	n := 0
	mux.HandleFunc("POST /health-seed", func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		k := n
		mu.Unlock()
		q := r.URL.Query()
		out := map[string]string{"ok": "1"}
		switch q.Get("what") {
		case "connector":
			until := "2099-01-20T08:00:00Z"
			if q.Get("state") == "expired" {
				until = "2026-12-02T08:00:00Z"
			}
			label := "bench-c" + strconv.Itoa(k)
			w.qualify(t, "ten_aa", label, "demo.cap.h"+strconv.Itoa(k), "B", "2026-11-02T08:00:00Z", until)
			out["connector"], out["command"] = label, "demo cap h"+strconv.Itoa(k)
		case "failover":
			w.failover(t, "ten_aa", "corr_hb"+strconv.Itoa(k))
		case "acknowledged":
			w.acknowledge(t, "ten_aa", "rcp_hb"+strconv.Itoa(k), clock.System{}.Now().UTC().Format("2006-01-02T15:04:05Z"))
		case "verification":
			if !w.verification(t, "ten_aa", q.Get("state")) {
				http.Error(rw, "no", http.StatusBadRequest)
				return
			}
		default:
			http.Error(rw, "no", http.StatusBadRequest)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(out)
	})
}
