package opslistener_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002, REQ-SEC-006; INV-03, INV-12; A866, A948; SYNTHETIC): the scoped brake's engage route. The scope is in the path, there is no body and no reason code, the
// response set is closed and idempotent, and the only scope kinds are CAPABILITY and PRINCIPAL (the tenant stays on kill-switch).
// A1959: the same door clears a scope, with `:clear`, for the same verified operator.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

const (
	principalPath  = "/v1/ops/tenants/" + tenant + "/brakes/principal/usr_p1:engage"
	capabilityPath = "/v1/ops/tenants/" + tenant + "/brakes/capability/x.cap.alpha:engage"
)

func TestAnOperatorEngagesAPrincipalScope(t *testing.T) { // A866, A948
	w := newWorld(t)
	w.start()
	code, body, err := w.do(w.client(w.operator), http.MethodPost, principalPath, "")
	if err != nil || code != http.StatusOK || body != `{"kill_switch":true,"scope":"PRINCIPAL"}` {
		t.Fatalf("status %d body %q err %v", code, body, err)
	}
	want := brakeCall{tenant, corrID, brake.Scope{Kind: brake.Principal, Key: "usr_p1"}, controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: operator}}
	if got := w.br.got(); len(got) != 1 || got[0] != want {
		t.Fatalf("calls = %+v, want %+v", got, want)
	}
}

func TestAnOperatorEngagesACapabilityScope(t *testing.T) { // A866, A948
	w := newWorld(t)
	w.start()
	code, body, err := w.do(w.client(w.operator), http.MethodPost, capabilityPath, "")
	if err != nil || code != http.StatusOK || body != `{"kill_switch":true,"scope":"CAPABILITY"}` {
		t.Fatalf("status %d body %q err %v", code, body, err)
	}
	if got := w.br.got(); len(got) != 1 || got[0].scope != (brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}) {
		t.Fatalf("calls = %+v", got)
	}
}

func TestAnEngageWithABodyOrABadScopeCallsNothing(t *testing.T) { // A866: no body, no reason code; the scope is in the path
	w := newWorld(t)
	w.start()
	base := "/v1/ops/tenants/" + tenant + "/brakes/"
	for name, c := range map[string]struct{ path, body string }{
		"a body":               {principalPath, `{"reason_code":"x"}`},
		"the tenant kind":      {base + "tenant/x:engage", ""},
		"an unknown kind":      {base + "agent/x:engage", ""},
		"a capability bad key": {base + "capability/NOT_A_KEY:engage", ""},
		"another action":       {base + "principal/usr_p1:release", ""},
		"no action":            {base + "principal/usr_p1", ""},
		"a bad tenant":         {"/v1/ops/tenants/bad/brakes/principal/usr_p1:engage", ""},
	} {
		code, _, err := w.do(w.client(w.operator), http.MethodPost, c.path, c.body)
		if err == nil && code/100 == 2 {
			t.Errorf("%s: status %d, want a refusal", name, code)
		}
	}
	if n := len(w.br.got()) + len(w.br.gotCleared()); n != 0 {
		t.Fatalf("%d calls, want none", n)
	}
}

func TestAnOperatorClearsAScopeThroughTheSameDoor(t *testing.T) { // A1959, A866, INV-12: the identity is the certificate's, the scope is the path's
	for path, want := range map[string]brake.Scope{
		"/v1/ops/tenants/" + tenant + "/brakes/principal/usr_p1:clear":       {Kind: brake.Principal, Key: "usr_p1"},
		"/v1/ops/tenants/" + tenant + "/brakes/capability/x.cap.alpha:clear": {Kind: brake.Capability, Key: "x.cap.alpha"},
	} {
		w := newWorld(t)
		w.start()
		code, body, err := w.do(w.client(w.operator), http.MethodPost, path, "")
		if err != nil || code != http.StatusOK || body != `{"kill_switch":false,"scope":"`+string(want.Kind)+`"}` {
			t.Fatalf("%s: status %d body %q err %v", path, code, body, err)
		}
		call := brakeCall{tenant, corrID, want, controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: operator}}
		if got := w.br.gotCleared(); len(got) != 1 || got[0] != call || len(w.br.got()) != 0 {
			t.Fatalf("%s: cleared %+v, engaged %+v; want the one clear %+v", path, got, w.br.got(), call)
		}
	}
}

