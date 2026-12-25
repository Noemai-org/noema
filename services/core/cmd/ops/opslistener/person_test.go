package opslistener_test

// UI-08 slice 2 (REQ-TRU-017, REQ-EXE-008, REQ-SEC-004, REQ-SEC-006; INV-12, INV-16; A2021, A2022, A2023, A2025; SYNTHETIC): a person's own standard sign-in token, bound to one exact action and a one-time
// ID, authorises a stop, a release, a scoped brake or a mode change; the identity is the token's and nothing else; a certificate alone may stop and never release; the read-only preview and facts
// routes write nothing. The verifier and the switch behind the listener are recording fakes: what is under test is who may call what, and with what identity.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	trustop "github.com/Noemai-org/noema/services/core/trust/operator"
)

const oneTime = "ota_AAAAAAAAAAAAAAAAAAAAAA" // SYNTHETIC

type verifyCall struct {
	token, tenant string
	action        operatoraction.Action
}

type fakeActions struct {
	mu     sync.Mutex
	calls  []verifyCall
	err    error
	assure modes.Assurance
}

func (f *fakeActions) VerifyAction(token, tenantID string, a operatoraction.Action) (trustop.Verified, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, verifyCall{token, tenantID, a})
	if f.err != nil {
		return trustop.Verified{}, f.err
	}
	as := f.assure
	if as == "" {
		as = modes.AssuranceStepUp
	}
	return trustop.Verified{Operator: modes.Operator{PrincipalID: "operator:synthetic.alice", TenantID: tenantID, Permissions: []string{a.Permission()}, Assurance: as, TokenID: a.OneTimeID}, ActionHash: a.Hash()}, nil
}

func (f *fakeActions) got() []verifyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]verifyCall(nil), f.calls...)
}

type refusalCall struct {
	tenant, corr string
	caller       controlplane.Caller
	reason       string
}

type fakeRefusals struct {
	mu    sync.Mutex
	calls []refusalCall
}

func (f *fakeRefusals) RecordClearRefused(_ context.Context, tenant, corr string, c controlplane.Caller, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, refusalCall{tenant, corr, c, reason})
	return nil
}

func (f *fakeRefusals) got() []refusalCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]refusalCall(nil), f.calls...)
}

func personHeaders(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}, opsview.ActionIDHeader: {oneTime}}
}

const tok = "aaa.bbb.ccc" // SYNTHETIC: the verifier is a fake

func personCall(t *testing.T) controlplane.Caller {
	t.Helper()
	return controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "synthetic.alice", Person: &controlplane.Person{TokenID: oneTime}}
}

func sameCaller(a, b controlplane.Caller) bool {
	if a.Role != b.Role || a.PrincipalID != b.PrincipalID || (a.Person == nil) != (b.Person == nil) {
		return false
	}
	return a.Person == nil || *a.Person == *b.Person
}

func sameCall(a, b call) bool {
	return a.op == b.op && a.tenant == b.tenant && a.corr == b.corr && sameCaller(a.caller, b.caller)
}

func sameBrake(a, b brakeCall) bool {
	return a.tenant == b.tenant && a.corr == b.corr && a.scope == b.scope && sameCaller(a.caller, b.caller)
}

func TestATokenWithNoOneTimeIDIsNotAPersonsActAndTheCertificateKeepsItsStop(t *testing.T) { // INV-12: a stray header changes nothing
	w := newWorld(t)
	fa := &fakeActions{}
	w.cfg.Actions = fa
	w.start()
	code, _, err := w.doModes(setPath, "", http.Header{"Authorization": {"Bearer " + tok}}, http.MethodPost, true)
	if err != nil || code != http.StatusOK || len(fa.got()) != 0 {
		t.Fatalf("status %d err %v, verifier calls %d", code, err, len(fa.got()))
	}
	if calls := w.sw.got(); len(calls) != 1 || calls[0].caller != (controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: operator}) {
		t.Fatalf("calls %+v: the stop is the certificate's", calls)
	}
}

func TestAPersonStopsTheTenantWithTheirTokenAndTheRecordedIdentityIsTheTokens(t *testing.T) { // A2021, INV-12
	w := newWorld(t)
	fa := &fakeActions{}
	w.cfg.Actions = fa
	w.start()
	code, body, err := w.doModes(setPath, "", personHeaders(tok), http.MethodPost, true)
	if err != nil || code != http.StatusOK || body != `{"kill_switch":true}` {
		t.Fatalf("status %d body %q err %v", code, body, err)
	}
	got := fa.got()
	if len(got) != 1 || got[0].token != tok || got[0].tenant != tenant || got[0].action.Kind != operatoraction.BrakeEngage || got[0].action.OneTimeID != oneTime {
		t.Fatalf("the verifier saw %+v", got)
	}
	if v, _ := got[0].action.Param("scope_kind"); v != "tenant" {
		t.Fatalf("the action's scope is %v", v)
	}
	if calls := w.sw.got(); len(calls) != 1 || !sameCall(calls[0], call{"set", tenant, corrID, personCall(t)}) {
		t.Fatalf("the switch was called with %+v; the person is the token's, not the certificate's (%s)", calls, operator)
	}
}

