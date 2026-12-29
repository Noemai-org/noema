package app

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001; A1905): the console as the browser specs of ui/browser-console see it. It is NOT a test of anything: it is the harness that serves the real console
// (real settings, the real console_read login on a migrated database, the real OIDC flow against the SYNTHETIC provider) until it is stopped, and it does nothing unless
// NOEMA_CONSOLE_BROWSER_STACK_BUNDLE names the built bundle. A harness holds only _test.go files. Everything it serves is SYNTHETIC.
//
// Three consoles run on three ports over one database, one provider and ONE REAL OPS PROCESS (the listener over mutual TLS, the control plane and the mode store on the tenant's admin emitter
// login, the signed Record): the first with ordinary lengths, the second with a short idle length so a spec can watch a session end by silence, the third with a short life for a begun action
// so a spec can let a sign-in expire.

import (
	"context"
	"encoding/json"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/internal/testpg/consoleseed"
)

func TestBrowserStack(t *testing.T) {
	bundle := os.Getenv("NOEMA_CONSOLE_BROWSER_STACK_BUNDLE")
	if bundle == "" {
		t.Skip("the browser stack is started by ui/playwright.console.config.mjs only")
	}
	base, err := strconv.Atoi(os.Getenv("NOEMA_CONSOLE_BROWSER_STACK_PORT"))
	if err != nil || base < 1024 || base > 65000 {
		t.Fatal("NOEMA_CONSOLE_BROWSER_STACK_PORT must be a port")
	}
	w := newWorld(t)
	w.env["NOEMA_CONSOLE_BUNDLE_DIR"] = bundle
	w.idp.AddPerson("no-amr-person", idptest.Person{Subject: "usr_noamr01", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Second})                                                                                                                      // a token that names no factor
	w.idp.AddPerson("stale-person", idptest.Person{Subject: "usr_stale01", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Minute, IgnoresFresh: true, AMR: []string{"pwd", "hwk"}, Permissions: []string{"mode.change", "brake.clear", "handoff.open"}}) // a provider that does not log this person in again
	w.startOps(t)
	s := w.seeds(t)
	core := w.startCore(t, s)
	second, third := map[string]string{}, map[string]string{}
	for k, v := range w.env {
		second[k], third[k] = v, v
	}
	configure := func(env map[string]string, port, idle int) {
		env["NOEMA_CONSOLE_LISTEN_ADDR"] = "127.0.0.1:" + strconv.Itoa(port)
		env["NOEMA_CONSOLE_OIDC_REDIRECT_URI"] = "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/login/callback"
		env["NOEMA_CONSOLE_OIDC_ACTION_REDIRECT_URI"] = "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/actions/callback"
		env["NOEMA_CONSOLE_SESSION_IDLE_SECONDS"] = strconv.Itoa(idle)
		env["NOEMA_CONSOLE_REFRESH_SECONDS"] = "1" // SYNTHETIC: the bench polls fast so a spec does not wait
	}
	configure(w.env, base, 600)
	configure(second, base+1, 3)
	configure(third, base+2, 600)
	third["NOEMA_CONSOLE_ACTION_PENDING_SECONDS"] = "1" // SYNTHETIC: a begun action lives one second, so a spec can let one expire
	w.port = base
	plantDashboardSet(t, w, s)
	control(t, w, s, base+3, core)
	w.start(t)
	w2 := *w
	w2.env, w2.port = second, base+1
	w2.start(t)
	w3 := *w
	w3.env, w3.port = third, base+2
	w3.start(t)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
}

// plantDashboardSet plants the SYNTHETIC set of internal/testpg/consoleseed in the tenants, once, before the consoles start, as the browser specs find it: its instants moved so that its "now" is the real now,
// the control plane's facts left to the capabilities specs, the Record's keys and the logins the world made already, and a stored packet for each request it planted, as a real request has one.
func plantDashboardSet(t *testing.T, w *world, s *seeds) {
	t.Helper()
	oldShift, oldNo, oldLabel, oldPools := consoleseed.Shift, consoleseed.NoControlFacts, consoleseed.Label, consoleseed.Pools
	t.Cleanup(func() {
		consoleseed.Shift, consoleseed.NoControlFacts, consoleseed.Label, consoleseed.Pools = oldShift, oldNo, oldLabel, oldPools
	})
	consoleseed.Shift = clock.System{}.Now().UTC().Add(-time.Minute).Sub(consoleseed.AsOf)
	consoleseed.NoControlFacts = true                                       // the capabilities specs own the pack and the mode settings of this database
	consoleseed.Label = "console"                                           // the signing keys the world already registered for the Record's writers
	consoleseed.Pools = func(group, tenant, emitter string) *pgxpool.Pool { // the logins the world made already
		switch {
		case emitter == "core-trust":
			return s.trust[tenant]
		case emitter == "admin":
			return s.admin[tenant]
		case emitter == "" && group == "orchestrator_rw":
			return w.orchestratorLogin(t, tenant) // made once in a database: the health seeds that follow use this one, and do not make a second
		}
		return nil
	}
	consoleseed.Seed(t, w.admin, w.baseDSN)
	s.packetsForPlanted("ten_aa")
}

