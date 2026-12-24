package binding_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
)

// EXE-16 (N4; REQ-EXE-011; INV-14, INV-17, INV-03; SYNTHETIC): binding and revalidation come from the pack's descriptors. The identifiers below are made up for the test; the package knows none.

var descs = []binding.Descriptor{
	{CapabilityID: "x.cap.alpha", Operation: "op_alpha", ParamMap: map[string]string{"p1": "q1", "p2": "q2"}, Reads: []binding.Read{
		{Fact: "state", Comparison: binding.InSet},
		{Fact: "version", Comparison: binding.EqualsGrant},
	}},
	{CapabilityID: "x.cap.beta", Operation: "op_beta", ParamMap: nil},
}

func table(t *testing.T) *binding.Table {
	t.Helper()
	tb, err := binding.New(descs)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestACapabilityResolvesToItsDeclaredOperationWithItsParametersUnderTheirTargetNames(t *testing.T) { // REQ-EXE-011, A999: the param_map target names are what the connector receives
	op, err := table(t).Resolve("x.cap.alpha", map[string]any{"p1": "a", "p2": int64(2)})
	if err != nil || op.Name != "op_alpha" || !reflect.DeepEqual(op.Params, map[string]any{"q1": "a", "q2": int64(2)}) {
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
		"no operation":              {{CapabilityID: "x.cap.alpha"}},
		"no capability":             {{Operation: "op"}},
		"a duplicate":               {{CapabilityID: "x.cap.alpha", Operation: "a"}, {CapabilityID: "x.cap.alpha", Operation: "b"}},
		"a read with no comparison": {{CapabilityID: "x.cap.alpha", Operation: "a", Reads: []binding.Read{{Fact: "f"}}}},
	} {
		if _, err := binding.New(ds); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRevalidationJudgesEachDeclaredReadAgainstWhatTheGrantBound(t *testing.T) { // REQ-EXE-011; INV-17; A869
	bound := map[string][]string{"state": {"OPEN", "ROUTED"}, "version": {"v1"}}
	cases := []struct {
		name        string
		bound       map[string][]string
		fresh       map[string]string
		wantChanged []string
	}{
		{"nothing changed", bound, map[string]string{"state": "OPEN", "version": "v1"}, nil},
		{"state left the bound set", bound, map[string]string{"state": "CLOSED", "version": "v1"}, []string{"state"}},
		{"version moved", bound, map[string]string{"state": "ROUTED", "version": "v2"}, []string{"version"}},
		{"both changed", bound, map[string]string{"state": "CLOSED", "version": "v2"}, []string{"state", "version"}},
		{"a fresh value is missing: a change, never a pass", bound, map[string]string{"state": "OPEN"}, []string{"version"}},
		{"nothing was bound for a read: a change, never a pass", map[string][]string{"version": {"v1"}}, map[string]string{"state": "OPEN", "version": "v1"}, []string{"state"}},
		{"an EQUALS_GRANT read bound to two values: a change", map[string][]string{"state": {"OPEN"}, "version": {"v1", "v2"}}, map[string]string{"state": "OPEN", "version": "v1"}, []string{"version"}},
	}
	for _, c := range cases {
		got, err := table(t).Revalidate("x.cap.alpha", c.bound, c.fresh)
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

func TestAMissingFreshValueRefusesEvenWhenTheEmptyStringIsBound(t *testing.T) { // REQ-EXE-011, INV-17: a missing read is a change, never a pass
	tb, err := binding.New([]binding.Descriptor{{CapabilityID: "x.cap.delta", Operation: "op_delta", Reads: []binding.Read{{Fact: "flag", Comparison: binding.InSet}}}})
	if err != nil {
		t.Fatal(err)
	}
	bound := map[string][]string{"flag": {"", "ON"}}
	got, err := tb.Revalidate("x.cap.delta", bound, map[string]string{})
	if err != nil || !reflect.DeepEqual(got, []string{"flag"}) {
		t.Fatalf("got %v %v", got, err)
	}
	if got, _ := tb.Revalidate("x.cap.delta", bound, map[string]string{"flag": ""}); len(got) != 0 {
		t.Fatalf("a present empty value that is bound was refused: %v", got)
	}
}

func TestTwoParametersMappedToOneTargetBindNothing(t *testing.T) { // REQ-EXE-011, INV-17 (SR's P2 on #1161): the value the grant's hash covered must be the value sent, so a duplicate target is refused, not resolved by chance
	_, err := binding.New([]binding.Descriptor{{CapabilityID: "x.cap.alpha", Operation: "op_alpha", ParamMap: map[string]string{"p1": "q", "p2": "q", "p3": "r"}}})
	if !errors.Is(err, binding.ErrDuplicateTarget) {
		t.Fatalf("binding.New = %v; want ErrDuplicateTarget", err)
	}
	// a map that sends each parameter to a target of its own is still accepted, and a renamed target may equal another parameter's source name
	if _, err := binding.New([]binding.Descriptor{{CapabilityID: "x.cap.alpha", Operation: "op_alpha", ParamMap: map[string]string{"p1": "p2", "p2": "p1"}}}); err != nil {
		t.Fatalf("a swap of two names was refused: %v", err)
	}
}

// REQ-EXE-003 (EXE-16): the table gives a capability's declared reads in the pack's order, as a copy, and none for a capability it does not hold.
func TestTheTableGivesTheDeclaredReads(t *testing.T) {
	want := []binding.Read{{Fact: "b", Comparison: binding.EqualsGrant}, {Fact: "a", Comparison: binding.InSet}}
	table, err := binding.New([]binding.Descriptor{{CapabilityID: "x.cap.make", Operation: "make", Reads: slices.Clone(want)}})
	if err != nil {
		t.Fatal(err)
	}
	got := table.Reads("x.cap.make")
	if !slices.Equal(got, want) || table.Reads("x.cap.other") != nil {
		t.Fatalf("got %v, want %v", got, want)
	}
	got[0].Fact = "changed by the caller"
	if !slices.Equal(table.Reads("x.cap.make"), want) {
		t.Fatal("a caller can change the table")
	}
}
