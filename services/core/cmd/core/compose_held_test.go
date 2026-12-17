package main

// GW1, A1396 (REQ-TRU-002, REQ-TRU-003, REQ-AMB-003; INV-12, INV-14, INV-19; AGENT-09): what the composition adds so that a node whose subject is the one the principal holds is resolved,
// owned and checked from the enterprise's own list: the Interpreter's list of what a principal holds, one Ownership per tenant and the Candidates that ask the held list first and leave
// every other node to the process's own. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type heldSource struct {
	refs  []string
	err   error
	asked []string
}

func (h *heldSource) Owned(_ context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error) {
	h.asked = append(h.asked, string(tenant)+"|"+kind+"|"+principal)
	return h.refs, h.err
}

func heldCtx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func TestTheInterpretersListOfWhatAPrincipalHoldsIsTheEnterprisesOwn(t *testing.T) {
	src := &heldSource{refs: []string{"v.thing:T1"}}
	got, err := (heldLister{src: src}).Held(heldCtx(t), "ten_alpha", "usr_bravo", "v.thing")
	if err != nil || len(got) != 1 || got[0] != "v.thing:T1" || len(src.asked) != 1 || src.asked[0] != "ten_alpha|v.thing|usr_bravo" {
		t.Fatalf("got %v %v, asked %v: want the one held subject, asked for the session's tenant, kind and principal", got, err, src.asked)
	}
	if _, err := (heldLister{}).Held(heldCtx(t), "ten_alpha", "usr_bravo", "v.thing"); err == nil {
		t.Error("a lister with no source answered")
	}
	boom := errors.New("boom")
	if _, err := (heldLister{src: &heldSource{err: boom}}).Held(heldCtx(t), "ten_alpha", "usr_bravo", "v.thing"); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the source's", err)
	}
}

type ownerStub struct {
	owned bool
	calls int
}

func (o *ownerStub) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	o.calls++
	return o.owned, nil
}

func TestOwnershipIsThatOfTheSessionsTenantAndNoOther(t *testing.T) {
	a, b := &ownerStub{owned: true}, &ownerStub{owned: false}
	o := tenantOwnership{"ten_alpha": a, "ten_beta": b}
	if owned, err := o.OwnsTarget(heldCtx(t), "ten_alpha", "usr_bravo", intake.AdmittedIntent{}); err != nil || !owned || a.calls != 1 || b.calls != 0 {
		t.Errorf("tenant alpha: %v %v, calls %d %d", owned, err, a.calls, b.calls)
	}
	if owned, err := o.OwnsTarget(heldCtx(t), "ten_beta", "usr_bravo", intake.AdmittedIntent{}); err != nil || owned || b.calls != 1 {
		t.Errorf("tenant beta: %v %v, calls %d", owned, err, b.calls)
	}
	if owned, err := o.OwnsTarget(heldCtx(t), "ten_gamma", "usr_bravo", intake.AdmittedIntent{}); err == nil || owned {
		t.Errorf("a tenant with none: %v %v, want a refusal", owned, err)
	}
}

type candStub struct {
	err   error
	named string
	calls int
}

func (c *candStub) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	c.calls++
	return intake.TargetCandidates{SetID: c.named}, c.err
}

func (c *candStub) RankResolved(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	c.calls++
	return intake.TargetCandidates{SetID: c.named}, c.err
}

func TestTheHeldListIsAskedFirstAndANodeItDoesNotCoverIsLeftToTheProcessesOwn(t *testing.T) {
	held, base := &candStub{named: "held"}, &candStub{named: "base"}
	r := routedCandidates{base: base, held: map[string]heldRanker{"ten_alpha": held}}
	a := intake.AdmittedIntent{View: decide.IntentView{}}
	if tc, err := r.RankResolved(heldCtx(t), "ten_alpha", "usr_bravo", a); err != nil || tc.SetID != "held" || base.calls != 0 {
		t.Errorf("held node: %+v %v, base calls %d", tc, err, base.calls)
	}
	held.err = intake.ErrCandidatesNotNeeded
	if tc, err := r.ScopedCandidates(heldCtx(t), "ten_alpha", "usr_bravo", a); err != nil || tc.SetID != "base" || base.calls != 1 {
		t.Errorf("another node: %+v %v, base calls %d", tc, err, base.calls)
	}
	held.err = errors.New("read failed")
	if _, err := r.RankResolved(heldCtx(t), "ten_alpha", "usr_bravo", a); err == nil || base.calls != 1 {
		t.Errorf("a failed held read: err %v, base calls %d: want the error and no fall-back", err, base.calls)
	}
	if tc, err := r.RankResolved(heldCtx(t), "ten_beta", "usr_bravo", a); err != nil || tc.SetID != "base" {
		t.Errorf("a tenant with no held list: %+v %v, want the process's own", tc, err)
	}
}

func TestWithNoOwnCandidatesAResolvedSlotNeedsNone(t *testing.T) {
	r := routedCandidates{held: map[string]heldRanker{}}
	if _, err := r.RankResolved(heldCtx(t), "ten_alpha", "usr_bravo", intake.AdmittedIntent{}); !errors.Is(err, intake.ErrCandidatesNotNeeded) {
		t.Errorf("err = %v, want ErrCandidatesNotNeeded", err)
	}
	if _, err := r.ScopedCandidates(heldCtx(t), "ten_alpha", "usr_bravo", intake.AdmittedIntent{}); err == nil || errors.Is(err, intake.ErrCandidatesNotNeeded) {
		t.Errorf("err = %v, want a refusal that is not 'not needed'", err)
	}
}
