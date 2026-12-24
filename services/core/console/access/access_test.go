package access_test

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001; A1905, A2022): the enterprise's groups map to the console's roles; an unmapped group gets NOTHING; a person who maps to two different roles
// gets nothing (the session carries exactly one role, ruling A1, and the safer reading of two is none). SYNTHETIC group names.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const doc = `{"groups":{"noema-ops":"ops","noema-approvers":"approver","noema-audit":"audit","noema-ops-2":"ops"}}`

func load(t *testing.T, s string) *access.Map {
	t.Helper()
	m, err := access.Load(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAGroupMapsToItsRole(t *testing.T) {
	m := load(t, doc)
	for group, want := range map[string]access.Role{"noema-ops": access.Ops, "noema-approvers": access.Approver, "noema-audit": access.Audit} {
		got, ok := m.Resolve([]string{group})
		if !ok || got != want {
			t.Errorf("%s -> %q %v, want %q", group, got, ok, want)
		}
	}
}

func TestAnUnmappedGroupGetsNothing(t *testing.T) {
	m := load(t, doc)
	for _, groups := range [][]string{nil, {}, {"everyone"}, {"NOEMA-OPS"}, {"noema-ops "}, {" noema-ops"}, {"noema-op"}, {"noema-ops\x00"}, {""}, {"*"}} {
		if r, ok := m.Resolve(groups); ok {
			t.Errorf("groups %q resolved to %q", groups, r)
		}
	}
	// a mapped group among unmapped ones still maps; the unmapped add nothing
	if r, ok := m.Resolve([]string{"everyone", "noema-audit", "staff"}); !ok || r != access.Audit {
		t.Errorf("mixed groups: %q %v", r, ok)
	}
}

func TestTwoDifferentRolesGetNothing(t *testing.T) {
	m := load(t, doc)
	if r, ok := m.Resolve([]string{"noema-ops", "noema-audit"}); ok {
		t.Fatalf("ops and audit together resolved to %q", r)
	}
	if r, ok := m.Resolve([]string{"noema-ops", "noema-ops-2"}); !ok || r != access.Ops {
		t.Fatalf("two groups of the same role: %q %v", r, ok)
	}
}

func TestTheMapFileIsStrict(t *testing.T) {
	for name, s := range map[string]string{
		"empty":                ``,
		"not json":             `x`,
		"no groups":            `{"groups":{}}`,
		"unknown member":       `{"groups":{"a":"ops"},"x":1}`,
		"unknown role":         `{"groups":{"a":"admin"}}`,
		"role of the customer": `{"groups":{"a":"customer"}}`,
		"role in capitals":     `{"groups":{"a":"OPS"}}`,
		"empty group name":     `{"groups":{"":"ops"}}`,
		"group name too long":  `{"groups":{"` + strings.Repeat("g", 1025) + `":"ops"}}`,
		"trailing data":        `{"groups":{"a":"ops"}} {}`,
		"role is a list":       `{"groups":{"a":["ops"]}}`,
		"duplicate group":      `{"groups":{"a":"ops","a":"audit"}}`,
		"too many groups":      manyGroups(10001),
		"a role by number":     `{"groups":{"a":1}}`,
	} {
		if _, err := access.Load(strings.NewReader(s)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func manyGroups(n int) string {
	var b strings.Builder
	b.WriteString(`{"groups":{`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"g` + strings.Repeat("x", 0) + itoa(i) + `":"ops"`)
	}
	b.WriteString(`}}`)
	return b.String()
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var d []byte
	for ; i > 0; i /= 10 {
		d = append([]byte{byte('0' + i%10)}, d...)
	}
	return string(d)
}

// A1905 and design note 7.1: the screens and actions each role has, and no more.
func TestEachRoleHasExactlyItsScreensAndActions(t *testing.T) {
	type S = contracts.ConsoleCommonV1Screen
	type A = contracts.ConsoleCommonV1ActionKind
	want := map[access.Role]struct {
		screens []S
		actions []A
	}{
		access.Ops:      {[]S{"dashboard", "analytics", "capabilities", "handoffs", "cases", "health"}, []A{"mode.change", "brake.engage", "brake.clear", "handoff.open"}},
		access.Approver: {[]S{"approvals", "cases"}, []A{"approval.answer"}},
		access.Audit:    {[]S{"dashboard", "analytics", "capabilities", "approvals", "handoffs", "cases", "health"}, nil},
	}
	for role, w := range want {
		gs, ga := role.Screens(), role.Actions()
		if !sameS(gs, w.screens) {
			t.Errorf("%s screens = %v, want %v", role, gs, w.screens)
		}
		if !sameA(ga, w.actions) {
			t.Errorf("%s actions = %v, want %v", role, ga, w.actions)
		}
	}
	if access.Role("customer").Screens() != nil || access.Role("").Screens() != nil || access.Role("admin").Actions() != nil {
		t.Error("an unknown role has screens or actions")
	}
}

func TestAnAuditorHoldsNoWriteAndAnApproverOnlyAnswers(t *testing.T) {
	if len(access.Audit.Actions()) != 0 {
		t.Error("audit may start a write")
	}
	for _, a := range access.Approver.Actions() {
		if a != "approval.answer" {
			t.Errorf("approver may %s", a)
		}
	}
	for _, a := range access.Ops.Actions() {
		if a == "approval.answer" {
			t.Error("ops may answer an approval: no second approver, and ops is not the approver")
		}
	}
}

func sameS(a, b []contracts.ConsoleCommonV1Screen) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[contracts.ConsoleCommonV1Screen]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, x := range b {
		if !m[x] {
			return false
		}
	}
	return true
}

func sameA(a, b []contracts.ConsoleCommonV1ActionKind) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[contracts.ConsoleCommonV1ActionKind]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, x := range b {
		if !m[x] {
			return false
		}
	}
	return true
}
