package opslistener_test

// TRU-25 (REQ-TRU-017, REQ-SEC-006; INV-12; A1867): the route that chooses where a tenant's handoffs go. It needs the operator client certificate of the listener and the operator token of the person; the body
// names neither a tenant nor a person. What is behind the route is a recording fake here. All data is SYNTHETIC.

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	opertoken "github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	settingPath = "/v1/ops/tenants/" + tenant + "/handoff-settings"
	settingBody = `{"schema_version":"1.0","capability_id":"","expected_version":0,"destination":"CONNECTOR","connector_id":"synthetic_kind","channel_ref":"desk_one","label":"Synthetic desk"}`
)

type fakeSettings struct {
	calls  int
	tenant string
	token  string
	req    contracts.HandoffSettingChangeRequestV1
	err    error
}

func (f *fakeSettings) ChangeHandoffSetting(_ context.Context, _, tenantID, tok string, req contracts.HandoffSettingChangeRequestV1) (settings.Setting, error) {
	f.calls, f.tenant, f.token, f.req = f.calls+1, tenantID, tok, req
	return settings.Setting{Version: 3, Destination: settings.Connector, ConnectorID: "synthetic_kind", ChannelRef: "desk_one", Label: "Synthetic desk"}, f.err
}

func (w *world) startSettings() *fakeSettings {
	w.t.Helper()
	f := &fakeSettings{}
	w.cfg.HandoffSettings = f
	w.start()
	return f
}

func TestAnOperatorChoosesAChannelThroughTheRoute(t *testing.T) {
	w := newWorld(t)
	f := w.startSettings()
	code, body, err := w.doModes(settingPath, settingBody, bearer("Bearer "+token), http.MethodPost, true)
	if err != nil || code != http.StatusOK || body != `{"handoff_setting":"applied","version":3,"destination":"CONNECTOR"}` {
		t.Fatalf("%d %q %v", code, body, err)
	}
	if f.calls != 1 || f.tenant != tenant || f.token != token || f.req.ConnectorId == nil || *f.req.ConnectorId != "synthetic_kind" {
		t.Fatalf("%+v", f)
	}
}

func TestTheSettingRouteCallsNothingForARequestItCannotRead(t *testing.T) {
	w := newWorld(t)
	f := w.startSettings()
	good := bearer("Bearer " + token)
	for name, tc := range map[string]struct {
		path, body string
		head       http.Header
		want       int
	}{
		"no token":           {settingPath, settingBody, nil, http.StatusUnauthorized},
		"a tenant's name":    {strings.Replace(settingPath, tenant, "tenant-one", 1), settingBody, good, http.StatusBadRequest},
		"nothing":            {settingPath, "", good, http.StatusBadRequest},
		"a tenant in it":     {settingPath, strings.Replace(settingBody, `{`, `{"tenant_id":"ten_other",`, 1), good, http.StatusBadRequest},
		"an address":         {settingPath, strings.Replace(settingBody, "desk_one", "https://example.invalid/", 1), good, http.StatusBadRequest},
		"half a destination": {settingPath, strings.Replace(settingBody, `"channel_ref":"desk_one",`, "", 1), good, http.StatusBadRequest},
		"two documents":      {settingPath, settingBody + settingBody, good, http.StatusBadRequest},
		"too much":           {settingPath, settingBody + strings.Repeat(" ", 4096), good, http.StatusBadRequest},
	} {
		if code, _, err := w.doModes(tc.path, tc.body, tc.head, http.MethodPost, true); err != nil || code != tc.want {
			t.Errorf("%s: %d %v, want %d", name, code, err, tc.want)
		}
	}
	if code, _, err := w.doModes(settingPath, settingBody, good, http.MethodPost, false); err == nil && code/100 == 2 {
		t.Errorf("no certificate: %d", code)
	}
	if f.calls != 0 {
		t.Errorf("%d calls", f.calls)
	}
}

func TestTheSettingRouteAnswersWhyAndNamesNothingItWasNotTold(t *testing.T) { // AGENT-13
	w := newWorld(t)
	f := w.startSettings()
	for _, tc := range []struct {
		err  error
		code int
		has  string
	}{
		{opertoken.ErrInvalid, http.StatusUnauthorized, "not_authenticated"},
		{opertoken.ErrNotForThisRequest, http.StatusForbidden, "TOKEN_NOT_FOR_REQUEST"},
		{&modes.Refusal{Code: modes.CodeStaleVersion}, http.StatusConflict, "STALE_VERSION"},
		{&modes.Refusal{Code: modes.CodeStepUpRequired}, http.StatusForbidden, "STEP_UP_REQUIRED"},
		{&modes.Refusal{Code: "SOMETHING_NEW", Reason: "SECRET-REASON"}, http.StatusInternalServerError, "internal"},
		{errors.New("SECRET-REASON"), http.StatusInternalServerError, "internal"},
	} {
		f.err = tc.err
		code, body, err := w.doModes(settingPath, settingBody, bearer("Bearer "+token), http.MethodPost, true)
		if err != nil || code != tc.code || !strings.Contains(body, tc.has) || strings.Contains(body, "SECRET") || strings.Contains(body, "desk_one") {
			t.Errorf("%v: %d %q %v", tc.err, code, body, err)
		}
	}
}

func TestThereIsNoSettingRouteWithoutAChanger(t *testing.T) { // AGENT-16
	w := newWorld(t)
	w.start()
	if code, _, err := w.doModes(settingPath, settingBody, bearer("Bearer "+token), http.MethodPost, true); err != nil || code != http.StatusNotFound {
		t.Fatalf("%d %v", code, err)
	}
}

// The handler asks for the verified certificate itself, whatever the handshake let through.
func TestTheSettingRouteAsksForTheCertificateItself(t *testing.T) { // REQ-SEC-006, INV-12
	w := newWorld(t)
	f := &fakeSettings{}
	w.cfg.HandoffSettings = f
	l, err := opslistener.New(w.cfg)
	if err != nil {
		t.Fatal(err)
	}
	for name, st := range map[string]*tls.ConnectionState{"no TLS": nil, "TLS with no verified certificate": {}} {
		req := httptest.NewRequest(http.MethodPost, settingPath, strings.NewReader(settingBody))
		req.Header, req.TLS = bearer("Bearer "+token), st
		rec := httptest.NewRecorder()
		l.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || f.calls != 0 {
			t.Errorf("%s: %d and %d calls", name, rec.Code, f.calls)
		}
	}
}
