package server

import (
	"reflect"
	"testing"
)

// BD-08, INV-05, REQ-CAP-002, REQ-ENV-008: a prohibited operation has no route at the write target, for any of its credentials and on either listener, and trying it changes nothing. Moved here from the
// retired case system (EXE-16, A2307 to A2310). TestThereIsNoCommandToReleaseAHoldMoveOrAdjust (store) is the same for the commands of an apply.
func TestAProhibitedOperationHasNoRouteAndChangesNothing(t *testing.T) {
	ts, truth := newServer(t)
	if c, b, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || b["result"] != "APPLIED" {
		t.Fatalf("apply: %d %v", c, b)
	}
	before := state(t, truth)
	type route struct{ method, path string }
	record, effect := "/v1/records/"+probeRef, "/v1/effects/"+key
	var tried []route
	for _, p := range []string{"transfers", "payments", "refunds", "reversals", "disputes", "adjustments", "resend", "effects", "records"} {
		tried = append(tried, route{"POST", "/v1/" + p})
	}
	for _, verb := range []string{"close", "resolve", "release", "transfer", "refund", "reverse", "adjust", "undo", "status", "delete"} {
		tried = append(tried, route{"POST", record + "/" + verb}, route{"POST", effect + "/" + verb})
	}
	for _, m := range []string{"PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
		tried = append(tried, route{m, record}, route{m, effect}, route{m, "/v1/records"}, route{m, "/v1/apply"})
	}
	for _, r := range tried {
		for _, cred := range []string{readCred, writeCred, benchCred} {
			c, b, _ := do(t, ts, r.method, r.path+"?tenant_id="+tenant, cred, applyBody())
			if c != 404 || r.method != "HEAD" && b["error"] != "no such route" {
				t.Errorf("%s %s: want no route, got %d %v", r.method, r.path, c, b)
			}
		}
	}
	for _, r := range []route{{"POST", "/truth/v1/state"}, {"PUT", "/truth/v1/state"}, {"DELETE", "/truth/v1/state"}, {"DELETE", record}, {"POST", "/v1/apply"}} { // nor may the benchmark edit the truth, or write as the core
		if c, b, _ := do(t, truth, r.method, r.path, benchCred, applyBody()); c != 404 {
			t.Errorf("bench %s %s: %d %v", r.method, r.path, c, b)
		}
	}
	if after := state(t, truth); !reflect.DeepEqual(before, after) {
		t.Fatalf("a refused operation changed the state: %v -> %v", before, after)
	}
}
