package fineract

// A2282 (SR condition 2 on noema#1855), ING-01, A2081, design v4.3 §11.3 (INV-07, AGENT-08): one send is one request on the wire even when the write has an empty body. Go's
// transport treats a request with no body as replayable, whatever its GetBody, so a POST carrying the adapter's Idempotency-Key with an empty body is resent on a reused
// connection that is lost (net/http Request.isReplayable). The target answers a read, then takes each write and hangs up with no byte of answer. The count is the target's own.
// SYNTHETIC.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type passOnEmpty struct{ inner http.RoundTripper }

func (p passOnEmpty) RoundTrip(req *http.Request) (*http.Response, error) {
	return p.inner.RoundTrip(req)
}

type hangUpEmpty struct {
	mu       sync.Mutex
	answered bool     // the first write is answered: it leaves a connection a later write could reuse
	writes   []string // the remote address of each write lost
}

func (s *hangUpEmpty) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		_, _ = w.Write([]byte(`{}`))
		return
	}
	s.mu.Lock()
	first := !s.answered
	s.answered = true
	if !first {
		s.writes = append(s.writes, r.RemoteAddr)
	}
	s.mu.Unlock()
	_, _ = io.Copy(io.Discard, r.Body)
	if first {
		_, _ = w.Write([]byte(`{}`))
		return
	}
	if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
		_ = conn.Close()
	}
}

func TestA2282AnEmptyBodyWriteIsOneRequestOnTheWire(t *testing.T) {
	for name, wrap := range map[string]bool{"a caller's transport": false, "a caller's wrapped transport": true} {
		t.Run(name, func(t *testing.T) {
			_, _, cfg := setup(t)
			s := &hangUpEmpty{}
			srv := httptest.NewServer(s)
			t.Cleanup(srv.Close)
			inner := &http.Transport{}
			t.Cleanup(inner.CloseIdleConnections)
			cfg.BaseURL = srv.URL + "/api"
			cfg.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: inner}
			if wrap {
				cfg.HTTP.Transport = passOnEmpty{inner: inner}
			}
			c, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, _, _, err := c.call(ctx, c.cfg.Read, http.MethodGet, "/v1/savingsaccounts/1", nil, ""); err != nil {
				t.Fatalf("the warming read: %v", err)
			}
			if _, _, _, err := c.call(ctx, c.cfg.Write, http.MethodPost, "/v1/savingsaccounts/1", []byte(`{}`), "SYNTHETIC-k1"); err != nil { // warms the writes' own connections
				t.Fatalf("the warming write: %v", err)
			}
			_, _, _, err = c.call(ctx, c.cfg.Write, http.MethodPost, "/v1/savingsaccounts/1", nil, "SYNTHETIC-key-2")
			s.mu.Lock()
			n := len(s.writes)
			s.mu.Unlock()
			switch {
			case wrap && n == 0 && err != nil: // a transport the connector cannot make single-use: refused before sending, never sent twice
			case n != 1:
				t.Fatalf("one empty-body write reached the target %d times (%v), err %v: the transport resent it", n, s.writes, err)
			}
		})
	}
}
