package standin_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// AMB-03 (AGENT-13): the last four digits of the other party's account, served for a transaction as the load states them. testdata/derive-suffix-golden.json is derive() of a fixture with two payees
// of one name; benchmark/fixtures/test_standin.py fails when derive() no longer gives it. SYNTHETIC.
func TestAMB03TheOtherPartysAccountSuffixIsServedOnlyWhereTheLoadStatesIt(t *testing.T) {
	golden, err := os.ReadFile("testdata/derive-suffix-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t)
	if res := r.load(golden); res.status != 200 {
		t.Fatalf("load: %d %s", res.status, res.body)
	}
	res := do(t, "GET", r.data.URL+"/standin/v1/transactions", runtimeToken, "usr_aa", nil)
	var page struct {
		Items []map[string]any `json:"items"`
	}
	if res.status != 200 || json.Unmarshal([]byte(res.body), &page) != nil || len(page.Items) != 3 {
		t.Fatalf("%d %s", res.status, res.body)
	}
	for _, item := range page.Items {
		want := map[string]any{"TX1": "3334", "TX2": "4594"}[item["transaction_ref"].(string)]
		if got, stated := item["counterparty_account_last4"]; got != want || stated != (want != nil) {
			t.Errorf("%v: %v (stated %v); want %v", item["transaction_ref"], got, stated, want)
		}
	}
	for _, bad := range []string{"334", "33340", "0123456789", "33a4"} {
		if res := r.load([]byte(strings.Replace(string(golden), `"counterparty_account_last4": "3334"`, `"counterparty_account_last4": "`+bad+`"`, 1))); res.status != 400 || strings.Contains(res.body, bad) {
			t.Errorf("%s: %d %s; want a refused load that repeats nothing", bad, res.status, res.body)
		}
	}
}
