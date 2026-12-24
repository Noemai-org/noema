package server

import (
	"strings"
	"testing"
)

// A1340 (SYNTHETIC): the bench loads the records of a case in the seed records' shape, once, on the bench listener only; a record that is not of the shape or that exists refuses the load.
func TestTheBenchLoadsRecordsOfTheSeedShapeOnceAndTheRuntimeCannot(t *testing.T) {
	ts, truth := newServer(t)
	good := `{"LD-One":{"kind":"DEBIT","status":"FAILED","amount_minor":250000,"currency":"ZZZ","corrected_minor":0,"label":"SYNTHETIC failed debit"},` +
		`"LD-Two":{"kind":"CHARGE","matched":false,"delivered":false,"amount_minor":7500,"currency":"ZZZ","label":"SYNTHETIC unmatched charge"}}`
	c, body, _ := do(t, truth, "POST", "/control/v1/load", benchCred, good)
	refs, _ := body["subject_refs"].(map[string]any)
	if c != 200 || body["result"] != "LOADED" || refs["LD-One"] != "fin.transaction:LD-One" {
		t.Fatalf("load: %d %v", c, body)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/records/fin.transaction:LD-One?tenant_id="+tenant, readCred, ""); c != 200 {
		t.Fatalf("the loaded record is served: %d", c)
	}
	if c, _, _ := do(t, truth, "POST", "/control/v1/load", benchCred, good); c != 409 {
		t.Errorf("a record that exists: %d", c)
	}
	for name, bad := range map[string]string{
		"an id outside the form": strings.Replace(good, "LD-One", "ENT-1001", 1),
		"an id of another form":  strings.Replace(good, "LD-One", "XX1001", 1),
		"an unknown member":      `{"LD-Three":{"kind":"DEBIT","status":"FAILED","amount_minor":5,"currency":"ZZZ","corrected_minor":0,"label":"SYNTHETIC x","extra":1}}`,
		"a fraction":             `{"LD-Four":{"kind":"DEBIT","status":"FAILED","amount_minor":2.5,"currency":"ZZZ","corrected_minor":0,"label":"SYNTHETIC x"}}`,
		"a label that is not so": `{"LD-Five":{"kind":"DEBIT","status":"FAILED","amount_minor":5,"currency":"ZZZ","corrected_minor":0,"label":"real"}}`,
		"another kind":           `{"LD-Six":{"kind":"HOLD","amount_minor":5,"currency":"ZZZ","label":"SYNTHETIC x"}}`,
		"one good and one bad":   `{"LD-Seven":{"kind":"DEBIT","status":"FAILED","amount_minor":5,"currency":"ZZZ","corrected_minor":0,"label":"SYNTHETIC x"},"LD-Eight":{"kind":"X"}}`,
		"nothing":                `{}`,
		"not a load":             `[`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/load", benchCred, bad); c != 400 {
			t.Errorf("%s: %d, want 400", name, c)
		}
	}
	if c, _, _ := do(t, ts, "GET", "/v1/records/fin.transaction:LD-Seven?tenant_id="+tenant, readCred, ""); c != 404 {
		t.Errorf("a refused load left a record: %d", c)
	}
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, ts, "POST", "/control/v1/load", cred, good); c != 404 {
			t.Errorf("the runtime listener: %d", c)
		}
	}
	for _, cred := range []string{"", readCred, writeCred} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/load", cred, good); c != 401 {
			t.Errorf("credential %q: %d", cred, c)
		}
	}
}
