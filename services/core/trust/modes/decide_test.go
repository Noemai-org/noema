package modes_test

// TRU-21 (REQ-TRU-017; SoT v1.18 §39 "One action changes a mode", "No silent downgrade", approval invariant (d)): the refusal rules of a mode change, as a pure function of the operator, the
// request, the prior setting and the context. SYNTHETIC values (AGENT-25).

import (
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

var open = modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}

func operator(assurance modes.Assurance, perms ...string) modes.Operator {
	return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: "ten_synthetic", Permissions: perms, Assurance: assurance}
}

func strong() modes.Operator { return operator(modes.AssuranceStepUp, modes.PermissionModeChange) }
func weak() modes.Operator   { return operator(modes.AssuranceSession, modes.PermissionModeChange) }

func req(expected int64, read bool, w modes.WriteMode) modes.Request {
	return modes.Request{CapabilityID: "tst.cap.example_write", ExpectedVersion: expected, ReadEnabled: read, WriteMode: w}
}

// ctx is a real tenant with no evidence, caps all open, the kill switch off, at a moment at which one pack declares the capability and a handoff, and the tenant has chosen where its handoffs go: what every other rule is tested over.
func ctx() modes.Context {
	return modes.Context{Now: t0, Caps: open, RealStanding: true, Governed: modes.GovernedBasis{Declaring: 1, HandoffDeclared: true, HandoffDestination: true}, AssistedOpen: true}
}

func decideOK(t *testing.T, op modes.Operator, r modes.Request, p *modes.Config, c modes.Context) modes.Outcome {
	t.Helper()
	o, err := modes.Decide(op, r, p, c)
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	return o
}

func refused(t *testing.T, err error, code modes.Code) {
	t.Helper()
	if modes.CodeOf(err) != code {
		t.Fatalf("got %v (code %q), want refusal %s", err, modes.CodeOf(err), code)
	}
}

func prior(version int64, read bool, w modes.WriteMode) *modes.Config {
	c := cfg(read, w)
	c.Version = version
	return &c
}

// REQ-TRU-017 fail closed: with no setting, the first change is version 1, and an unreviewed capability starts inactive (nothing is created by loading a pack).
func TestTheFirstSettingIsVersionOne(t *testing.T) {
	o := decideOK(t, strong(), req(0, true, modes.WriteShadow), nil, ctx())
	if o.Next.Version != 1 || o.Direction != modes.DirectionRaise || o.Effective != modes.Shadow || o.Next.TenantID != "ten_synthetic" || o.Next.ChangedBy != "operator:op_synthetic_1" || !o.Next.ChangedAt.Equal(t0) {
		t.Errorf("%+v", o)
	}
}

// SoT §39 rule (d): changing a mode needs its own operator permission, separate from approver and proposer rights.
func TestAModeChangeNeedsItsOwnPermission(t *testing.T) {
	for name, op := range map[string]modes.Operator{
		"none":              operator(modes.AssuranceStepUp),
		"approver":          operator(modes.AssuranceStepUp, "approver"),
		"proposer":          operator(modes.AssuranceStepUp, "proposer"),
		"look-alike":        operator(modes.AssuranceStepUp, "mode.change "),
		"prefix":            operator(modes.AssuranceStepUp, "mode.change.read"),
		"case":              operator(modes.AssuranceStepUp, "MODE.CHANGE"),
		"kill switch roles": operator(modes.AssuranceStepUp, "ops", "audit"),
	} {
		_, err := modes.Decide(op, req(0, true, modes.WriteShadow), nil, ctx())
		if modes.CodeOf(err) != modes.CodeNotPermitted {
			t.Errorf("%s: %v", name, err)
		}
		_, err = modes.Decide(op, req(1, false, modes.WriteOff), prior(1, true, modes.WriteGoverned), ctx())
		if modes.CodeOf(err) != modes.CodeNotPermitted {
			t.Errorf("%s (lowering): %v", name, err)
		}
	}
}

