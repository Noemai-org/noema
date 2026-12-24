package connectorsdk_test

// CON-13 (INV-07, AGENT-08): Go's HTTP transport retries a request on its own when a reused connection is closed after the request was sent, if the request is replayable. A POST that carries an
// Idempotency-Key header is replayable. A connector that does not know this sends a write twice for one apply: a retry that needs a new grant. NoReplay makes a request not replayable. The
// server below is a real HTTP server that closes the connection of a POST with no answer, as a reset after the commit does. SYNTHETIC.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

func postAfterGet(t *testing.T, noReplay bool) (hits int64, err error) {
	t.Helper()
	var posts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close() // the write committed (as far as the client can tell) and the answer is lost
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	client := &http.Client{}
	res, err := client.Get(srv.URL) // the connection that the POST will reuse
	if err != nil {
		t.Fatal(err)
	}
	// Read the answer to its end before closing: a body closed unread makes the transport drop the connection, so the POST would not reuse it and the hazard would show only by timing (Go 1.24 in CI).
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	req, err := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Idempotency-Key", "idk_v1_"+strings.Repeat("0", 64))
	if noReplay {
		sdk.NoReplay(req)
	}
	_, err = client.Do(req)
	return posts.Load(), err
}

func TestAWriteWithAnIdempotencyKeyIsSentTwiceByTheTransportUnlessItIsMadeNotReplayable(t *testing.T) {
	if hits, err := postAfterGet(t, false); err == nil || hits < 2 {
		t.Fatalf("the hazard this guards against did not show: hits %d err %v (the Go transport no longer retries a keyed POST?)", hits, err)
	}
	if hits, err := postAfterGet(t, true); err == nil || hits != 1 {
		t.Fatalf("with NoReplay the write must be sent once: hits %d err %v", hits, err)
	}
}

func TestNoReplayKeepsTheBodyAndTheHeaders(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:1/x", strings.NewReader(`{"a":1}`))
	req.Header.Set("Idempotency-Key", "k")
	sdk.NoReplay(req)
	if req.GetBody != nil || req.Body == nil || req.Header.Get("Idempotency-Key") != "k" || req.ContentLength != 7 {
		t.Fatalf("%+v", req)
	}
}
