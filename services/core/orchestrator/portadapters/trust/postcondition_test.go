package trustport_test

// RCV-02, ruling A1549 D-2 (PERD 30.2; REQ-RCV-001; US-16, EC-E04; AGENT-08; SYNTHETIC): the adapter hands Trust what the Record says about an acknowledged write with no effect, and never
// hides a read that failed.

import (
	"context"
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type unverifiedStub struct {
	used       int
	unverified bool
	err        error
	asked      []intake.DispatchKey
}

func (s *unverifiedStub) Used(context.Context, intake.DispatchKey) (int, error) { return s.used, nil }

func (s *unverifiedStub) PostconditionUnverified(_ context.Context, k intake.DispatchKey) (bool, error) {
	s.asked = append(s.asked, k)
	return s.unverified, s.err
}

func TestA1549TheCountCarriesTheUnverifiedPostconditionOfTheKey(t *testing.T) {
	k := intake.DispatchKey{TenantID: "ten_1", CorrelationID: "corr_1", CapabilityID: "cap", TargetRef: "tgt"}
	for _, unverified := range []bool{true, false} {
		s := &unverifiedStub{used: 1, unverified: unverified}
		d, err := trustport.NewDispatches(s, 2)
		if err != nil {
			t.Fatal(err)
		}
		c, err := d.Count(ctx(t), k)
		if err != nil || c.PostconditionUnverified != unverified || c.Used != 1 || c.Limit != 2 {
			t.Fatalf("unverified %t: %+v %v", unverified, c, err)
		}
		if len(s.asked) != 1 || s.asked[0] != k {
			t.Fatalf("the Record was asked about %+v, want the key", s.asked)
		}
	}
}

// Fail closed: a Record that cannot answer is an error, never "verified". A key that was never dispatched has nothing to verify and costs no second read of the chain.
func TestA1549AFailedReadIsAnErrorAndAKeyNeverDispatchedIsNotAsked(t *testing.T) {
	k := intake.DispatchKey{TenantID: "ten_1", CorrelationID: "corr_1", CapabilityID: "cap", TargetRef: "tgt"}
	d, _ := trustport.NewDispatches(&unverifiedStub{used: 1, err: errors.New("down")}, 2)
	if c, err := d.Count(ctx(t), k); err == nil {
		t.Fatalf("a failed read became %+v", c)
	}
	s := &unverifiedStub{unverified: true}
	d, _ = trustport.NewDispatches(s, 2)
	if c, err := d.Count(ctx(t), k); err != nil || c.PostconditionUnverified || len(s.asked) != 0 {
		t.Fatalf("a key never dispatched: %+v %v, asked %d times", c, err, len(s.asked))
	}
}
