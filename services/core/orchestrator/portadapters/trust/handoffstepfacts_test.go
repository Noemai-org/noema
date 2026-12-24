package trustport

// EXE-18 (REQ-TRU-010, REQ-RES-002; INV-17, INV-19, INV-20; A1853, A1855): a handoff is needed exactly when the target's facts are missing, disagree or are frozen, so the grant of its delivery is not tied
// to them. Every other step is, as before. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	hsfDelivery = "zz.cap.deliver_synthetic"
	hsfOther    = "zz.cap.other_synthetic"
)

type hsfInner struct {
	err   error
	facts RecordStepFacts
	asked []string
}

func (i *hsfInner) StepFacts(_ context.Context, _ SealedSnapshot, st intake.RecordStep) (RecordStepFacts, error) {
	i.asked = append(i.asked, st.CapabilityID)
	return i.facts, i.err
}

func hsfDelivers(tenant, capability string) (bool, error) {
	return tenant == recTenant && capability == hsfDelivery, nil
}

func hsfStep(capability, target string) intake.RecordStep {
	return intake.RecordStep{CapabilityID: capability, TargetRef: target}
}

func TestADeliveryIsGrantedWhenItsTargetHasNoUsableFacts(t *testing.T) {
	for name, cause := range map[string]error{"no usable version": ErrStepVersion, "frozen or insufficient evidence": ErrStepPermission} {
		inner := &hsfInner{err: cause}
		got, err := HandoffStepFacts{Inner: inner, Delivers: hsfDelivers}.StepFacts(context.Background(), SealedSnapshot{TenantID: recTenant}, hsfStep(hsfDelivery, recTarget))
		if err != nil {
			t.Fatalf("%s: %v; want the facts of a delivery", name, err)
		}
		if len(got.TargetVersions) != 0 || got.Slot != nil {
			t.Errorf("%s: %+v; want no version of the target: the delivery does not write to it", name, got)
		}
		if !got.Permission.Valid() || got.Permission.Capability() != hsfDelivery || got.Permission.Target() != recTarget {
			t.Errorf("%s: permission %+v; want one for this delivery and this target alone", name, got.Permission)
		}
	}
}

func TestEveryOtherStepKeepsTheFactsAndTheRefusalsOfItsTarget(t *testing.T) {
	perm, err := reconcile.NewFreezeGate(nil).PermitTarget(false, hsfOther, recTarget)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, tenant, capability string }{
		{"another capability", recTenant, hsfOther},
		{"a delivery of another tenant's pack", "ten_other", hsfDelivery},
	} {
		for _, cause := range []error{ErrStepVersion, ErrStepPermission, nil} {
			inner := &hsfInner{err: cause}
			if cause == nil {
				inner.facts = RecordStepFacts{Permission: perm}
			}
			got, err := HandoffStepFacts{Inner: inner, Delivers: hsfDelivers}.StepFacts(context.Background(), SealedSnapshot{TenantID: tc.tenant}, hsfStep(tc.capability, recTarget))
			if !errors.Is(err, cause) || got.Permission != inner.facts.Permission || len(inner.asked) != 1 {
				t.Errorf("%s, %v: %+v, %v, asked %v; want the inner source's own answer", tc.name, cause, got, err, inner.asked)
			}
		}
	}
}

func TestADeliveryThatCannotBeJudgedGetsNoFacts(t *testing.T) {
	broken := errors.New("SYNTHETIC")
	for name, tc := range map[string]struct {
		src    HandoffStepFacts
		tenant string
		target string
		want   error
	}{
		"the pack cannot answer":        {HandoffStepFacts{Inner: &hsfInner{}, Delivers: func(string, string) (bool, error) { return true, broken }}, recTenant, recTarget, ErrStepPermission},
		"no answer is wired":            {HandoffStepFacts{Inner: &hsfInner{}}, recTenant, recTarget, ErrConfig},
		"no inner source":               {HandoffStepFacts{Delivers: hsfDelivers}, recTenant, recTarget, ErrConfig},
		"no target":                     {HandoffStepFacts{Inner: &hsfInner{}, Delivers: hsfDelivers}, recTenant, "", ErrStepTargetRef},
		"a target that is no reference": {HandoffStepFacts{Inner: &hsfInner{}, Delivers: hsfDelivers}, recTenant, "TX 1", ErrStepTargetRef},
		"no tenant":                     {HandoffStepFacts{Inner: &hsfInner{}, Delivers: func(string, string) (bool, error) { return true, nil }}, "", recTarget, ErrStepTargetRef},
	} {
		got, err := tc.src.StepFacts(context.Background(), SealedSnapshot{TenantID: tc.tenant}, hsfStep(hsfDelivery, tc.target))
		if !errors.Is(err, tc.want) || got.Permission.Valid() {
			t.Errorf("%s: %+v, %v; want no facts and %v", name, got, err, tc.want)
		}
	}
}
