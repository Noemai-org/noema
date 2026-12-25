package modestore_test

// TRU-21 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12, INV-17; SoT v1.18 §39 "One action changes a mode", "No silent downgrade", "Mode config is versioned data"): the store writes a mode change and its Record
// event in one transaction, or neither. SYNTHETIC values.

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func (w *world) set(t *testing.T, o modes.Operator, r modes.Request) (modestore.Result, error) {
	t.Helper()
	return w.store.Set(ctx(t), corr, o, r)
}

// REQ-TRU-017, REQ-AUD-001: a change is a new version and a CONFIG_CHANGED Record event, written by admin as the operator, that says who, before, after and the config version, and its payload is the contract's.
func TestAChangeWritesTheVersionAndItsRecordEvent(t *testing.T) {
	w := newWorld(t)
	res, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted))
	if err != nil {
		t.Fatal(err)
	}
	if res.Config.Version != 1 || res.Effective != modes.Assisted || res.Direction != modes.DirectionRaise {
		t.Errorf("%+v", res)
	}
	if got := w.rows(tenantA, capID); len(got) != 1 || got[0].Version != 1 || got[0].Write != "ASSISTED" || !got[0].Read || got[0].By != "operator:op_synthetic_1" {
		t.Errorf("rows %+v", got)
	}
	ev := w.events(tenantA, "CONFIG_CHANGED")
	if len(ev) != 1 || ev[0].WrittenBy != "admin" || ev[0].Actor != "operator:op_synthetic_1" {
		t.Fatalf("events %+v", ev)
	}
	var p contracts.ModeChangedPayloadV1
	if err := json.Unmarshal([]byte(ev[0].Raw), &p); err != nil {
		t.Fatalf("the payload is not mode-changed-payload.v1: %v", err)
	}
	if p.Change != "RAISE" || string(p.ChangedBy) != "operator:op_synthetic_1" || p.After.ConfigVersion != 1 || p.After.WriteMode != "ASSISTED" || p.Before != nil || p.EffectiveMode != "ASSISTED" || len(p.CappedBy) != 0 {
		t.Errorf("payload %+v", p)
	}
	// the second change carries before
	w.clk.Advance(time.Minute)
	res, err = w.set(t, strong(tenantA), req(capID, 1, true, modes.WriteShadow))
	if err != nil || res.Config.Version != 2 || res.Direction != modes.DirectionLower {
		t.Fatalf("%+v %v", res, err)
	}
	ev = w.events(tenantA, "CONFIG_CHANGED")
	var p2 contracts.ModeChangedPayloadV1
	if len(ev) != 2 || json.Unmarshal([]byte(ev[1].Raw), &p2) != nil || p2.Before == nil || p2.Before.ConfigVersion != 1 || p2.Before.WriteMode != "ASSISTED" || p2.After.ConfigVersion != 2 || p2.Change != "LOWER" {
		t.Errorf("second event %+v", ev)
	}
}

// REQ-TRU-017: a cap that holds the effective mode down is on the Record, never silent.
func TestTheCapThatHeldItDownIsOnTheRecord(t *testing.T) {
	w := newWorld(t)
	w.src.caps = modes.Caps{Pack: modes.Governed, Tier: modes.Assisted, Policy: modes.Governed}
	res, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteGoverned))
	if err != nil || res.Effective != modes.Assisted || len(res.CappedBy) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	ev := w.events(tenantA, "CONFIG_CHANGED")
	var p contracts.ModeChangedPayloadV1
	if len(ev) != 1 || json.Unmarshal([]byte(ev[0].Raw), &p) != nil || p.EffectiveMode != "ASSISTED" || len(p.CappedBy) != 1 || p.CappedBy[0] != "TIER" || p.After.WriteMode != "GOVERNED" {
		t.Errorf("%+v", ev)
	}
}

