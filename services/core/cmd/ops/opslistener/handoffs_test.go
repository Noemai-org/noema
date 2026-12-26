package opslistener_test

// EXE-18 (REQ-TRU-010, REQ-SEC-004, REQ-SEC-006; INV-12; A1891, A2021): the route that opens a handoff. It needs the operator client certificate AND the operator token of the person, has no body, and answers a
// closed set. What is behind it is tested in cmd/ops over a real database. All data is SYNTHETIC.

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	opertoken "github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	openRef  = "hof_01SYNTHETIC"
	openPath = "/v1/ops/tenants/" + tenant + "/handoffs/" + openRef + "/open"
)

type fakeOpener struct {
	calls [][3]string
	res   opslistener.HandoffOpening
	err   error
}

func (f *fakeOpener) Open(_ context.Context, tenantID, token, ref string) (opslistener.HandoffOpening, error) {
	f.calls = append(f.calls, [3]string{tenantID, token, ref})
	return f.res, f.err
}

func (w *world) startOpener() *fakeOpener {
	w.t.Helper()
	f := &fakeOpener{res: opslistener.HandoffOpening{HandoffRef: openRef, OpenedBy: "operator:op_synthetic_1", OpenedAt: time.Date(2026, 12, 24, 9, 0, 0, 5000, time.UTC), First: true}}
	w.cfg.Handoffs = f
	w.start()
	return f
}

func TestAnOperatorOpensAHandoffWithTheirToken(t *testing.T) {
	w := newWorld(t)
	f := w.startOpener()
	code, body, err := w.doModes(openPath, "", bearer("Bearer "+token), http.MethodPost, true)
	want := `{"handoff":"opened","handoff_ref":"hof_01SYNTHETIC","opened_by":"operator:op_synthetic_1","opened_at":"2026-12-24T09:00:00.000005Z","first":true}`
	if err != nil || code != http.StatusOK || body != want {
		t.Fatalf("%d %q %v, want %q", code, body, err, want)
	}
	if len(f.calls) != 1 || f.calls[0] != [3]string{tenant, token, openRef} {
		t.Fatalf("calls %v", f.calls)
	}
}

func TestTheOpenRouteCallsNothingForARequestItRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		path, body string
		h          http.Header
		method     string
		want       int
	}{
		"no token":              {openPath, "", nil, http.MethodPost, http.StatusUnauthorized},
		"not a bearer token":    {openPath, "", bearer("Basic " + token), http.MethodPost, http.StatusUnauthorized},
		"two tokens":            {openPath, "", http.Header{"Authorization": {"Bearer " + token, "Bearer " + token}}, http.MethodPost, http.StatusUnauthorized},
		"a body":                {openPath, `{"opened_by":"operator:somebody"}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a malformed tenant":    {"/v1/ops/tenants/nobody/handoffs/" + openRef + "/open", "", bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a malformed reference": {"/v1/ops/tenants/" + tenant + "/handoffs/dec_01SYNTHETIC/open", "", bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a read":                {openPath, "", bearer("Bearer " + token), http.MethodGet, http.StatusMethodNotAllowed},
	} {
		w := newWorld(t)
		f := w.startOpener()
		if code, body, err := w.doModes(c.path, c.body, c.h, c.method, true); err != nil || code != c.want {
			t.Errorf("%s: %d %q %v, want %d", name, code, body, err, c.want)
		}
		if len(f.calls) != 0 {
			t.Errorf("%s: called %v", name, f.calls)
		}
	}
	w := newWorld(t)
	f := w.startOpener()
	if code, _, err := w.doModes(openPath, "", bearer("Bearer "+token), http.MethodPost, false); err == nil && code/100 == 2 || len(f.calls) != 0 {
		t.Errorf("no client certificate: %d, calls %v", code, f.calls)
	}
}

// The route checks the certificate itself, whatever the TLS layer did (A783).
func TestTheOpenRouteRefusesACertificateTheListenerDoesNotAccept(t *testing.T) {
	w := newWorld(t)
	f := w.startOpener()
	_, _, long := w.opCA.leaf(t, leafOpts{cn: operator, usages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, notBefore: synthNow.Add(-time.Hour), notAfter: synthNow.Add(w.cfg.MaxCertValidity + time.Hour)})
	req, err := http.NewRequest(http.MethodPost, w.srv.URL+openPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := w.client(long).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || len(f.calls) != 0 {
		t.Errorf("status %d, calls %v", resp.StatusCode, f.calls)
	}
}

// Each refusal has its own answer, a fault never says why, and nothing in the 404 says whether the reference exists elsewhere.
func TestTheOpenRouteAnswersAClosedSet(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want int
		body string
	}{
		"an unusable token":         {opertoken.ErrInvalid, http.StatusUnauthorized, `{"error":"not_authenticated"}`},
		"a token for another":       {opertoken.ErrNotForThisRequest, http.StatusForbidden, `"code":"TOKEN_NOT_FOR_REQUEST"`},
		"no permission":             {&modes.Refusal{Code: modes.CodeNotPermitted, Reason: "synthetic"}, http.StatusForbidden, `"code":"NOT_PERMITTED"`},
		"a used token":              {&modes.Refusal{Code: modes.CodeTokenReplayed, Reason: "synthetic"}, http.StatusConflict, `"code":"TOKEN_REPLAYED"`},
		"no such handoff":           {opslistener.ErrHandoffNotFound, http.StatusNotFound, `{"error":"not_found"}`},
		"a handoff in SHADOW":       {opslistener.ErrHandoffShadow, http.StatusConflict, `"code":"HANDOFF_IN_SHADOW"`},
		"a handoff of no live mode": {opslistener.ErrHandoffMode, http.StatusConflict, `"code":"HANDOFF_NOT_OPENABLE"`},
		"a refusal of another kind": {&modes.Refusal{Code: modes.CodeStaleVersion, Reason: "synthetic"}, http.StatusInternalServerError, `{"error":"internal"}`},
		"a fault":                   {errors.New("synthetic detail"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		w := newWorld(t)
		w.startOpener().err = c.err
		code, body, err := w.doModes(openPath, "", bearer("Bearer "+token), http.MethodPost, true)
		if err != nil || code != c.want || !strings.Contains(body, c.body) || strings.Contains(body, "synthetic detail") {
			t.Errorf("%s: %d %q %v, want %d %s", name, code, body, err, c.want, c.body)
		}
	}
}

func TestTheOpenRouteIsNotThereWithoutAnOpener(t *testing.T) { // AGENT-16
	w := newWorld(t)
	w.start()
	if code, _, err := w.doModes(openPath, "", bearer("Bearer "+token), http.MethodPost, true); err != nil || code != http.StatusNotFound {
		t.Fatalf("status %d err %v", code, err)
	}
}
