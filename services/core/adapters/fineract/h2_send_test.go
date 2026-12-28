package fineract

// A2320 (SR2 on noema#1855), ING-01, A2081, A2282, design v4.3 §11.3 (INV-07, AGENT-08): one send is one request on the wire over HTTP/2 too. Go's HTTP/2 transport sends a
// request with no body again, on its own, when the target answers RST_STREAM with REFUSED_STREAM, whatever DisableKeepAlives says (SR2 saw the HEADERS frame three times). The
// target below answers every stream so and counts what reaches it. A write with a body is the control. SYNTHETIC.

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/internal/wiretest"
)

func TestA2320AWriteIsOneRequestOverHTTP2TooWhateverItsBody(t *testing.T) {
	for name, body := range map[string][]byte{"an empty body": nil, "a body": []byte(`{}`)} {
		t.Run(name, func(t *testing.T) {
			_, _, cfg := setup(t)
			target := wiretest.Start(t)
			inner := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: target.Roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true}
			t.Cleanup(inner.CloseIdleConnections)
			cfg.BaseURL = target.URL + "/api"
			cfg.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: inner}
			c, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _, _, _ = c.call(ctx, c.cfg.Write, http.MethodPost, "/v1/savingsaccounts/1", body, "SYNTHETIC-h2")
			if n := target.Requests(); n != 1 {
				t.Fatalf("one write reached the target %d times (%d over HTTP/2): the transport sent it again", n, target.OverHTTP2())
			}
		})
	}
}
