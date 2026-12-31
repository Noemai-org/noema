package web_test

import (
	"testing"
)

// A2307, A2308 (UI-08): the console's own unit is the action. The list is /console/v1/actions and one action is
// /console/v1/actions/{ref}; the old /console/v1/cases routes are not there. All values are SYNTHETIC.
func TestTheActionsRoutesAreServedAndTheCasesRoutesAreNot(t *testing.T) {
	r := acRig(t, &fakeAC{})
	b := r.browser()
	b.signIn("ops-person")
	if res := b.get("/console/v1/actions"); res.StatusCode != 200 {
		t.Fatalf("/console/v1/actions: %d %s", res.StatusCode, res.Body)
	}
	if res := b.get("/console/v1/actions/inv_zz9"); res.StatusCode != 404 {
		t.Fatalf("an unknown action must be 404: %d", res.StatusCode)
	}
	for _, p := range []string{"/console/v1/cases", "/console/v1/cases/inv_zz9"} {
		if res := b.get(p); res.StatusCode != 404 {
			t.Fatalf("%s must not be a route: %d", p, res.StatusCode)
		}
	}
}