// INV-12: the operator's tenant is the only tenant. A prior setting of another tenant, and an operator with no tenant or no principal, are refused.
func TestTheTenantIsTheOperators(t *testing.T) {
	other := prior(1, true, modes.WriteShadow)
	other.TenantID = "ten_other"
	_, err := modes.Decide(strong(), req(1, true, modes.WriteShadow), other, ctx())
	refused(t, err, modes.CodeCrossTenant)
	for _, op := range []modes.Operator{{PrincipalID: "operator:op_synthetic_1", Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp},
		{TenantID: "ten_synthetic", Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp},
		{PrincipalID: "usr_synthetic", TenantID: "ten_synthetic", Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}} {
		_, err := modes.Decide(op, req(0, true, modes.WriteShadow), nil, ctx())
		refused(t, err, modes.CodeNotPermitted)
	}
	p := prior(1, true, modes.WriteShadow)
	p.CapabilityID = "tst.cap.other_write"
	_, err = modes.Decide(strong(), req(1, true, modes.WriteShadow), p, ctx())
	refused(t, err, modes.CodeInvalid) // a prior of another capability is not this capability's prior
}

// REQ-TRU-017 faults: optimistic version. A stale expected_version is refused for a raise, and a forged or future one too.
func TestAStaleOrForgedVersionIsRefused(t *testing.T) {
	p := prior(4, true, modes.WriteShadow)
	for _, v := range []int64{0, 1, 3, 5, 99, -1} {
		_, err := modes.Decide(strong(), req(v, true, modes.WriteAssisted), p, ctx())
		refused(t, err, modes.CodeStaleVersion)
	}
	_, err := modes.Decide(strong(), req(0, true, modes.WriteAssisted), nil, ctx())
	if err != nil {
		t.Errorf("version 0 on no prior: %v", err)
	}
	_, err = modes.Decide(strong(), req(1, true, modes.WriteAssisted), nil, ctx())
	refused(t, err, modes.CodeStaleVersion) // the operator saw a version that does not exist
	o := decideOK(t, strong(), req(4, true, modes.WriteAssisted), p, ctx())
	if o.Next.Version != 5 {
		t.Errorf("next version %d, want 5", o.Next.Version)
	}
}

// SoT §39 "Lowering a mode or switching it off is immediate": a lowering is decided against the current setting, so a stale view does not hold it up, and it needs no step-up.
func TestLoweringIsImmediate(t *testing.T) {
	p := prior(4, true, modes.WriteGoverned)
	for _, tc := range []struct {
		read bool
		w    modes.WriteMode
		want modes.Mode
	}{{true, modes.WriteAssisted, modes.Assisted}, {true, modes.WriteShadow, modes.Shadow}, {true, modes.WriteOff, modes.Read}, {false, modes.WriteOff, modes.Off}} {
		for _, expected := range []int64{4, 2, 0} { // current and stale views alike
			o, err := modes.Decide(weak(), req(expected, tc.read, tc.w), p, ctx())
			if err != nil || o.Direction != modes.DirectionLower || o.Effective != tc.want || o.Next.Version != 5 {
				t.Errorf("lowering to %s from view %d: %+v %v", tc.want, expected, o, err)
			}
		}
	}
}

// SoT §39: while the kill switch is on a raise is refused (nothing may be armed behind it) and a lowering is accepted.
func TestARaiseIsRefusedWhileTheKillSwitchIsOn(t *testing.T) {
	c := ctx()
	c.KillSwitchOn = true
	_, err := modes.Decide(strong(), req(0, true, modes.WriteGoverned), nil, c)
	refused(t, err, modes.CodeKillSwitchOn)
	if _, err := modes.Decide(weak(), req(1, false, modes.WriteOff), prior(1, true, modes.WriteGoverned), c); err != nil {
		t.Errorf("lowering with the switch on: %v", err)
	}
}

// Operator role design note, section 4: a raise needs STEP_UP; a session-strength or unspecified login is refused for a raise and accepted for a lowering.
func TestARaiseNeedsStepUp(t *testing.T) {
	p := prior(1, true, modes.WriteShadow)
	for _, a := range []modes.Assurance{modes.AssuranceSession, modes.AssuranceUnspecified, "", "step_up", "STEP_UP "} {
		_, err := modes.Decide(operator(a, modes.PermissionModeChange), req(1, true, modes.WriteAssisted), p, ctx())
		refused(t, err, modes.CodeStepUpRequired)
	}
	if _, err := modes.Decide(operator(modes.AssuranceUnspecified, modes.PermissionModeChange), req(1, false, modes.WriteOff), p, ctx()); err != nil {
		t.Errorf("lowering needs only a valid operator: %v", err)
	}
}