func TestAStopWithATokenNeverFallsBackToTheCertificate(t *testing.T) { // INV-12: a token that is present and not accepted is a refusal
	for name, c := range map[string]struct {
		actions *fakeActions
		hdr     http.Header
		want    int
	}{
		"no verifier composed":      {nil, personHeaders(tok), http.StatusUnauthorized},
		"token refused":             {&fakeActions{err: trustop.ErrInvalid}, personHeaders(tok), http.StatusUnauthorized},
		"a bad id":                  {&fakeActions{}, http.Header{"Authorization": {"Bearer " + tok}, opsview.ActionIDHeader: {"x y"}}, http.StatusBadRequest},
		"two ids":                   {&fakeActions{}, http.Header{"Authorization": {"Bearer " + tok}, opsview.ActionIDHeader: {oneTime, oneTime}}, http.StatusBadRequest},
		"an id with no token":       {&fakeActions{}, http.Header{opsview.ActionIDHeader: {oneTime}}, http.StatusBadRequest},
		"not a token":               {&fakeActions{}, http.Header{"Authorization": {"Bearer not a token"}, opsview.ActionIDHeader: {oneTime}}, http.StatusUnauthorized},
		"another scheme":            {&fakeActions{}, http.Header{"Authorization": {"Basic " + tok}, opsview.ActionIDHeader: {oneTime}}, http.StatusUnauthorized},
		"token of another action":   {&fakeActions{err: trustop.ErrNotForThisRequest}, personHeaders(tok), http.StatusForbidden},
		"person without permission": {&fakeActions{err: trustop.ErrNotPermitted}, personHeaders(tok), http.StatusForbidden},
	} {
		w := newWorld(t)
		if c.actions != nil {
			w.cfg.Actions = c.actions
		}
		w.start()
		code, _, err := w.doModes(setPath, "", c.hdr, http.MethodPost, true)
		if err != nil || code != c.want {
			t.Errorf("%s: status %d err %v, want %d", name, code, err, c.want)
		}
		if n := len(w.sw.got()); n != 0 {
			t.Errorf("%s: the switch was called %d times", name, n)
		}
	}
}

func TestAPersonReleasesTheTenantOnlyWithAFreshSignInAndTheirOwnToken(t *testing.T) { // A2023, A1905
	w := newWorld(t)
	fa := &fakeActions{}
	rec := &fakeRefusals{}
	w.cfg.Actions, w.cfg.ClearRefusals = fa, rec
	w.start()
	code, body, err := w.doModes(clrPath, "", personHeaders(tok), http.MethodPost, true)
	if err != nil || code != http.StatusOK || body != `{"kill_switch":false}` {
		t.Fatalf("status %d body %q err %v", code, body, err)
	}
	if got := fa.got(); len(got) != 1 || got[0].action.Kind != operatoraction.BrakeClear {
		t.Fatalf("verified %+v", got)
	}
	if calls := w.sw.got(); len(calls) != 1 || !sameCall(calls[0], call{"clear", tenant, corrID, personCall(t)}) {
		t.Fatalf("the switch was called with %+v", calls)
	}
	// a login that is not fresh: refused, recorded, and nothing is called
	w2 := newWorld(t)
	rec2 := &fakeRefusals{}
	w2.cfg.Actions, w2.cfg.ClearRefusals = &fakeActions{assure: modes.AssuranceSession}, rec2
	w2.start()
	code, body, err = w2.doModes(clrPath, "", personHeaders(tok), http.MethodPost, true)
	if err != nil || code != http.StatusForbidden || !strings.Contains(body, "STEP_UP_REQUIRED") || len(w2.sw.got()) != 0 {
		t.Fatalf("a stale login: status %d body %q err %v calls %v", code, body, err, w2.sw.got())
	}
	if got := rec2.got(); len(got) != 1 || got[0].reason != "STEP_UP_REQUIRED" {
		t.Fatalf("the refusal was recorded as %+v", got)
	}
}

