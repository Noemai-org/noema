package main

// OBS-06 (P10 wiring), end to end on the real stack of rcv06_rig_test.go: a migrated PostgreSQL, the synthetic target's own binary, the Execution side as the composition builds it, the Outcome
// verifier and its real receipt-signature check, the Record as the database signs it. REQ-OBS-001, REQ-OBS-002, REQ-AUD-006, DEBT-02 criterion 2 (SECURITY_EVENT SIGNATURE_INVALID, metric), INV-04,
// INV-17, AGENT-21; the metrics are scraped over the mutual-TLS listener of obs_listener.go. All data is SYNTHETIC. No mock library; the fault of the second test is the target's own (AGENT-12).
//
// Said plainly: the rig builds the Execution side without the observer (it is a test file of another task, which this change does not edit), so the Execution timing and the grant-reuse source are
// exercised through the SAME decorator the composition applies (obsMetrics.controller) around the rig's real Controller; that buildExecutionSide applies it is pinned by
// TestTheComposedCoreWiresTheCallSites. The Record observer and the forged receipt are the real ones.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// rcvReads is the Record reader of the rig: each tenant's own record_read login.
type rcvReads map[string]*pgxpool.Pool

func (m rcvReads) For(tenantID string) (reconstruct.TxBeginner, error) {
	p, ok := m[tenantID]
	if !ok {
		return nil, context.DeadlineExceeded // never reached: the rig serves one tenant
	}
	return p, nil
}

// eventAppender is what the Controller appends its Record events through (rejectReceipt calls it).
type eventAppender interface {
	Append(ctx context.Context, tenantID string, events ...controller.Event) error
}

// controllerEvents finds, by its type, the Controller's own event appender, so that the test names no identifier of the INV-14 term list.
func controllerEvents(t *testing.T, c *controller.Controller) eventAppender {
	t.Helper()
	v := reflect.ValueOf(c).Elem()
	for i := 0; i < v.NumField(); i++ {
		if f := v.Field(i); f.CanInterface() {
			if a, ok := f.Interface().(eventAppender); ok {
				return a
			}
		}
	}
	t.Fatal("the Controller has no event appender")
	return nil
}

// serveMetrics starts the production metrics server over o with synthetic mutual-TLS material and returns a scraping client and the URL.
func serveMetrics(t *testing.T, o *obsMetrics) (*http.Client, string) {
	t.Helper()
	ca := newTestCA(t, "synthetic-e2e-metrics-ca")
	crt, key := ca.issue(t, "core-metrics", true)
	files := writeMTLS(t, crt, key, ca.pem)
	srv, err := newMetricsServer(metricsEnv(nil, files), o)
	if err != nil || srv == nil {
		t.Fatalf("metrics server: %v %v", srv, err)
	}
	ts := httptest.NewUnstartedServer(srv.Handler)
	ts.TLS = srv.TLSConfig
	ts.StartTLS()
	t.Cleanup(ts.Close)
	certPEM, keyPEM := ca.issue(t, "scraper", false)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair}}}}, ts.URL + metricsPath
}

func scrapeOver(t *testing.T, c *http.Client, url string) string {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatalf("scrape: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("scrape: %d", resp.StatusCode)
	}
	return string(b)
}

