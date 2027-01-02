package coreclient_test

// UI-08 slice 4 (REQ-TRU-009, REQ-SEC-001; INV-12, INV-25; A1901 item 4, A1905, A2022, A2305): the one write of the approvals screen is the approver's answer, sent once to the core's confirmation route
// with the approval token the enterprise's identity provider signed for the packet the approver saw, in `X-Noema-Approval-Token`, and NOTHING as an identity: no Authorization, no cookie, no tenant,
// no role. The provider's ID token is never sent. SYNTHETIC; the core here is a fake that records what it was sent.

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
	token   = "synthetic.approval.token"
	session = "synthetic.session.token"
)

func TestTheAnswerIsOnePostWithTheSessionTokenTheApprovalTokenAndNoOtherIdentity(t *testing.T) {
	var s seen
	c := fakeCore(t, 202, `{"state":"RECORDED"}`, &s)
	a, err := c.Answer(context.Background(), session, token, "cfr_01A", "DECLINE")
	if err != nil || !a.Recorded || a.Code != "" {
		t.Fatalf("%+v %v", a, err)
	}
	if s.method != "POST" || s.path != "/v1/confirmations/cfr_01A" || s.auth != "Bearer "+session || s.cookie != "" || s.ev != token || !strings.HasPrefix(s.ctype, "application/json") || s.n != 1 {
		t.Errorf("the core was sent %s %s auth=%q (the session token is the one credential of identity) cookie=%q evidence=%q type=%q n=%d", s.method, s.path, s.auth, s.cookie, s.ev, s.ctype, s.n)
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
		a, err := fakeCore(t, c.status, c.body, &s).Answer(context.Background(), session, token, "cfr_01A", "ACCEPT")
		if err != nil || a.Recorded || a.Code != c.code {
			t.Errorf("%s: %+v %v, want code %s", name, a, err, c.code)
		}
	}
}

// AGENT-07, INV-07: a timeout, a 5xx, an odd 2xx or silence is "could not confirm": never recorded, never a refusal, and the sign-in is not sent again by this client.
func TestAnAnswerThatIsNotClearIsNeverConfirmed(t *testing.T) {
	for name, status := range map[string]int{"a server error": 500, "unavailable": 503, "a 200 that is not the 202": 200, "a redirect": 302, "a 204": 204} {
		var s seen
		a, err := fakeCore(t, status, `{}`, &s).Answer(context.Background(), session, token, "cfr_01A", "ACCEPT")
		if err == nil || a.Recorded || s.n != 1 {
			t.Errorf("%s: %+v %v after %d calls", name, a, err, s.n)
		}
	}
	var s seen
	a, err := fakeCore(t, 0, `{}`, &s).Answer(context.Background(), session, token, "cfr_01A", "ACCEPT") // silence for longer than the timeout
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
	if a, err := c.Answer(context.Background(), session, token, "cfr_01A", "ACCEPT"); err == nil || a.Recorded || s.n != 0 {
		t.Errorf("an untrusted certificate: %+v %v (%d calls)", a, err, s.n)
	}
	for name, in := range map[string][3]string{"a request that is not one": {"cfr", "ACCEPT", ""}, "a path": {"cfr_01A/../x", "ACCEPT", ""}, "an answer that is not one": {"cfr_01A", "MAYBE", ""},
		"no token": {"cfr_01A", "ACCEPT"}} {
		tok := token
		if name == "no token" {
			tok = ""
		}
		var s2 seen
		a, err := fakeCore(t, 202, `{}`, &s2).Answer(context.Background(), session, tok, in[0], in[1])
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

// A2305, INV-12: the token is a header value the client did not make; a value that is not one compact token (a line break, a space, another header's text, a huge one) is never sent.
func TestATokenThatIsNotOneCompactTokenIsNeverSent(t *testing.T) {
	for name, tok := range map[string]string{"empty": "", "a line break": "a.b.c\r\nAuthorization: Bearer x", "a space": "a.b.c d", "two parts": "a.b", "four parts": "a.b.c.d", "huge": strings.Repeat("a", 20000) + ".b.c", "an empty part": "a..c"} {
		var s seen
		a, err := fakeCore(t, 202, `{}`, &s).Answer(context.Background(), session, tok, "cfr_01A", "ACCEPT")
		if err == nil || a.Recorded || s.n != 0 {
			t.Errorf("%s: %+v %v after %d calls", name, a, err, s.n)
		}
	}
}

// A2305, INV-12: the session token is a header value the client did not make either; one that is not one compact token is never sent, and an approval token alone is not an answer.
func TestASessionTokenThatIsNotOneCompactTokenIsNeverSent(t *testing.T) {
	for name, sess := range map[string]string{"empty": "", "a line break": "a.b.c\r\nX-Evil: 1", "a space": "a.b.c d", "two parts": "a.b", "huge": strings.Repeat("a", 20<<10) + ".b.c"} {
		var s seen
		a, err := fakeCore(t, 202, `{}`, &s).Answer(context.Background(), sess, token, "cfr_01A", "ACCEPT")
		if err == nil || a.Recorded || s.n != 0 {
			t.Errorf("%s: %+v %v after %d calls", name, a, err, s.n)
		}
	}
}

// A2305: neither token reaches an error text.
func TestNeitherTokenIsNamedInAnError(t *testing.T) {
	var s seen
	_, err := fakeCore(t, 500, `{}`, &s).Answer(context.Background(), session, token, "cfr_01A", "ACCEPT")
	if err == nil || strings.Contains(err.Error(), session) || strings.Contains(err.Error(), token) {
		t.Fatalf("%v", err)
	}
}
