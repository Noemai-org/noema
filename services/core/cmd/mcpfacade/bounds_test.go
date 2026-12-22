package main

// The facade's transport bounds and the facade-to-core hop (BEN-39 M2; SR's and the adversarial review on noema#1595; AGENT-16: every bound comes from a setting,
// none is chosen here). The client of the core bounds the dial, the TLS handshake, the wait for the reply's header and an idle connection by the call deadline
// (the intake's NOEMA_INPUT_RECORD_TIMEOUT, A1742), which already bounds the whole call, so none is looser than before. The listener bounds the request's header and body and an idle
// connection by the read bound (the same intake timeout, A1742), and writing the reply by the read bound plus the call deadline: a handler reads the body, makes one call
// and writes. The hop to the core is https only. SYNTHETIC.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func boundSettings(t *testing.T) settings {
	t.Helper()
	env := validEnv()
	env[EnvIntakeTimeout] = "1700ms"
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheClientOfTheCoreIsBoundedByTheCallDeadline(t *testing.T) {
	s := boundSettings(t)
	c := newClient(s)
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the client's transport is %T", c.Transport)
	}
	want := 1700 * time.Millisecond
	if tr.TLSHandshakeTimeout != want || tr.ResponseHeaderTimeout != want || tr.IdleConnTimeout != want {
		t.Fatalf("want the TLS handshake, the reply header and an idle connection bounded by %v, got %v, %v, %v", want, tr.TLSHandshakeTimeout, tr.ResponseHeaderTimeout, tr.IdleConnTimeout)
	}
	if d := dialerOf(s); d.Timeout != want || tr.DialContext == nil {
		t.Fatalf("want the dial bounded by %v, got %v (dial func set: %v)", want, d.Timeout, tr.DialContext != nil)
	}
	if tr.DialTLSContext == nil || tr.TLSClientConfig != nil {
		t.Fatalf("every connection to the core must be the mTLS hop's own dial (A1743)")
	}
	if tr.Proxy != nil || !tr.DisableCompression {
		t.Fatalf("the client must use no proxy and ask for no compression")
	}
	if c.Timeout != 0 && c.Timeout != want {
		t.Fatalf("a client timeout other than the call deadline: %v", c.Timeout)
	}
}

func TestTheListenerIsBoundedByTheReadBoundAndTheCallDeadline(t *testing.T) {
	s := boundSettings(t)
	srv := newServer(s, http.NotFoundHandler())
	read, call := 1700*time.Millisecond, 1700*time.Millisecond
	if srv.ReadHeaderTimeout != read || srv.ReadTimeout != read || srv.IdleTimeout != read || srv.WriteTimeout != read+call {
		t.Fatalf("want header %v, read %v, idle %v, write %v; got %v, %v, %v, %v", read, read, read, read+call, srv.ReadHeaderTimeout, srv.ReadTimeout, srv.IdleTimeout, srv.WriteTimeout)
	}
	if srv.Addr != s.listen {
		t.Fatalf("the listener's address is not the setting")
	}
}

// The hop to the core is https only: an http origin is refused at start (the error names the setting), and no flag allows it.
func TestTheCoreOriginMustBeHTTPS(t *testing.T) {
	for _, v := range []string{"http://core.invalid:8080", "HTTP://core.invalid", "http://127.0.0.1:8080"} {
		env := validEnv()
		env[EnvCoreBaseURL] = v
		_, err := loadSettings(getenvOf(env))
		if err == nil || !strings.Contains(err.Error(), EnvCoreBaseURL) {
			t.Fatalf("%s accepted, or the error does not name the setting: %v", v, err)
		}
	}
	env := validEnv()
	env[EnvCoreBaseURL] = "https://core.invalid:8443"
	if _, err := loadSettings(getenvOf(env)); err != nil {
		t.Fatalf("an https origin refused: %v", err)
	}
}

// A core whose certificate is not trusted is no reply: the state is not known, never success, and the caller's credentials are not read by it.
func TestAnUntrustedCoreIsNoReply(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	srv := httptest.NewTLSServer(core)
	defer srv.Close()
	env := validEnv()
	env[EnvCoreBaseURL] = srv.URL
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	tr := result(t, rpc(t, newHandler(s, newClient(s)), call(proposeTool, oddArgs), creds()))
	if !tr.IsError || len(tr.StructuredContent) != 0 || core.n() != 0 {
		t.Fatalf("an untrusted core was read (calls %d): %+v", core.n(), tr)
	}
}
