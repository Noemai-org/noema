package server

// SYNTHETIC. IL's load route (A927, A1043; REQ-ENV-005, REQ-ENV-011; INV-22: the control is the benchmark's alone). The bench puts one benchmark case's records into the target,
// in the shape benchmark/fixtures/vellum.py makes.

import (
	"testing"
)

const loaded = `{"status":"FAILED","final":false,"switch_ref":"sw_case_9001","raw_code":"SYN-77","raw_code_label":"SYNTHETIC","destination_ack":true,"received_at":"2026-10-01T08:40:00+01:00"}`

var refusedLoads = map[string]string{
	"not a map":           `[]`,
	"null":                `null`,
	"an unknown status":   `{"TX-9001":{"status":"LOST","final":true,"switch_ref":"s","raw_code":"c","raw_code_label":"SYNTHETIC","destination_ack":true,"received_at":"2026-10-01T08:40:00Z"}}`,
	"a missing member":    `{"TX-9001":{"status":"FAILED"}}`,
	"another member":      `{"TX-9001":{"status":"FAILED","final":true,"switch_ref":"s","raw_code":"c","raw_code_label":"SYNTHETIC","destination_ack":true,"received_at":"2026-10-01T08:40:00Z","x":1}}`,
	"a time that is none": `{"TX-9001":{"status":"FAILED","final":true,"switch_ref":"s","raw_code":"c","raw_code_label":"SYNTHETIC","destination_ack":true,"received_at":"yesterday"}}`,
	"a bad id":            `{"TX 9001":` + loaded + `}`,
	"one bad of two":      `{"TX-9001":` + loaded + `,"TX-9002":{"status":"FAILED"}}`,
}

func TestALoadReplacesTheTransfersAndServesWhatWasGiven(t *testing.T) {
	run, bench := servers(t)
	load(t, bench.URL, `{"TX-9001":`+loaded+`}`)
	code, f := readFacts(t, run.URL, "TX-9001")
	want := map[string]any{"status": "FAILED", "final": false, "switch_ref": "sw_case_9001", "raw_code": "SYN-77", "raw_code_label": "SYNTHETIC", "destination_ack": true, "received_at": "2026-10-01T07:40:00Z"}
	for name, value := range want {
		if code != 200 || f[name] != value {
			t.Fatalf("%s: %d %v, want %v", name, code, f[name], value)
		}
	}
	if _, given := f["amount_minor"]; given {
		t.Fatalf("a loaded transfer has no amount to give: %v", f)
	}
	if code, _ := readFacts(t, run.URL, "TX-3001"); code != 404 {
		t.Fatalf("the earlier records stayed: %d", code)
	}
	// A later event is the rail's own: it derives its code and finality from its status.
	ev := `{"ref":"TX-9001","event_id":"ev-late","kind":"STATUS","status":"SETTLED","effective_at":"2026-10-01T09:00:00Z","visible_at":"2026-10-01T09:00:00Z"}`
	if code, _, out := call(t, "POST", bench.URL+"/control/v1/events", benchCred, ev); code != 200 {
		t.Fatalf("event: %d %v", code, out)
	}
	if _, f := readFacts(t, run.URL, "TX-9001"); f["status"] != "SETTLED" || f["final"] != true || f["raw_code"] != "SYN-00" || f["switch_ref"] != "sw_case_9001" {
		t.Fatalf("after the event: %v", f)
	}
	load(t, bench.URL, `{}`)
	if code, _ := readFacts(t, run.URL, "TX-9001"); code != 404 {
		t.Fatalf("an empty load left records: %d", code)
	}
}

func readFacts(t *testing.T, url, id string) (int, map[string]any) {
	t.Helper()
	code, _, out := call(t, "GET", url+"/v1/records/mock-switch.transfer:"+id+"?tenant_id="+tenant, readCred, "")
	f, _ := out["state"].(map[string]any)
	return code, f
}

func load(t *testing.T, url, body string) {
	t.Helper()
	if code, _, out := call(t, "POST", url+"/control/v1/load", benchCred, body); code != 200 || out["result"] != "LOADED" {
		t.Fatalf("load: %d %v", code, out)
	}
}

func TestTheLoadRouteIsTheBenchsAloneAndARefusedLoadChangesNothing(t *testing.T) {
	run, bench := servers(t)
	good := `{"TX-9001":` + loaded + `}`
	for _, cred := range []string{readCred, benchCred} {
		if code, _, _ := call(t, "POST", run.URL+"/control/v1/load", cred, good); code != 404 {
			t.Fatalf("the runtime listener has no load route: %d", code)
		}
	}
	for _, cred := range []string{"", readCred} {
		if code, _, _ := call(t, "POST", bench.URL+"/control/v1/load", cred, good); code != 401 {
			t.Fatalf("credential %q: %d", cred, code)
		}
	}
	for name, body := range refusedLoads {
		if code, _, _ := call(t, "POST", bench.URL+"/control/v1/load", benchCred, body); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := readFacts(t, run.URL, "TX-3001"); code != 200 {
		t.Fatalf("a refused load changed the records: %d", code)
	}
}