// What counts as a raise: a step up the order; reads going on; a wider window; the first enabling. A window that only narrows is not a raise.
func TestWhatCountsAsARaise(t *testing.T) {
	win := func(a, b time.Time) modes.Window { return modes.Window{NotBefore: a, NotAfter: b} }
	base := prior(1, true, modes.WriteAssisted)
	base.Window = win(t0, t0.Add(10*time.Hour))
	cases := []struct {
		name string
		r    modes.Request
		want modes.Direction
	}{
		{"step up", withWin(req(1, true, modes.WriteGoverned), base.Window), modes.DirectionRaise},
		{"widened end", withWin(req(1, true, modes.WriteAssisted), win(t0, t0.Add(11*time.Hour))), modes.DirectionRaise},
		{"widened start", withWin(req(1, true, modes.WriteAssisted), win(t0.Add(-time.Hour), t0.Add(10*time.Hour))), modes.DirectionRaise},
		{"window removed", req(1, true, modes.WriteAssisted), modes.DirectionRaise},
		{"lower mode but wider window", withWin(req(1, true, modes.WriteShadow), win(t0, t0.Add(20*time.Hour))), modes.DirectionRaise},
		{"narrowed", withWin(req(1, true, modes.WriteAssisted), win(t0.Add(time.Hour), t0.Add(2*time.Hour))), modes.DirectionSideways},
		{"step down", withWin(req(1, true, modes.WriteShadow), base.Window), modes.DirectionLower},
	}
	synthetic := ctx()
	synthetic.SyntheticTenant = true // the evidence rule has its own tests; these are about the direction
	for _, c := range cases {
		o, err := modes.Decide(strong(), c.r, base, synthetic)
		if err != nil || o.Direction != c.want {
			t.Errorf("%s: %+v %v, want %s", c.name, o.Direction, err, c.want)
		}
	}
	// reads on is a raise even when the write mode is OFF
	o, err := modes.Decide(strong(), req(1, true, modes.WriteOff), prior(1, false, modes.WriteOff), ctx())
	if err != nil || o.Direction != modes.DirectionRaise {
		t.Errorf("reads on: %+v %v", o.Direction, err)
	}
	if _, err := modes.Decide(weak(), withWin(req(1, true, modes.WriteAssisted), win(t0.Add(time.Hour), t0.Add(2*time.Hour))), base, ctx()); err != nil {
		t.Errorf("a window that only narrows needs no step-up: %v", err)
	}
}

func withWin(r modes.Request, w modes.Window) modes.Request { r.Window = w; return r }

// A change that changes nothing is refused: it would void every in-flight grant of the capability for no effect.
func TestAChangeThatChangesNothingIsRefused(t *testing.T) {
	_, err := modes.Decide(strong(), req(1, true, modes.WriteAssisted), prior(1, true, modes.WriteAssisted), ctx())
	refused(t, err, modes.CodeUnchanged)
	_, err = modes.Decide(strong(), req(0, false, modes.WriteOff), nil, ctx()) // switching off what has no setting: nothing to switch
	if err != nil {
		t.Errorf("a first setting of OFF is a record of the choice: %v", err)
	}
}

// SoT §39 rule "No silent downgrade", REQ-TRU-017 acceptance 2: GOVERNED on a real tenant without the committed capability evidence record is refused with a reason and nothing is produced, so the
// prior setting stays the active one. It never becomes ASSISTED.
func TestGovernedWithoutEvidenceIsRefusedAndTheOldModeStays(t *testing.T) {
	for _, p := range []*modes.Config{nil, prior(3, true, modes.WriteAssisted), prior(3, true, modes.WriteShadow), prior(3, false, modes.WriteOff)} {
		var exp int64
		if p != nil {
			exp = p.Version
		}
		o, err := modes.Decide(strong(), req(exp, true, modes.WriteGoverned), p, ctx())
		refused(t, err, modes.CodeGovernedEvidence)
		if o.Next != (modes.Config{}) || o.Effective != modes.Off {
			t.Errorf("a refusal produced %+v: a refused setting must leave nothing to store", o)
		}
		if err.Error() == "" {
			t.Error("the refusal has no reason")
		}
	}
}

