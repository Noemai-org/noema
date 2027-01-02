package wiretest

// Two more targets for the one-send tests (A2320 item 6; A2081, A2282; design v4.3 §11.2, §11.3). Plain HTTP, counted at the target's own end. SYNTHETIC.

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

// Redirecting returns the URL of a target that answers every request 307 to a second target, and the two counts of requests that reached each. A client that follows the
// redirect sends the write a second time to somewhere nobody chose.
func Redirecting(t testing.TB) (url string, first, second *atomic.Int64) {
	t.Helper()
	first, second = new(atomic.Int64), new(atomic.Int64)
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { second.Add(1); _, _ = io.Copy(io.Discard, r.Body) }))
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		http.Redirect(w, r, b.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	return a.URL, first, second
}

// Resender returns the URL of an intermediary that sends each request it takes to a target twice, with the same method, path, headers and body, and answers its client with
// the first answer; and a function that lists what reached the target, one entry per arrival: the Idempotency-Key header and the body. Noema cannot stop an intermediary
// from resending; what it can do is send every copy the same, so a target that honours the key does the write once (design v4.3 §11.2, the repeat key per effect).
func Resender(t testing.TB) (url string, arrivals func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r.Header.Get("Idempotency-Key")+"|"+string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var first *http.Response
		for i := 0; i < 2; i++ {
			req, _ := http.NewRequest(r.Method, target.URL+r.URL.RequestURI(), nil)
			req.Header = r.Header.Clone()
			req.Body = io.NopCloser(bytes.NewReader(b))
			req.ContentLength = int64(len(b))
			req.GetBody = nil // the intermediary sends exactly two copies; Go must not add a third (the one-send rule, A2320)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				continue
			}
			if first == nil {
				first = resp
			} else {
				_ = resp.Body.Close()
			}
		}
		if first == nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer first.Body.Close()
		w.WriteHeader(first.StatusCode)
		_, _ = io.Copy(w, first.Body)
	}))
	t.Cleanup(proxy.Close)
	t.Cleanup(target.Close)
	return proxy.URL, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), got...) }
}