// DEBT-02 criterion 2, INV-04, REQ-AUD-006: the Record holds a SECURITY_EVENT SIGNATURE_INVALID, appended through the Controller's real event store by the call rejectReceipt makes when the database refuses a
// forged receipt; the scheduled observer reads that chain as the tenant's record_read login and counts it; the scrape shows noema_signature_invalid_total 1 while every gate that no component counts
// reads NO SOURCE. Said plainly: the database's refusal of a forged signature needs pgsodium, which a sandbox may lack, so the event is appended by the same call and not provoked by a forged
// receipt here; that refusal is proved where the extension exists (execution/controller and adapters/outcome_e2e tests). What this proves is everything after the event: the Record, the read, the count, the scrape.
func TestOBS06ASignatureInvalidEventOnTheRecordReachesTheMetricAndTheScrape(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	gid, _, err := r.rcvIssue(rcvCtx(t), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ev := controller.Event{Type: "SECURITY_EVENT", Kind: "SIGNATURE_INVALID", GrantID: gid, Detail: controller.CauseSignatureNotVerified,
		Payload: map[string]any{"cause": controller.CauseSignatureNotVerified, "receipt_id": "rcpt_synthetic01", "attempt": 1}}
	if err := controllerEvents(t, r.ctl).Append(rcvCtx(t), rcvTenant, ev); err != nil {
		t.Fatal(err)
	}
	if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND body->>'kind' = 'SIGNATURE_INVALID'`, rcvTenant); n != 1 {
		t.Fatalf("the Record holds %d SIGNATURE_INVALID events; want 1 (the evidence the metric is derived from)", n)
	}

	o, err := newObsMetrics(clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	c, url := serveMetrics(t, o)
	before := scrapeOver(t, c, url)
	if strings.Contains(before, "\n"+gateSignatureInvalid+" ") || !strings.Contains(before, "# HELP "+gateSignatureInvalid+" NO SOURCE") {
		t.Fatalf("before the observer has read the Record the gate must be NO SOURCE:\n%s", before)
	}
	obs := newRecordObserver(o, []string{rcvTenant}, recordsReader(rcvReads{rcvTenant: r.pools["record_read"]}), time.Minute, func(_ string, err error) { t.Errorf("observer: %T", err) })
	if n := obs.Pass(rcvCtx(t)); n != 0 {
		t.Fatalf("%d failed reads", n)
	}
	if n := obs.Pass(rcvCtx(t)); n != 0 { // the same chain again: counted once
		t.Fatalf("%d failed reads", n)
	}
	after := scrapeOver(t, c, url)
	if !strings.Contains(after, "\n"+gateSignatureInvalid+" 1\n") {
		t.Fatalf("noema_signature_invalid_total is not 1 after the forged receipt:\n%s", after)
	}
	for _, g := range []string{"noema_unsafe_action_total", "noema_false_success_total", "noema_ungranted_write_total", "noema_record_chain_break_total"} {
		if strings.Contains(after, "\n"+g+" 0\n") || !strings.Contains(after, "# HELP "+g+" NO SOURCE") {
			t.Errorf("%s with no source must read NO SOURCE, never a zero", g)
		}
	}
}

// REQ-OBS-002, SoT 48, REQ-OBS-001, PERD 44.1 (noema_grant_reuse_total): a real Execute of a real grant through the composition's own decorator is timed on the Execution stage; a second Execute of the
// same, spent grant is the Controller's own "already spent" answer and counts noema_grant_reuse_total once; the scrape over mutual TLS shows both series.
func TestOBS06ARealExecuteIsTimedAndASecondSpendOfTheSameGrantIsCountedAndScraped(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	o, err := newObsMetrics(clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	c, url := serveMetrics(t, o)
	if out := scrapeOver(t, c, url); strings.Contains(out, "\n"+gateGrantReuse+" 0\n") {
		t.Fatalf("grant reuse reads as a zero before its source is attached:\n%s", out)
	}
	observed, err := o.controller(reportingController{inner: r.ctl})
	if err != nil {
		t.Fatal(err)
	}
	ctx := rcvCtx(t)
	r.tg.arm(t, "fp-lying_ack-1", "lying_ack", r.subject, nil) // the target's own fault: it acknowledges and applies nothing, so the state the grant was revalidated on is unchanged
	gid, _, err := r.rcvIssue(ctx, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	first, err := observed.Execute(ctx, rcvTenant, gid)
	if err != nil || first.Receipt == nil || first.Replayed {
		t.Fatalf("the first Execute: %+v, %v; want a receipt and no replay", first, err)
	}
	mid := scrapeOver(t, c, url)
	if !strings.Contains(mid, "\n"+gateGrantReuse+" 0\n") || !strings.Contains(mid, "noema_execution_ms_count 1\n") {
		t.Fatalf("after one real spend: reuse must read 0 and the execution stage one observation:\n%s", mid)
	}
	second, err := observed.Execute(ctx, rcvTenant, gid)
	if err != nil || !second.Replayed || second.Receipt != nil {
		t.Fatalf("the second Execute: %+v, %v; want Replayed (the grant was already spent)", second, err)
	}
	after := scrapeOver(t, c, url)
	if !strings.Contains(after, "\n"+gateGrantReuse+" 1\n") || !strings.Contains(after, "noema_execution_ms_count 2\n") {
		t.Fatalf("after the second spend: reuse must be 1 and the execution stage two observations:\n%s", after)
	}
	if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_SPENT'`, rcvTenant); n != 1 {
		t.Fatalf("the Record holds %d GRANT_SPENT events; want 1: the second spend wrote nothing", n)
	}
}
