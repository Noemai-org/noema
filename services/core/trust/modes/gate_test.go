package modes_test

// TRU-21 (REQ-TRU-017; SoT v1.18 §39 "Downgrade in flight", "ASSISTED", "Mode config is versioned data"): the two enforcement primitives. AuthorizeStep is what Trust asks before it issues a grant and
// RevalidateDispatch is what Execution asks before it spends one. Both fail closed. SYNTHETIC values.

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func conf(v int64, read bool, w modes.WriteMode) *modes.Config { return prior(v, read, w) }

var (
	autonomous = modes.Path{}
	selfOnly   = modes.Path{Confirmed: true}
	named      = modes.Path{Confirmed: true, NamedApprover: true}
)

// REQ-TRU-017: a capability with no setting is inactive: no grant (fail closed).
func TestNoSettingIssuesNoGrant(t *testing.T) {
	_, err := modes.AuthorizeStep(nil, open, named, t0, nil)
	refused(t, err, modes.CodeNoConfig)
}

// REQ-TRU-017 acceptance 1: only ASSISTED and GOVERNED issue a grant. OFF, READ and SHADOW do not, whatever the path.
func TestOnlyAssistedAndGovernedIssueAGrant(t *testing.T) {
	for _, c := range []*modes.Config{conf(1, false, modes.WriteOff), conf(1, true, modes.WriteOff), conf(1, true, modes.WriteShadow)} {
		for _, p := range []modes.Path{autonomous, selfOnly, named} {
			_, err := modes.AuthorizeStep(c, open, p, t0, nil)
			refused(t, err, modes.CodeModeInsufficient)
		}
	}
}

// SoT §39 ASSISTED: every action needs the named approver's approval. No confirmation and a confirmation of the requester's own intent are not that.
func TestAssistedNeedsTheNamedApprover(t *testing.T) {
	c := conf(3, true, modes.WriteAssisted)
	for _, p := range []modes.Path{autonomous, selfOnly, {NamedApprover: true}} {
		_, err := modes.AuthorizeStep(c, open, p, t0, nil)
		refused(t, err, modes.CodeApprovalRequired)
	}
	b, err := modes.AuthorizeStep(c, open, named, t0, nil)
	if err != nil || b.ConfigVersion != 3 || b.Effective != modes.Assisted || b.CapabilityID != c.CapabilityID {
		t.Errorf("%+v %v", b, err)
	}
}

// SoT §39 GOVERNED: no per-action approval; the grant binds the config version and the effective mode the caps allowed.
func TestGovernedNeedsNoApprovalAndBindsTheVersion(t *testing.T) {
	c := conf(7, true, modes.WriteGoverned)
	for _, p := range []modes.Path{autonomous, selfOnly, named} {
		b, err := modes.AuthorizeStep(c, open, p, t0, nil)
		if err != nil || b.ConfigVersion != 7 || b.Effective != modes.Governed {
			t.Errorf("%+v %v", b, err)
		}
	}
	// a cap below GOVERNED turns the same setting into ASSISTED's rule (the cap, not the setting, decides what the step needs)
	capped := modes.Caps{Pack: modes.Governed, Tier: modes.Assisted, Policy: modes.Governed}
	_, err := modes.AuthorizeStep(c, capped, autonomous, t0, nil)
	refused(t, err, modes.CodeApprovalRequired)
	b, err := modes.AuthorizeStep(c, capped, named, t0, nil)
	if err != nil || b.Effective != modes.Assisted {
		t.Errorf("%+v %v", b, err)
	}
	_, err = modes.AuthorizeStep(c, modes.Caps{}, named, t0, nil)
	refused(t, err, modes.CodeModeInsufficient) // an absent cap allows nothing
}

