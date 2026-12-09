package opslistener_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002, REQ-SEC-006; INV-03, INV-12; A866, A948; SYNTHETIC): the scoped brake's engage route. The scope is in the path, there is no body and no reason code, the
// response set is closed and idempotent, and the only scope kinds are CAPABILITY and PRINCIPAL (the tenant stays on kill-switch). Nothing here clears a scope.

import (
	"errors"
	"net/http"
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
		"a clear":              {base + "principal/usr_p1:clear", ""},
		"no action":            {base + "principal/usr_p1", ""},
		"a bad tenant":         {"/v1/ops/tenants/bad/brakes/principal/usr_p1:engage", ""},
	} {
		code, _, err := w.do(w.client(w.operator), http.MethodPost, c.path, c.body)
		if err == nil && code/100 == 2 {
			t.Errorf("%s: status %d, want a refusal", name, code)
		}
	}
	if n := len(w.br.got()); n != 0 {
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
		code, body, err := w.do(w.client(w.operator), http.MethodPost, principalPath, "")
		if err != nil || code != c.code || body != c.body || strings.Contains(body, "10.0.0.1") {
			t.Errorf("%s: status %d body %q err %v", name, code, body, err)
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
