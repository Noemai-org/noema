package fineract

// A2320 item 6 (noema#1855, #1862), INV-07, AGENT-08, A2081, design v4.3 §11.2: a redirect is never followed to a second write, and a write that an intermediary sends twice
// carries the same key and body both times, so a target that honours the key does it once. The counts are the targets' own. SYNTHETIC.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/internal/wiretest"
)

func TestA2320AWriteIsNeverFollowedThroughARedirect(t *testing.T) {
	_, _, cfg := setup(t)
	url, first, second := wiretest.Redirecting(t)
	cfg.BaseURL = url + "/api"
	cfg.HTTP = &http.Client{Timeout: 5 * time.Second}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, _, _ = c.call(ctx, c.cfg.Write, http.MethodPost, "/v1/savingsaccounts/1", nil, "SYNTHETIC-k-redirect")
	if first.Load() != 1 || second.Load() != 0 {
		t.Fatalf("the write reached the first target %d times and the redirect's target %d times, want 1 and 0", first.Load(), second.Load())
	}
}

func TestA2320AnIntermediarysSecondCopyOfAWriteIsTheSameWrite(t *testing.T) {
	_, _, cfg := setup(t)
	url, arrivals := wiretest.Resender(t)
	cfg.BaseURL = url + "/api"
	cfg.HTTP = &http.Client{Timeout: 5 * time.Second}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, _, _ = c.call(ctx, c.cfg.Write, http.MethodPost, "/v1/savingsaccounts/1", []byte(`{"a":1}`), "SYNTHETIC-k-resend")
	got := arrivals()
	if len(got) != 2 || got[0] != got[1] || got[0] != `SYNTHETIC-k-resend|{"a":1}` {
		t.Fatalf("the target saw %q, want two identical arrivals of the one keyed write", got)
	}
}
