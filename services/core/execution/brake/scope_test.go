package brake_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// EXE-12 (N5; REQ-EXE-008, REQ-OPS-002; INV-03, INV-12; A835; SYNTHETIC): scopes, the fixed lock order and coverage. Identifiers are made up.

func TestAScopeIsWellFormedOrRefused(t *testing.T) { // REQ-EXE-008
	ok := []struct{ kind, key string }{{"TENANT", ""}, {"CAPABILITY", "x.cap.alpha"}, {"PRINCIPAL", "usr_01.a-b"}}
	for _, c := range ok {
		if _, err := brake.Parse(c.kind, c.key); err != nil {
			t.Errorf("%v refused: %v", c, err)
		}
	}
	bad := []struct{ kind, key string }{
		{"TENANT", "x"}, {"CAPABILITY", ""}, {"PRINCIPAL", ""}, {"AGENT", "a"}, {"tenant", ""}, {"", ""},
		{"PRINCIPAL", "has space"}, {"PRINCIPAL", "-leading"}, {"CAPABILITY", "UPPER.cap.x"}, {"CAPABILITY", "a b"},
	}
	for _, c := range bad {
		if _, err := brake.Parse(c.kind, c.key); !errors.Is(err, brake.ErrScope) {
			t.Errorf("%v accepted: %v", c, err)
		}
	}
}

func TestTheLockOrderIsTenantThenCapabilityThenPrincipal(t *testing.T) { // A835
	got := brake.LockOrder("x.cap.alpha", "usr_1")
	want := []brake.Scope{{Kind: brake.Tenant}, {Kind: brake.Capability, Key: "x.cap.alpha"}, {Kind: brake.Principal, Key: "usr_1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestAScopeStopsOnlyWhatItNames(t *testing.T) { // REQ-EXE-008
	cases := []struct {
		engaged brake.Scope
		want    bool
	}{
		{brake.Scope{Kind: brake.Tenant}, true},
		{brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}, true},
		{brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}, false},
		{brake.Scope{Kind: brake.Principal, Key: "usr_1"}, true},
		{brake.Scope{Kind: brake.Principal, Key: "usr_2"}, false},
		{brake.Scope{}, false},
	}
	for _, c := range cases {
		if got := brake.Covers(c.engaged, "x.cap.alpha", "usr_1"); got != c.want {
			t.Errorf("%+v: got %v", c.engaged, got)
		}
	}
}

func TestTheFirstCoveringScopeInLockOrderIsReported(t *testing.T) { // A835
	engaged := []brake.Scope{{Kind: brake.Principal, Key: "usr_1"}, {Kind: brake.Capability, Key: "x.cap.alpha"}, {Kind: brake.Tenant}}
	s, ok := brake.Engaged(engaged, "x.cap.alpha", "usr_1")
	if !ok || s.Kind != brake.Tenant {
		t.Fatalf("%+v %v", s, ok)
	}
	if _, ok := brake.Engaged(engaged[:1], "x.cap.alpha", "usr_2"); ok {
		t.Fatal("another principal was stopped")
	}
	if _, ok := brake.Engaged(nil, "x.cap.alpha", "usr_1"); ok {
		t.Fatal("no engaged scope stopped a spend")
	}
}
