package server_test

// PGE-02, Mode 2 (R48): the fetch the enterprise's documents come through is https only, reaches only the tenant's domain and its subdomains, follows no redirect, and caps size and time. SYNTHETIC hosts.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/server"
)

func fetcherFor(t *testing.T, h http.Handler, domain string, max int64, timeout time.Duration) (func(context.Context, string) ([]byte, error), string) {
	t.Helper()
	ts := httptest.NewTLSServer(h)
	t.Cleanup(ts.Close)
	_, port, _ := net.SplitHostPort(ts.Listener.Addr().String())
	tr := ts.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.ServerName = ""
	tr.DialTLSContext = nil
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, ts.Listener.Addr().String())
	}
	tr.TLSClientConfig.InsecureSkipVerify = true // the test server's own certificate; the host check is what is under test
	_ = tls.VersionTLS12
	f, err := server.NewFetcher(&http.Client{Transport: tr}, domain, max, timeout)
	if err != nil {
		t.Fatal(err)
	}
	return f, port
}

func TestTheFetcherIsHTTPSOnlyAndStaysOnTheTenantsDomain(t *testing.T) {
	f, _ := fetcherFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }), "example.test", 1024, time.Second)
	for url, ok := range map[string]bool{
		"https://example.test/a":         true,
		"https://auth.example.test/a":    true,
		"http://example.test/a":          false,
		"https://evil.test/a":            false,
		"https://notexample.test/a":      false,
		"https://example.test.evil.test": false,
		"https://user@example.test/a":    false,
	} {
		_, err := f(context.Background(), url)
		if (err == nil) != ok {
			t.Errorf("%s: err=%v, want ok=%v", url, err, ok)
		}
	}
}

func TestTheFetcherFollowsNoRedirectAndCapsSizeAndTime(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.test/a", http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(strings.Repeat("x", 2048))) })
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("/bad", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusInternalServerError) })
	f, _ := fetcherFor(t, mux, "example.test", 1024, 200*time.Millisecond)
	for _, p := range []string{"/redirect", "/big", "/slow", "/bad"} {
		if b, err := f(context.Background(), "https://example.test"+p); err == nil {
			t.Errorf("%s was accepted (%d bytes)", p, len(b))
		}
	}
}

func TestTheFetcherNeedsAllItsParts(t *testing.T) {
	for name, args := range map[string]struct {
		c   *http.Client
		d   string
		max int64
		to  time.Duration
	}{"no client": {nil, "example.test", 1, time.Second}, "no domain": {&http.Client{}, "", 1, time.Second}, "no cap": {&http.Client{}, "example.test", 0, time.Second}, "no timeout": {&http.Client{}, "example.test", 1, 0}} {
		if _, err := server.NewFetcher(args.c, args.d, args.max, args.to); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

type rt func(*http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(code int, loc, body string) *http.Response {
	h := http.Header{}
	if loc != "" {
		h.Set("Location", loc)
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}

// The scheme and the redirect are checked by the fetcher itself, not left to the transport or the status.
func TestTheFetcherItselfRefusesPlainHTTPAndFollowsNoRedirect(t *testing.T) {
	var seen []string
	f, err := server.NewFetcher(&http.Client{Transport: rt(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.String())
		if r.URL.Path == "/hop" {
			return answer(http.StatusFound, "https://example.test/landed", ""), nil
		}
		return answer(http.StatusOK, "", "ok"), nil
	})}, "example.test", 1024, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f(context.Background(), "http://example.test/a"); err == nil || len(seen) != 0 {
		t.Fatalf("plain http was sent: %v %v", err, seen)
	}
	if _, err := f(context.Background(), "https://example.test/hop"); err == nil {
		t.Fatal("a redirect was accepted")
	}
	for _, u := range seen {
		if strings.HasSuffix(u, "/landed") {
			t.Fatalf("the redirect was followed: %v", seen)
		}
	}
}