// control is the browser specs' hand on the database and the provider, on a plain HTTP port of this machine only: it seeds a handoff, changes what the SYNTHETIC provider issues, ends the
// provider's session, turns the stored kill switch on and off, and counts what the database holds of the openings. A spec reads the answers and asserts on them; the console under test never calls it.
func control(t *testing.T, w *world, s *seeds, port int, core *stubCore) {
	t.Helper()
	var mu sync.Mutex
	n := 0
	answer := func(rw http.ResponseWriter, v any) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(v)
	}
	mux := http.NewServeMux()
	healthControl(mux, t, w) // UI-08 console slice 6: the System health rows
	// POST /seed?mode=GOVERNED&confirmed=1&reason=demo.reason.stale&tenant=ten_aa gives {"ref": "hof_...", "mask": "****5001"}: the mask is the last four of the handoff's target, one of its own, so a spec can tell its handoff
	// on the page from every other one (the harness counts across the runs of a worker; a spec's own counter would start again with the worker)
	mux.HandleFunc("POST /seed", func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		k := n
		mu.Unlock()
		suffix := "b" + strconv.Itoa(k)
		q := r.URL.Query()
		tenant := q.Get("tenant")
		if tenant == "" {
			tenant = "ten_aa"
		}
		mask := "****" + strconv.Itoa(5000+k)
		reason := q.Get("reason")
		if reason == "" {
			reason = "demo.reason.stale"
		}
		answer(rw, map[string]string{"ref": s.escalatedWith(tenant, suffix, q.Get("mode"), q.Get("confirmed") == "1", mask, reason), "mask": mask})
	})
	// POST /issue?kind=normal|expired|other_handoff|other_tenant|fixed_id makes the next tokens of the provider so
	mux.HandleFunc("POST /issue", func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("kind") {
		case "expired":
			w.idp.Mutate(func(c map[string]any) {
				c["exp"] = clock.System{}.Now().Add(-time.Hour).Unix()
				c["iat"] = clock.System{}.Now().Add(-2 * time.Hour).Unix()
				c["auth_time"] = clock.System{}.Now().Add(-2 * time.Hour).Unix()
			})
		case "other_handoff":
			w.idp.Mutate(func(c map[string]any) { c["nonce"] = "sha256:" + strings.Repeat("0", 64) })
		default:
			w.idp.Mutate(nil)
		}
		answer(rw, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /provider-signout", func(rw http.ResponseWriter, _ *http.Request) {
		w.idp.ForgetSession()
		answer(rw, map[string]bool{"ok": true})
	})
	// POST /provider-session?person=ops-other makes the provider's own login that of the person named (the provider holds one at a time)
	mux.HandleFunc("POST /provider-session", func(rw http.ResponseWriter, r *http.Request) {
		if !w.idp.SetSession(r.URL.Query().Get("person")) {
			http.Error(rw, "no", http.StatusBadRequest)
			return
		}
		answer(rw, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /killswitch", func(rw http.ResponseWriter, r *http.Request) {
		on := r.URL.Query().Get("on") == "1"
		if _, err := w.admin.Exec(r.Context(), `UPDATE tenant SET kill_switch = $1 WHERE tenant_id = 'ten_aa'`, on); err != nil {
			http.Error(rw, "no", http.StatusInternalServerError)
			return
		}
		answer(rw, map[string]bool{"on": on})
	})
	// POST /seed-approval?state=waiting|expired|answered|verified&mask=2144 puts a request with its packet and its action in the tenant and gives {"request","action","mask"}; the mask is its own
	mux.HandleFunc("POST /seed-approval", func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		k := n
		mu.Unlock()
		suffix := "ap" + strconv.Itoa(k)
		mask := strconv.Itoa(6000 + k)
		ttl := time.Hour
		if r.URL.Query().Get("state") == "expired" {
			ttl = 2 * time.Second
		}
		req, cs := s.approval("ten_aa", suffix, ttl, mask)
		switch r.URL.Query().Get("state") {
		case "answered", "verified":
			if err := answerRow(r.Context(), w.admin, "ten_aa", "cfe_"+suffix, req, "ACCEPT"); err != nil {
				http.Error(rw, "no", http.StatusInternalServerError)
				return
			}
			if r.URL.Query().Get("state") == "verified" {
				s.verified("ten_aa", suffix)
			}
		case "unknown":
			s.unknown("ten_aa", suffix)
		case "expired":
			time.Sleep(2500 * time.Millisecond)
		}
		answer(rw, map[string]string{"request": req, "action": cs, "mask": mask})
	})
	// POST /core-mode?mode=accept|expired|ineligible|down is what the stand-in core answers next; GET /core-calls is what it was sent (no token)
	mux.HandleFunc("POST /core-mode", func(rw http.ResponseWriter, r *http.Request) {
		core.mu.Lock()
		core.mode = r.URL.Query().Get("mode")
		core.mu.Unlock()
		answer(rw, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /core-calls", func(rw http.ResponseWriter, _ *http.Request) {
		core.mu.Lock()
		defer core.mu.Unlock()
		out := core.calls
		if out == nil {
			out = []stubCall{}
		}
		answer(rw, out)
	})
	// POST /seed-analytics answers that the SYNTHETIC set of internal/testpg/consoleseed is planted: the harness plants it once, before the consoles start (actions open, unknown, expired and answered without an action,
	// approvals, handoffs with one SHADOW, two currencies and another tenant's, moved so that its "now" is the real now). GET /truth then answers, by independent queries over the stored tables, the numbers a
	// spec expects on the dashboard: the page must say the same.
	mux.HandleFunc("POST /seed-analytics", func(rw http.ResponseWriter, _ *http.Request) { answer(rw, map[string]bool{"ok": true}) })
	mux.HandleFunc("GET /truth", func(rw http.ResponseWriter, r *http.Request) {
		answer(rw, truth(t, w, r.Context()))
	})
	mux.HandleFunc("GET /counts", func(rw http.ResponseWriter, _ *http.Request) {
		ev, rows, spent := w.recorded(t, "ten_aa")
		answer(rw, map[string]int{"events": ev, "rows": rows, "spent": spent})
	})
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
}

