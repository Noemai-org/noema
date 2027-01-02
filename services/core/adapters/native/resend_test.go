package native_test

// ING-01, A2081, design v4.3 §11.3 (INV-07, AGENT-08, REQ-EXE-006): one send by Noema is one request on the wire. SYNTHETIC.
//
// Go's HTTP transport sends a request again, by itself, when a reused keep-alive connection is lost after the request was written and before the first byte of the answer, if the request is
// replayable: it has no body or a GetBody, and it is a GET, HEAD, OPTIONS or TRACE or carries an Idempotency-Key or X-Idempotency-Key header (net/http Request.isReplayable,
// persistConn.shouldRetryRequest, rewindBody). The target below warms one connection with an answered read, then takes each write and hangs up: after its headers, after its whole body (no byte of answer), or inside the answer. The count is
// the target's own: how many write requests reached it for one Apply. The connection is checked to be the warmed one, so the test cannot pass because the hazard did not arise.
//
// The keyed cases put the header on the request through the one seam the connector has, its Target.HTTP client: a RoundTripper that adds the header and hands the request to a real
// *http.Transport, as a gateway library, a tracing wrapper or a later change to call would. The connector's own request decides whether the transport may replay it.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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

// lossy is a SYNTHETIC target: reads are answered, and every write is read and then lost in the way drop names.
type lossy struct {
	mu     sync.Mutex
	drop   string
	writes []string // the remote address of each write request received
	reads  []string // the remote address of each read answered
}

func (s *lossy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.mu.Lock()
		s.reads = append(s.reads, r.RemoteAddr)
		s.mu.Unlock()
		w.Header().Set("X-Mock-Synthetic", "true")
		_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": "1.0", "operation": "read_state", "kind": "response", "as_of": "2026-12-11T09:00:00Z", "version_token": "v1",
			"state": map[string]any{}, "corrections": []any{}})
		return
	}
	s.mu.Lock()
	s.writes = append(s.writes, r.RemoteAddr)
	s.mu.Unlock()
	if s.drop != "after the headers" {
		_, _ = io.Copy(io.Discard, r.Body)
	}
	conn, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	if s.drop == "inside the answer" {
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 400\r\n\r\n{\"schema")
		_ = buf.Flush()
	}
	_ = conn.Close()
}

func (s *lossy) seen() (writes, reads []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.writes...), append([]string(nil), s.reads...)
}

func lossyConnector(t *testing.T, s *lossy, header string) *native.Connector {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	read, write := filepath.Join(dir, "read"), filepath.Join(dir, "write")
	for p, v := range map[string]string{read: "SYNTHETIC-r", write: "SYNTHETIC-w"} {
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := native.ParseBinding([]byte(`{"kinds":{"x.thing":"t"},"commands":{"make":{"kind":"x.thing","target_command":"x.cap.make","subject_param":"original_ref"}},"entities":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	inner := http.RoundTripper(&http.Transport{})
	t.Cleanup(inner.(*http.Transport).CloseIdleConnections)
	client := &http.Client{Timeout: 5 * time.Second, Transport: inner}
	if header != "" {
		client.Transport = keyed{inner: inner, header: header}
	}
	c, err := native.New(effTenant, b, map[string]native.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, WriteTokenFile: write, HTTP: client}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func readOf() contracts.ActionConnectorV1ReadStateRequest {
	return contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: effTenant, SubjectRef: effSubject}
}

// ING-01, A2081, design v4.3 §11.3: for every way the answer of a write can be lost on a reused connection, and with or without a key header on the request, the target receives the write once.
func TestING01A2081AWriteLostOnAReusedConnectionReachesTheTargetOnce(t *testing.T) {
	for _, header := range []string{"", "Idempotency-Key", "X-Idempotency-Key"} {
		for _, drop := range []string{"after the body", "after the headers", "inside the answer"} {
			name := "no key header, lost " + drop
			if header != "" {
				name = header + ", lost " + drop
			}
			t.Run(name, func(t *testing.T) {
				s := &lossy{drop: drop}
				c := lossyConnector(t, s, header)
				if _, err := c.ReadState(t.Context(), readOf()); err != nil { // the answered read leaves the connection the write reuses
					t.Fatalf("the warming read failed: %v", err)
				}
				got := c.Apply(t.Context(), applyOf(map[string]string{"original_ref": effSubject}))
				writes, reads := s.seen()
				// Through a caller's *http.Transport every write opens its own connection (A2282): the warmed one is never reused, so there is nothing to resend on. Through a
				// caller's wrapper the connector cannot reach the keep-alives, so the write reuses the warmed connection and the hazard is set up.
				if header == "" && (len(reads) != 1 || len(writes) == 0 || writes[0] == reads[0]) {
					t.Fatalf("the write reused the warmed connection through a transport the connector makes single-use (reads %v, writes %v)", reads, writes)
				}
				if header != "" && (len(reads) != 1 || len(writes) == 0 || writes[0] != reads[0]) {
					t.Fatalf("the write did not reuse the warmed connection (reads %v, writes %v): the hazard was not set up", reads, writes)
				}
				if len(writes) != 1 {
					t.Fatalf("one Apply reached the target %d times (connections %v): the transport resent the write", len(writes), writes)
				}
				if applied(t, got) {
					t.Fatalf("a write whose answer was lost was read as applied: %+v", got)
				}
			})
		}
	}
}
