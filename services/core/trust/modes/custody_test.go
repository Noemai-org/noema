package modes_test

// SEC-24 step 6 wiring (A1894, A1895, A2017, A2131; REQ-SEC-005, REQ-TRU-017; SoT v1.18 §39 and §47.4; INV-03): the key-custody part of GOVERNED lives in the one mode check. At the set-time
// (CheckGoverned) a real tenant's GOVERNED needs the managed signers, a rotation in force and current anchors, together with the evidence record; at grant issuance (AuthorizeStep) a lapse of any of
// them treats GOVERNED as ASSISTED. There is no second check and no waiver. SYNTHETIC identities and times.

import (
	"context"
	"errors"
	"testing"
	"time"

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

var custodyIdentities = []string{"core-trust", "core-execution"}

func heldCustody() keycustody.Inputs {
	in := keycustody.Inputs{Now: t0, Identities: custodyIdentities, RotationInterval: 90 * 24 * time.Hour, AnchorInterval: time.Hour, AnchorTolerance: 2 * time.Hour,
		Signers: map[string]signer.Signer{}, ActiveKeyCreated: map[string]time.Time{}, NewestAnchor: t0.Add(-30 * time.Minute), AnchorFound: true}
	for _, id := range custodyIdentities {
		in.Signers[id] = managedLike{}
		in.ActiveKeyCreated[id] = t0.Add(-24 * time.Hour)
	}
	return in
}

// A1894, A2017: on a real tenant the one check refuses GOVERNED for each missing part of the custody, whatever the evidence says, and the refusal names the part and no value.
func TestGovernedOnARealTenantNeedsTheKeyCustodyAsWell(t *testing.T) {
	b := realBasis()
	b.Custody = heldCustody()
	if err := modes.CheckGoverned(false, capID, b); err != nil {
		t.Fatalf("evidence and custody both present: %v", err)
	}
	for name, mutate := range map[string]func(*keycustody.Inputs){
		"a signer on a key file":  func(in *keycustody.Inputs) { in.Signers["core-execution"] = fileLike{} },
		"a signer missing":        func(in *keycustody.Inputs) { delete(in.Signers, "core-execution") },
		"no rotation interval":    func(in *keycustody.Inputs) { in.RotationInterval = 0 },
		"a key past its interval": func(in *keycustody.Inputs) { in.ActiveKeyCreated["core-trust"] = t0.Add(-91 * 24 * time.Hour) },
		"no anchor":               func(in *keycustody.Inputs) { in.AnchorFound = false },
		"anchor unreadable":       func(in *keycustody.Inputs) { in.AnchorUnreadable = true },
		"anchor too old":          func(in *keycustody.Inputs) { in.NewestAnchor = t0.Add(-4 * time.Hour) },
	} {
		c := realBasis()
		c.Custody = heldCustody()
		mutate(&c.Custody)
		err := modes.CheckGoverned(false, capID, c)
		refused(t, err, modes.CodeGovernedEvidence)
		if !errors.Is(err, keycustody.ErrNotManaged) && !errors.Is(err, keycustody.ErrNoRotation) && !errors.Is(err, keycustody.ErrNotAnchored) {
			t.Errorf("%s: the refusal does not name the missing custody part: %v", name, err)
		}
	}
	// nothing composed: the zero custody is a refusal, never a pass
	none := realBasis()
	none.Custody = keycustody.Inputs{}
	refused(t, modes.CheckGoverned(false, capID, none), modes.CodeGovernedEvidence)
	// a synthetic tenant is not touched (A1894)
	if err := modes.CheckGoverned(true, capID, modes.GovernedBasis{}); err != nil {
		t.Errorf("synthetic: %v", err)
	}
	// custody is not a way around the evidence record
	c := waiverBasis()
	c.Custody = heldCustody()
	refused(t, modes.CheckGoverned(false, capID, c), modes.CodeGovernedEvidence)
}

// A2017: at grant issuance a lapse treats GOVERNED as ASSISTED: the grant needs the named approver's approval, and the binding records the mode that was in force (ASSISTED) and that custody held it down.
func TestACustodyLapseTreatsGovernedAsAssistedAtIssuance(t *testing.T) {
	c := conf(7, true, modes.WriteGoverned)
	lapse := keycustody.ErrNotAnchored
	for _, p := range []modes.Path{autonomous, selfOnly} {
		_, err := modes.AuthorizeStep(c, open, p, t0, lapse)
		refused(t, err, modes.CodeApprovalRequired)
	}
	b, err := modes.AuthorizeStep(c, open, named, t0, lapse)
	if err != nil || b.Effective != modes.Assisted || !b.CustodyLapse || b.ConfigVersion != 7 {
		t.Errorf("a named approval under a lapse: %+v %v", b, err)
	}
	b, err = modes.AuthorizeStep(c, open, autonomous, t0, nil)
	if err != nil || b.Effective != modes.Governed || b.CustodyLapse {
		t.Errorf("custody held: %+v %v", b, err)
	}
}

// A lapse changes nothing below GOVERNED and never raises a mode: ASSISTED stays ASSISTED, SHADOW, READ and OFF still issue no grant, and a cap below GOVERNED is not hidden by a lapse.
func TestACustodyLapseNeverRaisesAMode(t *testing.T) {
	lapse := keycustody.ErrNotManaged
	a := conf(2, true, modes.WriteAssisted)
	b, err := modes.AuthorizeStep(a, open, named, t0, lapse)
	if err != nil || b.Effective != modes.Assisted || b.CustodyLapse {
		t.Errorf("ASSISTED under a lapse: %+v %v", b, err)
	}
	for _, w := range []modes.WriteMode{modes.WriteOff, modes.WriteShadow} {
		_, err := modes.AuthorizeStep(conf(2, true, w), open, named, t0, lapse)
		refused(t, err, modes.CodeModeInsufficient)
	}
	capped := modes.Caps{Pack: modes.Governed, Tier: modes.Shadow, Policy: modes.Governed}
	_, err = modes.AuthorizeStep(conf(2, true, modes.WriteGoverned), capped, named, t0, lapse)
	refused(t, err, modes.CodeModeInsufficient)
}
