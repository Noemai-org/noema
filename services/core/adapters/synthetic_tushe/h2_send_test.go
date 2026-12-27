package synthetic_tushe

// A2320 (SR2 on noema#1855), ING-01, A2081, A2282, design v4.3 §11.3 (INV-07, AGENT-08): one send is one request on the wire over HTTP/2 too. See the fineract test of the same
// name: the target answers every HTTP/2 stream RST_STREAM REFUSED_STREAM and counts what reaches it. SYNTHETIC.

import (
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/internal/wiretest"
)

func TestA2320AWriteIsOneRequestOverHTTP2TooWhateverItsBody(t *testing.T) {
	for name, body := range map[string]map[string]string{"an empty body": nil, "a body": {}} {
		t.Run(name, func(t *testing.T) {
			target := wiretest.Start(t)
			inner := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: target.Roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true}
			t.Cleanup(inner.CloseIdleConnections)
			c, err := NewCaseClient(target.URL, tokenFile(t), &http.Client{Timeout: 5 * time.Second, Transport: inner})
			if err != nil {
				t.Fatal(err)
			}
			var in any
			if body != nil {
				in = body
			}
			_, _, _, _ = c.send(deadline(t), http.MethodPost, "/v1/cases", nil, map[string]string{keyHeader: "SYNTHETIC-h2"}, in)
			if n := target.Requests(); n != 1 {
				t.Fatalf("one write reached the target %d times (%d over HTTP/2): the transport sent it again", n, target.OverHTTP2())
			}
		})
	}
}
