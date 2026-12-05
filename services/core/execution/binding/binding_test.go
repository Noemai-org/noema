package binding_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
)

// EXE-16 (N4; REQ-EXE-011; INV-14, INV-17, INV-03; SYNTHETIC): binding and revalidation come from the pack's descriptors. The identifiers below are made up for the test; the package knows none.

var descs = []binding.Descriptor{
	{CapabilityID: "x.cap.alpha", Operation: "op_alpha", Params: []string{"p1", "p2"}, Reads: []binding.Read{
		{Fact: "state", Comparison: binding.InSet, Allowed: []string{"OPEN", "ROUTED"}},
		{Fact: "version", Comparison: binding.EqualsGrant},
	}},
	{CapabilityID: "x.cap.beta", Operation: "op_beta", Params: nil},
}

func table(t *testing.T) *binding.Table {
	t.Helper()
	tb, err := binding.New(descs)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestACapabilityResolvesToItsDeclaredOperationWithItsParametersUnchanged(t *testing.T) { // REQ-EXE-011
	op, err := table(t).Resolve("x.cap.alpha", map[string]any{"p1": "a", "p2": int64(2)})
	if err != nil || op.Name != "op_alpha" || !reflect.DeepEqual(op.Params, map[string]any{"p1": "a", "p2": int64(2)}) {
		t.Fatalf("%+v %v", op, err)
	}
}

func TestAnUnmappedCapabilityIsNotDispatched(t *testing.T) { // REQ-EXE-011 failure behaviour
	if _, err := table(t).Resolve("x.cap.gamma", nil); !errors.Is(err, binding.ErrUnmapped) {
		t.Fatalf("%v", err)
	}
}

func TestAParameterOutsideTheInputSchemaIsRefused(t *testing.T) { // REQ-EXE-011
	if _, err := table(t).Resolve("x.cap.alpha", map[string]any{"p1": "a", "zzz": "b"}); !errors.Is(err, binding.ErrUnknownParam) {
		t.Fatalf("%v", err)
	}
	if _, err := table(t).Resolve("x.cap.beta", map[string]any{"p1": "a"}); !errors.Is(err, binding.ErrUnknownParam) {
		t.Fatalf("a capability that declares no parameter accepted one: %v", err)
	}
}

func TestAPackThatIsNotWholeBindsNothing(t *testing.T) { // REQ-EXE-011, INV-17
	for name, ds := range map[string][]binding.Descriptor{
		"no operation":                 {{CapabilityID: "x.cap.alpha"}},
		"no capability":                {{Operation: "op"}},
		"a duplicate":                  {{CapabilityID: "x.cap.alpha", Operation: "a"}, {CapabilityID: "x.cap.alpha", Operation: "b"}},
		"a read with no comparison":    {{CapabilityID: "x.cap.alpha", Operation: "a", Reads: []binding.Read{{Fact: "f"}}}},
		"an InSet read with no values": {{CapabilityID: "x.cap.alpha", Operation: "a", Reads: []binding.Read{{Fact: "f", Comparison: binding.InSet}}}},
	} {
		if _, err := binding.New(ds); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRevalidationJudgesEachDeclaredReadByItsComparison(t *testing.T) { // REQ-EXE-011; INV-17
	cases := []struct {
		name         string
		atGrant, now map[string]string
		wantChanged  []string
	}{
		{"nothing changed", map[string]string{"version": "v1"}, map[string]string{"state": "OPEN", "version": "v1"}, nil},
		{"state left the allowed set", map[string]string{"version": "v1"}, map[string]string{"state": "CLOSED", "version": "v1"}, []string{"state"}},
		{"version moved", map[string]string{"version": "v1"}, map[string]string{"state": "ROUTED", "version": "v2"}, []string{"version"}},
		{"both changed", map[string]string{"version": "v1"}, map[string]string{"state": "CLOSED", "version": "v2"}, []string{"state", "version"}},
		{"a fresh value is missing: a change, never a pass", map[string]string{"version": "v1"}, map[string]string{"state": "OPEN"}, []string{"version"}},
	}
	for _, c := range cases {
		got, err := table(t).Revalidate("x.cap.alpha", c.atGrant, c.now)
		if err != nil || !reflect.DeepEqual(got, c.wantChanged) {
			t.Errorf("%s: got %v %v, want %v", c.name, got, err, c.wantChanged)
		}
	}
}

func TestRevalidatingAnUnmappedCapabilityIsAnErrorNotAPass(t *testing.T) { // REQ-EXE-011, INV-17
	if _, err := table(t).Revalidate("x.cap.gamma", nil, nil); !errors.Is(err, binding.ErrUnmapped) {
		t.Fatalf("%v", err)
	}
}

func TestAMissingFreshValueRefusesEvenWhenTheEmptyStringIsAllowed(t *testing.T) { // REQ-EXE-011, INV-17: a missing read is a change, never a pass
	tb, err := binding.New([]binding.Descriptor{{CapabilityID: "x.cap.delta", Operation: "op_delta", Reads: []binding.Read{
		{Fact: "flag", Comparison: binding.InSet, Allowed: []string{"", "ON"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := tb.Revalidate("x.cap.delta", nil, map[string]string{})
	if err != nil || !reflect.DeepEqual(got, []string{"flag"}) {
		t.Fatalf("got %v %v", got, err)
	}
	if got, _ := tb.Revalidate("x.cap.delta", nil, map[string]string{"flag": ""}); len(got) != 0 {
		t.Fatalf("a present empty value that is allowed was refused: %v", got)
	}
}