// truth counts, with queries of its own over the stored tables of tenant ten_aa, what the dashboard should say now: the requests of today and of the day before (and how many actions the day holds at all, for
// the case where the page says `No data`), the approvals waiting and the unknown outcomes open. It is the browser specs' independent check; the console under test never calls it.
func truth(t *testing.T, w *world, ctx context.Context) map[string]int64 {
	t.Helper()
	now := clock.System{}.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	out := map[string]int64{}
	one := func(name, q string, args ...any) {
		var n int64
		if err := w.admin.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Errorf("truth %s: %v", name, err)
		}
		out[name] = n
	}
	req := `SELECT count(*) FROM investigation i JOIN record_event e ON e.tenant_id = i.tenant_id AND e.event_id = i.input_received_ref WHERE i.tenant_id = 'ten_aa' AND e.at >= $1 AND e.at < $2`
	one("requests_today", req, today, today.AddDate(0, 0, 1))
	one("requests_yesterday", req, today.AddDate(0, 0, -1), today)
	one("approvals_waiting", `SELECT count(*) FROM confirmation_request q WHERE q.tenant_id = 'ten_aa' AND q.expires_at > $1
		AND NOT EXISTS (SELECT 1 FROM confirmation_answer a WHERE a.confirmation_request_id = q.confirmation_request_id) AND NOT EXISTS (SELECT 1 FROM confirmation_expiry x WHERE x.confirmation_request_id = q.confirmation_request_id)`, now)
	one("approvals_all", `SELECT count(*) FROM confirmation_request WHERE tenant_id = 'ten_aa'`)
	one("unknown_open", `SELECT count(*) FROM execution_receipt r WHERE r.tenant_id = 'ten_aa' AND COALESCE((SELECT v.verdict FROM outcome_verdict v WHERE v.receipt_id = r.receipt_id ORDER BY v.verified_at DESC LIMIT 1), CASE WHEN r.execution_state = 'OUTCOME_UNKNOWN' THEN 'UNKNOWN' END) = 'UNKNOWN'`)
	one("receipts_all", `SELECT count(*) FROM execution_receipt WHERE tenant_id = 'ten_aa'`)
	return out
}