func TestAReplayedOneTimeIDIsA409AndNamesNothing(t *testing.T) { // A2021
	w := newWorld(t)
	w.cfg.Actions = &fakeActions{}
	w.sw.err = controlplane.ErrTokenReplayed
	w.start()
	for _, p := range []string{setPath, clrPath} {
		code, body, err := w.doModes(p, "", personHeaders(tok), http.MethodPost, true)
		if err != nil || code != http.StatusConflict || !strings.Contains(body, "TOKEN_REPLAYED") || strings.Contains(body, oneTime) || strings.Contains(body, "alice") {
			t.Fatalf("%s: status %d body %q err %v", p, code, body, err)
		}
	}
}

func TestAScopedBrakeIsEngagedAndReleasedByAPersonWithTheScopeInTheAction(t *testing.T) { // A1959, A2021
	w := newWorld(t)
	fa := &fakeActions{}
	w.cfg.Actions = fa
	w.start()
	base := "/v1/ops/tenants/" + tenant + "/brakes/capability/x.cap.alpha"
	if code, _, err := w.doModes(base+":engage", "", personHeaders(tok), http.MethodPost, true); err != nil || code != http.StatusOK {
		t.Fatalf("engage: %d %v", code, err)
	}
	if code, _, err := w.doModes(base+":clear", "", personHeaders(tok), http.MethodPost, true); err != nil || code != http.StatusOK {
		t.Fatalf("clear: %d %v", code, err)
	}
	got := fa.got()
	if len(got) != 2 || got[0].action.Kind != operatoraction.BrakeEngage || got[1].action.Kind != operatoraction.BrakeClear {
		t.Fatalf("verified %+v", got)
	}
	for _, g := range got {
		if k, _ := g.action.Param("scope_kind"); k != "capability" {
			t.Errorf("scope kind %v", k)
		}
		if k, _ := g.action.Param("scope_key"); k != "x.cap.alpha" {
			t.Errorf("scope key %v", k)
		}
	}
	scope := brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}
	want := brakeCall{tenant, corrID, scope, personCall(t)}
	if e, c := w.br.got(), w.br.gotCleared(); len(e) != 1 || !sameBrake(e[0], want) || len(c) != 1 || !sameBrake(c[0], want) {
		t.Fatalf("engaged %+v cleared %+v", e, c)
	}
}

type fakeVerifiedModes struct {
	fakeModes
	vcalls []vmodeCall
}

type vmodeCall struct {
	op  modes.Operator
	req contracts.ModeChangeRequestV1
}

func (f *fakeVerifiedModes) ChangeVerified(_ context.Context, corr, tenant string, op modes.Operator, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vcalls = append(f.vcalls, vmodeCall{op, req})
	return f.res, f.err
}

const modeBody = `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":3,"read_enabled":true,"write_mode":"SHADOW"}`

func TestAModeChangeWithAnActionIDIsVerifiedAsTheNewFormAndTheLegacyTokenPathIsLeftAlone(t *testing.T) { // A2021, byte-for-byte legacy
	w := newWorld(t)
	fa := &fakeActions{}
	fm := &fakeVerifiedModes{fakeModes: fakeModes{res: opslistener.ModeChange{Version: 4, Change: "LOWER", EffectiveMode: "SHADOW", CappedBy: []string{}}}}
	w.cfg.Actions, w.cfg.Modes = fa, fm
	w.start()
	code, body, err := w.doModes("/v1/ops/tenants/"+tenant+"/modes", modeBody, personHeaders(tok), http.MethodPost, true)
	if err != nil || code != http.StatusOK || !strings.Contains(body, `"version":4`) {
		t.Fatalf("status %d body %q err %v", code, body, err)
	}
	got := fa.got()
	if len(got) != 1 || got[0].action.Kind != operatoraction.ModeChange {
		t.Fatalf("verified %+v", got)
	}
	want := operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, true, "SHADOW", "", "")
	for k, v := range want {
		if g, _ := got[0].action.Param(k); g != v {
			t.Errorf("param %s = %v, want %v", k, g, v)
		}
	}
	if len(fm.vcalls) != 1 || fm.vcalls[0].op.PrincipalID != "operator:synthetic.alice" || fm.vcalls[0].op.TokenID != oneTime || len(fm.fakeModes.got()) != 0 {
		t.Fatalf("changer calls %+v / legacy %+v", fm.vcalls, fm.fakeModes.got())
	}
	// no action id: the legacy path, with the legacy token, exactly as before
	code, _, err = w.doModes("/v1/ops/tenants/"+tenant+"/modes", modeBody, bearer("Bearer aaa.bbb.ccc"), http.MethodPost, true)
	if err != nil || code != http.StatusOK || len(fm.fakeModes.got()) != 1 || len(fa.got()) != 1 {
		t.Fatalf("legacy: %d %v; legacy calls %d, verifier calls %d", code, err, len(fm.fakeModes.got()), len(fa.got()))
	}
	// a person with no permission, a token of another action: the refusal codes of the route
	for err, want := range map[error]string{trustop.ErrNotPermitted: "NOT_PERMITTED", trustop.ErrNotForThisRequest: "TOKEN_NOT_FOR_REQUEST"} {
		fa.err = err
		code, body, _ := w.doModes("/v1/ops/tenants/"+tenant+"/modes", modeBody, personHeaders(tok), http.MethodPost, true)
		if code != http.StatusForbidden || !strings.Contains(body, want) {
			t.Errorf("%v: %d %q", err, code, body)
		}
	}
	fa.err = errors.New("x")
	if code, _, _ := w.doModes("/v1/ops/tenants/"+tenant+"/modes", modeBody, personHeaders(tok), http.MethodPost, true); code != http.StatusUnauthorized {
		t.Errorf("a token the verifier refuses: %d", code)
	}
}

