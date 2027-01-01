package modegate_test

// SEC-24 step 6 wiring (A1894, A2017, A2131; REQ-SEC-005, REQ-TRU-017, REQ-AUD-007; INV-03, INV-12): the Trust gate asks the key custody at grant issuance, in the one mode check, and a lapse treats a GOVERNED
// capability as ASSISTED and raises an alert. The anchoring facts are REC-07's status read, over the Trust login's own tenant rows, through a real PostgreSQL with every migration. SYNTHETIC.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

type managedLike struct{}

func (managedLike) KeyID() string     { return "core-trust.ed25519.1" }
func (managedLike) Algorithm() string { return "ED25519" }
func (managedLike) Backend() string   { return "managed" }
func (managedLike) Sign(context.Context, []byte) (string, error) {
	return "", errors.New("SYNTHETIC: not a signer")
}

type fileLike struct{ managedLike }

func (fileLike) Backend() string { return "file" }

type alerts struct {
	mu   sync.Mutex
	list []struct {
		tenant, capability string
		part               error
	}
}

func (a *alerts) CustodyLapsed(_ context.Context, tenantID, capabilityID string, part error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.list = append(a.list, struct {
		tenant, capability string
		part               error
	}{tenantID, capabilityID, part})
}

func (a *alerts) count() int { a.mu.Lock(); defer a.mu.Unlock(); return len(a.list) }

var custodyIDs = []string{"core-trust", "core-execution"}

