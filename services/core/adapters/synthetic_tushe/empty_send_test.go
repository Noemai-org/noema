package synthetic_tushe

// A2282 (SR condition 2 on noema#1855), ING-01, A2081, design v4.3 §11.3 (INV-07, AGENT-08): one send is one request on the wire even when the write has an empty body. Go's
// transport treats a request with no body as replayable, whatever its GetBody, so a POST carrying an Idempotency-Key with an empty body is resent on a reused connection that
// is lost (net/http Request.isReplayable). The target answers a read, then takes each write and hangs up with no byte of answer. The count is the target's own. SYNTHETIC.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// keyHeader is a header Go's transport reads as making a request replayable.
const keyHeader = "Idempotency-Key"

func TestA2282AnEmptyBodyWriteIsOneRequestOnTheWire(t *testing.T) {
	clients := map[string]func(t *testing.T) (*http.Client, bool){
		"the default client": func(*testing.T) (*http.Client, bool) { return nil, false },
		"a caller's transport": func(t *testing.T) (*http.Client, bool) {
			tr := &http.Transport{}
			t.Cleanup(tr.CloseIdleConnections)
			return &http.Client{Transport: tr}, false
		},
		"a caller's wrapped transport": func(t *testing.T) (*http.Client, bool) {
			tr := &http.Transport{}
			t.Cleanup(tr.CloseIdleConnections)
			return &http.Client{Transport: passOn{inner: tr}}, true
		},
	}
	for name, client := range clients {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var writes []string // the remote address of each write lost
			answered := false   // the first write is answered: it leaves a connection a later write could reuse
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					_, _ = w.Write([]byte(`{}`))
					return
				}
				mu.Lock()
				first := !answered
				answered = true
				if !first {
					writes = append(writes, r.RemoteAddr)
				}
				mu.Unlock()
				_, _ = io.Copy(io.Discard, r.Body)
				if first {
					_, _ = w.Write([]byte(`{}`))
					return
				}
				if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
					_ = conn.Close()
				}
			}))
			t.Cleanup(srv.Close)
			hc, wrap := client(t)
			c, err := NewCaseClient(srv.URL, tokenFile(t), hc)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := c.send(deadline(t), http.MethodGet, "/v1/cases/cas_1", nil, nil, nil); err != nil {
				t.Fatalf("the warming read: %v", err)
			}
			if _, _, _, err := c.send(deadline(t), http.MethodPost, "/v1/cases", nil, map[string]string{keyHeader: "SYNTHETIC-k1"}, map[string]string{}); err != nil {
				t.Fatalf("the warming write: %v", err) // an answered write warms the writes' own connections
			}
			_, _, _, err = c.send(deadline(t), http.MethodPost, "/v1/cases", nil, map[string]string{keyHeader: "SYNTHETIC-k3"}, nil)
			mu.Lock()
			n := len(writes)
			mu.Unlock()
			switch {
			case wrap && n == 0 && err != nil: // a transport the client cannot make single-use: refused before sending, never sent twice
			case n != 1:
				t.Fatalf("one empty-body write reached the target %d times (%v), err %v: the transport resent it", n, writes, err)
			}
		})
	}
}
