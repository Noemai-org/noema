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
	s, err := modesource.New(modesource.Config{Logins: w.admins, Pack: fakePack{h}, PolicyCap: modes.Governed, Clock: w.clk, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestADestinationCountsOnlyWhenThisTenantChoseItAndThePackHandsOverToIt(t *testing.T) {
	w := newWorld(t)
	want := func(why, tenant, capability string, h *packdoc.Handoff, step, destination bool) {
		t.Helper()
		b, err := w.handing(t, h).Governed(ctx(t), tenant, capability)
		if err != nil || b.HandoffStep != step || b.HandoffDestination != destination {
			t.Errorf("%s: step %v destination %v (%v), want %v %v", why, b.HandoffStep, b.HandoffDestination, err, step, destination)
		}
	}
	console, connector, none := bothWays(), bothWays(), bothWays()
	console.Connector, connector.Console, none.Steps = false, false, nil

	want("nothing is chosen", tenantA, capGov, bothWays(), true, false)
	w.choose(t, tenantA, "", "CONSOLE_ONLY", 0)
	want("the tenant's default is the console", tenantA, capGov, bothWays(), true, true)
	want("the pack hands over to a connector only", tenantA, capGov, connector, true, false)
	want("another tenant chose nothing", tenantB, capGov, bothWays(), true, false)
	want("the pack declares no handoff", tenantA, capGov, nil, false, false)
	want("the pack declares one with no step", tenantA, capGov, none, false, false)
	want("the pack does not know the capability", tenantA, capNone, bothWays(), false, false)

	w.choose(t, tenantA, capGov, "CONNECTOR", 0)
	want("the capability's own choice comes before the default", tenantA, capGov, console, true, false)
	want("and it is a connector", tenantA, capGov, connector, true, true)
	want("another capability keeps the default", tenantA, capPlain, console, true, true)
	w.choose(t, tenantA, capGov, "CONSOLE_ONLY", 1)
	want("the newest choice counts", tenantA, capGov, console, true, true)
}

func TestTheRealStoreRefusesGovernedUntilADestinationIsChosen(t *testing.T) {
	w := newWorld(t)
	w.classify(tenantA, "SYNTHETIC")
	op := modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenantA, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	raise := func(h *packdoc.Handoff, version int64, to modes.WriteMode) error {
		st := &modestore.Store{Logins: w.admins, Appender: w.appnd, Sources: w.handing(t, h), Clock: w.clk, Timeout: 5 * time.Second}
		_, err := st.Set(ctx(t), corr, op, modes.Request{CapabilityID: capPlain, ExpectedVersion: version, ReadEnabled: true, WriteMode: to})
		return err
	}
	if err := raise(bothWays(), 0, modes.WriteAssisted); err != nil {
		t.Fatal(err)
	}
	if err := raise(nil, 1, modes.WriteGoverned); modes.CodeOf(err) != modes.CodeHandoffStep {
		t.Errorf("no step: %v", err)
	}
	if err := raise(bothWays(), 1, modes.WriteGoverned); modes.CodeOf(err) != modes.CodeHandoffDestination {
		t.Errorf("no destination: %v", err)
	}
	if n := w.versions(t, tenantA); n != 1 {
		t.Fatalf("%d versions: the prior mode must stay and nothing else be written", n)
	}
	w.choose(t, tenantA, "", "CONSOLE_ONLY", 0)
	if err := raise(bothWays(), 1, modes.WriteGoverned); err != nil {
		t.Errorf("the console only is a choice: %v", err)
	}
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
		facts, err := modesource.FromTrustPack(p)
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
	s := w.handing(t, bothWays())
	over, cancel := context.WithCancel(ctx(t))
	cancel()
	if b, err := s.Governed(over, tenantA, capGov); err == nil || !errors.Is(err, context.Canceled) || b != (modes.GovernedBasis{}) {
		t.Errorf("%+v %v", b, err)
	}
	if _, err := w.admin.Exec(ctx(t), `ALTER FUNCTION handoff_setting_lock_t(text) RENAME TO handoff_setting_lock_gone`); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Governed(ctx(t), tenantA, capGov); err == nil || b != (modes.GovernedBasis{}) {
		t.Errorf("an unreadable choice: %+v %v", b, err)
	}
}
