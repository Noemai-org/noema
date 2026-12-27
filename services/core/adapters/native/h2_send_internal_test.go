package native

// A2320 (SR2 on noema#1855), ING-01, A2081, A2282, design v4.3 §11.3 (INV-07, AGENT-08): one send is one request on the wire over HTTP/2 too. See the fineract test of the same
// name: the target answers every HTTP/2 stream RST_STREAM REFUSED_STREAM and counts what reaches it. SYNTHETIC.

import (
	"context"
	"crypto/tls"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/internal/wiretest"
)

func TestA2320AWriteIsOneRequestOverHTTP2TooWhateverItsBody(t *testing.T) {
	for name, body := range map[string][]byte{"an empty body": nil, "a body": []byte(`{}`)} {
		t.Run(name, func(t *testing.T) {
			target := wiretest.Start(t)
			inner := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: target.Roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true}
			t.Cleanup(inner.CloseIdleConnections)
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
			hc := &http.Client{Timeout: 5 * time.Second, Transport: inner}
			c, err := New("ten_a", b, map[string]Target{"t": {BaseURL: target.URL, ReadTokenFile: read, WriteTokenFile: write, HTTP: hc}})
			if err != nil {
				t.Fatal(err)
			}
			tg := c.targets["t"]
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _ = c.call(ctx, tg, http.MethodPost, "/v1/apply", tg.write, body)
			if n := target.Requests(); n != 1 {
				t.Fatalf("one write reached the target %d times (%d over HTTP/2): the transport sent it again", n, target.OverHTTP2())
			}
		})
	}
}
