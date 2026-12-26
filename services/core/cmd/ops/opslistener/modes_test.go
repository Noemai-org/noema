package opslistener_test

// TRU-22 (REQ-TRU-017, REQ-SEC-001, REQ-SEC-006; INV-12; SoT v1.18 §39, BD-17; docs/design/operator-role.md sections 3, 5 and 7): the mode-change route on the ops listener. It needs the operator client
// certificate of the listener AND the operator token of the person; the tenant is the token's, the person is the token's, and the body is a mode-change-request.v1 that names neither. One authenticated
// operator action, no second approver. What is behind the route (the token verifier and the store) is tested where it lives; here it is a recording fake, because what is under test is who may call it, with
// what, and what the caller is told. All data is SYNTHETIC.

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	opertoken "github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	modesPath = "/v1/ops/tenants/" + tenant + "/modes"
	goodBody  = `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":0,"read_enabled":true,"write_mode":"ASSISTED"}`
	token     = "aaa.bbb.ccc" // SYNTHETIC: the fake does not read it
)

type modeCall struct {
	corr, tenant, token string
	req                 contracts.ModeChangeRequestV1
}

type fakeModes struct {
	mu    sync.Mutex
	calls []modeCall
	res   opslistener.ModeChange
	err   error
}

func (f *fakeModes) Change(_ context.Context, corr, tenant, token string, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, modeCall{corr, tenant, token, req})
	return f.res, f.err
}

func (f *fakeModes) got() []modeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]modeCall(nil), f.calls...)
}

func (w *world) startModes() *fakeModes {
	w.t.Helper()
	f := &fakeModes{res: opslistener.ModeChange{Version: 1, Change: "RAISE", EffectiveMode: "ASSISTED", CappedBy: []string{"TIER"}}}
	w.cfg.Modes = f
	w.start()
	return f
}