// REQ-TRU-017: a setting outside its window issues no grant.
func TestOutsideTheWindowNoGrantIsIssued(t *testing.T) {
	c := conf(1, true, modes.WriteGoverned)
	c.Window = modes.Window{NotBefore: t0.Add(time.Hour), NotAfter: t0.Add(2 * time.Hour)}
	_, err := modes.AuthorizeStep(c, open, named, t0, nil)
	refused(t, err, modes.CodeModeInsufficient)
	if _, err := modes.AuthorizeStep(c, open, named, t0.Add(time.Hour), nil); err != nil {
		t.Errorf("%v", err)
	}
}

// REQ-TRU-017 acceptance 3: a change between grant and dispatch refuses dispatch. Any other version, a missing setting, another row, or a setting no longer active refuses; the same version passes.
func TestADispatchRevalidatesTheVersion(t *testing.T) {
	c := conf(5, true, modes.WriteGoverned)
	b, err := modes.AuthorizeStep(c, open, autonomous, t0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := modes.RevalidateDispatch(b, c, t0); err != nil {
		t.Errorf("unchanged: %v", err)
	}
	for _, v := range []int64{1, 4, 6, 99} { // a downgrade, a re-raise or a forged number: all differ
		n := conf(v, true, modes.WriteGoverned)
		refused(t, modes.RevalidateDispatch(b, n, t0), modes.CodeConfigChanged)
	}
	refused(t, modes.RevalidateDispatch(b, nil, t0), modes.CodeNoConfig)
	other := conf(5, true, modes.WriteGoverned)
	other.CapabilityID = "tst.cap.other_write"
	refused(t, modes.RevalidateDispatch(b, other, t0), modes.CodeConfigChanged)
	cross := conf(5, true, modes.WriteGoverned)
	cross.TenantID = "ten_other"
	refused(t, modes.RevalidateDispatch(b, cross, t0), modes.CodeConfigChanged)
	// the same version whose window has closed since the grant: the mode in force is OFF
	w := conf(5, true, modes.WriteGoverned)
	w.Window = modes.Window{NotBefore: t0.Add(-time.Hour), NotAfter: t0.Add(time.Minute)}
	if err := modes.RevalidateDispatch(b, w, t0); err != nil {
		t.Errorf("inside the window: %v", err)
	}
	refused(t, modes.RevalidateDispatch(b, w, t0.Add(time.Minute)), modes.CodeModeInsufficient)
}

// A binding that is empty or malformed binds nothing: dispatch is refused (a grant issued before modes existed has none).
func TestAnEmptyBindingRefusesDispatch(t *testing.T) {
	refused(t, modes.RevalidateDispatch(modes.Binding{}, conf(1, true, modes.WriteGoverned), t0), modes.CodeConfigChanged)
	refused(t, modes.RevalidateDispatch(modes.Binding{TenantID: "ten_synthetic", CapabilityID: "tst.cap.example_write", ConfigVersion: 1}, conf(1, true, modes.WriteGoverned), t0), modes.CodeConfigChanged) // no effective mode
}

// REQ-TRU-017 property: whatever happens to the setting after the grant, dispatch is allowed only when the version is the bound one and the setting is still active at or above the bound mode.
func TestDispatchIsAllowedOnlyForTheBoundVersion(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		bound := conf(rapid.Int64Range(1, 50).Draw(t, "bound"), true, modes.WriteGoverned)
		b, err := modes.AuthorizeStep(bound, open, autonomous, t0, nil)
		if err != nil {
			t.Fatal(err)
		}
		now := conf(rapid.Int64Range(1, 50).Draw(t, "now"), true, rapid.SampledFrom([]modes.WriteMode{modes.WriteOff, modes.WriteShadow, modes.WriteAssisted, modes.WriteGoverned}).Draw(t, "mode"))
		err = modes.RevalidateDispatch(b, now, t0)
		if now.Version != bound.Version && err == nil {
			t.Fatalf("dispatch allowed on version %d, bound %d", now.Version, bound.Version)
		}
		if now.Version == bound.Version && now.WriteMode != modes.WriteGoverned && err == nil {
			t.Fatalf("dispatch allowed after a downgrade to %s under the same version", now.WriteMode)
		}
	})
}