// PERD 32.4, EC-E16 (REQ-AUD-001): the Record comes with the change or the change does not happen. A crash after the row is written and before the event is appended leaves no row.
func TestARecordThatCannotTakeTheEventFailsTheChange(t *testing.T) {
	w := newWorld(t)
	w.fail.set(true)
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err == nil || errors.Is(err, modes.ErrRefused) {
		t.Fatalf("expected a fault, got %v", err)
	}
	if got := w.rows(tenantA, capID); len(got) != 0 {
		t.Errorf("a row survived the failed append: %+v", got)
	}
	if ev := w.events(tenantA, "CONFIG_CHANGED"); len(ev) != 0 {
		t.Errorf("an event survived: %+v", ev)
	}
	w.fail.set(false)
	if res, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil || res.Config.Version != 1 {
		t.Errorf("the retry: %+v %v", res, err)
	}
}

// SoT §39 "No silent downgrade": GOVERNED on a real tenant with no evidence is refused, nothing is written, and the prior setting is still the current one.
func TestGovernedWithoutEvidenceLeavesThePriorSettingAndWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.src.synthetic = map[string]bool{} // a real tenant
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	before := len(w.events(tenantA, "CONFIG_CHANGED"))
	_, err := w.set(t, strong(tenantA), req(capID, 1, true, modes.WriteGoverned))
	if modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Fatalf("%v", err)
	}
	got := w.rows(tenantA, capID)
	if len(got) != 1 || got[0].Write != "ASSISTED" {
		t.Errorf("rows %+v: the prior setting is not the only one", got)
	}
	if len(w.events(tenantA, "CONFIG_CHANGED")) != before {
		t.Error("a refusal wrote a change event")
	}
	w.src.basis = realBasis()
	if res, err := w.set(t, strong(tenantA), req(capID, 1, true, modes.WriteGoverned)); err != nil || res.Config.Version != 2 {
		t.Errorf("with evidence: %+v %v", res, err)
	}
}

// REQ-TRU-017 faults: concurrent changes. Eight operators read version 0 and each raise the capability over a window of their own (none is inside another, so none is a lowering of another): exactly
// one wins, the rest are refused as stale, and the chain is one row. (A lowering is judged against the current setting and is accepted from a stale view, so it is not part of this race.)
func TestConcurrentChangesResolveToOne(t *testing.T) {
	w := newWorld(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var won, stale, other int
	start := w.clk.Now()
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := req(capID, 0, true, modes.WriteAssisted)
			r.Window = modes.Window{NotBefore: start.Add(time.Duration(i) * 2 * time.Hour), NotAfter: start.Add(time.Duration(i)*2*time.Hour + time.Hour)}
			_, err := w.store.Set(ctx(t), corr, strong(tenantA), r)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				won++
			case modes.CodeOf(err) == modes.CodeStaleVersion:
				stale++
			default:
				other++
				t.Errorf("unexpected: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if won != 1 || stale != 7 || other != 0 {
		t.Errorf("won %d, stale %d, other %d", won, stale, other)
	}
	if got := w.rows(tenantA, capID); len(got) != 1 {
		t.Errorf("rows %+v", got)
	}
	if ev := w.events(tenantA, "CONFIG_CHANGED"); len(ev) != 1 {
		t.Errorf("%d events for one winner", len(ev))
	}
}

// A stale or forged expected version is refused and writes nothing.
func TestAStaleVersionWritesNothing(t *testing.T) {
	w := newWorld(t)
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteShadow)); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int64{0, 2, 99} {
		_, err := w.set(t, strong(tenantA), req(capID, v, true, modes.WriteAssisted))
		if modes.CodeOf(err) != modes.CodeStaleVersion {
			t.Errorf("view %d: %v", v, err)
		}
	}
	if got := w.rows(tenantA, capID); len(got) != 1 {
		t.Errorf("rows %+v", got)
	}
}

// SoT §39 (d): without the operator's own permission nothing changes and nothing is recorded as a change.
func TestWithoutThePermissionNothingChanges(t *testing.T) {
	w := newWorld(t)
	for _, o := range []modes.Operator{op(tenantA, modes.AssuranceStepUp), op(tenantA, modes.AssuranceStepUp, "approver"), op(tenantA, modes.AssuranceStepUp, "ops")} {
		if _, err := w.set(t, o, req(capID, 0, true, modes.WriteShadow)); modes.CodeOf(err) != modes.CodeNotPermitted {
			t.Errorf("%v", err)
		}
	}
	if len(w.rows(tenantA, capID)) != 0 || len(w.events(tenantA, "CONFIG_CHANGED")) != 0 {
		t.Error("a refused change left a trace")
	}
}