func (w *world) doModes(path, body string, headers http.Header, method string, withCert bool) (int, string, error) {
	w.t.Helper()
	req, err := http.NewRequest(method, w.srv.URL+path, strings.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	for k, vs := range headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	c := w.client()
	if withCert {
		c = w.client(w.operator)
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), nil
}

func bearer(v string) http.Header { return http.Header{"Authorization": {v}} }

func TestAnOperatorChangesAModeWithTheirTokenAndTheRouteAnswersWhatHappened(t *testing.T) { // REQ-TRU-017, INV-12
	w := newWorld(t)
	f := w.startModes()
	code, body, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusOK {
		t.Fatalf("status %d body %q err %v", code, body, err)
	}
	if want := `{"mode_change":"applied","version":1,"change":"RAISE","effective_mode":"ASSISTED","capped_by":["TIER"]}`; body != want {
		t.Fatalf("body %q, want %q", body, want)
	}
	got := f.got()
	if len(got) != 1 || got[0].corr != corrID || got[0].tenant != tenant || got[0].token != token || got[0].req.CapabilityId != "tst.cap.example_write" || got[0].req.WriteMode != "ASSISTED" || !got[0].req.ReadEnabled {
		t.Fatalf("calls %+v", got)
	}
}

func TestACapListThatIsEmptyIsAnEmptyListNotNull(t *testing.T) { // the closed answer
	w := newWorld(t)
	f := w.startModes()
	f.res = opslistener.ModeChange{Version: 3, Change: "LOWER", EffectiveMode: "OFF"}
	_, body, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || !strings.Contains(body, `"capped_by":[]`) {
		t.Fatalf("%q %v", body, err)
	}
}

func TestTheRouteIsNotThereWithoutAChanger(t *testing.T) { // AGENT-16: a process with no operator settings serves no route
	w := newWorld(t)
	w.start()
	code, _, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusNotFound {
		t.Fatalf("status %d err %v", code, err)
	}
}

func TestNothingIsCalledWithoutTheOperatorCertificate(t *testing.T) { // REQ-SEC-006, INV-12
	w := newWorld(t)
	f := w.startModes()
	code, _, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, false)
	if err == nil && code/100 == 2 {
		t.Fatalf("status %d: served", code)
	}
	if n := len(f.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}

func TestACertificateThatLivesLongerThanTheListenerAllowsIsNotAnIdentityHere(t *testing.T) { // REQ-SEC-006, INV-12 (A783): there is no revocation, so a long-lived certificate is refused by the route itself
	w := newWorld(t)
	f := w.startModes()
	_, _, long := w.opCA.leaf(t, leafOpts{cn: operator, usages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, notBefore: synthNow.Add(-time.Hour), notAfter: synthNow.Add(w.cfg.MaxCertValidity + time.Hour)})
	req, err := http.NewRequest(http.MethodPost, w.srv.URL+modesPath, strings.NewReader(goodBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := w.client(long).Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			t.Fatalf("status %d", resp.StatusCode)
		}
	}
	if n := len(f.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}

func TestNothingIsCalledWithoutOneWellFormedBearerToken(t *testing.T) { // REQ-TRU-017, INV-12
	w := newWorld(t)
	f := w.startModes()
	for name, h := range map[string]http.Header{
		"no header":       {},
		"basic":           bearer("Basic " + token),
		"lower case":      bearer("bearer " + token),
		"no token":        bearer("Bearer "),
		"no space":        bearer("Bearer" + token),
		"two spaces":      bearer("Bearer  " + token),
		"a space inside":  bearer("Bearer a b"),
		"two headers":     {"Authorization": {"Bearer " + token, "Bearer " + token}},
		"a cookie only":   {"Cookie": {"token=" + token}},
		"a query-style":   {"X-Operator-Token": {token}},
		"a control char":  bearer("Bearer a\tb"),
		"an overlong one": bearer("Bearer " + strings.Repeat("a", 8000)),
	} {
		code, body, err := w.doModes(modesPath, goodBody, h, http.MethodPost, true)
		if err == nil && code != http.StatusUnauthorized && code != http.StatusBadRequest && code != http.StatusRequestHeaderFieldsTooLarge {
			t.Errorf("%s: status %d body %q", name, code, body)
		}
	}
	if n := len(f.got()); n != 0 {
		t.Fatalf("%d calls were made without a good token", n)
	}
}

func TestABodyThatNamesATenantAPersonOrAWaiverIsRefusedAndNothingIsCalled(t *testing.T) { // REQ-TRU-017, INV-12, AGENT-10: the request names none of them
	w := newWorld(t)
	f := w.startModes()
	for name, body := range map[string]string{
		"a tenant":           strings.Replace(goodBody, `"segment"`, `"tenant_id":"ten_bb","segment"`, 1),
		"a principal":        strings.Replace(goodBody, `"segment"`, `"principal_id":"operator:x","segment"`, 1),
		"a changed_by":       strings.Replace(goodBody, `"segment"`, `"changed_by":"operator:x","segment"`, 1),
		"a waiver":           strings.Replace(goodBody, `"segment"`, `"founder_waiver":"DEC-2026-12-22-x","segment"`, 1),
		"an evidence record": strings.Replace(goodBody, `"segment"`, `"evidence":{},"segment"`, 1),
		"an approver":        strings.Replace(goodBody, `"segment"`, `"second_approver":"operator:y","segment"`, 1),
		"a null member":      strings.Replace(goodBody, `"expected_version":0`, `"expected_version":null`, 1),
		"a missing member":   strings.Replace(goodBody, `"expected_version":0,`, ``, 1),
		"an unknown mode":    strings.Replace(goodBody, `"ASSISTED"`, `"AUTONOMOUS"`, 1),
		"write without read": strings.Replace(goodBody, `"read_enabled":true`, `"read_enabled":false`, 1),
		"an array":           `[` + goodBody + `]`,
		"two documents":      goodBody + goodBody,
		"text after":         goodBody + ` x`,
		"empty":              ``,
		"not json":           `{`,
		"too large":          goodBody[:len(goodBody)-1] + `,"padding":"` + strings.Repeat("a", 4096) + `"}`,
	} {
		code, _, err := w.doModes(modesPath, body, bearer("Bearer "+token), http.MethodPost, true)
		if err == nil && code/100 == 2 {
			t.Errorf("%s: served (%d)", name, code)
		}
	}
	if n := len(f.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}

func TestOnlyAPostToATenantOfTheRightFormIsRouted(t *testing.T) {
	w := newWorld(t)
	f := w.startModes()
	for name, c := range map[string]struct{ method, path string }{
		"a get":          {http.MethodGet, modesPath},
		"a put":          {http.MethodPut, modesPath},
		"a delete":       {http.MethodDelete, modesPath},
		"a bad tenant":   {http.MethodPost, "/v1/ops/tenants/bad/modes"},
		"a capability":   {http.MethodPost, modesPath + "/tst.cap.example_write"},
		"a clear action": {http.MethodPost, modesPath + ":clear"},
	} {
		code, _, err := w.doModes(c.path, goodBody, bearer("Bearer "+token), c.method, true)
		if err == nil && code/100 == 2 {
			t.Errorf("%s: served (%d)", name, code)
		}
	}
	if n := len(f.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}

func TestEveryRefusalIsAPlainEnvelopeWithItsCodeAndNamesNothing(t *testing.T) { // REQ-TRU-017, AGENT-13: a clear reason, never a tenant, a person or a value
	for name, c := range map[string]struct {
		err    error
		status int
		body   string
	}{
		"a token the core will not accept": {opertoken.ErrInvalid, http.StatusUnauthorized, `{"error":"not_authenticated"}`},
		"a token for another request":      {opertoken.ErrNotForThisRequest, http.StatusForbidden, `{"error":"refused","code":"TOKEN_NOT_FOR_REQUEST","reason":"the token is for another tenant or another change"}`},
		"no permission":                    {&modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not change a mode"}, http.StatusForbidden, `{"error":"refused","code":"NOT_PERMITTED","reason":"the operator may not change a mode"}`},
		"another tenant's setting":         {&modes.Refusal{Code: modes.CodeCrossTenant, Reason: "the prior setting is not this tenant's"}, http.StatusForbidden, `{"error":"refused","code":"CROSS_TENANT","reason":"the prior setting is not this tenant's"}`},
		"no step up":                       {&modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "raising a mode needs a fresh strong login"}, http.StatusForbidden, `{"error":"refused","code":"STEP_UP_REQUIRED","reason":"raising a mode needs a fresh strong login"}`},
		"a stale version":                  {&modes.Refusal{Code: modes.CodeStaleVersion, Reason: "the setting has changed since you read it: read the current version and decide again"}, http.StatusConflict, `{"error":"refused","code":"STALE_VERSION","reason":"the setting has changed since you read it: read the current version and decide again"}`},
		"the kill switch":                  {&modes.Refusal{Code: modes.CodeKillSwitchOn, Reason: "the tenant's kill switch is on: nothing is raised until a person clears it"}, http.StatusConflict, `{"error":"refused","code":"KILL_SWITCH_ON","reason":"the tenant's kill switch is on: nothing is raised until a person clears it"}`},
		"no evidence for GOVERNED":         {&modes.Refusal{Code: modes.CodeGovernedEvidence, Reason: "GOVERNED on a real tenant needs the committed capability evidence record, and none is committed for this capability"}, http.StatusConflict, `{"error":"refused","code":"GOVERNED_EVIDENCE_REQUIRED","reason":"GOVERNED on a real tenant needs the committed capability evidence record, and none is committed for this capability"}`},
		"a pack with no handoff":           {&modes.Refusal{Code: modes.CodeHandoffUndeclared, Reason: "GOVERNED needs a pack that declares where what it cannot do is handed over"}, http.StatusConflict, `{"error":"refused","code":"HANDOFF_NOT_DECLARED","reason":"GOVERNED needs a pack that declares where what it cannot do is handed over"}`},
		"no chosen destination":            {&modes.Refusal{Code: modes.CodeHandoffDestination, Reason: "GOVERNED needs the tenant's own setting of where its handoffs go: the operator console is one"}, http.StatusConflict, `{"error":"refused","code":"HANDOFF_DESTINATION_REQUIRED","reason":"GOVERNED needs the tenant's own setting of where its handoffs go: the operator console is one"}`},
		"a replayed token":                 {&modes.Refusal{Code: modes.CodeTokenReplayed, Reason: "the operator token has been used already"}, http.StatusConflict, `{"error":"refused","code":"TOKEN_REPLAYED","reason":"the operator token has been used already"}`},
		"nothing changes":                  {&modes.Refusal{Code: modes.CodeUnchanged, Reason: "the request changes nothing"}, http.StatusConflict, `{"error":"refused","code":"UNCHANGED","reason":"the request changes nothing"}`},
		"an invalid config":                {&modes.Refusal{Code: modes.CodeInvalid, Reason: "modes: SHADOW needs reads, because it needs evidence"}, http.StatusUnprocessableEntity, `{"error":"refused","code":"INVALID_CONFIG","reason":"modes: SHADOW needs reads, because it needs evidence"}`},
		"a segment":                        {&modes.Refusal{Code: modes.CodeSegmentUnsupported, Reason: "a setting for a segment is not kept until the segment of an action can be told"}, http.StatusUnprocessableEntity, `{"error":"refused","code":"SEGMENT_UNSUPPORTED","reason":"a setting for a segment is not kept until the segment of an action can be told"}`},
		"a fault":                          {errors.New("tenant ten_aa db at 10.0.0.1 failed with Bearer " + token), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		w := newWorld(t)
		f := w.startModes()
		f.err = c.err
		code, body, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, true)
		if err != nil || code != c.status || body != c.body || strings.Contains(body, "10.0.0.1") || strings.Contains(body, token) {
			t.Errorf("%s: status %d body %q err %v; want %d %q", name, code, body, err, c.status, c.body)
		}
	}
}

func TestTheListenerRefusesACodeItDoesNotKnow(t *testing.T) { // the set of answers is closed: an unknown refusal is an internal fault, never passed through
	w := newWorld(t)
	f := w.startModes()
	f.err = &modes.Refusal{Code: "SOMETHING_NEW", Reason: "a reason with ten_aa in it"}
	code, body, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusInternalServerError || body != `{"error":"internal"}` {
		t.Fatalf("%d %q %v", code, body, err)
	}
}

func TestNoCorrelationIDMeansNoCall(t *testing.T) { // PERD 32.4: no Record trail, no change
	w := newWorld(t)
	w.cfg.CorrelationIDs = func() (string, error) { return "", errors.New("no ids") }
	f := w.startModes()
	code, _, err := w.doModes(modesPath, goodBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusInternalServerError || len(f.got()) != 0 {
		t.Fatalf("%d %v %d", code, err, len(f.got()))
	}
}
