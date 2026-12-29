package modesource_test

// EXE-18, A1855 (REQ-TRU-017, REQ-SEC-004): whether the pack hands over, and whether the tenant has chosen where to, read from a real PostgreSQL through the tenant's own admin login and through the real
// mode store. SYNTHETIC.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func (w *world) handing(t *testing.T, h *packdoc.Handoff) *modesource.Sources {
	t.Helper()
	s, err := modesource.New(modesource.Config{Logins: w.admins, Packs: []modesource.Pack{fakePack{h}}, PolicyCap: modes.Governed, Clock: w.clk, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestADestinationCountsOnlyWhenThisTenantChoseItAndThePackHandsOverToIt(t *testing.T) {
	w := newWorld(t)
	want := func(why, tenant, capability string, h *packdoc.Handoff, declared, destination bool) {
		t.Helper()
		b, err := w.handing(t, h).Governed(ctx(t), tenant, capability)
		if err != nil || b.HandoffDeclared != declared || b.HandoffDestination != destination {
			t.Errorf("%s: declared %v destination %v (%v), want %v %v", why, b.HandoffDeclared, b.HandoffDestination, err, declared, destination)
		}
	}
	elsewhere := &packdoc.Handoff{Steps: []packdoc.HandoffStep{{CapabilityID: "tst.cap.hand_over", Archetype: "DELIVER_HANDOFF"}}, Connector: true}

	want("nothing is chosen", tenantA, capGov, toTheConsole(), true, false)
	w.choose(t, tenantA, capPlain, 0)
	want("another capability's own setting is not this one's", tenantA, capGov, toTheConsole(), true, false)
	want("the capability's own setting is", tenantA, capPlain, toTheConsole(), true, true)
	w.choose(t, tenantA, "", 0)
	want("the tenant's default is the console", tenantA, capGov, toTheConsole(), true, true)
	want("the pack does not hand over to the console", tenantA, capGov, elsewhere, true, false)
	want("another tenant chose nothing", tenantB, capGov, toTheConsole(), true, false)
	want("the pack declares no handoff", tenantA, capGov, nil, false, false)
	want("the pack does not know the capability", tenantA, capNone, toTheConsole(), false, false)
}

func TestTheRealStoreRefusesGovernedUntilADestinationIsChosen(t *testing.T) {
	w := newWorld(t)
	w.classify(tenantA, "SYNTHETIC")
	op := modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenantA, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	raise := func(h *packdoc.Handoff, version int64, to modes.WriteMode) error {
		st := &modestore.Store{Logins: w.admins, Appender: w.appnd, Sources: w.handing(t, h), Clock: w.clk, Timeout: 5 * time.Second, AssistedOpen: true}
		op.TokenID = nextToken() // each change is one sign-in; a used token is refused before the reason under test
		_, err := st.Set(ctx(t), corr, op, modes.Request{CapabilityID: capPlain, ExpectedVersion: version, ReadEnabled: true, WriteMode: to})
		return err
	}
	if err := raise(toTheConsole(), 0, modes.WriteAssisted); err != nil {
		t.Fatal(err)
	}
	if err := raise(nil, 1, modes.WriteGoverned); modes.CodeOf(err) != modes.CodeHandoffUndeclared {
		t.Errorf("no handoff: %v", err)
	}
	if err := raise(toTheConsole(), 1, modes.WriteGoverned); modes.CodeOf(err) != modes.CodeHandoffDestination {
		t.Errorf("no destination: %v", err)
	}
	if n := w.versions(t, tenantA); n != 1 {
		t.Fatalf("%d versions: the prior mode must stay and nothing else be written", n)
	}
	w.choose(t, tenantA, "", 0)
	if err := raise(toTheConsole(), 1, modes.WriteGoverned); err != nil {
		t.Errorf("the console only is a choice: %v", err)
	}
	for why, tc := range map[string]struct { // A1996: the setting is stored; the pack in force decides what it is worth, and names itself when it holds it
		h    *packdoc.Handoff
		want modes.Mode
	}{"a pack that hands over": {toTheConsole(), modes.Governed}, "a pack that does not": {nil, modes.Assisted},
		"a pack that hands over somewhere else than the console": {&packdoc.Handoff{Steps: []packdoc.HandoffStep{{CapabilityID: "tst.cap.hand_over", Archetype: "DELIVER_HANDOFF"}}, Connector: true}, modes.Assisted}} {
		c, err := w.handing(t, tc.h).Caps(ctx(t), tenantA, capPlain)
		if got, by := modes.Effective(modes.Governed, c); err != nil || got != tc.want || (got != modes.Governed) != (len(by) == 1 && by[0] == modes.CapPack) {
			t.Errorf("%s: in force %s held by %v (%v), want %s", why, got, by, err, tc.want)
		}
	}
}

// A2121 (a): what the control plane says of the mode in force is what the grant path does: GOVERNED is held at ASSISTED until this tenant chose a destination, for the capability or for all of them.
func TestTheCapsHoldGovernedUntilThisTenantChoseADestination(t *testing.T) {
	w := newWorld(t)
	s := w.handing(t, toTheConsole())
	held := func(when, tenant string, want modes.Mode) {
		t.Helper()
		if c, err := s.Caps(ctx(t), tenant, capPlain); err != nil || c.Pack != want {
			t.Errorf("%s: the cap of the pack is %s, %v; want %s", when, c.Pack, err, want)
		}
	}
	held("no destination", tenantA, modes.Assisted)
	w.choose(t, tenantB, "", 0)
	held("another tenant chose one", tenantA, modes.Assisted)
	held("the default of the tenant", tenantB, modes.Governed)
	w.choose(t, tenantA, capGov, 0)
	held("chosen for another capability", tenantA, modes.Assisted)
	w.choose(t, tenantA, capPlain, 0)
	held("chosen for the capability", tenantA, modes.Governed)
}

func TestTheFactsNameTheHandoffOfEveryShippedPack(t *testing.T) { // REQ-TRU-017: read from the loaded pack, and at least one declares one
	dir := os.DirFS(filepath.Join("..", "..", "..", "..", "..", "packs"))
	names, err := fs.Glob(dir, "*_v1.json")
	if err != nil || len(names) < 2 {
		t.Fatalf("packs %v %v", names, err)
	}
	declared := 0
	for _, name := range names {
		p, err := trustpack.LoadPack(dir, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		facts, err := modesource.FromTrustPack(p, hashOf("a"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want, err := packdoc.HandoffOf(p.PackBytes())
		if err != nil || !reflect.DeepEqual(facts.Handoff(), want) {
			t.Errorf("%s: %+v, want %+v (%v)", name, facts.Handoff(), want, err)
		}
		if want != nil {
			declared++
		}
	}
	if declared == 0 {
		t.Error("no shipped pack declares a handoff")
	}
}

func TestAChoiceThatCannotBeReadIsAFaultAndNoAnswer(t *testing.T) { // fail closed
	w := newWorld(t)
	s := w.handing(t, toTheConsole())
	over, cancel := context.WithCancel(ctx(t))
	cancel()
	if b, err := s.Governed(over, tenantA, capGov); err == nil || !errors.Is(err, context.Canceled) || !reflect.DeepEqual(b, modes.GovernedBasis{}) {
		t.Errorf("%+v %v", b, err)
	}
	if _, err := w.admin.Exec(ctx(t), `ALTER FUNCTION handoff_setting_lock_t(text) RENAME TO handoff_setting_lock_gone`); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Governed(ctx(t), tenantA, capGov); err == nil || !reflect.DeepEqual(b, modes.GovernedBasis{}) {
		t.Errorf("an unreadable choice: %+v %v", b, err)
	}
}
