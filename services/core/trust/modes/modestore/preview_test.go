package modestore_test

// UI-08 slice 2 (REQ-TRU-017, REQ-UI-003; INV-12; A2025): the mode preview comes from the SAME check that decides the change (modes.Decide, in the same locked read of the setting and the kill switch),
// and writes nothing: no setting, no Record event, no spent token. The facts of a capability say what limits it. SYNTHETIC values.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func (w *world) counts(t *testing.T) (settings, events, spent int) {
	t.Helper()
	for q, dst := range map[string]*int{
		`SELECT count(*) FROM capability_mode_config`: &settings, `SELECT count(*) FROM record_event`: &events, `SELECT count(*) FROM operator_token_spent`: &spent,
	} {
		if err := w.admin.QueryRow(ctx(t), q).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestThePreviewOfARaiseSaysRaiseAndNeedsAFreshLoginAndWritesNothing(t *testing.T) { // A2025, A1905
	w := newWorld(t)
	before := [3]int{}
	before[0], before[1], before[2] = w.counts(t)
	p, err := w.store.Preview(ctx(t), tenantA, req(capID, 0, true, modes.WriteAssisted))
	if err != nil {
		t.Fatal(err)
	}
	if p.Refusal != nil || p.Change != modes.DirectionRaise || p.Seen != 0 || p.Before != modes.Off || p.After != modes.Assisted || p.AfterEffective != modes.Assisted || !p.FreshLoginRequired {
		t.Fatalf("%+v", p)
	}
	if a, b, c := w.counts(t); a != before[0] || b != before[1] || c != before[2] {
		t.Fatalf("a preview wrote: %d %d %d, was %v", a, b, c, before)
	}
}

func TestThePreviewIsTheDecisionsOwnAnswerForEveryRefusalItCanGive(t *testing.T) { // A2025: not a second check
	w := newWorld(t)
	if _, err := w.store.Set(ctx(t), corr, strong(tenantA), req(capID, 0, true, modes.WriteShadow)); err != nil {
		t.Fatal(err)
	}
	// the same request, decided for real and previewed, must agree on the verdict and the code
	for name, c := range map[string]struct {
		r    modes.Request
		prep func()
		want modes.Code
	}{
		"unchanged":        {r: req(capID, 1, true, modes.WriteShadow), want: modes.CodeUnchanged},
		"kill switch":      {r: req(capID, 1, true, modes.WriteAssisted), prep: func() { w.killSwitch(tenantA, true) }, want: modes.CodeKillSwitchOn},
		"segment":          {r: modes.Request{CapabilityID: capID, Segment: "x", ReadEnabled: true, WriteMode: modes.WriteAssisted}, want: modes.CodeSegmentUnsupported},
		"write needs read": {r: modes.Request{CapabilityID: capID, ReadEnabled: false, WriteMode: modes.WriteAssisted}, want: modes.CodeInvalid},
	} {
		w2 := w
		if c.prep != nil {
			c.prep()
		}
		p, perr := w2.store.Preview(ctx(t), tenantA, c.r)
		if perr != nil || p.Refusal == nil || p.Refusal.Code != c.want {
			t.Errorf("%s: preview %+v err %v, want refusal %s", name, p, perr, c.want)
		}
		_, derr := w2.store.Set(ctx(t), corr, strong(tenantA), modes.Request{CapabilityID: c.r.CapabilityID, Segment: c.r.Segment, ExpectedVersion: 1, ReadEnabled: c.r.ReadEnabled, WriteMode: c.r.WriteMode})
		if modes.CodeOf(derr) != c.want {
			t.Errorf("%s: the decision itself gave %v, want %s", name, derr, c.want)
		}
		w.killSwitch(tenantA, false)
	}
}

func TestAPreviewOfALoweringNeedsNoFreshLoginAndAKillSwitchDoesNotStopIt(t *testing.T) { // A1905
	w := newWorld(t)
	if _, err := w.store.Set(ctx(t), corr, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	w.killSwitch(tenantA, true)
	p, err := w.store.Preview(ctx(t), tenantA, req(capID, 1, true, modes.WriteShadow))
	if err != nil || p.Refusal != nil || p.Change != modes.DirectionLower || p.FreshLoginRequired || p.Seen != 1 || p.Before != modes.Assisted || p.After != modes.Shadow {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestAPreviewNamesTheCapsThatHoldTheModeDownAndUsesNoVersionTheOperatorSent(t *testing.T) { // REQ-TRU-017: a cap is never silent; the preview is made against the version in force
	w := newWorld(t)
	w.src.caps = modes.Caps{Pack: modes.Governed, Tier: modes.Shadow, Policy: modes.Governed}
	p, err := w.store.Preview(ctx(t), tenantA, req(capID, 99, true, modes.WriteAssisted)) // 99 is stale: a preview reads the setting itself
	if err != nil || p.Refusal != nil || p.AfterEffective != modes.Shadow || len(p.CappedBy) != 1 || p.CappedBy[0] != modes.CapTier || p.Seen != 0 {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestAPreviewFailsClosedWhenASourceFailsAndForAnotherTenantsLogin(t *testing.T) { // INV-12
	w := newWorld(t)
	w.src.err = errors.New("synthetic: the pack is unreadable")
	if _, err := w.store.Preview(ctx(t), tenantA, req(capID, 0, true, modes.WriteShadow)); err == nil {
		t.Fatal("a source fault gave a preview")
	}
	w.src.err = nil
	if _, err := w.store.Preview(ctx(t), "ten_zz", req(capID, 0, true, modes.WriteShadow)); err == nil {
		t.Fatal("a tenant with no admin login gave a preview")
	}
}

func TestTheFactsOfACapabilityAreWhatTheDecisionReads(t *testing.T) { // REQ-UI-003: highest allowed, evidence, kill switch, tenant class
	w := newWorld(t)
	w.src.synthetic[tenantA] = false
	w.src.caps = modes.Caps{Pack: modes.Governed, Tier: modes.Assisted, Policy: modes.Governed}
	w.killSwitch(tenantA, true)
	f, err := w.store.Facts(ctx(t), tenantA, capID)
	if err != nil {
		t.Fatal(err)
	}
	if f.Synthetic || f.Caps.Tier != modes.Assisted || !f.KillSwitchOn || f.RealStanding != w.store.RealStanding || f.GovernedRefusal == nil || f.GovernedRefusal.Code != modes.CodeGovernedEvidence {
		t.Fatalf("%+v", f)
	}
	w.src.synthetic[tenantA] = true
	if f, err = w.store.Facts(ctx(t), tenantA, capID); err != nil || f.GovernedRefusal != nil || !f.Synthetic {
		t.Fatalf("a synthetic tenant needs no evidence record: %+v %v", f, err)
	}
	var _ modestore.Facts = f
}

func TestTheFactsCarryTheSettingInForceAndTheModeItGivesAfterTheCaps(t *testing.T) { // REQ-UI-003: the screen shows the mode in force, not a second reading of it
	w := newWorld(t)
	w.src.caps = modes.Caps{Pack: modes.Governed, Tier: modes.Shadow, Policy: modes.Governed}
	f, err := w.store.Facts(ctx(t), tenantA, capID)
	if err != nil || f.Current != nil || f.Effective != modes.Off {
		t.Fatalf("a capability with no setting: %+v %v", f, err)
	}
	if _, err := w.store.Set(ctx(t), corr, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	f, err = w.store.Facts(ctx(t), tenantA, capID)
	if err != nil || f.Current == nil || f.Current.Version != 1 || f.Current.Requested() != modes.Assisted || f.Effective != modes.Shadow || len(f.CappedBy) != 1 || f.CappedBy[0] != modes.CapTier {
		t.Fatalf("%+v %v", f, err)
	}
}
