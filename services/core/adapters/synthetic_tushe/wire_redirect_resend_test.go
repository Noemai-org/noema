package synthetic_tushe

// A2320 item 6 (noema#1855, #1862), INV-07, AGENT-08, A2081, design v4.3 §11.2: a redirect is never followed to a second write, and a write that an intermediary sends twice
// carries the same key and body both times. The counts are the targets' own. SYNTHETIC.

import (
	"net/http"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/internal/wiretest"
)

func TestA2320AWriteIsNeverFollowedThroughARedirect(t *testing.T) {
	url, first, second := wiretest.Redirecting(t)
	c, err := NewCaseClient(url, tokenFile(t), &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _ = c.send(deadline(t), http.MethodPost, "/v1/cases", nil, map[string]string{keyHeader: "SYNTHETIC-redirect"}, nil) // an empty body is the case Go follows on its own
	if first.Load() != 1 || second.Load() != 0 {
		t.Fatalf("the write reached the first target %d times and the redirect's target %d times, want 1 and 0", first.Load(), second.Load())
	}
}

func TestA2320AnIntermediarysSecondCopyOfAWriteIsTheSameWrite(t *testing.T) {
	url, arrivals := wiretest.Resender(t)
	c, err := NewCaseClient(url, tokenFile(t), &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _ = c.send(deadline(t), http.MethodPost, "/v1/cases", nil, map[string]string{keyHeader: "SYNTHETIC-resend"}, map[string]string{"a": "1"})
	got := arrivals()
	if len(got) != 2 || got[0] != got[1] || got[0] == "" {
		t.Fatalf("the target saw %q, want two identical arrivals of the one keyed write", got)
	}
}
