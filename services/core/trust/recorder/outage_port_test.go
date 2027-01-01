package recorder_test

// SEC-24 (A2133, A2018; REQ-TRU-001, REQ-AUD-001, REQ-SEC-001; INV-03, INV-07). When Trust cannot sign, the decision or the step is refused and nothing is stored; the refusal is reported to the outage
// port by class, and a later success is reported as a recovery. SYNTHETIC data only.

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

var errSigningDown = errors.New("the key service is unavailable") // SYNTHETIC

// failingSigner signs with the real synthetic key, except that its n-th call and every later one fail while down is set from that call on.
type failingSigner struct {
	grants.Signer
	calls    atomic.Int64
	failFrom atomic.Int64 // 0: never fail; k: the k-th call and every later one fail
}

func (f *failingSigner) Sign(ctx context.Context, msg []byte) (string, error) {
	n := f.calls.Add(1)
	if k := f.failFrom.Load(); k > 0 && n >= k {
		return "", errSigningDown
	}
	return f.Signer.Sign(ctx, msg)
}

type port struct {
	mu                 sync.Mutex
	refused, recovered []string
	reportErr          error
}

func (p *port) Refused(_ context.Context, tn string, c signoutage.Class) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refused = append(p.refused, tn+"/"+string(c))
	return p.reportErr
}
func (p *port) Recovered(_ context.Context, tn string, c signoutage.Class) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recovered = append(p.recovered, tn+"/"+string(c))
	return nil
}
func (p *port) Settle(context.Context, string) (int, error) { return 0, nil }

func outageWorld(t *testing.T) (*world, *failingSigner, *port) {
	w := newWorld(t)
	f := &failingSigner{Signer: w.keys}
	clk := w.w.Clock
	issuer, err := grants.NewIssuer(f, ids.New(clk, rand.New(rand.NewSource(7))), rand.New(rand.NewSource(8)), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	p := &port{}
	w.w.Signer, w.w.Issuer, w.w.Outage = f, issuer, p
	return w, f, p
}

func allowWithOneStep(t *testing.T, w *world) (recorder.Result, error) {
	b := evaluated(t)
	return w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
}

// The Decision Record cannot be signed: the decision is not made, nothing is stored, the refusal is DECISION_RECORD_SIGNING for the tenant.
func TestADecisionRecordThatCannotBeSignedIsRefusedAndReported(t *testing.T) {
	w, f, p := outageWorld(t)
	f.failFrom.Store(1)
	if _, err := allowWithOneStep(t, w); !errors.Is(err, errSigningDown) {
		t.Fatalf("the write did not fail with the signing failure: %v", err)
	}
	if n := w.count(t, recordsQ); n != 0 {
		t.Fatalf("%d decision records stored", n)
	}
	if len(p.refused) != 1 || p.refused[0] != tenant+"/DECISION_RECORD_SIGNING" || len(p.recovered) != 0 {
		t.Fatalf("refused %v recovered %v", p.refused, p.recovered)
	}
}

// The record signs and the grant cannot: no grant is authorised, nothing is stored, the refusal is GRANT_ISSUANCE; the record's signing was a success of its class.
func TestAGrantThatCannotBeSignedIsRefusedAndReported(t *testing.T) {
	w, f, p := outageWorld(t)
	f.failFrom.Store(2)
	_, err := allowWithOneStep(t, w)
	if !errors.Is(err, errSigningDown) || !errors.Is(err, grants.ErrSign) {
		t.Fatalf("the write did not fail with the signing failure: %v", err)
	}
	if w.count(t, recordsQ) != 0 || w.count(t, `SELECT count(*) FROM decision_grant`) != 0 {
		t.Fatal("a decision or a grant was stored although the grant could not be signed")
	}
	if len(p.refused) != 1 || p.refused[0] != tenant+"/GRANT_ISSUANCE" || len(p.recovered) != 1 || p.recovered[0] != tenant+"/DECISION_RECORD_SIGNING" {
		t.Fatalf("refused %v recovered %v", p.refused, p.recovered)
	}
}

// A success reports both classes recovered and nothing refused; a failure to report is joined to the signing failure and changes nothing.
func TestARecoveryIsReportedAndAFailureToReportIsJoined(t *testing.T) {
	w, f, p := outageWorld(t)
	f.failFrom.Store(1)
	p.reportErr = errors.New("the outage table is unreachable") // SYNTHETIC
	_, err := allowWithOneStep(t, w)
	if !errors.Is(err, errSigningDown) || !errors.Is(err, p.reportErr) {
		t.Fatalf("the error hides one of the failures: %v", err)
	}
	f.failFrom.Store(0)
	p.refused, p.recovered = nil, nil
	if _, err := allowWithOneStep(t, w); err != nil {
		t.Fatal(err)
	}
	if len(p.refused) != 0 || len(p.recovered) != 2 || p.recovered[0] != tenant+"/DECISION_RECORD_SIGNING" || p.recovered[1] != tenant+"/GRANT_ISSUANCE" {
		t.Fatalf("refused %v recovered %v", p.refused, p.recovered)
	}
}
