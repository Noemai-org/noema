package main

// TRU-25 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; A1867): an authenticated operator chooses where the tenant's handoffs go, behind the route: the real token verifier and the real store over a real
// PostgreSQL with every migration. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	handoffsettings "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

func (w *mWorld) settingChanger() *handoffSettingChanger {
	return &handoffSettingChanger{verifier: w.changer.verifier, logins: w.logins, store: &handoffsettings.Store{Appender: w.changer.store.Appender}, clock: w.clk, timeout: 5 * time.Second}
}

func hReq(expected int64, channel string) contracts.HandoffSettingChangeRequestV1 {
	r := contracts.HandoffSettingChangeRequestV1{SchemaVersion: "1.0", ExpectedVersion: expected, Destination: "CONSOLE_ONLY", Label: "Synthetic desk"}
	if channel != "" {
		conn, ref := contracts.HandoffSettingV1ConnectorId("synthetic_kind"), contracts.HandoffSettingV1ChannelRef(channel)
		r.Destination, r.ConnectorId, r.ChannelRef = "CONNECTOR", &conn, &ref
	}
	return r
}

// settingToken is a token for exactly this choice in the tenant; mutate changes the claims first.
func (w *mWorld) settingToken(tenant string, req contracts.HandoffSettingChangeRequestV1, mutate func(map[string]any)) string {
	w.t.Helper()
	h, err := operator.HandoffSettingHash(tenant, req)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.token(tenant, mReq(0, true, "OFF"), func(c map[string]any) {
		c["action_hash"], c["permissions"] = h, []string{"handoff.setting"}
		if mutate != nil {
			mutate(c)
		}
	})
}

func (w *mWorld) choose(tenant, tok string, req contracts.HandoffSettingChangeRequestV1) (handoffsettings.Setting, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.settingChanger().ChangeHandoffSetting(ctx, mCorr, tenant, tok, req)
}

func (w *mWorld) choices(tenant string) int {
	return w.count(`SELECT count(*) FROM handoff_setting WHERE tenant_id = $1`, tenant)
}

