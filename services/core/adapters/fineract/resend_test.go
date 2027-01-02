package fineract

// ING-01, A2081, design v4.3 §11.3 (INV-07, AGENT-08, REQ-EXE-006): one send by Noema is one request on the wire, for each of the four writes. SYNTHETIC.
//
// The adapter sends an Idempotency-Key on every write, which makes the request replayable to Go's transport unless it has no GetBody (net/http Request.isReplayable); http.go clears GetBody.
// The target below is the package's SYNTHETIC double behind a front that answers reads and takes each write and hangs up: after its headers, after its whole body (no byte of answer), or
// inside the answer. The adapter's own pre-write read warms the connection the write reuses, and the test checks that it did. The count is the target's own. The X-Idempotency-Key case adds
// the other header Go treats as a key, through the connector's one seam, its Config.HTTP client.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// keyed adds a key header to every request and sends it through inner, a real transport.
type keyed struct {
	inner  http.RoundTripper
	header string
}

func (k keyed) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set(k.header, "SYNTHETIC-key-1")
	return k.inner.RoundTrip(r)
}

// front passes reads, and writes until lose is set, to the double; once lose is set every write is lost in the way drop names.
type front struct {
	f      *fake
	mu     sync.Mutex
	lose   bool
	drop   string
	writes []string // the remote address of each lost write received
	reads  []string // the remote address of each read answered after lose was set
}

func (s *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	lose := s.lose
	if lose && r.Method == http.MethodGet {
		s.reads = append(s.reads, r.RemoteAddr)
	}
	if lose && r.Method != http.MethodGet {
		s.writes = append(s.writes, r.RemoteAddr)
	}
	s.mu.Unlock()
	if !lose || r.Method == http.MethodGet {
		s.f.ServeHTTP(w, r)
		return
	}
	if s.drop != "after the headers" {
		_, _ = io.Copy(io.Discard, r.Body)
	}
	conn, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	if s.drop == "inside the answer" {
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 400\r\n\r\n{\"resource")
		_ = buf.Flush()
	}
	_ = conn.Close()
}

// ING-01, A2081, design v4.3 §11.3: every write the adapter makes reaches the target once when its answer is lost on a reused connection, with the adapter's own key header and with both.
func TestING01A2081EveryWriteLostOnAReusedConnectionReachesTheTargetOnce(t *testing.T) {
	writes := map[string]func(t *testing.T, c *Connector) result{
		"deposit": func(t *testing.T, c *Connector) result {
			return apply(t, c, request(cmdDeposit, key1, version(t, c, account), money()))
		},
		"hold": func(t *testing.T, c *Connector) result {
			return apply(t, c, request(cmdHold, key1, version(t, c, account), money()))
		},
		"undo": func(t *testing.T, c *Connector) result {
			return apply(t, c, request(cmdUndo, key2, version(t, c, account), map[string]any{"subject_ref": account, "transaction_id": 101}))
		},
		"client update": func(t *testing.T, c *Connector) result {
			return apply(t, c, request(cmdContact, key1, version(t, c, "x.contact:5"), map[string]any{"subject_ref": "x.contact:5", "mobile_no": "0800000002"}))
		},
	}
	for name, write := range writes {
		for _, header := range []string{"", "X-Idempotency-Key"} {
			for _, drop := range []string{"after the body", "after the headers", "inside the answer"} {
				t.Run(name+" "+header+" lost "+drop, func(t *testing.T) {
					f, _, cfg := setup(t)
					s := &front{f: f, drop: drop}
					srv := httptest.NewServer(s)
					t.Cleanup(srv.Close)
					inner := &http.Transport{}
					t.Cleanup(inner.CloseIdleConnections)
					cfg.BaseURL = srv.URL + "/api"
					cfg.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: inner}
					if header != "" {
						cfg.HTTP.Transport = keyed{inner: inner, header: header}
					}
					c, err := New(cfg)
					if err != nil {
						t.Fatal(err)
					}
					if name == "undo" { // the transaction the undo names, written and answered
						if got := apply(t, c, request(cmdDeposit, key1, version(t, c, account), money())); got.Result != "APPLIED" {
							t.Fatalf("the deposit to undo was not applied: %+v", got)
						}
					}
					s.mu.Lock()
					s.lose = true
					s.mu.Unlock()
					got := write(t, c)
					s.mu.Lock()
					lost, reads := append([]string(nil), s.writes...), append([]string(nil), s.reads...)
					s.mu.Unlock()
					// version() reads once and the adapter reads the subject again before writing: the second read's connection is the one the write reuses.
					// Through a caller's *http.Transport every write opens its own connection (A2282): the read's is never reused, so there is nothing to resend on. Through
					// a caller's wrapper the adapter cannot reach the keep-alives, so the write reuses the read's connection and the hazard is set up.
					if header == "" && (len(reads) < 2 || len(lost) == 0 || lost[0] == reads[len(reads)-1]) {
						t.Fatalf("the write reused the read's connection through a transport the adapter makes single-use (reads %v, writes %v)", reads, lost)
					}
					if header != "" && (len(reads) < 2 || len(lost) == 0 || lost[0] != reads[len(reads)-1]) {
						t.Fatalf("the write did not reuse the read's connection (reads %v, writes %v): the hazard was not set up", reads, lost)
					}
					if len(lost) != 1 {
						t.Fatalf("one apply reached the target %d times (connections %v): the transport resent the write", len(lost), lost)
					}
					if got.Result != "TRANSPORT_UNKNOWN" {
						t.Fatalf("a write whose answer was lost is %+v, want TRANSPORT_UNKNOWN", got)
					}
				})
			}
		}
	}
}
