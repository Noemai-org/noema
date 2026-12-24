package caseconnector_test

// EXE-16 (A1860): the parity as a property. Whatever the plan's parameters, the fault and the state of the target, the two paths do the same thing, or the generic one refuses with nothing sent for a
// reason this file names. SYNTHETIC.

import (
	"maps"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// stricter names why the generic path may refuse a write the old one sends, or "" when it may not.
func stricter(req controller.DispatchRequest) string {
	for k, v := range req.Params {
		s, isText := v.(string)
		switch {
		case isText && !utf8.ValidString(s):
			return "not UTF-8"
		case !isText && (k == "priority" || k == "owner_queue"):
			return "an optional value of another type"
		}
	}
	if ref, ok := req.Params["transaction_ref"]; ok && ref != req.TargetRef {
		return "another subject"
	}
	return ""
}

func TestPropertyTheTwoPathsWriteTheSame(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	faults := writeFaults()
	delete(faults, "timeout") // the table test waits for it; here it would only cost time
	names := slices.Sorted(maps.Keys(faults))
	sent := 0
	rapid.Check(t, func(rt *rapid.T) {
		req := requestOf(rapid.SampledFrom(capabilities).Draw(rt, "capability"))
		value := rapid.OneOf(rapid.String().AsAny(), rapid.Int64Range(-2, 5).AsAny(), rapid.Bool().AsAny(), rapid.Just(any(nil)), rapid.SampledFrom([]any{"", "0", "1", "01", "a\xff", subject}).AsAny())
		for _, k := range slices.Sorted(maps.Keys(req.Params)) {
			switch rapid.IntRange(0, 19).Draw(rt, "change "+k) {
			case 0:
				delete(req.Params, k)
			case 1:
				req.Params[k] = value.Draw(rt, k)
			}
		}
		if rapid.IntRange(0, 9).Draw(rt, "extra") == 0 {
			req.Params["another"] = value.Draw(rt, "another")
		}
		if rapid.IntRange(0, 5).Draw(rt, "no version") == 0 {
			req.ExpectedFrom = nil
		}
		s := faults[rapid.SampledFrom(names).Draw(rt, "fault")]
		a, b := dispatch(g, old, req, s), dispatch(g, generic, req, s)
		switch {
		case reflect.DeepEqual(a, b):
			sent += len(b.wire)
		case b.result.Class == controller.TransportDefect && len(b.wire) == 0 && (len(a.wire) == 0 && a.result.Class == controller.TransportDefect || stricter(req) != ""):
			// both refuse for different reasons, or only the generic path does for a named one
		default:
			rt.Fatalf("%s %+v:\n old     %+v\n generic %+v", req.CapabilityID, req.Params, a, b)
		}
	})
	if sent == 0 {
		t.Error("no draw reached the target, so nothing was compared")
	}
}

func TestPropertyTheTwoPathsRevalidateTheSame(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	verdicts := map[string]int{}
	rapid.Check(t, func(rt *rapid.T) {
		capability := rapid.SampledFrom(capabilities).Draw(rt, "capability")
		pick := func(name string, usual any, others ...any) any {
			if rapid.IntRange(0, 7).Draw(rt, name+" is unusual") == 0 {
				return rapid.SampledFrom(others).Draw(rt, name)
			}
			return usual
		}
		foreign := false
		draw := func(name string) map[string]any {
			e := map[string]any{"tenant_id": pick(name+" tenant", tenant, "ten_bb"), "principal_id": pick(name+" principal", principal, "usr_200"),
				"transaction_ref": pick(name+" transaction", subject, "sim.transaction:TX2", "TX1"), "status": pick(name+" status", "OPEN", "ROUTED", "CLOSED")}
			foreign = foreign || name != "case" && (e["tenant_id"] != tenant || e["principal_id"] != principal || e["transaction_ref"] != subject)
			e["epoch"], e["version_token"] = rapid.IntRange(0, 3).Draw(rt, name+" epoch"), rapid.SampledFrom([]string{"v1", "v2"}).Draw(rt, name+" version")
			return aCase(e)
		}
		held := draw("case")
		rows := []any{}
		for range rapid.IntRange(0, 3).Draw(rt, "rows") {
			rows = append(rows, draw("row"))
		}
		complaints := []any{}
		if rapid.Bool().Draw(rt, "a complaint") {
			complaints = append(complaints, aComplaint())
		}
		complete, next := true, ""
		if rapid.IntRange(0, 7).Draw(rt, "incomplete") == 0 {
			complete, next = false, "more"
		}
		s := func(r *http.Request, _ []byte) reply {
			switch r.URL.Path {
			case "/v1/cases":
				return reply{status: 200, body: jsonOf(map[string]any{"items": rows, "complete": complete, "next_cursor": next})}
			case "/v1/complaints":
				return reply{status: 200, body: jsonOf(map[string]any{"items": complaints, "complete": complete, "next_cursor": next})}
			}
			return reply{status: 200, body: jsonOf(held)}
		}
		epoch := rapid.Int64Range(0, 3).Draw(rt, "epoch")
		params, asText := paramsOf(capability), paramsOf(capability)
		if _, ok := params["epoch"]; ok {
			params["epoch"], asText["epoch"] = epoch, jsonOf(epoch)
		}
		a, b := revalidate(g, old, capability, params, s), revalidate(g, generic, capability, asText, s)
		switch {
		case reflect.DeepEqual(a, b) && b.failed:
			verdicts["error"]++
		case reflect.DeepEqual(a, b) && b.passed:
			verdicts["passed"]++
		case reflect.DeepEqual(a, b):
			verdicts["changed"]++
		case b.failed && !b.passed && foreign && capability == bridge.CapCreateEscalationCase && reflect.DeepEqual(a.wire, b.wire):
			verdicts["foreign row"]++
		default:
			rt.Fatalf("%s:\n old     %+v\n generic %+v", capability, a, b)
		}
	})
	for _, v := range []string{"error", "passed", "changed"} /* the foreign row is reached for certain in the table test */ {
		if verdicts[v] == 0 {
			t.Errorf("no draw reached %q: %v", v, verdicts)
		}
	}
}