func TestAClearWithABodyABadScopeOrNoCertificateCallsNothing(t *testing.T) { // A866, INV-12, REQ-SEC-006
	w := newWorld(t)
	w.start()
	base := "/v1/ops/tenants/" + tenant + "/brakes/"
	for name, c := range map[string]struct {
		path, body string
		anonymous  bool
	}{
		"a body that names a person": {base + "principal/usr_p1:clear", `{"principal":"usr_boss"}`, false},
		"the tenant kind":            {base + "tenant/x:clear", "", false},
		"a key that is not one":      {base + "capability/NOT_A_KEY:clear", "", false},
		"both actions":               {base + "principal/usr_p1:engage:clear", "", false},
		"a bad tenant":               {"/v1/ops/tenants/bad/brakes/principal/usr_p1:clear", "", false},
		"no certificate":             {base + "principal/usr_p1:clear", "", true},
	} {
		client := w.client(w.operator)
		if c.anonymous {
			client = w.client()
		}
		if code, _, err := w.do(client, http.MethodPost, c.path, c.body); err == nil && code/100 == 2 {
			t.Errorf("%s: status %d, want a refusal", name, code)
		}
	}
	if n := len(w.br.got()) + len(w.br.gotCleared()); n != 0 {
		t.Fatalf("%d calls, want none", n)
	}
}

func TestAnEngageWithoutACertificateCallsNothing(t *testing.T) { // REQ-SEC-006, INV-12
	w := newWorld(t)
	w.start()
	code, _, err := w.do(w.client(), http.MethodPost, principalPath, "")
	if err == nil && code/100 == 2 {
		t.Fatalf("status %d: served", code)
	}
	if n := len(w.br.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}

func TestTheBrakeRouteItselfRefusesARequestWithNoVerifiedCertificate(t *testing.T) { // REQ-SEC-006, INV-12: the handler checks, whatever the TLS layer did
	w := newWorld(t)
	w.start()
	for _, action := range []string{":engage", ":clear"} {
		r := httptest.NewRequest(http.MethodPost, "/v1/ops/tenants/"+tenant+"/brakes/principal/usr_p1"+action, nil)
		rec := httptest.NewRecorder()
		w.l.Handler().ServeHTTP(rec, r)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", action, rec.Code)
		}
	}
	if n := len(w.br.got()) + len(w.br.gotCleared()); n != 0 {
		t.Fatalf("%d calls, want none", n)
	}
}

func TestAnEngageAnswersFromAClosedSetAndNamesNothing(t *testing.T) { // AGENT-13, A866
	for name, c := range map[string]struct {
		err  error
		code int
		body string
	}{
		"forbidden":  {controlplane.ErrForbidden, http.StatusForbidden, `{"error":"forbidden"}`},
		"caller":     {controlplane.ErrCaller, http.StatusUnauthorized, `{"error":"not_authenticated"}`},
		"some cause": {errors.New("tenant ten_aa db at 10.0.0.1 failed"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		w := newWorld(t)
		w.br.err = c.err
		w.start()
		for _, path := range []string{principalPath, strings.Replace(principalPath, ":engage", ":clear", 1)} {
			code, body, err := w.do(w.client(w.operator), http.MethodPost, path, "")
			if err != nil || code != c.code || body != c.body || strings.Contains(body, "10.0.0.1") {
				t.Errorf("%s, %s: status %d body %q err %v", name, path, code, body, err)
			}
		}
	}
}

func TestTheListenerRefusesToBuildWithoutABrake(t *testing.T) { // AGENT-16: no default
	w := newWorld(t)
	w.cfg.Brakes = nil
	if _, err := opslistener.New(w.cfg); err == nil {
		t.Fatal("built without a brake")
	}
}
