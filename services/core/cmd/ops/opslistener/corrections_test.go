package opslistener_test

// REC-07 (REQ-AUD-007, REQ-SEC-001; INV-12, INV-21; A2241, A2301 to A2306; SYNTHETIC): a person corrects a wrong anchor through the listener, with the operator certificate AND a token of their own. The request
// names the wrong anchor and the reason and nothing else: no tenant (the path's and the token's), no person, no role. What is behind the route (the verifier, the Record first, the spend) is tested in cmd/ops.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	opertoken "github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	correctionPath = "/v1/ops/tenants/" + tenant + "/anchor-corrections"
	correctionBody = `{"wrong_key":"anchors/ten_aa/00000000000000000042-SCHEDULED.json","wrong_version_id":"3sL4kTh-Abcd.EfGh","reason":"The head was written for another run by mistake."}`
)

type correctionCall struct {
	tenant, token string
	c             opslistener.AnchorCorrection
}

type fakeCorrector struct {
	calls []correctionCall
	res   opslistener.AnchorCorrectionResult
	err   error
}

func (f *fakeCorrector) Correct(_ context.Context, tenantID, token string, c opslistener.AnchorCorrection) (opslistener.AnchorCorrectionResult, error) {
	f.calls = append(f.calls, correctionCall{tenantID, token, c})
	return f.res, f.err
}

func (w *world) startCorrector(err error) *fakeCorrector {
	w.t.Helper()
	f := &fakeCorrector{err: err, res: opslistener.AnchorCorrectionResult{Key: "anchors/ten_aa/corrections/correction-0123456789abcdef0123456789abcdef.json", VersionID: "v1.x"}}
	w.cfg.AnchorCorrections = f
	w.start()
	return f
}

func TestAPersonCorrectsAnAnchorWithTheirToken(t *testing.T) {
	w := newWorld(t)
	f := w.startCorrector(nil)
	code, body, err := w.doModes(correctionPath, correctionBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusOK || body != `{"correction":"stored","correction_key":"anchors/ten_aa/corrections/correction-0123456789abcdef0123456789abcdef.json","version_id":"v1.x"}` {
		t.Fatalf("%d %q %v", code, body, err)
	}
	want := correctionCall{tenant, token, opslistener.AnchorCorrection{WrongKey: "anchors/ten_aa/00000000000000000042-SCHEDULED.json", WrongVersionID: "3sL4kTh-Abcd.EfGh", Reason: "The head was written for another run by mistake."}}
	if len(f.calls) != 1 || f.calls[0] != want {
		t.Fatalf("calls %+v, want %+v", f.calls, want)
	}
}

// Nothing is called for a request the route refuses, and a token that is present and not accepted never falls back to the certificate.
func TestTheCorrectionRouteCallsNothingForARequestItRefuses(t *testing.T) {
	good := bearer("Bearer " + token)
	for name, c := range map[string]struct {
		body, answer string
		h            http.Header
		want         int
	}{
		"a certificate alone":   {correctionBody, "PERSON_REQUIRED", nil, http.StatusForbidden},
		"not a bearer token":    {correctionBody, "not_authenticated", bearer("Basic " + token), http.StatusUnauthorized},
		"two tokens":            {correctionBody, "not_authenticated", http.Header{"Authorization": {"Bearer " + token, "Bearer " + token}}, http.StatusUnauthorized},
		"an empty token":        {correctionBody, "not_authenticated", bearer("Bearer "), http.StatusUnauthorized},
		"no body":               {"", "bad_request", good, http.StatusBadRequest},
		"a tenant in the body":  {`{"tenant_id":"ten_zz","wrong_key":"k","wrong_version_id":"v","reason":"r"}`, "bad_request", good, http.StatusBadRequest},
		"a person in the body":  {`{"operator":"usr_boss","wrong_key":"k","wrong_version_id":"v","reason":"r"}`, "bad_request", good, http.StatusBadRequest},
		"a missing member":      {`{"wrong_key":"k","wrong_version_id":"v"}`, "bad_request", good, http.StatusBadRequest},
		"an empty member":       {`{"wrong_key":"","wrong_version_id":"v","reason":"r"}`, "bad_request", good, http.StatusBadRequest},
		"a number for a text":   {`{"wrong_key":1,"wrong_version_id":"v","reason":"r"}`, "bad_request", good, http.StatusBadRequest},
		"two documents":         {correctionBody + correctionBody, "bad_request", good, http.StatusBadRequest},
		"not json":              {`wrong_key=k`, "bad_request", good, http.StatusBadRequest},
		"a body over its bound": {`{"wrong_key":"k","wrong_version_id":"v","reason":"` + strings.Repeat("a", 20000) + `"}`, "bad_request", good, http.StatusBadRequest},
	} {
		w := newWorld(t)
		f := w.startCorrector(nil)
		code, body, err := w.doModes(correctionPath, c.body, c.h, http.MethodPost, true)
		if err != nil || code != c.want || !strings.Contains(body, c.answer) || len(f.calls) != 0 {
			t.Errorf("%s: %d %q %v, %d calls; want %d %s and none", name, code, body, err, len(f.calls), c.want, c.answer)
		}
	}
	w := newWorld(t)
	f := w.startCorrector(nil)
	if code, body, err := w.doModes("/v1/ops/tenants/not-a-tenant/anchor-corrections", correctionBody, good, http.MethodPost, true); err != nil || code != http.StatusBadRequest || len(f.calls) != 0 {
		t.Errorf("a path that is not a tenant: %d %q %v, %d calls", code, body, err, len(f.calls))
	}
}

func TestTheCorrectionRouteNeedsTheOperatorCertificate(t *testing.T) { // every route of this listener
	w := newWorld(t)
	f := w.startCorrector(nil)
	code, _, err := w.doModes(correctionPath, correctionBody, bearer("Bearer "+token), http.MethodPost, false)
	if err == nil && code == http.StatusOK || len(f.calls) != 0 {
		t.Fatalf("%d %v, %d calls: a request with no operator certificate was served", code, err, len(f.calls))
	}
}

func TestWithNoOperatorSettingsThereIsNoCorrectionRoute(t *testing.T) { // AGENT-16: nothing is guessed
	w := newWorld(t)
	w.start()
	code, _, err := w.doModes(correctionPath, correctionBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusNotFound {
		t.Fatalf("%d %v, want 404", code, err)
	}
}

func TestACorrectionAnswersFromAClosedSetAndNamesNothing(t *testing.T) { // AGENT-13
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
		"a request not valid":  {opslistener.ErrCorrectionRequest, http.StatusBadRequest, `bad_request`},
		"no such anchor":       {opslistener.ErrCorrectionNoAnchor, http.StatusNotFound, `not_found`},
		"recorded, not stored": {opslistener.ErrCorrectionNotStored, http.StatusBadGateway, `CORRECTION_NOT_STORED`},
		"a refusal not listed": {&modes.Refusal{Code: modes.CodeStaleVersion, Reason: "ten_aa at 10.0.0.1"}, http.StatusInternalServerError, `{"error":"internal"}`},
		"some cause":           {errors.New("ten_aa store at 10.0.0.1 failed"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		w := newWorld(t)
		w.startCorrector(c.err)
		code, body, err := w.doModes(correctionPath, correctionBody, bearer("Bearer "+token), http.MethodPost, true)
		if err != nil || code != c.code || !strings.Contains(body, c.has) || strings.Contains(body, "10.0.0.1") {
			t.Errorf("%s: %d %q %v; want %d %s", name, code, body, err, c.code, c.has)
		}
	}
}
