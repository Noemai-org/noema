package opslistener_test

// EXE-12 (REQ-EXE-008, REQ-SEC-006; INV-12; A1959, A2165; SYNTHETIC): an authorised operator clears a scope of the brake through the listener, with the operator certificate AND a token of their own. What is
// behind the route is tested in cmd/ops over a real database.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	opertoken "github.com/Noemai-org/noema/services/core/trust/operator"
)

const clearPath = "/v1/ops/tenants/" + tenant + "/brakes/principal/usr_p1:clear"

type clearCall struct {
	tenant, corr, token string
	scope               brake.Scope
}

type fakeClearer struct {
	calls []clearCall
	err   error
}

func (f *fakeClearer) Clear(_ context.Context, tenantID, corr, token string, sc brake.Scope) error {
	f.calls = append(f.calls, clearCall{tenantID, corr, token, sc})
	return f.err
}

func (w *world) startClearer(err error) *fakeClearer {
	w.t.Helper()
	f := &fakeClearer{err: err}
	w.cfg.BrakeClears = f
	w.start()
	return f
}

func TestAnOperatorClearsAScopeWithTheirToken(t *testing.T) {
	w := newWorld(t)
	f := w.startClearer(nil)
	code, body, err := w.doModes(clearPath, "", bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusOK || body != `{"kill_switch":false,"scope":"PRINCIPAL"}` {
		t.Fatalf("%d %q %v", code, body, err)
	}
	if want := (clearCall{tenant, corrID, token, brake.Scope{Kind: brake.Principal, Key: "usr_p1"}}); len(f.calls) != 1 || f.calls[0] != want {
		t.Fatalf("calls %+v, want %+v", f.calls, want)
	}
	if n := len(w.br.got()) + len(w.br.gotCleared()); n != 0 {
		t.Fatalf("%d calls with the certificate's identity, want none", n)
	}
}

func TestAPersonClearsTheTenantsSwitchWithTheirToken(t *testing.T) { // A2268
	w := newWorld(t)
	f := w.startClearer(nil)
	code, body, err := w.doModes(clrPath, "", bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusOK || body != `{"kill_switch":false}` {
		t.Fatalf("%d %q %v", code, body, err)
	}
	if want := (clearCall{tenant, corrID, token, brake.Scope{Kind: brake.Tenant}}); len(f.calls) != 1 || f.calls[0] != want {
		t.Fatalf("calls %+v, want %+v", f.calls, want)
	}
	if n := len(w.sw.got()); n != 0 {
		t.Fatalf("%d calls with the certificate's identity, want none", n)
	}
}

// A token that is present and not accepted never falls back to the certificate, and a certificate alone is still refused where a person could clear.
func TestTheClearRouteCallsNothingForARequestItRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		body, answer string
		h            http.Header
		want         int
	}{
		"a certificate alone": {"", "PERSON_REQUIRED", nil, http.StatusForbidden},
		"not a bearer token":  {"", "not_authenticated", bearer("Basic " + token), http.StatusUnauthorized},
		"two tokens":          {"", "not_authenticated", http.Header{"Authorization": {"Bearer " + token, "Bearer " + token}}, http.StatusUnauthorized},
		"an empty token":      {"", "not_authenticated", bearer("Bearer "), http.StatusUnauthorized},
		"a body":              {`{"principal":"usr_boss"}`, "bad_request", bearer("Bearer " + token), http.StatusBadRequest},
	} {
		for _, path := range []string{clearPath, clrPath} {
			w := newWorld(t)
			f := w.startClearer(nil)
			code, body, err := w.doModes(path, c.body, c.h, http.MethodPost, true)
			if err != nil || code != c.want || !strings.Contains(body, c.answer) || len(f.calls) != 0 || len(w.br.gotCleared())+len(w.sw.got()) != 0 {
				t.Errorf("%s, %s: %d %q %v, %d calls; want %d %s and none", name, path, code, body, err, len(f.calls), c.want, c.answer)
			}
		}
	}
}

func TestWithNoOperatorSettingsATokenClearsNothing(t *testing.T) { // AGENT-16: fail closed
	w := newWorld(t)
	w.start()
	code, body, err := w.doModes(clearPath, "", bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusForbidden || !strings.Contains(body, "PERSON_REQUIRED") {
		t.Fatalf("%d %q %v", code, body, err)
	}
}

func TestAClearAnswersFromAClosedSetAndNamesNothing(t *testing.T) { // AGENT-13
	for name, c := range map[string]struct {
		err  error
		code int
		has  string
	}{
		"an invalid token":     {opertoken.ErrInvalid, http.StatusUnauthorized, `not_authenticated`},
		"another action":       {opertoken.ErrNotForThisRequest, http.StatusForbidden, `TOKEN_NOT_FOR_REQUEST`},
		"no permission":        {&modes.Refusal{Code: modes.CodeNotPermitted, Reason: "r"}, http.StatusForbidden, `NOT_PERMITTED`},
		"an old sign-in":       {&modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "r"}, http.StatusForbidden, `STEP_UP_REQUIRED`},
		"a used token":         {&modes.Refusal{Code: modes.CodeTokenReplayed, Reason: "r"}, http.StatusConflict, `TOKEN_REPLAYED`},
		"a refusal not listed": {&modes.Refusal{Code: modes.CodeStaleVersion, Reason: "ten_aa at 10.0.0.1"}, http.StatusInternalServerError, `{"error":"internal"}`},
		"some cause":           {errors.New("ten_aa db at 10.0.0.1 failed"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		for _, path := range []string{clearPath, clrPath} {
			w := newWorld(t)
			w.startClearer(c.err)
			code, body, err := w.doModes(path, "", bearer("Bearer "+token), http.MethodPost, true)
			if err != nil || code != c.code || !strings.Contains(body, c.has) || strings.Contains(body, "10.0.0.1") {
				t.Errorf("%s, %s: %d %q %v; want %d %s", name, path, code, body, err, c.code, c.has)
			}
		}
	}
}
