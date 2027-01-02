package reconstruct_test

// EXP-01 (REQ-AUD-003, REQ-AUD-004, REQ-SEC-004; INV-12, INV-21; EC-E16; SYNTHETIC): the reader under a writer that is still appending, and after a restart. Every test reads the real database through
// the record_read login, as the service does.

import (
	"bytes"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A reader that runs while the chain grows serves a chain that verifies, or nothing: never a chain that fails its own check and never a half-written event (REQ-AUD-004). Each event is its own
// transaction, so a read between two of them sees a prefix of the story, and a prefix is refused as unprojectable or not yet found, never served as a broken chain.
func TestAReaderDuringConcurrentAppendsServesAVerifiedChainOrNothing(t *testing.T) {
	w := newWorld(t)
	events := us06()
	var wg sync.WaitGroup
	done := make(chan struct{})
	served, refused := 0, 0
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-done:
				return
			default:
			}
			raw, err := build(t, w, tenant, "corr_us06")
			switch {
			case err == nil:
				var b body
				if jerr := json.Unmarshal(raw, &b); jerr != nil || !b.Chain.Verified {
					t.Errorf("a served reconstruction is not a verified chain: %v verified=%v", jerr, b.Chain.Verified)
					return
				}
				served++
			case errors.Is(err, reconstruct.ErrIntegrity):
				t.Errorf("a read during an append reported a broken chain: %v", err)
				return
			default:
				refused++
			}
		}
	}()
	w.append(t, tenant, "corr_us06", events...)
	close(done)
	wg.Wait()
	final, err := build(t, w, tenant, "corr_us06")
	if err != nil {
		t.Fatalf("after the last append: %v", err)
	}
	var b body
	if err := json.Unmarshal(final, &b); err != nil || !b.Chain.Verified || len(b.Events) != len(events) {
		t.Fatalf("after the last append: verified=%v, %d events, want %d (%v)", b.Chain.Verified, len(b.Events), len(events), err)
	}
	t.Logf("while appending: %d reads served a verified chain, %d were refused", served, refused)
}

// A restart changes nothing the reader says: a new pool over the same database serves the same bytes (INV-21: a reconstruction is a function of the Record alone).
func TestARestartedReaderServesTheSameBytes(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	before, err := build(t, w, tenant, "corr_us06")
	if err != nil {
		t.Fatal(err)
	}
	cfg := w.readers[tenant].Config().Copy() // the same login, a new pool: what a restarted service holds
	w.readers[tenant].Close()
	fresh, err := pgxpool.NewWithConfig(ctx(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fresh.Close)
	w.readers[tenant] = fresh
	after, err := build(t, w, tenant, "corr_us06")
	if err != nil {
		t.Fatalf("after the restart: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a restarted reader served other bytes for the same Record")
	}
}

// Two readers of the same correlation at the same moment serve the same bytes, and another tenant's reader serves nothing for it (INV-12, REQ-SEC-004).
func TestSimultaneousReadsServeTheSameBytesAndAnotherTenantNothing(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_us06", us06()...)
	const n = 8
	outs := make([][]byte, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			outs[i], errs[i] = build(t, w, tenant, "corr_us06")
		}(i)
	}
	wg.Wait()
	for i := range outs {
		if errs[i] != nil || !bytes.Equal(outs[i], outs[0]) {
			t.Fatalf("read %d: %v, or bytes differ from read 0", i, errs[i])
		}
	}
	var who struct {
		TenantID string `json:"tenant_id"`
	}
	if err := json.Unmarshal(outs[0], &who); err != nil || who.TenantID != tenant {
		t.Fatalf("the reconstruction names tenant %q, want the caller's %q (%v)", who.TenantID, tenant, err)
	}
	if _, err := build(t, w, other, "corr_us06"); !errors.Is(err, reconstruct.ErrNotFound) {
		t.Fatalf("another tenant's read: %v, want ErrNotFound", err)
	}
}
