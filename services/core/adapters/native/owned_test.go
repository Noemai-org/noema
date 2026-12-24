package native_test

// SYNTHETIC. GW1 (A1359; REQ-TRU-002, REQ-TRU-003, REQ-CTX-006; INV-11, INV-12, INV-19): the subjects of a kind that one principal holds, read from the target's own principal route with the
// read credential and no other.

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func ownedConnector(t *testing.T, status int, body string, seen *[]string) func(kind, principal string) ([]string, error) {
	t.Helper()
	c, auth := effectConnector(t, func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, r.URL.Path+"?"+r.URL.RawQuery)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	_ = auth
	return func(kind, principal string) ([]string, error) {
		return c.Owned(context.Background(), effTenant, kind, principal)
	}
}

func TestOwnedGivesTheRefsOfTheKindThePrincipalHoldsAndAsksTheTenantsPrincipalRoute(t *testing.T) { // REQ-CTX-006
	var seen []string
	owned := ownedConnector(t, 200, `{"principal":{"principal_id":"prn_1","account_refs":["S1","S2"],"roles":["x"],"beneficiaries":[]}}`, &seen)
	got, err := owned("x.thing", "prn_1")
	if err != nil || strings.Join(got, ",") != "x.thing:S1,x.thing:S2" {
		t.Fatalf("got %v err %v", got, err)
	}
	if len(seen) != 1 || seen[0] != "/v1/principals/prn_1?tenant_id="+effTenant {
		t.Fatalf("asked %v", seen)
	}
}

func TestOwnedIsEmptyForAnUnknownPrincipalAndAnErrorForAnythingItCannotRead(t *testing.T) { // INV-19
	var seen []string
	if got, err := ownedConnector(t, 404, `{}`, &seen)("x.thing", "prn_1"); err != nil || len(got) != 0 {
		t.Fatalf("an unknown principal holds nothing: %v %v", got, err)
	}
	for name, c := range map[string]struct {
		status int
		body   string
	}{"server error": {500, `{}`}, "not json": {200, `x`}, "a ref that is not text": {200, `{"principal":{"account_refs":[1]}}`}, "a ref with a path": {200, `{"principal":{"account_refs":["a/../b"]}}`}} {
		if got, err := ownedConnector(t, c.status, c.body, &seen)("x.thing", "prn_1"); err == nil {
			t.Fatalf("%s: %v", name, got)
		}
	}
}

func TestOwnedRefusesAKindTheBindingDoesNotHoldAndAnotherTenantAndAPrincipalThatIsNotAnID(t *testing.T) { // INV-11, INV-12
	var seen []string
	owned := ownedConnector(t, 200, `{"principal":{"account_refs":[]}}`, &seen)
	if _, err := owned("x.other", "prn_1"); err == nil {
		t.Fatal("a kind the binding does not hold")
	}
	if _, err := owned("x.thing", "prn_1/../x"); err == nil {
		t.Fatal("a principal that is a path")
	}
	c, _ := effectConnector(t, func(http.ResponseWriter, *http.Request) {})
	if _, err := c.Owned(context.Background(), "ten_other", "x.thing", "prn_1"); err == nil {
		t.Fatal("another tenant")
	}
	if len(seen) != 0 {
		t.Fatalf("asked %v", seen)
	}
}
