package native

// A2282 (SR condition 2 on noema#1855), ING-01, A2081, design v4.3 §11.3 (INV-07, AGENT-08): one send is one request on the wire even when the write has an empty body. Go's
// transport treats a request with no body as replayable, whatever its GetBody, so a keyed POST with an empty body is resent on a reused connection that is lost (net/http
// Request.isReplayable). The target below answers a read, which leaves the connection a write would reuse, then takes each write and hangs up with no byte of answer. The
// count is the target's own. SYNTHETIC.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// keyHeader is a header Go's transport reads as making a request replayable.
const keyHeader = "Idempotency-Key"

type passOn struct{ inner http.RoundTripper }

func (p passOn) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set(keyHeader, "SYNTHETIC-k2")
	return p.inner.RoundTrip(r)
}

type hangUp struct {
	mu       sync.Mutex
	answered bool     // the first write is answered: it leaves a connection a later write could reuse
	writes   []string // the remote address of each write lost
}

func (s *hangUp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("X-Mock-Synthetic", "true")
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
			s := &hangUp{}
			srv := httptest.NewServer(s)
			t.Cleanup(srv.Close)
			inner := &http.Transport{}
			t.Cleanup(inner.CloseIdleConnections)
			hc := &http.Client{Timeout: 5 * time.Second, Transport: inner}
			if wrap {
				hc.Transport = passOn{inner: inner}
			}
			dir := t.TempDir()
			read, write := filepath.Join(dir, "read"), filepath.Join(dir, "write")
			for p, v := range map[string]string{read: "SYNTHETIC-r", write: "SYNTHETIC-w"} {
				if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			b, err := ParseBinding([]byte(`{"kinds":{"x.thing":"t"},"commands":{"make":{"kind":"x.thing","target_command":"x.cap.make","subject_param":"original_ref"}},"entities":{}}`))
			if err != nil {
				t.Fatal(err)
			}
			c, err := New("ten_a", b, map[string]Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, WriteTokenFile: write, HTTP: hc}})
			if err != nil {
				t.Fatal(err)
			}
			tg := c.targets["t"]
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := c.call(ctx, tg, http.MethodGet, "/v1/describe", tg.read, nil); err != nil {
				t.Fatalf("the warming read: %v", err)
			}
			if _, err := c.call(ctx, tg, http.MethodPost, "/v1/apply", tg.write, []byte(`{}`)); err != nil { // an answered write warms the writes' own connections
				t.Fatalf("the warming write: %v", err)
			}
			_, err = c.call(ctx, tg, http.MethodPost, "/v1/apply", tg.write, nil)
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
