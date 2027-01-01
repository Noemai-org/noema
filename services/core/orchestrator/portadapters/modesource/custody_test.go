package modesource_test

// SEC-24 step 6 wiring (A1894, A2017, A2131; REQ-SEC-005, REQ-TRU-017): at the set-time the store's Governed source carries the key custody into the one GOVERNED check. A composition that supplies none
// refuses GOVERNED on a real tenant; a custody that lapsed, in each of its three parts, refuses it; a synthetic tenant is not asked. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

type managedLike struct{}

func (managedLike) KeyID() string     { return "core-trust.ed25519.1" }
func (managedLike) Algorithm() string { return "ED25519" }
func (managedLike) Backend() string   { return "managed" }
func (managedLike) Sign(context.Context, []byte) (string, error) {
	return "", errors.New("SYNTHETIC: not a signer")
}

type heldCustody struct{}

func (heldCustody) Facts(_ context.Context, _ string) (keycustody.Inputs, error) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	return keycustody.Inputs{Now: now, Identities: []string{"core-trust"}, Signers: map[string]signer.Signer{"core-trust": managedLike{}}, ActiveKeyCreated: map[string]time.Time{"core-trust": now.Add(-time.Hour)},
		RotationInterval: 24 * time.Hour, NewestAnchor: now.Add(-time.Minute), AnchorFound: true, AnchorInterval: time.Hour, AnchorTolerance: time.Hour}, nil
}

type lapsedCustody struct{ mutate func(*keycustody.Inputs) }

func (l lapsedCustody) Facts(ctx context.Context, t string) (keycustody.Inputs, error) {
	in, _ := heldCustody{}.Facts(ctx, t)
	l.mutate(&in)
	return in, nil
}

type failingCustody struct{}

func (failingCustody) Facts(context.Context, string) (keycustody.Inputs, error) {
	return keycustody.Inputs{}, errors.New("synthetic outage")
}

func TestGovernedOnARealTenantAlsoNeedsTheKeyCustodyAtTheSetTime(t *testing.T) { // A1894, A2017; the one check, not a second one
	w := newWorld(t)
	w.choose(t, tenantA, "", 0) // the tenant's own handoff destination (A2046), so only the custody decides
	w.qualify(tenantA, "A", 24*time.Hour)
	good := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}}
	raise := modes.Request{CapabilityID: capGov, ExpectedVersion: 0, ReadEnabled: true, WriteMode: modes.WriteGoverned}
	set := func(c modesource.Custody) error {
		st := &modestore.Store{RealStanding: true, AssistedOpen: true, Logins: w.admins, Appender: w.appnd, Sources: w.sourcesWith(t, good, modes.Governed, c), Clock: w.clk, Timeout: 5 * time.Second}
		_, err := st.Set(ctx(t), corr, setOp(tenantA), raise)
		return err
	}
	for name, c := range map[string]modesource.Custody{
		"none supplied":           nil,
		"a source that failed":    failingCustody{},
		"a signer on a key file":  lapsedCustody{func(in *keycustody.Inputs) { in.Signers["core-trust"] = nil }},
		"no rotation in force":    lapsedCustody{func(in *keycustody.Inputs) { in.RotationInterval = 0 }},
		"the anchors not current": lapsedCustody{func(in *keycustody.Inputs) { in.AnchorFound = false }},
	} {
		if err := set(c); modes.CodeOf(err) != modes.CodeGovernedEvidence {
			t.Errorf("%s: %v", name, err)
		}
	}
	if rows := w.versions(t, tenantA); rows != 0 {
		t.Fatalf("%d versions were written by refusals", rows)
	}
	if err := set(heldCustody{}); err != nil {
		t.Fatalf("custody held: %v", err)
	}
}

// ownTenantCustody answers for one tenant only, as a composition's per-tenant status read does: another tenant's question is no answer (never the first tenant's facts).
type ownTenantCustody struct{ tenant string }

func (c ownTenantCustody) Facts(ctx context.Context, tenantID string) (keycustody.Inputs, error) {
	if tenantID != c.tenant {
		return keycustody.Inputs{}, errors.New("synthetic: no facts for this tenant")
	}
	return heldCustody{}.Facts(ctx, tenantID)
}

// Attack (SEC-24, A2017): the custody is asked for the tenant being set, never another's. A custody held for tenant B does not let tenant A into GOVERNED; held for A it does.
func TestTheKeyCustodyOfAnotherTenantDoesNotCount(t *testing.T) {
	w := newWorld(t)
	w.choose(t, tenantA, "", 0)
	w.qualify(tenantA, "A", 24*time.Hour)
	good := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}}
	raise := modes.Request{CapabilityID: capGov, ExpectedVersion: 0, ReadEnabled: true, WriteMode: modes.WriteGoverned}
	set := func(c modesource.Custody) error {
		st := &modestore.Store{RealStanding: true, AssistedOpen: true, Logins: w.admins, Appender: w.appnd, Sources: w.sourcesWith(t, good, modes.Governed, c), Clock: w.clk, Timeout: 5 * time.Second}
		_, err := st.Set(ctx(t), corr, setOp(tenantA), raise)
		return err
	}
	if err := set(ownTenantCustody{tenant: tenantB}); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Fatalf("custody held for another tenant: %v", err)
	}
	if rows := w.versions(t, tenantA); rows != 0 {
		t.Fatalf("%d versions were written by the refusal", rows)
	}
	if err := set(ownTenantCustody{tenant: tenantA}); err != nil {
		t.Fatalf("custody held for this tenant: %v", err)
	}
}