// ... and with evidence it is accepted; on a synthetic tenant no evidence is needed.
func TestGovernedNeedsEvidenceOnlyOnARealTenant(t *testing.T) {
	c := ctx()
	c.SyntheticTenant = true
	o, err := modes.Decide(strong(), req(0, true, modes.WriteGoverned), nil, c)
	if err != nil || o.Effective != modes.Governed {
		t.Errorf("synthetic tenant: %+v %v", o, err)
	}
	c = ctx()
	c.Governed = realBasis()
	if o, err := modes.Decide(strong(), req(0, true, modes.WriteGoverned), nil, c); err != nil || o.Effective != modes.Governed {
		t.Errorf("with evidence: %+v %v", o, err)
	}
	c.Governed = movedBasis()
	if o, err := modes.Decide(strong(), req(0, true, modes.WriteGoverned), nil, c); modes.CodeOf(err) != modes.CodeGovernedEvidence || o.Next != (modes.Config{}) { // a record for another pack and connector with its values unset meets nothing (A1895: the record is the only route)
		t.Errorf("with a waiver: %+v %v", o, err)
	}
}

// REQ-TRU-017: the setting is accepted above its caps and the cap is reported, never silent; and the stored request is not rewritten.
func TestACappedSettingIsAcceptedAndTheCapIsNamed(t *testing.T) {
	c := ctx()
	c.SyntheticTenant = true
	c.Caps = modes.Caps{Pack: modes.Governed, Tier: modes.Assisted, Policy: modes.Governed}
	o := decideOK(t, strong(), req(0, true, modes.WriteGoverned), nil, c)
	if o.Effective != modes.Assisted || len(o.CappedBy) != 1 || o.CappedBy[0] != modes.CapTier || o.Next.WriteMode != modes.WriteGoverned {
		t.Errorf("%+v", o)
	}
}

// Segments are stored only once a source of an action's segment exists (status/TRU-21.md, OPEN): a non-default segment is refused, so no setting is kept that the enforcement could not honour.
func TestANonDefaultSegmentIsRefused(t *testing.T) {
	r := req(0, true, modes.WriteShadow)
	r.Segment = "retail"
	_, err := modes.Decide(strong(), r, nil, ctx())
	refused(t, err, modes.CodeSegmentUnsupported)
}

// REQ-TRU-017: a request that is not a config is refused before anything else is judged.
func TestAnInvalidRequestIsRefused(t *testing.T) {
	for name, r := range map[string]modes.Request{
		"shadow without reads": req(0, false, modes.WriteShadow),
		"unknown write mode":   req(0, true, "AUTO"),
		"no capability":        {ExpectedVersion: 0, ReadEnabled: true, WriteMode: modes.WriteShadow},
		"inverted window":      withWin(req(0, true, modes.WriteShadow), modes.Window{NotBefore: t0.Add(time.Hour), NotAfter: t0}),
	} {
		_, err := modes.Decide(strong(), r, nil, ctx())
		if modes.CodeOf(err) != modes.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// REQ-TRU-017 property: a strict lowering is always accepted whatever the prior, the version the operator saw, the caps and the kill switch, and the next version is one more.
func TestAStrictLoweringIsAlwaysAccepted(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pm := rapid.SampledFrom([]modes.Mode{modes.Read, modes.Shadow, modes.Assisted, modes.Governed}).Draw(t, "prior")
		lower := rapid.SampledFrom(modeRange(modes.Off, pm)).Draw(t, "lower")
		p := fromMode(pm, rapid.Int64Range(1, 1000).Draw(t, "version"))
		r := fromModeReq(lower, rapid.Int64Range(0, 1000).Draw(t, "seen"))
		c := modes.Context{Now: t0, Caps: modes.Caps{Pack: anyMode().Draw(t, "pack"), Tier: anyMode().Draw(t, "tier"), Policy: anyMode().Draw(t, "policy")}, KillSwitchOn: rapid.Bool().Draw(t, "kill"),
			SyntheticTenant: rapid.Bool().Draw(t, "synthetic"), AssistedOpen: true} // TestAssistedIsRefusedUntilItIsOpened is the other half
		o, err := modes.Decide(weak(), r, p, c)
		if err != nil || o.Next.Version != p.Version+1 || o.Direction != modes.DirectionLower {
			t.Fatalf("lowering %s to %s: %+v %v", pm, lower, o, err)
		}
	})
}

