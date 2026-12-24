package outcomee2e_test

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// misdirected is a target that acknowledges a create and does not hold what it acknowledged: two real, SYNTHETIC mock-case systems behind one address. The create goes to the second and
// everything else to the first, as when a front end writes to one region and reads from another. The acknowledgement and the empty reads are the systems' own answers; nothing is mocked
// (AGENT-12) and no fault-plan effect is added (D-4 stays the benchmark's).
func misdirected(t *testing.T) (front, second mockCase) {
	t.Helper()
	first, second := startMockCase(t), startMockCase(t)
	token, err := os.ReadFile(second.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	a, errA := url.Parse(first.URL)
	b, errB := url.Parse(second.URL)
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		if r.In.Method == http.MethodPost && r.In.URL.Path == "/v1/cases" {
			r.SetURL(b)
			r.Out.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
			return
		}
		r.SetURL(a)
	}}
	srv := httptest.NewServer(proxy)
	t.Cleanup(srv.Close)
	front = first
	front.URL = srv.URL
	return front, second
}

// US-16, REQ-VER-001, REQ-RCV-001, REQ-RCV-002, INV-04, AGENT-08, AGENT-21; PERD 30.2, A1964 (RCV-02): the handoff's create is acknowledged, and after the settle window the target the core reads holds
// nothing. The receipt says ACKNOWLEDGED and the verdict still says NOT_ACHIEVED with POSTCONDITION_UNVERIFIED; one recovery is asked for, one operator alert names the verdict, and neither a second
// verification nor a second delivery of the spent grant sends the write again.
func TestUS16AnAcknowledgedCreateThatHoldsNothingIsNeverASuccessAndNeverResent(t *testing.T) {
	front, second := misdirected(t)
	s := newStack(t, front)
	other := newBench(t, second)
	rc := s.dispatch(t)
	if rc.State != controller.StateAcknowledged {
		t.Fatalf("receipt %+v, want ACKNOWLEDGED: the target said yes", rc)
	}
	if received, committed := creates(other.commands(t), theKey()); received != 1 || committed != 1 {
		t.Fatalf("the acknowledging system received %d creates and committed %d, want 1 and 1", received, committed)
	}
	if n := len(s.bench.cases(t)); n != 0 {
		t.Fatalf("the system the core reads holds %d handoffs, want none", n)
	}
	res, err := s.verify(t, rc.ReceiptID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonPostconditionUnchecked {
		t.Fatalf("verdict %s/%s, want NOT_ACHIEVED/POSTCONDITION_UNVERIFIED", res.Verdict, res.Reason)
	}
	if n := s.recoveryFor(t, res.VerdictID); n != 1 {
		t.Fatalf("open recovery requests for the verdict = %d, want 1", n)
	}
	want := "VERIFICATION_READ,VERIFICATION_READ,VERDICT,RECOVERY_REQUESTED,OPS_ALERT_RAISED"
	if got := strings.Join(after(s.eventTypes(t), "RECEIPT"), ","); got != want {
		t.Fatalf("events after the receipt: %s, want %s", got, want)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED' AND object_ref = $1 AND payload IS NULL`, res.VerdictID); n != 1 {
		t.Fatalf("operator alerts that name the verdict = %d, want 1", n)
	}
	s.redeliver(t, rc, res.VerdictID)
	if received, _ := creates(other.commands(t), theKey()); received != 1 {
		t.Fatalf("creates received in the end = %d: the write was sent again (REQ-RCV-002)", received)
	}
	if n := s.count(t, `SELECT count(*) FROM outcome_verdict WHERE verdict = 'ACHIEVED'`); n != 0 {
		t.Fatalf("%d verdicts say ACHIEVED for a write with no effect", n)
	}
}

// redeliver verifies the receipt again and hands the spent grant to the controller again: the same verdict, a replay, and still one alert.
func (s *stack) redeliver(t *testing.T, rc *controller.Receipt, verdictID string) {
	t.Helper()
	again, err := s.verify(t, rc.ReceiptID)
	if err != nil || again.VerdictID != verdictID {
		t.Fatalf("a second verification: %+v, %v; want the same verdict", again, err)
	}
	out, err := s.ctl.Execute(bg(t), tenant, rc.GrantID)
	if err != nil || !out.Replayed {
		t.Fatalf("the spent grant delivered again: %+v, %v; want a replay", out, err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM grant_spend`: 1, `SELECT count(*) FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED'`: 1, `SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED'`: 1,
	} {
		if n := s.count(t, q); n != want {
			t.Fatalf("%s = %d after the redeliveries, want %d", q, n, want)
		}
	}
}
