package binding_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// EXE-16 (REQ-EXE-011; A869; SYNTHETIC): a binding descriptor is read from capability-descriptor.v3, and nothing is guessed when it is not there.

func v3(ab *contracts.CapabilityDescriptorV3AdapterBinding, reads ...contracts.CapabilityDescriptorV3RevalidationReadsItem) *contracts.CapabilityDescriptorV3 {
	return &contracts.CapabilityDescriptorV3{CapabilityId: "x.cap.alpha", AdapterBinding: ab, RevalidationReads: &reads}
}

func TestADescriptorIsReadFromTheV3AdapterBinding(t *testing.T) {
	d, err := binding.FromDescriptor(v3(
		&contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "x.conn", Command: "op_alpha", ParamMap: map[string]string{"p2": "q2", "p1": "q1"}},
		contracts.CapabilityDescriptorV3RevalidationReadsItem{Name: "state", Comparison: contracts.CapabilityDescriptorV3RevalidationReadsItemComparisonINSET},
		contracts.CapabilityDescriptorV3RevalidationReadsItem{Name: "version", Comparison: contracts.CapabilityDescriptorV3RevalidationReadsItemComparisonEQUALSGRANT},
	))
	want := binding.Descriptor{CapabilityID: "x.cap.alpha", ConnectorRef: "x.conn", Operation: "op_alpha", ParamMap: map[string]string{"p1": "q1", "p2": "q2"},
		Reads: []binding.Read{{Fact: "state", Comparison: binding.InSet}, {Fact: "version", Comparison: binding.EqualsGrant}}}
	if err != nil || !reflect.DeepEqual(d, want) {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestADescriptorWithoutABindingBindsNothing(t *testing.T) { // INV-17, INV-05: a prohibited or unbound capability has no path
	if _, err := binding.FromDescriptor(v3(nil)); err == nil {
		t.Fatal("a descriptor with no adapter_binding was read")
	}
	if _, err := binding.FromDescriptor(nil); err == nil {
		t.Fatal("nil was read")
	}
}

func TestADescriptorWhoseTwoParametersShareATargetBindsNothing(t *testing.T) { // REQ-EXE-011, INV-17 (SR's P2 on #1161)
	_, err := binding.FromDescriptor(v3(&contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "x.conn", Command: "op_alpha", ParamMap: map[string]string{"p1": "q", "p2": "q"}}))
	if !errors.Is(err, binding.ErrDuplicateTarget) {
		t.Fatalf("binding.FromDescriptor = %v; want ErrDuplicateTarget", err)
	}
}
