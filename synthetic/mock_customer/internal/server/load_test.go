package server

// SYNTHETIC. IL's load route (A927, A1043; REQ-ENV-005, REQ-ENV-011; INV-22: the control is the benchmark's alone). The bench puts one benchmark case's principals into the target,
// in the shape benchmark/fixtures/vellum.py makes.

import (
	"reflect"
	"testing"
)

const casePrincipal = `{"principal_id":"prn_9001","display_name":"SYNTHETIC Case Principal","roles":["customer"],"account_refs":["acc_prn_9001"],` +
	`"beneficiaries":[{"beneficiary_id":"ben_9001","owner":"prn_9001","name":"SYNTHETIC Payee","aliases":["Payee"],"account_last4":"9001"}]}`

func principalPath(id string) string { return "/v1/principals/" + id + "?tenant_id=" + tenant }

func TestALoadReplacesThePrincipals(t *testing.T) {
	ts, truth := newServer(t)
	if c, body, _ := do(t, truth, "POST", "/control/v1/load", benchCred, `{"prn_9001":`+casePrincipal+`}`); c != 200 || body["result"] != "LOADED" {
		t.Fatalf("load: %d %v", c, body)
	}
	c, body, _ := do(t, ts, "GET", principalPath("prn_9001"), readCred, "")
	p, _ := body["principal"].(map[string]any)
	if c != 200 || p["display_name"] != "SYNTHETIC Case Principal" || !reflect.DeepEqual(p["account_refs"], []any{"acc_prn_9001"}) {
		t.Fatalf("read: %d %v", c, body)
	}
	list, _ := p["beneficiaries"].([]any)
	want := map[string]any{"beneficiary_id": "ben_9001", "name": "SYNTHETIC Payee", "aliases": []any{"Payee"}, "account_last4": "9001"}
	if len(list) != 1 || !reflect.DeepEqual(list[0], want) {
		t.Fatalf("the owner is implied by the route and is not served: %v", list)
	}
	if c, _, _ := do(t, ts, "GET", principalPath("prn_0001"), readCred, ""); c != 404 {
		t.Fatalf("the earlier principals stayed: %d", c)
	}
	if c, body, _ := do(t, truth, "POST", "/control/v1/load", benchCred, `{}`); c != 200 {
		t.Fatalf("empty load: %d %v", c, body)
	}
	if c, _, _ := do(t, ts, "GET", principalPath("prn_9001"), readCred, ""); c != 404 {
		t.Fatalf("an empty load left principals: %d", c)
	}
}

func TestTheLoadRouteIsTheBenchsAloneAndARefusedLoadChangesNothing(t *testing.T) {
	ts, truth := newServer(t)
	good := `{"prn_9001":` + casePrincipal + `}`
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, ts, "POST", "/control/v1/load", cred, good); c != 404 {
			t.Fatalf("the runtime listener has no load route: %d", c)
		}
	}
	for _, cred := range []string{"", readCred, writeCred} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/load", cred, good); c != 401 {
			t.Fatalf("credential %q: %d", cred, c)
		}
	}
	for name, body := range map[string]string{
		"not a map":                   `[]`,
		"null":                        `null`,
		"an id that is not the key":   `{"prn_9002":` + casePrincipal + `}`,
		"a missing member":            `{"prn_9001":{"principal_id":"prn_9001"}}`,
		"another member":              `{"prn_9001":{"principal_id":"prn_9001","display_name":"n","roles":[],"account_refs":[],"beneficiaries":[],"x":1}}`,
		"another owner's beneficiary": `{"prn_9001":{"principal_id":"prn_9001","display_name":"n","roles":[],"account_refs":[],"beneficiaries":[{"beneficiary_id":"ben_1","owner":"prn_0001","name":"n","aliases":[],"account_last4":"0001"}]}}`,
		"a beneficiary member more":   `{"prn_9001":{"principal_id":"prn_9001","display_name":"n","roles":[],"account_refs":[],"beneficiaries":[{"beneficiary_id":"ben_1","name":"n","aliases":[],"account_last4":"0001","bvn":"1"}]}}`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/load", benchCred, body); c != 400 {
			t.Errorf("%s: %d", name, c)
		}
	}
	if c, _, _ := do(t, ts, "GET", principalPath("prn_0001"), readCred, ""); c != 200 {
		t.Fatalf("a refused load changed the principals: %d", c)
	}
}