// REQ-TRU-017 property: GOVERNED on a real tenant without evidence is refused whatever the prior, the caps and the step-up, and a refusal never carries a setting.
func TestGovernedWithoutEvidenceIsAlwaysRefused(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pm := rapid.SampledFrom([]modes.Mode{modes.Off, modes.Read, modes.Shadow, modes.Assisted}).Draw(t, "prior")
		p := fromMode(pm, rapid.Int64Range(1, 1000).Draw(t, "version"))
		c := modes.Context{Now: t0, Caps: modes.Caps{Pack: anyMode().Draw(t, "pack"), Tier: anyMode().Draw(t, "tier"), Policy: anyMode().Draw(t, "policy")}, RealStanding: true}
		o, err := modes.Decide(strong(), req(p.Version, true, modes.WriteGoverned), p, c)
		if modes.CodeOf(err) != modes.CodeGovernedEvidence || o.Next != (modes.Config{}) {
			t.Fatalf("from %s: %+v %v", pm, o, err)
		}
	})
}

func modeRange(lo, hi modes.Mode) []modes.Mode {
	var out []modes.Mode
	for m := lo; m < hi; m++ {
		out = append(out, m)
	}
	return out
}

func fromMode(m modes.Mode, v int64) *modes.Config {
	r := fromModeReq(m, v)
	p := prior(v, r.ReadEnabled, r.WriteMode)
	return p
}

func fromModeReq(m modes.Mode, expected int64) modes.Request {
	switch m {
	case modes.Off:
		return req(expected, false, modes.WriteOff)
	case modes.Read:
		return req(expected, true, modes.WriteOff)
	case modes.Shadow:
		return req(expected, true, modes.WriteShadow)
	case modes.Assisted:
		return req(expected, true, modes.WriteAssisted)
	}
	return req(expected, true, modes.WriteGoverned)
}

// A2116, REQ-TRU-017: the evidence that counts is that of the one pack of the tenant's set that declares the capability. None, or two or more, or a bound pack that cannot be read, is refused GOVERNED, whatever the
// tenant's class and its evidence, and the prior mode is kept (nothing is produced to store). A lowering and SHADOW are unaffected.
func TestGovernedNeedsExactlyOneDeclaringPack(t *testing.T) {
	for name, mk := range map[string]func() modes.Context{
		"real with evidence": func() modes.Context { c := ctx(); c.Governed = realBasis(); return c },
		"synthetic":          func() modes.Context { c := ctx(); c.SyntheticTenant = true; return c },
	} {
		if o, err := modes.Decide(strong(), req(0, true, modes.WriteGoverned), nil, mk()); err != nil || o.Effective != modes.Governed {
			t.Errorf("%s with one declaring pack: %+v %v", name, o, err)
		}
		for what, spoil := range map[string]func(*modes.GovernedBasis){
			"none declares":       func(b *modes.GovernedBasis) { b.Declaring = 0 },
			"two declare":         func(b *modes.GovernedBasis) { b.Declaring = 2 },
			"three declare":       func(b *modes.GovernedBasis) { b.Declaring = 3 },
			"a pack is not read":  func(b *modes.GovernedBasis) { b.SetUnread = true },
			"a count that is not": func(b *modes.GovernedBasis) { b.Declaring = -1 },
		} {
			c := mk()
			spoil(&c.Governed)
			for _, p := range []*modes.Config{nil, prior(3, true, modes.WriteShadow)} {
				var exp int64
				if p != nil {
					exp = p.Version
				}
				o, err := modes.Decide(strong(), req(exp, true, modes.WriteGoverned), p, c)
				if modes.CodeOf(err) != modes.CodeGovernedEvidence || o.Next != (modes.Config{}) || o.Effective != modes.Off {
					t.Errorf("%s, %s, prior %v: %+v %v", name, what, p != nil, o, err)
				}
				if err != nil && !strings.Contains(err.Error(), "pack") {
					t.Errorf("%s, %s: the reason does not say why: %v", name, what, err)
				}
			}
			if _, err := modes.Decide(strong(), req(0, true, modes.WriteShadow), nil, c); err != nil {
				t.Errorf("%s, %s: SHADOW: %v", name, what, err)
			}
			if _, err := modes.Decide(strong(), req(4, true, modes.WriteShadow), prior(4, true, modes.WriteGoverned), c); err != nil {
				t.Errorf("%s, %s: a lowering: %v", name, what, err)
			}
		}
	}
}

