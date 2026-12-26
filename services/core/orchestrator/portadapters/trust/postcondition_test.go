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

func (s *unverifiedStub) Read(_ context.Context, k intake.DispatchKey) (trustport.KeyUse, error) {
	s.asked = append(s.asked, k)
	return trustport.KeyUse{Used: s.used, PostconditionUnverified: s.unverified}, s.err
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

// Fail closed: a Record that cannot answer is an error, never "verified". A key this conversation never dispatched carries what an earlier one showed (A1954), from one read.
func TestA1549AFailedReadIsAnErrorAndAKeyNeverDispatchedCarriesAnEarlierWrite(t *testing.T) {
	k := intake.DispatchKey{TenantID: "ten_1", CorrelationID: "corr_1", CapabilityID: "cap", TargetRef: "tgt"}
	d, _ := trustport.NewDispatches(&unverifiedStub{used: 1, err: errors.New("down")}, 2)
	if c, err := d.Count(ctx(t), k); err == nil {
		t.Fatalf("a failed read became %+v", c)
	}
	s := &unverifiedStub{unverified: true}
	d, _ = trustport.NewDispatches(s, 2)
	if c, err := d.Count(ctx(t), k); err != nil || !c.PostconditionUnverified || c.Used != 0 || len(s.asked) != 1 {
		t.Fatalf("a key never dispatched: %+v %v, asked %d times", c, err, len(s.asked))
	}
}