// INV-12, REQ-SEC-004: the tenant is the operator's. An operator of one tenant changes that tenant's setting and no other's, and a tenant with no login is a fault, not another tenant's write.
func TestTheTenantIsTheOperators(t *testing.T) {
	w := newWorld(t)
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteShadow)); err != nil {
		t.Fatal(err)
	}
	if len(w.rows(tenantB, capID)) != 0 || len(w.events(tenantB, "CONFIG_CHANGED")) != 0 {
		t.Error("tenant B was touched by tenant A's operator")
	}
	if _, err := w.set(t, strong("ten_zz"), req(capID, 0, true, modes.WriteShadow)); err == nil {
		t.Error("a tenant with no admin login was written")
	}
	if _, err := w.set(t, strong(""), req(capID, 0, true, modes.WriteShadow)); modes.CodeOf(err) != modes.CodeNotPermitted {
		t.Errorf("an operator with no tenant: %v", err)
	}
	// the setting of one tenant is invisible to the other tenant's logins
	for _, p := range []string{"trust", "exec"} {
		pool := w.trust[tenantB]
		if p == "exec" {
			pool = w.exec[tenantB]
		}
		var n int
		if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM capability_mode_config`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s login of tenant B sees %d rows (%v)", p, n, err)
		}
	}
	var n int
	if err := w.trust[tenantA].QueryRow(ctx(t), `SELECT count(*) FROM capability_mode_config`).Scan(&n); err != nil || n != 1 {
		t.Errorf("trust login of tenant A sees %d rows (%v)", n, err)
	}
}

// SoT §39 "Lowering is immediate": a lowering with a session-strength login and a stale view is accepted, and recorded.
func TestALoweringIsImmediate(t *testing.T) {
	w := newWorld(t)
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	res, err := w.set(t, op(tenantA, modes.AssuranceSession, modes.PermissionModeChange), req(capID, 0, false, modes.WriteOff))
	if err != nil || res.Config.Version != 2 || res.Effective != modes.Off {
		t.Fatalf("%+v %v", res, err)
	}
	if got := w.rows(tenantA, capID); len(got) != 2 || got[1].Write != "OFF" || got[1].Read {
		t.Errorf("%+v", got)
	}
}

// SoT §39: the kill switch overrides every mode. A raise is refused while it is on and a lowering is accepted.
func TestTheKillSwitchIsReadInTheTransaction(t *testing.T) {
	w := newWorld(t)
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	w.killSwitch(tenantA, true)
	if _, err := w.set(t, strong(tenantA), req(capID, 1, true, modes.WriteShadow)); err != nil {
		t.Errorf("a lowering with the switch on: %v", err)
	}
	if _, err := w.set(t, strong(tenantA), req(capID, 2, true, modes.WriteAssisted)); modes.CodeOf(err) != modes.CodeKillSwitchOn {
		t.Errorf("a raise with the switch on: %v", err)
	}
	if got := w.rows(tenantA, capID); len(got) != 2 {
		t.Errorf("%+v", got)
	}
}

// Fail closed: a source that cannot answer (caps, evidence, tenant class) means no change, and nothing is written.
func TestASourceThatCannotAnswerChangesNothing(t *testing.T) {
	w := newWorld(t)
	w.src.err = errors.New("synthetic: the pack cannot be read")
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteShadow)); err == nil || errors.Is(err, modes.ErrRefused) {
		t.Errorf("%v", err)
	}
	if len(w.rows(tenantA, capID)) != 0 || len(w.events(tenantA, "CONFIG_CHANGED")) != 0 {
		t.Error("a trace")
	}
}

// A capability's versions are independent: a change to one does not change another's version.
func TestVersionsAreOfOneCapability(t *testing.T) {
	w := newWorld(t)
	for _, c := range []string{capID, capID2} {
		if res, err := w.set(t, strong(tenantA), req(c, 0, true, modes.WriteShadow)); err != nil || res.Config.Version != 1 {
			t.Fatalf("%s: %+v %v", c, res, err)
		}
	}
	if res, err := w.set(t, strong(tenantA), req(capID, 1, true, modes.WriteAssisted)); err != nil || res.Config.Version != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if got := w.rows(tenantA, capID2); len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

// A store that is not configured does nothing.
func TestAnUnconfiguredStoreRefuses(t *testing.T) {
	var s *modestore.Store
	if _, err := s.Set(ctx(t), corr, strong(tenantA), req(capID, 0, true, modes.WriteShadow)); !errors.Is(err, modestore.ErrConfig) {
		t.Errorf("%v", err)
	}
	w := newWorld(t)
	for name, mut := range map[string]func(*modestore.Store){
		"no logins":   func(s *modestore.Store) { s.Logins = nil },
		"no appender": func(s *modestore.Store) { s.Appender = nil },
		"no sources":  func(s *modestore.Store) { s.Sources = nil },
		"no clock":    func(s *modestore.Store) { s.Clock = nil },
		"no timeout":  func(s *modestore.Store) { s.Timeout = 0 },
	} {
		c := *w.store
		mut(&c)
		if _, err := c.Set(ctx(t), corr, strong(tenantA), req(capID, 0, true, modes.WriteShadow)); !errors.Is(err, modestore.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := w.store.Set(ctx(t), "not a correlation id", strong(tenantA), req(capID, 0, true, modes.WriteShadow)); err == nil {
		t.Error("a bad correlation id was accepted")
	}
}

func ptr[T any](v T) *T { return &v }

// realBasis is a committed, VALIDATED record that meets D-25 under SYNTHETIC test values.
func realBasis() modes.GovernedBasis {
	b := contracts.CapabilityEvidenceRecordV1EvidenceToEnterGoverned{IndependentCaseCount: ptr(int64(7)), SelectionMethod: ptr("SYNTHETIC test value"), BoundMethod: ptr("SYNTHETIC test value"), BlockingFailureClasses: []string{"SYNTHETIC_CLASS"}}
	r := &contracts.CapabilityEvidenceRecordV1{SchemaVersion: "1.0", Label: contracts.CapabilityEvidenceRecordV1LabelVALIDATED, CapabilityId: capID, PackVersion: ptr("tst@1.0"), ConnectorId: ptr("synthetic-conn"),
		ConnectorQualificationTier: ptr(contracts.CapabilityEvidenceRecordV1ConnectorQualificationTierA), EvidenceToEnterGoverned: b, RecordCommittedIn: ptr("0123abc")}
	// the key custody is the other half of GOVERNED on a real tenant (SEC-24; A1894, A2017): managed signer, a rotation in force, current anchors
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	custody := keycustody.Inputs{Now: now, Identities: []string{"core-trust"}, Signers: map[string]signer.Signer{"core-trust": managedSigner{}}, ActiveKeyCreated: map[string]time.Time{"core-trust": now.Add(-time.Hour)},
		RotationInterval: 24 * time.Hour, NewestAnchor: now.Add(-time.Minute), AnchorFound: true, AnchorInterval: time.Hour, AnchorTolerance: time.Hour}
	return modes.GovernedBasis{Evidence: r, PackVersion: "tst@1.0", ConnectorID: "synthetic-conn", Tier: "A", Declaring: 1, HandoffDeclared: true, HandoffDestination: true, Custody: custody}
}

// managedSigner stands for a signer whose keys are in a managed key service (SYNTHETIC: it signs nothing).
type managedSigner struct{}

func (managedSigner) KeyID() string     { return "core-trust.ed25519.1" }
func (managedSigner) Algorithm() string { return "ED25519" }
func (managedSigner) Backend() string   { return "managed" }
func (managedSigner) Sign(context.Context, []byte) (string, error) {
	return "", errors.New("SYNTHETIC: not a signer")
}