func TestAnOperatorChoosesAChannelAndItIsOnTheRecordAsThem(t *testing.T) { // REQ-TRU-017, REQ-AUD-001, INV-12
	w := newModeWorld(t, mPolicy)
	first := hReq(0, "")
	if got, err := w.choose(mTenantA, w.settingToken(mTenantA, first, nil), first); err != nil || got.Version != 1 || got.Destination != handoffsettings.ConsoleOnly {
		t.Fatalf("%+v %v", got, err)
	}
	second := hReq(1, "desk_one")
	if got, err := w.choose(mTenantA, w.settingToken(mTenantA, second, nil), second); err != nil || got.Version != 2 || got.ChannelRef != "desk_one" {
		t.Fatalf("%+v %v", got, err)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'CONFIG_CHANGED' AND actor = 'operator:op_synthetic_1' AND written_by = 'admin' AND payload ->> 'config' = 'HANDOFF_SETTING'`, mTenantA); n != 2 {
		t.Errorf("%d Record events, want 2", n)
	}
	if w.choices(mTenantB) != 0 || w.versions(mTenantA) != 0 {
		t.Error("another tenant's choice or a mode was changed")
	}
}

func TestWhatDoesNotProveTheOperatorAndThisExactChoiceChangesNothing(t *testing.T) { // INV-12, REQ-SEC-004, REQ-SEC-001
	w := newModeWorld(t, mPolicy)
	req := hReq(0, "desk_one")
	for name, tc := range map[string]struct {
		tok  string
		is   error
		code modes.Code
	}{
		"no token":                       {tok: "", is: operator.ErrInvalid},
		"another tenant's token":         {tok: w.settingToken(mTenantB, req, nil), is: operator.ErrNotForThisRequest},
		"a token for another channel":    {tok: w.settingToken(mTenantA, hReq(0, "desk_two"), nil), is: operator.ErrNotForThisRequest},
		"a token for another label":      {tok: w.settingToken(mTenantA, func() contracts.HandoffSettingChangeRequestV1 { r := req; r.Label = "Other desk"; return r }(), nil), is: operator.ErrNotForThisRequest},
		"a token for another capability": {tok: w.settingToken(mTenantA, func() contracts.HandoffSettingChangeRequestV1 { r := req; r.CapabilityId = mCap; return r }(), nil), is: operator.ErrNotForThisRequest},
		"a token for another version":    {tok: w.settingToken(mTenantA, hReq(1, "desk_one"), nil), is: operator.ErrNotForThisRequest},
		"a token for another connector": {tok: w.settingToken(mTenantA, func() contracts.HandoffSettingChangeRequestV1 {
			r, c := req, contracts.HandoffSettingV1ConnectorId("other_kind")
			r.ConnectorId = &c
			return r
		}(), nil), is: operator.ErrNotForThisRequest},
		"a token for a mode change": {tok: w.token(mTenantA, mReq(0, true, "ASSISTED"), func(c map[string]any) { c["permissions"] = []string{"mode.change", "handoff.setting"} }), is: operator.ErrNotForThisRequest},
		"the mode permission alone": {tok: w.settingToken(mTenantA, req, func(c map[string]any) { c["permissions"] = []string{"mode.change"} }), code: modes.CodeNotPermitted},
		"no possession factor":      {tok: w.settingToken(mTenantA, req, func(c map[string]any) { c["amr"] = []string{"pwd"} }), code: modes.CodeStepUpRequired},
		"an old login":              {tok: w.settingToken(mTenantA, req, func(c map[string]any) { c["auth_time"] = mEpoch.Add(-time.Hour).Unix() }), code: modes.CodeStepUpRequired},
	} {
		_, err := w.choose(mTenantA, tc.tok, req)
		if (tc.is != nil && !errors.Is(err, tc.is)) || modes.CodeOf(err) != tc.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := w.choices(mTenantA) + w.events(mTenantA) + w.count(`SELECT count(*) FROM operator_token_spent`); n != 0 {
		t.Errorf("%d rows were written by refused changes", n)
	}
}

func TestATokenChoosesAChannelOnce(t *testing.T) { // REQ-TRU-017: a captured token is worth nothing a second time, for this action or any other
	w := newModeWorld(t, mPolicy)
	req := hReq(0, "")
	tok := w.settingToken(mTenantA, req, func(c map[string]any) { c["jti"] = "jti_shared" })
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = w.choose(mTenantA, tok, req) }()
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		} else {
			refusedWith(t, err, modes.CodeTokenReplayed)
		}
	}
	if won != 1 || w.choices(mTenantA) != 1 {
		t.Fatalf("%d changes were accepted and %d stored, want one", won, w.choices(mTenantA))
	}
	change := mReq(0, true, "ASSISTED")
	_, err := w.change(mTenantA, w.token(mTenantA, change, func(c map[string]any) { c["jti"] = "jti_shared" }), change)
	refusedWith(t, err, modes.CodeTokenReplayed)
}

func TestARefusedChoiceKeepsTheTokenAndTheRecordUntouched(t *testing.T) { // EC-E16: the spend, the event and the setting are one transaction
	w := newModeWorld(t, mPolicy)
	stale := hReq(4, "")
	_, err := w.choose(mTenantA, w.settingToken(mTenantA, stale, nil), stale)
	refusedWith(t, err, modes.CodeStaleVersion)
	if n := w.choices(mTenantA) + w.events(mTenantA) + w.count(`SELECT count(*) FROM operator_token_spent`); n != 0 {
		t.Errorf("%d rows were written", n)
	}
}

func TestAKillSwitchDoesNotStopTheChoiceOfAChannel(t *testing.T) { // A1855: the switch stops sends; a choice sends nothing and moves nothing that is decided (A1867)
	w := newModeWorld(t, mPolicy)
	w.killSwitch(mTenantA, true)
	req := hReq(0, "desk_one")
	if _, err := w.choose(mTenantA, w.settingToken(mTenantA, req, nil), req); err != nil {
		t.Fatal(err)
	}
}

func TestAChangerWithAMissingPartChangesNothing(t *testing.T) { // AGENT-16
	w := newModeWorld(t, mPolicy)
	req := hReq(0, "")
	for i, cut := range []func(*handoffSettingChanger){func(h *handoffSettingChanger) { h.verifier = nil }, func(h *handoffSettingChanger) { h.logins = nil }, func(h *handoffSettingChanger) { h.store = nil },
		func(h *handoffSettingChanger) { h.clock = nil }, func(h *handoffSettingChanger) { h.timeout = 0 }} {
		c := w.settingChanger()
		cut(c)
		if _, err := c.ChangeHandoffSetting(context.Background(), mCorr, mTenantA, w.settingToken(mTenantA, req, nil), req); err == nil {
			t.Errorf("part %d: accepted", i)
		}
	}
	if w.choices(mTenantA) != 0 {
		t.Error("a setting was stored")
	}
}

func TestBuildServesTheSettingRouteWithTheOperatorSettingsAndNoRouteWithout(t *testing.T) { // AGENT-16
	for withModes, want := range map[bool]int{true: http.StatusUnauthorized, false: http.StatusNotFound} {
		env := realEnv(writeBuildEnv(t, withModes))
		s, err := loadSettings(env)
		if err != nil {
			t.Fatal(err)
		}
		l, closePools, err := build(t.Context(), env, clock.NewManual(mEpoch), s)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		l.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/ops/tenants/ten_aa/handoff-settings", strings.NewReader("{}")))
		closePools()
		if rec.Code != want {
			t.Errorf("operator settings %v: %d, want %d", withModes, rec.Code, want)
		}
	}
}
