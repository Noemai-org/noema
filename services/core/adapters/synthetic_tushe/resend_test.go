package synthetic_tushe

// ING-01, A2081, design v4.3 §11.3 (INV-07, AGENT-08, REQ-EXE-006): one send by Noema is one request on the wire, for each write of the case client, whatever HTTP client it is given. SYNTHETIC.
//
// Every write carries an Idempotency-Key, so Go's transport may resend it when a reused connection is lost before the first byte of the answer (net/http Request.isReplayable). The client
// guards this by giving its writes a transport that keeps no connection (noReuse), which it can do only for an *http.Transport: any other RoundTripper is used as it is. The wrapped case is a
// RoundTripper that only passes the request on to a real *http.Transport, as an OpenTelemetry or logging wrapper does. The target answers a read, which warms the connection, and then takes
// the write and hangs up after its whole body with no byte of answer. The count is the target's own.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
)

// passOn is a RoundTripper that is not an *http.Transport and changes nothing.
type passOn struct{ inner http.RoundTripper }

func (p passOn) RoundTrip(req *http.Request) (*http.Response, error) { return p.inner.RoundTrip(req) }

// ING-01, A2081, design v4.3 §11.3: each write reaches the target once when its answer is lost, with the default client, a caller's *http.Transport and a caller's wrapped transport.
func TestING01A2081EveryCaseWriteLostAfterAReadReachesTheTargetOnceWhateverTheClient(t *testing.T) {
	writes := map[string]func(t *testing.T, c *CaseClient) adapters.WriteResult{
		"create": func(t *testing.T, c *CaseClient) adapters.WriteResult {
			return c.CreateCase(deadline(t), createIn("idem-create-1"))
		},
		"evidence": func(t *testing.T, c *CaseClient) adapters.WriteResult {
			return c.AppendEvidence(deadline(t), evidenceIn())
		},
		"complaint": func(t *testing.T, c *CaseClient) adapters.WriteResult {
			return c.LogComplaint(deadline(t), adapters.LogComplaintInput{IdempotencyKey: "idem-cm-1", TenantID: "ten_a", CaseID: "cas_1", Timeout: 3 * time.Second})
		},
		"route": func(t *testing.T, c *CaseClient) adapters.WriteResult {
			return c.RouteCase(deadline(t), adapters.RouteCaseInput{TenantID: "ten_a", CaseID: "cas_1", OwnerQueue: "SYNTHETIC_QUEUE", ExpectedVersionToken: "v1", IdempotencyKey: "idem-rt-1",
				Timeout: 3 * time.Second})
		},
	}
	clients := map[string]func(t *testing.T) *http.Client{
		"the default client": func(*testing.T) *http.Client { return nil },
		"a caller's transport": func(t *testing.T) *http.Client {
			tr := &http.Transport{}
			t.Cleanup(tr.CloseIdleConnections)
			return &http.Client{Transport: tr}
		},
		"a caller's wrapped transport": func(t *testing.T) *http.Client {
			tr := &http.Transport{}
			t.Cleanup(tr.CloseIdleConnections)
			return &http.Client{Transport: passOn{inner: tr}}
		},
	}
	for wname, write := range writes {
		for cname, client := range clients {
			t.Run(wname+" with "+cname, func(t *testing.T) {
				var mu sync.Mutex
				var lost, reads []string
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodGet {
						mu.Lock()
						reads = append(reads, r.RemoteAddr)
						mu.Unlock()
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusNotFound) // any answer read to its end: it warms the connection a write could reuse
						_, _ = w.Write([]byte(`{}`))
						return
					}
					mu.Lock()
					lost = append(lost, r.RemoteAddr)
					mu.Unlock()
					_, _ = io.Copy(io.Discard, r.Body)
					conn, _, err := w.(http.Hijacker).Hijack()
					if err == nil {
						_ = conn.Close()
					}
				}))
				t.Cleanup(srv.Close)
				c, err := NewCaseClient(srv.URL, tokenFile(t), client(t))
				if err != nil {
					t.Fatal(err)
				}
				_, _ = c.GetCase(deadline(t), "ten_a", "cas_1") // SYNTHETIC: the answer does not matter, only the connection it leaves
				r := write(t, c)
				mu.Lock()
				got := append([]string(nil), lost...)
				mu.Unlock()
				if len(reads) != 1 || len(got) == 0 {
					t.Fatalf("reads %v, writes %v: the scenario was not set up", reads, got)
				}
				if len(got) != 1 {
					t.Fatalf("one write reached the target %d times (connections %v, the read's %v): the transport resent the write", len(got), got, reads)
				}
				if r.Class == adapters.ClassAck2xx {
					t.Fatalf("a write the target hung up on was acknowledged: %+v", r)
				}
			})
		}
	}
}
