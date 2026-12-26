package coreclient_test

// UI-08 slice 4 (REQ-TRU-009, REQ-SEC-001; INV-12, INV-25; A1901 item 4, A1905, A2022): the one write of the approvals screen is the approver's own answer, sent once to the core's confirmation route
// with the approver's own sign-in as the credential. The console adds no identity, no role and no tenant: the core takes all three from the credential. SYNTHETIC; the core here is a fake that
// records what it was sent.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/coreclient"
)

type seen struct {
	mu     sync.Mutex
	method string
	path   string
	auth   string
	cookie string
	ev     string
	ctype  string
	body   string
	n      int
}

func fakeCore(t *testing.T, status int, body string, s *seen) *coreclient.Client {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.method, s.path, s.auth, s.cookie, s.ev, s.ctype, s.body = r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Cookie"), r.Header.Get("X-Noema-Approval-Token"), r.Header.Get("Content-Type"), string(b)
		s.n++
		s.mu.Unlock()
		if status == 0 {
			time.Sleep(300 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		if status == 302 {
			w.Header().Set("Location", "/v1/confirmations/cfr_elsewhere") // a client that follows would send the credential again, to somewhere else
		}
		w.WriteHeader(max(status, 200))
		_, _ = io.WriteString(w, body)
	}))
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	c, err := coreclient.New(coreclient.Config{BaseURL: srv.URL, Roots: pool, Timeout: 100 * time.Millisecond * 5})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const (
	token = "synthetic.id.token"
	hash  = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func TestTheAnswerIsOnePostWithTheApproversOwnCredentialAndNothingElse(t *testing.T) {
	var s seen
	c := fakeCore(t, 202, `{"state":"RECORDED"}`, &s)
	a, err := c.Answer(context.Background(), token, "cfr_01A", "DECLINE", hash)
	if err != nil || !a.Recorded || a.Code != "" {
		t.Fatalf("%+v %v", a, err)
	}
	if s.method != "POST" || s.path != "/v1/confirmations/cfr_01A" || s.auth != "Bearer "+token || s.cookie != "" || s.ev != "" || !strings.HasPrefix(s.ctype, "application/json") || s.n != 1 {
		t.Errorf("the core was sent %s %s auth=%q cookie=%q evidence=%q type=%q n=%d", s.method, s.path, s.auth, s.cookie, s.ev, s.ctype, s.n)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(s.body), &body); err != nil || len(body) != 2 || body["request_id"] != "cfr_01A" || body["response"] != "DECLINE" {
		t.Errorf("the body is %q: exactly the request and the answer (the identity is the credential's)", s.body)
	}
}

func TestEveryAnswerOfTheCoreHasItsPlainCodeAndNoneIsASuccess(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"not eligible":        {403, `{"error":{"code":"APPROVER_NOT_ELIGIBLE","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "NOT_ELIGIBLE"},
		"expired":             {409, `{"error":{"code":"CONFIRMATION_EXPIRED","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "REQUEST_EXPIRED"},
		"answered before":     {409, `{"error":{"code":"IDEMPOTENCY_CONFLICT","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "ANSWERED_BEFORE"},
		"another conflict":    {409, `{"error":{"code":"SOMETHING_ELSE","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "NOT_WAITING"},
		"not found":           {404, `{"error":{"code":"NOT_FOUND_OR_NOT_AUTHORIZED","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "NOT_WAITING"},
		"rejected credential": {401, `{"error":{"code":"UNAUTHENTICATED","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "NOT_PERMITTED"},
		"a bad request":       {400, `{"error":{"code":"INPUT_INVALID","message":"x","retryable":false,"correlation_id":"corr_1"}}`, "NOT_PERMITTED"},
	} {
		var s seen
		a, err := fakeCore(t, c.status, c.body, &s).Answer(context.Background(), token, "cfr_01A", "ACCEPT", hash)
		if err != nil || a.Recorded || a.Code != c.code {
			t.Errorf("%s: %+v %v, want code %s", name, a, err, c.code)
		}
	}
}

// AGENT-07, INV-07: a timeout, a 5xx, an odd 2xx or silence is "could not confirm": never recorded, never a refusal, and the sign-in is not sent again by this client.
func TestAnAnswerThatIsNotClearIsNeverConfirmed(t *testing.T) {
	for name, status := range map[string]int{"a server error": 500, "unavailable": 503, "a 200 that is not the 202": 200, "a redirect": 302, "a 204": 204} {
		var s seen
		a, err := fakeCore(t, status, `{}`, &s).Answer(context.Background(), token, "cfr_01A", "ACCEPT", hash)
		if err == nil || a.Recorded || s.n != 1 {
			t.Errorf("%s: %+v %v after %d calls", name, a, err, s.n)
		}
	}
	var s seen
	a, err := fakeCore(t, 0, `{}`, &s).Answer(context.Background(), token, "cfr_01A", "ACCEPT", hash) // silence for longer than the timeout
	if err == nil || a.Recorded {
		t.Errorf("silence: %+v %v", a, err)
	}
	if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "cfr_01A")) {
		t.Errorf("the error names the token or the request: %v", err)
	}
}

func TestOnlyTheCoresOwnCertificateIsTrustedAndTheRequestIsChecked(t *testing.T) {
	var s seen
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.n++; w.WriteHeader(202) }))
	defer srv.Close()
	c, err := coreclient.New(coreclient.Config{BaseURL: srv.URL, Roots: x509.NewCertPool(), Timeout: time.Second}) // no root trusts this server
	if err != nil {
		t.Fatal(err)
	}
	if a, err := c.Answer(context.Background(), token, "cfr_01A", "ACCEPT", hash); err == nil || a.Recorded || s.n != 0 {
		t.Errorf("an untrusted certificate: %+v %v (%d calls)", a, err, s.n)
	}
	for name, in := range map[string][3]string{"a request that is not one": {"cfr", "ACCEPT", hash}, "a path": {"cfr_01A/../x", "ACCEPT", hash}, "an answer that is not one": {"cfr_01A", "MAYBE", hash},
		"no token": {"cfr_01A", "ACCEPT", hash}} {
		tok := token
		if name == "no token" {
			tok = ""
		}
		var s2 seen
		a, err := fakeCore(t, 202, `{}`, &s2).Answer(context.Background(), tok, in[0], in[1], in[2])
		if err == nil || a.Recorded || s2.n != 0 {
			t.Errorf("%s: %+v %v after %d calls", name, a, err, s2.n)
		}
	}
	for _, base := range []string{"", "http://core.invalid", "https://core.invalid/path", "https://user@core.invalid", "https://core.invalid?x=1"} {
		if _, err := coreclient.New(coreclient.Config{BaseURL: base, Roots: x509.NewCertPool(), Timeout: time.Second}); err == nil {
			t.Errorf("the base %q was accepted", base)
		}
	}
	if _, err := coreclient.New(coreclient.Config{BaseURL: "https://core.invalid", Timeout: time.Second}); err == nil {
		t.Error("no roots was accepted")
	}
	_ = tls.VersionTLS12
}

// A1810: the approval evidence is a separate token the enterprise's approval service supplies; the client sends one only when a supplier gives it, and a supplier that fails sends nothing at all.
func TestTheApprovalEvidenceIsSentOnlyWhenASupplierGivesIt(t *testing.T) {
	var s seen
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.ev, s.n = r.Header.Get("X-Noema-Approval-Token"), s.n+1
		s.mu.Unlock()
		w.WriteHeader(202)
	}))
	srv.StartTLS()
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	ok := func(_ context.Context, idToken, req, ph string) (string, error) {
		if idToken != token || req != "cfr_01A" || ph != hash {
			return "", io.ErrUnexpectedEOF
		}
		return "synthetic.approval.token", nil
	}
	c, _ := coreclient.New(coreclient.Config{BaseURL: srv.URL, Roots: pool, Timeout: time.Second, Evidence: ok})
	if a, err := c.Answer(context.Background(), token, "cfr_01A", "ACCEPT", hash); err != nil || !a.Recorded || s.ev != "synthetic.approval.token" {
		t.Errorf("with a supplier: %+v %v %q", a, err, s.ev)
	}
	s.n, s.ev = 0, ""
	if a, err := c.Answer(context.Background(), token, "cfr_01A", "DECLINE", hash); err != nil || !a.Recorded || s.ev != "" {
		t.Errorf("a decline needs no evidence: %+v %v %q", a, err, s.ev)
	}
	s.n = 0
	bad, _ := coreclient.New(coreclient.Config{BaseURL: srv.URL, Roots: pool, Timeout: time.Second, Evidence: func(context.Context, string, string, string) (string, error) { return "", io.ErrUnexpectedEOF }})
	if a, err := bad.Answer(context.Background(), token, "cfr_01A", "ACCEPT", hash); err != nil || a.Recorded || a.Code != "EVIDENCE_REQUIRED" || s.n != 0 {
		t.Errorf("a supplier that fails: %+v %v (%d calls)", a, err, s.n)
	}
}
