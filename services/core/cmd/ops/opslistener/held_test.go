package opslistener_test

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-SEC-004, REQ-SEC-006; INV-03, INV-07, INV-12; AGENT-16): the route that takes an operator's decision on a held action. It needs the operator client certificate AND the
// operator token of the person, takes a closed body that names neither a tenant nor a person, and answers a closed set. What is behind it is tested in cmd/ops over a real database. SYNTHETIC data.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	opertoken "github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	heldPath    = "/v1/ops/tenants/" + tenant + "/actions/inv_01SYNTHETIC/hold-decision"
	heldVersion = "habcdefghabcdefghabcdefghabcdefghabcdefghabcdefghabcdefghabcdefgh"
	heldBody    = `{"hold_version":"` + heldVersion + `","decision":"REFUSE","reason":"The identity source is back.","observed":null}`
	heldReasonN = 200
)

type fakeDecider struct {
	calls []opslistener.HeldDecision
	toks  []string
	res   opslistener.HeldDecided
	err   error
}

func (f *fakeDecider) Decide(_ context.Context, _, tok string, d opslistener.HeldDecision) (opslistener.HeldDecided, error) {
	f.calls, f.toks = append(f.calls, d), append(f.toks, tok)
	return f.res, f.err
}

func (w *world) startDecider() *fakeDecider {
	w.t.Helper()
	f := &fakeDecider{res: opslistener.HeldDecided{HoldRef: "hld_one", Decision: "REFUSE", EventID: "evt_one", DecidedAt: time.Date(2026, 12, 30, 10, 0, 0, 5000, time.UTC)}}
	w.cfg.Held, w.cfg.HeldReasonMax = f, heldReasonN
	w.start()
	return f
}

func TestAnOperatorDecidesOnAHoldWithTheirToken(t *testing.T) {
	w := newWorld(t)
	f := w.startDecider()
	code, body, err := w.doModes(heldPath, heldBody, bearer("Bearer "+token), http.MethodPost, true)
	want := `{"held":"decided","hold_ref":"hld_one","decision":"REFUSE","event_id":"evt_one","decided_at":"2026-12-30T10:00:00.000005Z","fresh_decision":false}`
	if err != nil || code != http.StatusOK || body != want {
		t.Fatalf("%d %q %v, want %q", code, body, err, want)
	}
	if len(f.calls) != 1 || f.toks[0] != token || f.calls[0] != (opslistener.HeldDecision{Ref: "inv_01SYNTHETIC", Version: heldVersion, Decision: "REFUSE", Reason: "The identity source is back."}) {
		t.Fatalf("calls %+v", f.calls)
	}
}