func (w *world) custody(t *testing.T, mutate func(*modegate.KeyCustodyConfig)) *modegate.KeyCustody {
	t.Helper()
	base := keycustody.Inputs{Identities: custodyIDs, RotationInterval: 90 * 24 * time.Hour, AnchorInterval: time.Hour, AnchorTolerance: 2 * time.Hour, Signers: map[string]signer.Signer{}}
	for _, id := range custodyIDs {
		base.Signers[id] = managedLike{}
	}
	cfg := modegate.KeyCustodyConfig{Base: base, Clock: w.clk, Timeout: 5 * time.Second,
		KeyCreated: func(context.Context, string) (time.Time, bool, error) {
			return w.clk.Now().Add(-24 * time.Hour), true, nil
		}}
	if mutate != nil {
		mutate(&cfg)
	}
	k, err := modegate.NewKeyCustody(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// plant stores a verification result as the verification login does; here the administrator plants it, as REC-07's own test does.
func (w *world) plant(t *testing.T, tenant, chainOutcome, anchorOutcome string, verifiedAt time.Time, newest *time.Time) {
	t.Helper()
	seq := int64(5)
	var s *int64
	if newest != nil {
		s = &seq
	}
	checked, findings := 1, 0 // the database says what the counts of an outcome must be (migration 0199)
	switch anchorOutcome {
	case "FINDINGS":
		findings = 1
	case "ERROR":
		checked, s, newest = 0, nil, nil
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
		VALUES ($1, $2, $3, 5, $4, $5, $6, $7, $8)`, tenant, verifiedAt, chainOutcome, anchorOutcome, checked, findings, s, newest); err != nil {
		t.Fatal(err)
	}
}

func (w *world) gatedBy(t *testing.T, k modegate.CustodyFacts, a modegate.LapseAlerter) *modegate.TrustGate {
	t.Helper()
	g, err := modegate.NewTrustGateWith(trustCaps{w.caps}, fakeConfs{"cfe_ROLE": {Confirmed: true, NamedApprover: true}}, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	g, err = g.WithCustody(k, a)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// A2017, A2131: on a real tenant the grant gate treats GOVERNED as ASSISTED unless the keys are managed, a rotation is in force and REC-07's status reads CURRENT. Each lapse needs the named approver and raises one alert.
func TestAKeyCustodyLapseTreatsGovernedAsAssistedAtGrantIssuance(t *testing.T) {
	now := func(w *world) time.Time { return w.clk.Now() }
	for name, tc := range map[string]struct {
		plant  func(w *world, t *testing.T)
		mutate func(*modegate.KeyCustodyConfig)
		part   error
	}{
		"anchors UNKNOWN: no verification result stored": {func(*world, *testing.T) {}, nil, keycustody.ErrNotAnchored},
		"anchors UNKNOWN: the anchor check failed": {func(w *world, t *testing.T) {
			n := now(w).Add(-time.Minute)
			w.plant(t, tenantA, "OK", "ERROR", now(w).Add(-time.Minute), &n)
		}, nil, keycustody.ErrNotAnchored},
		"anchors STALE: the check found a disagreement": {func(w *world, t *testing.T) {
			n := now(w).Add(-time.Minute)
			w.plant(t, tenantA, "OK", "FINDINGS", now(w).Add(-time.Minute), &n)
		}, nil, keycustody.ErrNotAnchored},
		"anchors STALE: the newest anchor is too old": {func(w *world, t *testing.T) {
			n := now(w).Add(-4 * time.Hour)
			w.plant(t, tenantA, "OK", "OK", now(w).Add(-time.Minute), &n)
		}, nil, keycustody.ErrNotAnchored},
		"another tenant's result is no anchor of this tenant": {func(w *world, t *testing.T) {
			n := now(w).Add(-time.Minute)
			w.plant(t, tenantB, "OK", "OK", now(w).Add(-time.Minute), &n)
		}, nil, keycustody.ErrNotAnchored},
		"a signer on a key file": {func(w *world, t *testing.T) {
			n := now(w).Add(-time.Minute)
			w.plant(t, tenantA, "OK", "OK", now(w).Add(-time.Minute), &n)
		}, func(c *modegate.KeyCustodyConfig) { c.Base.Signers["core-execution"] = fileLike{} }, keycustody.ErrNotManaged},
		"a key past the rotation interval": {func(w *world, t *testing.T) {
			n := now(w).Add(-time.Minute)
			w.plant(t, tenantA, "OK", "OK", now(w).Add(-time.Minute), &n)
		}, func(c *modegate.KeyCustodyConfig) {
			c.KeyCreated = func(context.Context, string) (time.Time, bool, error) {
				return c.Clock.Now().Add(-91 * 24 * time.Hour), true, nil
			}
		}, keycustody.ErrNoRotation},
		"a key whose creation cannot be read": {func(w *world, t *testing.T) {
			n := now(w).Add(-time.Minute)
			w.plant(t, tenantA, "OK", "OK", now(w).Add(-time.Minute), &n)
		}, func(c *modegate.KeyCustodyConfig) {
			c.KeyCreated = func(context.Context, string) (time.Time, bool, error) {
				return time.Time{}, false, errors.New("synthetic outage")
			}
		}, keycustody.ErrNoRotation},
	} {
		w := newRealWorld(t)
		w.set(tenantA, 0, true, modes.WriteGoverned)
		tc.plant(w, t)
		al := &alerts{}
		g := w.gatedBy(t, w.custody(t, tc.mutate), al)
		if _, err := w.authorizeWith(g, tenantA, ""); modes.CodeOf(err) != modes.CodeApprovalRequired {
			t.Errorf("%s: no approval under a lapse: %v", name, err)
		}
		b, err := w.authorizeWith(g, tenantA, "cfe_ROLE")
		if err != nil || b.Effective != modes.Assisted || !b.CustodyLapse {
			t.Errorf("%s: the named approver's grant: %+v %v", name, b, err)
		}
		if al.count() != 2 {
			t.Errorf("%s: %d alerts for two refused or downgraded issuances, want 2", name, al.count())
			continue
		}
		if !errors.Is(al.list[0].part, tc.part) || al.list[0].tenant != tenantA || al.list[0].capability != capID {
			t.Errorf("%s: the alert names %v for %s/%s, want %v", name, al.list[0].part, al.list[0].tenant, al.list[0].capability, tc.part)
		}
	}
}

// A2131: custody held (managed, rotated, anchors CURRENT by REC-07's status) lets GOVERNED stand with no approval and no alert; anchors of exactly the allowed age count.
func TestKeyCustodyHeldLetsGovernedStandAndRaisesNoAlert(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	n := w.clk.Now().Add(-3 * time.Hour) // AnchorInterval + AnchorTolerance, exactly
	w.plant(t, tenantA, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
	al := &alerts{}
	g := w.gatedBy(t, w.custody(t, nil), al)
	b, err := w.authorizeWith(g, tenantA, "")
	if err != nil || b.Effective != modes.Governed || b.CustodyLapse {
		t.Fatalf("custody held: %+v %v", b, err)
	}
	if al.count() != 0 {
		t.Errorf("an alert was raised with custody held")
	}
	w.clk.Advance(time.Second) // the anchor is now one second past the allowed age
	n2 := w.clk.Now()
	w.plant(t, tenantA, "OK", "OK", n2, &n) // a newer verification of the same, too old, anchor
	if _, err := w.authorizeWith(g, tenantA, ""); modes.CodeOf(err) != modes.CodeApprovalRequired {
		t.Errorf("an anchor one second too old: %v", err)
	}
}

// A1894: a synthetic tenant is not touched, and a lapse changes nothing for ASSISTED (no GOVERNED to downgrade, so no alert).
func TestASyntheticTenantAndAnAssistedCapabilityAreNotDowngradedOrAlerted(t *testing.T) {
	ws := newWorld(t)
	ws.set(tenantA, 0, true, modes.WriteGoverned)
	al := &alerts{}
	gs := ws.gatedBy(t, ws.custody(t, nil), al) // no anchor at all
	if b, err := ws.authorizeWith(gs, tenantA, ""); err != nil || b.Effective != modes.Governed || b.CustodyLapse {
		t.Errorf("synthetic tenant: %+v %v", b, err)
	}
	wr := newRealWorld(t)
	wr.set(tenantA, 0, true, modes.WriteAssisted)
	gr := wr.gatedBy(t, wr.custody(t, nil), al)
	if b, err := wr.authorizeWith(gr, tenantA, "cfe_ROLE"); err != nil || b.Effective != modes.Assisted || b.CustodyLapse {
		t.Errorf("ASSISTED: %+v %v", b, err)
	}
	if al.count() != 0 {
		t.Errorf("%d alerts, want none", al.count())
	}
}

// A2017 fail closed: a real tenant on a gate that was given no custody facts is treated as lapsed, and the custody source that cannot answer is a lapse, not a pass.
func TestAGateWithNoCustodyFactsOrAFailingSourceTreatsGovernedAsAssisted(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	plain, err := modegate.NewTrustGateWith(trustCaps{w.caps}, fakeConfs{}, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.authorizeWith(plain, tenantA, ""); modes.CodeOf(err) != modes.CodeApprovalRequired {
		t.Errorf("no custody facts on a real tenant: %v", err)
	}
	al := &alerts{}
	g := w.gatedBy(t, failingFacts{}, al)
	if _, err := w.authorizeWith(g, tenantA, ""); modes.CodeOf(err) != modes.CodeApprovalRequired {
		t.Errorf("a failing facts source: %v", err)
	}
	if al.count() != 1 {
		t.Errorf("%d alerts, want 1", al.count())
	}
	if _, err := (&modegate.TrustGate{}).WithCustody(nil, al); err == nil {
		t.Error("a gate took no custody source")
	}
	if _, err := plain.WithCustody(failingFacts{}, nil); err == nil {
		t.Error("a gate took no alerter")
	}
}

type failingFacts struct{}

func (failingFacts) Facts(context.Context, pgx.Tx, string) (keycustody.Inputs, error) {
	return keycustody.Inputs{}, errors.New("synthetic outage")
}
