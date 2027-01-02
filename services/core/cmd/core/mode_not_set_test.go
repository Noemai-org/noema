package main

// A2285 (REQ-TRU-017; SoT v1.18 §39 "Fail closed"; AGENT-16; SYNTHETIC): the composed Trust always asks whether a capability of the plan has a mode setting, over the tenants' own Trust logins.

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
)

func TestA2285TheComposedTrustAsksForTheModeSetting(t *testing.T) {
	p, closer, err := buildT(t, trustEnv(t), emptyRecord{}, fullAdapters(), &loaded{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	s, ok := p.Service.Modes.(*modegate.Settings)
	if !ok || s == nil {
		t.Fatalf("Modes is %T: a capability with no mode setting would be refused with a log line alone", p.Service.Modes)
	}
	if _, err := s.HasMode(t.Context(), "ten_none", "tst.cap.example_write"); err == nil {
		t.Error("a tenant with no login was answered")
	}
}

// enabled puts the composed question over the rig's real logins, and sets the capability's mode when mode is not empty, as the enterprise's administrator does.
func (w *us18World) enabled(mode string) {
	w.t.Helper()
	s, err := modegate.NewSettings(map[string]*pgxpool.Pool{confTenant: w.trust}, 10*time.Second)
	if err != nil {
		w.t.Fatal(err)
	}
	w.svc.Modes = s
	if mode == "" {
		return
	}
	adm := testpg.EmitterLogin(w.t, w.admin, w.admin.Config().ConnString(), confTenant, "admin")
	if _, err := adm.Exec(deadline(w.t), `SELECT capability_mode_apply_t($1, '', 0, true, $2, NULL, NULL, 'operator:op_synthetic_1', now())`, us18Pack.Capability, mode); err != nil {
		w.t.Fatal(err)
	}
}

// The whole turn over real PostgreSQL, the real intake, evidence, Recorder, Record and explainer: the user is asked to confirm nothing, the refusal and its closed reason are on the Record, and nothing is granted.
// A2410 (ruling 14 of 31 Dec 2026): a deliberate change of this test. The turn no longer ends REJECTED with CAPABILITY_MODE_NOT_SET; it ends in a handoff (ESCALATING) with CAPABILITY_NOT_ENABLED, a signed
// decision-record.v5 and a DECISION_MADE that state the reason; the confirmation and write assertions below are unchanged.
func TestA2285ATurnForACapabilityNobodyEnabledEndsInARecordedRefusal(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	w.enabled("")
	w.seal("AA1", us18Pack.Before)
	res, err := w.run.RunWrite(deadline(t), us18Session, us18Turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("the turn: %+v, %v; want ESCALATING (a handoff, A2043)", res, err)
	}
	if n := w.count(`SELECT count(*) FROM decision_record WHERE tenant_id = $1 AND outcome = 'ESCALATE' AND json ->> 'schema_version' = '5.0' AND json -> 'reason_codes' = '["CAPABILITY_NOT_ENABLED"]'::jsonb`, confTenant); n != 1 {
		t.Errorf("%d signed refusals state the reason, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'DECISION_MADE' AND payload ->> 'decision_outcome' = 'ESCALATE' AND payload -> 'reason_codes' = '["CAPABILITY_NOT_ENABLED"]'::jsonb`,
		confTenant); n != 1 {
		t.Errorf("%d DECISION_MADE events state the reason, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM confirmation_request WHERE tenant_id = $1`, confTenant); n != 0 {
		t.Errorf("the user was asked to confirm an action that cannot run: %d requests", n)
	}
	w.nothingWritten()
	w.chainVerifies()
}

// The control: the same turn, once the capability has a mode, goes on to the user's confirmation.
func TestA2285TheSameTurnGoesOnOnceTheCapabilityHasAMode(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	w.enabled("GOVERNED")
	w.ask()
}