func TestTheHeldRouteCallsNothingForARequestItRefuses(t *testing.T) {
	big := `{"hold_version":"` + heldVersion + `","decision":"REFUSE","reason":"` + strings.Repeat("a", heldReasonN*6+2048) + `","observed":null}`
	for name, c := range map[string]struct {
		path, body string
		h          http.Header
		method     string
		want       int
	}{
		"no token":                    {heldPath, heldBody, nil, http.MethodPost, http.StatusUnauthorized},
		"not a bearer token":          {heldPath, heldBody, bearer("Basic " + token), http.MethodPost, http.StatusUnauthorized},
		"two tokens":                  {heldPath, heldBody, http.Header{"Authorization": {"Bearer " + token, "Bearer " + token}}, http.MethodPost, http.StatusUnauthorized},
		"no body":                     {heldPath, "", bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a tenant in the body":        {heldPath, `{"hold_version":"` + heldVersion + `","decision":"REFUSE","reason":"x","observed":null,"tenant_id":"ten_other"}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a person in the body":        {heldPath, `{"hold_version":"` + heldVersion + `","decision":"REFUSE","reason":"x","observed":null,"operator":"operator:somebody"}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"an allowed flag":             {heldPath, `{"hold_version":"` + heldVersion + `","decision":"OVERRIDE","reason":"x","observed":null,"allowed":true}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a member missing":            {heldPath, `{"hold_version":"` + heldVersion + `","decision":"REFUSE","reason":"x"}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a decision that is no one":   {heldPath, `{"hold_version":"` + heldVersion + `","decision":"EXECUTE","reason":"x","observed":null}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"words on a re-check":         {heldPath, `{"hold_version":"` + heldVersion + `","decision":"RECHECK","reason":"x","observed":null}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"an outcome with no saying":   {heldPath, `{"hold_version":"` + heldVersion + `","decision":"RECORD_OUTCOME","reason":"x","observed":null}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a verdict as an attestation": {heldPath, `{"hold_version":"` + heldVersion + `","decision":"RECORD_OUTCOME","reason":"x","observed":"VERIFIED"}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a short version":             {heldPath, `{"hold_version":"habc","decision":"REFUSE","reason":"x","observed":null}`, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a second document":           {heldPath, heldBody + heldBody, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a body over the bound":       {heldPath, big, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a malformed tenant":          {"/v1/ops/tenants/nobody/actions/inv_01SYNTHETIC/hold-decision", heldBody, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a malformed reference":       {"/v1/ops/tenants/" + tenant + "/actions/hof_01SYNTHETIC/hold-decision", heldBody, bearer("Bearer " + token), http.MethodPost, http.StatusBadRequest},
		"a read":                      {heldPath, "", bearer("Bearer " + token), http.MethodGet, http.StatusMethodNotAllowed},
	} {
		w := newWorld(t)
		f := w.startDecider()
		if code, body, err := w.doModes(c.path, c.body, c.h, c.method, true); err != nil || code != c.want {
			t.Errorf("%s: %d %q %v, want %d", name, code, body, err, c.want)
		}
		if len(f.calls) != 0 {
			t.Errorf("%s: called %v", name, f.calls)
		}
	}
	w := newWorld(t)
	f := w.startDecider()
	if code, _, err := w.doModes(heldPath, heldBody, bearer("Bearer "+token), http.MethodPost, false); err == nil && code/100 == 2 || len(f.calls) != 0 {
		t.Errorf("no client certificate: %d, calls %v", code, f.calls)
	}
}

func TestAnOverrideAndARecordedOutcomeReachTheDeciderWithWhatTheyCarry(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		want opslistener.HeldDecision
	}{
		"override": {`{"hold_version":"` + heldVersion + `","decision":"OVERRIDE","reason":"Checked.","observed":null}`, opslistener.HeldDecision{Ref: "inv_01SYNTHETIC", Version: heldVersion, Decision: "OVERRIDE", Reason: "Checked."}},
		"re-check": {`{"hold_version":"` + heldVersion + `","decision":"RECHECK","reason":null,"observed":null}`, opslistener.HeldDecision{Ref: "inv_01SYNTHETIC", Version: heldVersion, Decision: "RECHECK"}},
		"outcome":  {`{"hold_version":"` + heldVersion + `","decision":"RECORD_OUTCOME","reason":"I looked.","observed":"HAPPENED"}`, opslistener.HeldDecision{Ref: "inv_01SYNTHETIC", Version: heldVersion, Decision: "RECORD_OUTCOME", Reason: "I looked.", Observed: "HAPPENED"}},
	} {
		w := newWorld(t)
		f := w.startDecider()
		if code, body, err := w.doModes(heldPath, c.body, bearer("Bearer "+token), http.MethodPost, true); err != nil || code != http.StatusOK {
			t.Fatalf("%s: %d %q %v", name, code, body, err)
		}
		if len(f.calls) != 1 || f.calls[0] != c.want {
			t.Errorf("%s: calls %+v, want %+v", name, f.calls, c.want)
		}
	}
}

func TestTheHeldRouteAnswersAClosedSet(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want int
		body string
	}{
		"an unusable token":           {opertoken.ErrInvalid, http.StatusUnauthorized, `{"error":"not_authenticated"}`},
		"a token for another":         {opertoken.ErrNotForThisRequest, http.StatusForbidden, `"code":"TOKEN_NOT_FOR_REQUEST"`},
		"no permission":               {&modes.Refusal{Code: modes.CodeNotPermitted, Reason: "synthetic"}, http.StatusForbidden, `"code":"NOT_PERMITTED"`},
		"a sign-in that is not new":   {&modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "synthetic"}, http.StatusForbidden, `"code":"STEP_UP_REQUIRED"`},
		"a used token":                {&modes.Refusal{Code: modes.CodeTokenReplayed, Reason: "synthetic"}, http.StatusConflict, `"code":"TOKEN_REPLAYED"`},
		"no such hold":                {opslistener.ErrHeldNotFound, http.StatusNotFound, `{"error":"not_found"}`},
		"a stale version":             {held.ErrStale, http.StatusConflict, `"code":"STATE_CHANGED"`},
		"an expired hold":             {held.ErrExpired, http.StatusConflict, `"code":"HOLD_EXPIRED"`},
		"already decided":             {held.ErrDecided, http.StatusConflict, `"code":"ALREADY_DECIDED"`},
		"a decision of another state": {held.ErrNotAllowed, http.StatusConflict, `"code":"NOT_ALLOWED"`},
		"an override not offered":     {held.ErrOverrideNotOffered, http.StatusConflict, `"code":"NOT_ALLOWED"`},
		"the requester":               {held.ErrMakerChecker, http.StatusForbidden, `"code":"NOT_PERMITTED"`},
		"the words":                   {held.ErrReason, http.StatusUnprocessableEntity, `"code":"REASON_REFUSED"`},
		"a refusal of another kind":   {&modes.Refusal{Code: modes.CodeStaleVersion, Reason: "synthetic"}, http.StatusInternalServerError, `{"error":"internal"}`},
		"a fault":                     {errors.New("synthetic detail"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		w := newWorld(t)
		w.startDecider().err = c.err
		code, body, err := w.doModes(heldPath, heldBody, bearer("Bearer "+token), http.MethodPost, true)
		if err != nil || code != c.want || !strings.Contains(body, c.body) || strings.Contains(body, "synthetic detail") {
			t.Errorf("%s: %d %q %v, want %d %s", name, code, body, err, c.want, c.body)
		}
	}
}

func TestTheHeldRouteIsNotThereWithoutADeciderAndTheListenerWillNotStartWithoutTheBound(t *testing.T) { // AGENT-16
	w := newWorld(t)
	w.start()
	if code, _, err := w.doModes(heldPath, heldBody, bearer("Bearer "+token), http.MethodPost, true); err != nil || code != http.StatusNotFound {
		t.Fatalf("status %d err %v", code, err)
	}
	w = newWorld(t)
	w.cfg.Held = &fakeDecider{}
	if _, err := opslistener.New(w.cfg); err == nil || !strings.Contains(err.Error(), "HeldReasonMax") {
		t.Errorf("a decider with no bound for the words started: %v", err)
	}
}
