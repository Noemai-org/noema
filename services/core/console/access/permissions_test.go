package access_test

// UI-08 slice 2 (REQ-SEC-001, REQ-TRU-017; A2022, A1905): the enterprise's groups also map to PERMISSIONS (mode.change, brake.engage, brake.clear, handoff.open), by the same file. A group the file
// does not name gets nothing; a permission is held only by the ops role; and an unknown permission, a repeated one and a permission for a group with no role are refused when the file is read.
// SYNTHETIC group names.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/access"
)

const pdoc = `{"groups":{"noema-ops":"ops","noema-stoppers":"ops","noema-audit":"audit","noema-approvers":"approver"},
 "permissions":{"noema-ops":["mode.change","brake.engage","brake.clear"],"noema-stoppers":["brake.engage"]}}`

func TestAGroupMapsToItsPermissionsAndAnUnmappedGroupToNone(t *testing.T) { // A2022
	m := load(t, pdoc)
	for name, c := range map[string]struct {
		groups []string
		want   string
	}{
		"all":      {[]string{"noema-ops"}, "brake.clear,brake.engage,mode.change"},
		"stop":     {[]string{"noema-stoppers"}, "brake.engage"},
		"both":     {[]string{"noema-stoppers", "noema-ops"}, "brake.clear,brake.engage,mode.change"},
		"audit":    {[]string{"noema-audit"}, ""},
		"unmapped": {[]string{"everyone", "NOEMA-OPS", "noema-ops "}, ""},
		"none":     {nil, ""},
	} {
		if got := strings.Join(m.Permissions(c.groups), ","); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestAFileWithNoPermissionsGivesNoneToAnyone(t *testing.T) { // the safer reading: a console with no map of permissions starts no write
	m := load(t, doc)
	if p := m.Permissions([]string{"noema-ops"}); len(p) != 0 {
		t.Fatalf("%v", p)
	}
}

func TestAPermissionFileThatIsWrongIsRefusedWhenItIsRead(t *testing.T) {
	for name, d := range map[string]string{
		"unknown permission":    `{"groups":{"a":"ops"},"permissions":{"a":["mode.delete"]}}`,
		"approval is not one":   `{"groups":{"a":"ops"},"permissions":{"a":["approval.answer"]}}`,
		"repeated":              `{"groups":{"a":"ops"},"permissions":{"a":["brake.engage","brake.engage"]}}`,
		"no role":               `{"groups":{"a":"ops"},"permissions":{"b":["brake.engage"]}}`,
		"audit holds none":      `{"groups":{"a":"audit"},"permissions":{"a":["brake.engage"]}}`,
		"approver holds none":   `{"groups":{"a":"approver"},"permissions":{"a":["brake.engage"]}}`,
		"empty list":            `{"groups":{"a":"ops"},"permissions":{"a":[]}}`,
		"not a list":            `{"groups":{"a":"ops"},"permissions":{"a":"brake.engage"}}`,
		"a group written twice": `{"groups":{"a":"ops"},"permissions":{"a":["brake.engage"],"a":["brake.clear"]}}`,
		"unknown member":        `{"groups":{"a":"ops"},"permissions":{"a":["brake.engage"]},"roles":{}}`,
		"permissions null":      `{"groups":{"a":"ops"},"permissions":null}`,
	} {
		if _, err := access.Load(strings.NewReader(d)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestARoleHoldsAnActionOnlyWhenItsPersonHoldsThePermission(t *testing.T) { // A2022: the actions the console offers are the permissions the groups map
	m := load(t, pdoc)
	acts := func(groups []string) string {
		role, _ := m.Resolve(groups)
		var out []string
		for _, a := range role.ActionsFor(m.Permissions(groups)) {
			out = append(out, string(a))
		}
		return strings.Join(out, ",")
	}
	if got := acts([]string{"noema-ops"}); got != "mode.change,brake.engage,brake.clear" {
		t.Errorf("ops with all: %q", got)
	}
	if got := acts([]string{"noema-stoppers"}); got != "brake.engage" {
		t.Errorf("ops who may stop: %q", got)
	}
	if got := acts([]string{"noema-approvers"}); got != "approval.answer" {
		t.Errorf("an approver keeps the answer of an approval, which is not a permission of this map: %q", got)
	}
	if got := acts([]string{"noema-audit"}); got != "" {
		t.Errorf("audit: %q", got)
	}
}
