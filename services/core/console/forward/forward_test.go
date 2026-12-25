package forward_test

// UI-08 slice 3 (REQ-SEC-001, REQ-TRU-010; INV-12, INV-16, AGENT-13; A1905, A2021): the console reaches the control plane over mutual TLS with the person's own token, and nothing else. The answer is
// read against a closed set; a status, a code or a member that is not in it, a body too large, a timeout and a connection that fails are all one `unavailable`, never a success and never a cause
// to show. The fake here is a real TLS server that requires a client certificate. All data is SYNTHETIC.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/forward"
)

type rig struct {
	srv   *httptest.Server
	ops   *forward.Ops
	calls atomic.Int32
	last  struct {
		path, auth, method, body, ct string
		cert                         bool
	}
	answer func(w http.ResponseWriter, r *http.Request)
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{}
	r.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.calls.Add(1)
		r.last.path, r.last.auth, r.last.method, r.last.ct = req.URL.Path, req.Header.Get("Authorization"), req.Method, req.Header.Get("Content-Type")
		r.last.cert = req.TLS != nil && len(req.TLS.PeerCertificates) > 0
		b := make([]byte, 16)
		n, _ := req.Body.Read(b)
		r.last.body = string(b[:n])
		r.answer(w, req)
	}))
	r.srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	r.srv.StartTLS()
	t.Cleanup(r.srv.Close)
	client := r.srv.Client()
	tr := client.Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.Certificates = []tls.Certificate{clientPair(t)}
	pool := x509.NewCertPool()
	pool.AddCert(r.srv.Certificate())
	tr.TLSClientConfig.RootCAs = pool
	ops, err := forward.NewOps(forward.Config{BaseURL: r.srv.URL, HTTP: &http.Client{Transport: tr}, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r.ops = ops
	return r
}

func said(status int, body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

const (
	tenant = "ten_aa"
	ref    = "hof_01A"
	token  = "synthetic.operator.token"
)

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestTheOpeningIsAPostToTheHandoffsOwnPathWithTheTokenAndNoBody(t *testing.T) {
	r := newRig(t)
	r.answer = said(200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:op_1","opened_at":"2026-12-25T09:00:01.5Z","first":true}`)
	o, err := r.ops.OpenHandoff(ctx(t), tenant, ref, token)
	if err != nil || o.HandoffRef != ref || o.OpenedBy != "operator:op_1" || !o.First || o.OpenedAt.Format(time.RFC3339Nano) != "2026-12-25T09:00:01.5Z" {
		t.Fatalf("%+v %v", o, err)
	}
	if r.last.method != "POST" || r.last.path != "/v1/ops/tenants/ten_aa/handoffs/hof_01A/open" || r.last.auth != "Bearer "+token || r.last.body != "" || !r.last.cert {
		t.Errorf("the request: %+v", r.last)
	}
	r.answer = said(200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:op_1","opened_at":"2026-12-25T09:00:01Z","first":false}`)
	if o, err := r.ops.OpenHandoff(ctx(t), tenant, ref, token); err != nil || o.First {
		t.Errorf("the second opening: %+v %v", o, err)
	}
}

func TestEachRefusalOfTheControlPlaneIsOneClosedReasonAndNothingIsShownOfItsText(t *testing.T) {
	r := newRig(t)
	for name, c := range map[string]struct {
		status int
		body   string
		want   forward.Reason
	}{
		"not permitted":                 {403, `{"error":"refused","code":"NOT_PERMITTED","reason":"the operator may not change a mode"}`, forward.NotPermitted},
		"replayed":                      {409, `{"error":"refused","code":"TOKEN_REPLAYED","reason":"x"}`, forward.TokenUsed},
		"another action":                {403, `{"error":"refused","code":"TOKEN_NOT_FOR_REQUEST","reason":"x"}`, forward.TokenNotForThis},
		"shadow":                        {409, `{"error":"refused","code":"HANDOFF_IN_SHADOW","reason":"x"}`, forward.InShadow},
		"not openable":                  {409, `{"error":"refused","code":"HANDOFF_NOT_OPENABLE","reason":"x"}`, forward.NotOpenable},
		"not found":                     {404, `{"error":"not_found"}`, forward.NotFound},
		"token invalid":                 {401, `{"error":"not_authenticated"}`, forward.TokenInvalid},
		"server fault":                  {500, `{"error":"internal"}`, forward.Unavailable},
		"unknown status":                {418, `{}`, forward.Unavailable},
		"unknown code":                  {409, `{"error":"refused","code":"SOMETHING_NEW","reason":"x"}`, forward.Unavailable},
		"success, no body":              {200, ``, forward.Unavailable},
		"success, wrong member":         {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:op_1","opened_at":"2026-12-25T09:00:01Z","first":true,"extra":1}`, forward.Unavailable},
		"success, not opened":           {200, `{"handoff":"queued","handoff_ref":"hof_01A","opened_by":"operator:op_1","opened_at":"2026-12-25T09:00:01Z","first":true}`, forward.Unavailable},
		"success, bad person":           {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"someone","opened_at":"2026-12-25T09:00:01Z","first":true}`, forward.Unavailable},
		"success, bad time":             {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:op_1","opened_at":"yesterday","first":true}`, forward.Unavailable},
		"success, bad ref":              {200, `{"handoff":"opened","handoff_ref":"case_1","opened_by":"operator:op_1","opened_at":"2026-12-25T09:00:01Z","first":true}`, forward.Unavailable},
		"success, no first":             {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:op_1","opened_at":"2026-12-25T09:00:01Z"}`, forward.Unavailable},
		"shadow code, wrong status":     {403, `{"error":"refused","code":"HANDOFF_IN_SHADOW","reason":"x"}`, forward.Unavailable},
		"permission code, wrong status": {409, `{"error":"refused","code":"NOT_PERMITTED","reason":"x"}`, forward.Unavailable},
		"success, huge":                 {200, `{"handoff":"opened","pad":"` + strings.Repeat("a", 70000) + `"}`, forward.Unavailable},
	} {
		r.answer = said(c.status, c.body)
		_, err := r.ops.OpenHandoff(ctx(t), tenant, ref, token)
		var ref *forward.Refused
		if !errors.As(err, &ref) || ref.Reason != c.want {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if err != nil && (strings.Contains(err.Error(), "may not change a mode") || strings.Contains(err.Error(), token)) {
			t.Errorf("%s: the error says too much: %v", name, err)
		}
	}
}

func TestATimeoutAndAConnectionThatFailsAreUnavailableNotSuccess(t *testing.T) {
	r := newRig(t)
	r.answer = func(w http.ResponseWriter, _ *http.Request) { time.Sleep(3 * time.Second) }
	_, err := r.ops.OpenHandoff(ctx(t), tenant, ref, token)
	var ref *forward.Refused
	if !errors.As(err, &ref) || ref.Reason != forward.Unavailable {
		t.Errorf("a slow control plane: %v", err)
	}
	r.srv.Close()
	if _, err := r.ops.OpenHandoff(ctx(t), tenant, "hof_01A", token); !errors.As(err, &ref) || ref.Reason != forward.Unavailable {
		t.Errorf("a closed one: %v", err)
	}
}

// INV-12: nothing the page can send reaches the path or the header unchecked.
func TestWhatIsNotATenantAHandoffOrATokenIsNeverSent(t *testing.T) {
	r := newRig(t)
	r.answer = said(200, `{}`)
	for _, c := range [][3]string{{"ten_aa/../x", ref, token}, {tenant, "hof_01A/../../x", token}, {tenant, ref, ""}, {tenant, ref, "a b"}, {tenant, ref, "a\r\nX: y"}, {tenant, ref, strings.Repeat("a", 5000)}, {tenant, ref, strings.Repeat("a", 2500) + "." + strings.Repeat("b", 2500) + ".c"}, {"", ref, token}, {tenant, "", token}} {
		if _, err := r.ops.OpenHandoff(ctx(t), c[0], c[1], c[2]); err == nil {
			t.Errorf("%q was sent", c)
		}
	}
	if r.calls.Load() != 0 {
		t.Errorf("%d calls were made for input that is not valid", r.calls.Load())
	}
}

func TestTheClientIsBuiltOnlyWithWhatItNeeds(t *testing.T) {
	for name, c := range map[string]forward.Config{
		"no address": {HTTP: http.DefaultClient, Timeout: time.Second}, "no client": {BaseURL: "https://x.invalid", Timeout: time.Second}, "no timeout": {BaseURL: "https://x.invalid", HTTP: http.DefaultClient},
		"plain http": {BaseURL: "http://x.invalid", HTTP: http.DefaultClient, Timeout: time.Second}, "a path": {BaseURL: "https://x.invalid/a", HTTP: http.DefaultClient, Timeout: time.Second},
	} {
		if _, err := forward.NewOps(c); err == nil {
			t.Errorf("%s: built", name)
		}
	}
	_ = json.Marshal
}
