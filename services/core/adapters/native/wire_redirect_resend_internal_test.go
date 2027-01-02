package native

// A2320 item 6 (noema#1855, #1862), INV-07, AGENT-08, A2081, design v4.3 §11.2: a redirect is never followed to a second write, and a write that an intermediary sends twice
// carries the same body both times. The counts are the targets' own. SYNTHETIC.

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/internal/wiretest"
)

func nativeFor(t *testing.T, baseURL string) (*Connector, target) {
	t.Helper()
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
	c, err := New("ten_a", b, map[string]Target{"t": {BaseURL: baseURL, ReadTokenFile: read, WriteTokenFile: write, HTTP: &http.Client{Timeout: 5 * time.Second}}})
	if err != nil {
		t.Fatal(err)
	}
	return c, c.targets["t"]
}

func TestA2320AWriteIsNeverFollowedThroughARedirect(t *testing.T) {
	url, first, second := wiretest.Redirecting(t)
	c, tg := nativeFor(t, url)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = c.call(ctx, tg, http.MethodPost, "/v1/apply", tg.write, nil) // an empty body is the case Go follows on its own
	if first.Load() != 1 || second.Load() != 0 {
		t.Fatalf("the write reached the first target %d times and the redirect's target %d times, want 1 and 0", first.Load(), second.Load())
	}
}

func TestA2320AnIntermediarysSecondCopyOfAWriteIsTheSameWrite(t *testing.T) {
	url, arrivals := wiretest.Resender(t)
	c, tg := nativeFor(t, url)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = c.call(ctx, tg, http.MethodPost, "/v1/apply", tg.write, []byte(`{"a":1}`))
	got := arrivals()
	if len(got) != 2 || got[0] != got[1] || got[1] == "" {
		t.Fatalf("the target saw %q, want two identical arrivals of the one write", got)
	}
}