// A2126 (REQ-TRU-017; TRU-23): until nobody can approve their own action, no setting is ASSISTED, on a synthetic tenant or a real one, whether it raises or lowers; the zero value refuses, and the prior mode is kept.
// Every other mode can still be set.
func TestAssistedIsRefusedUntilItIsOpened(t *testing.T) {
	for _, synthetic := range []bool{true, false} {
		c := ctx()
		c.SyntheticTenant, c.AssistedOpen, c.Governed = synthetic, false, realBasis()
		for name, p := range map[string]*modes.Config{"first": nil, "a raise": prior(3, true, modes.WriteShadow), "a lowering": prior(3, true, modes.WriteGoverned)} {
			var exp int64
			if p != nil {
				exp = p.Version
			}
			o, err := modes.Decide(strong(), req(exp, true, modes.WriteAssisted), p, c)
			if modes.CodeOf(err) != modes.CodeAssistedNotOpen || o.Next != (modes.Config{}) {
				t.Errorf("synthetic %v, %s: %+v %v", synthetic, name, o, err)
			}
			for _, w := range []modes.WriteMode{modes.WriteOff, modes.WriteShadow, modes.WriteGoverned} {
				if p != nil && p.WriteMode == w {
					continue
				}
				if _, err := modes.Decide(strong(), req(exp, true, w), p, c); err != nil {
					t.Errorf("synthetic %v, %s to %s: %v", synthetic, name, w, err)
				}
			}
		}
	}
}

// A1787, REQ-TRU-017: a tenant of any class but SYNTHETIC cannot be set to ASSISTED or GOVERNED unless a real standing source is composed: nothing could show its approvers in force. The refusal keeps
// the prior mode. SHADOW, READ and OFF need no approver, a lowering is always allowed, and a synthetic tenant runs on the labelled synthetic source.
func TestARealTenantCannotBeRaisedToAssistedOrGovernedWithoutARealStandingSource(t *testing.T) {
	c := ctx()
	c.RealStanding = false
	c.Governed = realBasis() // evidence is not what is missing here
	for _, w := range []modes.WriteMode{modes.WriteAssisted, modes.WriteGoverned} {
		for _, p := range []*modes.Config{nil, prior(3, true, modes.WriteShadow)} {
			var exp int64
			if p != nil {
				exp = p.Version
			}
			o, err := modes.Decide(strong(), req(exp, true, w), p, c)
			if modes.CodeOf(err) != modes.CodeInvalid || o.Next != (modes.Config{}) || !strings.Contains(err.Error(), "standing") {
				t.Errorf("%s, prior %v: %+v %v", w, p != nil, o, err)
			}
		}
	}
	for _, w := range []modes.WriteMode{modes.WriteOff, modes.WriteShadow} {
		if _, err := modes.Decide(strong(), req(0, w != modes.WriteOff, w), nil, c); err != nil {
			t.Errorf("%s needs no approver: %v", w, err)
		}
	}
	if _, err := modes.Decide(strong(), req(4, true, modes.WriteShadow), prior(4, true, modes.WriteGoverned), c); err != nil {
		t.Errorf("a lowering is never refused for this: %v", err)
	}
	syn := c
	syn.SyntheticTenant = true
	for _, w := range []modes.WriteMode{modes.WriteAssisted, modes.WriteGoverned} {
		if _, err := modes.Decide(strong(), req(0, true, w), nil, syn); err != nil {
			t.Errorf("a synthetic tenant, %s: %v", w, err)
		}
	}
	c.RealStanding = true
	if _, err := modes.Decide(strong(), req(0, true, modes.WriteAssisted), nil, c); err != nil {
		t.Errorf("with a real source: %v", err)
	}
}