type fakeViews struct {
	mu       sync.Mutex
	previews []contracts.ModeChangeRequestV1
	err      error
}

func (f *fakeViews) Preview(_ context.Context, tenant string, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.previews = append(f.previews, req)
	return opsview.ModePreview{Seen: 3, Before: "SHADOW", BeforeEffective: "SHADOW", Change: "RAISE", After: "ASSISTED", AfterEffective: "SHADOW", CappedBy: []string{"TIER"}, FreshLoginRequired: true}, f.err
}

func (f *fakeViews) Facts(_ context.Context, tenant string) (opsview.FactsAnswer, error) {
	return opsview.FactsAnswer{AsOf: "2026-12-25T10:00:00Z", Capabilities: []opsview.Facts{{CapabilityID: "tst.cap.example_write", Label: "Example write"}}}, f.err
}

func TestThePreviewAndFactsRoutesAreReadOnlyAndNeedTheCertificate(t *testing.T) { // A2025
	w := newWorld(t)
	fv := &fakeViews{}
	w.cfg.Views = fv
	w.start()
	pv := "/v1/ops/tenants/" + tenant + "/modes:preview"
	code, body, err := w.doModes(pv, modeBody, nil, http.MethodPost, true)
	if err != nil || code != http.StatusOK || !strings.Contains(body, `"change":"RAISE"`) || !strings.Contains(body, `"fresh_login_required":true`) {
		t.Fatalf("preview: %d %q %v", code, body, err)
	}
	code, body, err = w.doModes("/v1/ops/tenants/"+tenant+"/capabilities:facts", "", nil, http.MethodPost, true)
	if err != nil || code != http.StatusOK || !strings.Contains(body, `"tst.cap.example_write"`) {
		t.Fatalf("facts: %d %q %v", code, body, err)
	}
	if n := len(w.sw.got()) + len(w.br.got()) + len(w.br.gotCleared()); n != 0 {
		t.Fatalf("a read called a writer %d times", n)
	}
	if c, _, _ := w.doModes(pv, modeBody, nil, http.MethodPost, false); c == http.StatusOK {
		t.Error("a preview without the certificate")
	}
	for name, c := range map[string]struct{ method, body string }{"get": {http.MethodGet, modeBody}, "unknown member": {http.MethodPost, `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":3,"read_enabled":true,"write_mode":"SHADOW","tenant_id":"ten_zz"}`},
		"two values": {http.MethodPost, modeBody + modeBody}, "empty": {http.MethodPost, ""}, "write needs read": {http.MethodPost, `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":0,"read_enabled":false,"write_mode":"ASSISTED"}`}} {
		if c2, _, _ := w.doModes(pv, c.body, nil, c.method, true); c2 == http.StatusOK {
			t.Errorf("%s: accepted", name)
		}
	}
	fv.err = errors.New("pq: password for ten_aa")
	if code, body, _ := w.doModes(pv, modeBody, nil, http.MethodPost, true); code != http.StatusInternalServerError || strings.Contains(body, "password") {
		t.Errorf("a fault: %d %q", code, body)
	}
}

func TestTheViewRoutesAreNotThereWithoutViews(t *testing.T) { // AGENT-16: nothing is guessed
	w := newWorld(t)
	w.start()
	if code, _, _ := w.doModes("/v1/ops/tenants/"+tenant+"/modes:preview", modeBody, nil, http.MethodPost, true); code != http.StatusNotFound {
		t.Errorf("preview with no views: %d", code)
	}
}
