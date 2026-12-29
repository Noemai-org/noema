package main

// A788 (interim, relayed; REQ-STM-001, REQ-EXE-001; INV-03, INV-12, INV-14, AGENT-16): the composition builds the Execution side per tenant and gives the Input Gateway's write runner its
// ports. Every part that another lane still builds (the Dispatcher and the Revalidator, A707; the intent and plan sources; the Outcome verifier) is a NAMED GAP with fixed text and no
// stand-in; the step param policy is read from the verified pack (A774). Identifiers are SYNTHETIC.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

func wpPack(t *testing.T) PackSource {
	t.Helper()
	p, err := ownPack(loadTiTrust)
	if err != nil {
		t.Fatal(err)
	}
	return func(Env) (*trustpack.Pack, error) { return p, nil }
}

func wpIn(t *testing.T, tenants ...string) writePathIn {
	t.Helper()
	d, parts := sideParts(t, tenants...)
	clk := clock.NewManual(time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC))
	return writePathIn{Env: sideEnv(d, nil), Clock: clk, IDs: ids.New(clk, nil), Parts: parts, Verifier: (&verifierLoaded{}).load, QualKeys: (&qualLoaded{}).load, Pack: wpPack(t)}
}

func wpEnv(in writePathIn) writePathIn {
	e := envMap{EnvGrantPublicKeyDir: "/synthetic/grant-public-keys", EnvGrantKeyMaxActive: "1", qualsig.EnvPublicKeyDir: "/synthetic/qualification-keys", qualsig.EnvKeyMaxActive: "2"}
	base := in.Env
	in.Env = Env{Getenv: func(n string) string {
		if v := e[n]; v != "" {
			return v
		}
		return base.Getenv(n)
	}, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	return in
}

func gapsOf(w *writePath) string { return strings.Join(w.Gaps(), "|") }

// What no lane has built is named, in the order of the Execution side, and what the composition holds is not: the clock, the ids, the grant keys and the step param policy are given.
func TestTheWritePathNamesExactlyWhatNoLaneHasBuiltYet(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa", "ten_bb"))
	w, err := buildWritePath(context.Background(), in)
	if err != nil || w == nil {
		t.Fatalf("write path %v, err %v", w, err)
	}
	want := "execution: dispatcher missing|execution: revalidator missing|execution: intent source missing|execution: plan source missing|execution: verifier not built|execution: bindings not built"
	if got := gapsOf(w); got != want {
		t.Errorf("gaps %q; want %q", got, want)
	}
	if wp := w.Ports(Components{}); wp.Executor != nil || wp.Verifier != nil {
		t.Errorf("write ports %+v: a part-built set must be the zero WritePorts", wp)
	}
}

type wpDispatcher struct{}

func (wpDispatcher) Dispatch(context.Context, controller.DispatchRequest) controller.TransportResult {
	return controller.TransportResult{}
}

// With every seam given, the write ports are complete, and each tenant's Controller carries the pack's step param policy (A774), the grant keys and the dispatcher it was given.
func TestWithEverySeamGivenTheWritePortsAreCompleteAndTheControllersCarryThePacksPolicy(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa", "ten_bb"))
	in.Pack = workItemsSource(t) // the shipped pack binds no plan param of a write
	st := sideStub{}
	in.Seams = writePathSeams{Dispatcher: st, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	in.Components.Ports.Trust = nil
	w, err := buildWritePath(context.Background(), in)
	if err != nil || w == nil {
		t.Fatalf("write path %v, err %v", w, err)
	}
	if got := gapsOf(w); got != "execution: bindings not built" {
		t.Fatalf("gaps %q; want only the Trust Bindings (no Trust port is composed in this test)", got)
	}
	if len(w.side.Controllers) != 2 {
		t.Fatalf("controllers %d; want one for each tenant", len(w.side.Controllers))
	}
	for tenant, ctl := range w.side.Controllers {
		got, err := ctl.StepParams.Bound(tstRoute)
		if err != nil || len(got) != 2 || got["case_id"] != controller.HandlingVerbatim || got["owner_queue"] != controller.HandlingVerbatim {
			t.Errorf("%s: step params %v, %v; want the pack's two bound params, verbatim (A1316)", tenant, got, err)
		}
	}
}

// A grant key setting that is absent is the named gap; one that is present is loaded through the loader, never read here (INV-29).
func TestTheGrantKeysComeFromTheLoaderOrAreANamedGap(t *testing.T) {
	in := wpIn(t, "ten_aa")
	w, err := buildWritePath(context.Background(), in)
	if err != nil || !strings.Contains(gapsOf(w), "execution: grant keys missing") {
		t.Fatalf("no key settings: gaps %q, err %v; want the grant keys named", gapsOf(w), err)
	}
	l := &verifierLoaded{}
	in = wpEnv(wpIn(t, "ten_aa"))
	in.Verifier = l.load
	if _, err := buildWritePath(context.Background(), in); err != nil || l.calls != 1 || l.dir != "/synthetic/grant-public-keys" || l.maxActive != 1 {
		t.Errorf("loader called %d times with %q and %d, err %v; want once with the settings", l.calls, l.dir, l.maxActive, err)
	}
}

// verifierLoaded is the seam of Execution's grant verifier (the production one is keydir.Load over the public key directory): it records what it was asked and gives a registry of one key.
type verifierLoaded struct {
	dir       string
	maxActive int
	calls     int
}

func (l *verifierLoaded) load(dir string, maxActive int) (controller.KeyVerifier, error) {
	l.dir, l.maxActive = dir, maxActive
	l.calls++
	return sigtest.Synthetic("cmd-core", "trust.ed25519.1").Authoriser(), nil
}

// qualLoaded is the qualification key loader seam (the production one is qualsig.Load): it records what it was asked and gives a verifier that verifies nothing.
type qualLoaded struct {
	dir       string
	maxActive int
	calls     int
	err       error
}

func (l *qualLoaded) load(dir string, maxActive int) (connector.SignatureVerifier, error) {
	l.dir, l.maxActive = dir, maxActive
	l.calls++
	if l.err != nil {
		return nil, l.err
	}
	return sideQuals{}, nil
}

// EXE-15 (REQ-OPS-006, REQ-SEC-005; INV-34, AGENT-16; A1024): the qualification key ring is loaded through the loader from the two settings, or it is the named gap. An invalid overlap is an error
// that names the setting and not the value, and a ring that cannot be loaded is an error that names the directory setting and no path or key.
func TestTheQualificationKeysComeFromTheLoaderOrAreANamedGap(t *testing.T) {
	w, err := buildWritePath(context.Background(), wpIn(t, "ten_aa"))
	if err != nil || !strings.Contains(gapsOf(w), "execution: qualification keys missing") {
		t.Fatalf("no key settings: gaps %q, err %v; want the qualification keys named", gapsOf(w), err)
	}
	half := wpEnv(wpIn(t, "ten_aa"))
	base := half.Env
	half.Env = Env{Getenv: func(n string) string {
		if n == qualsig.EnvKeyMaxActive {
			return ""
		}
		return base.Getenv(n)
	}, ReadFile: base.ReadFile, ReadDir: base.ReadDir}
	if w, err := buildWritePath(context.Background(), half); err != nil || !strings.Contains(gapsOf(w), "execution: qualification keys missing") {
		t.Errorf("one setting only: gaps %q, err %v; want the gap, no default", gapsOf(w), err)
	}
	l := &qualLoaded{}
	in := wpEnv(wpIn(t, "ten_aa"))
	in.QualKeys = l.load
	w, err = buildWritePath(context.Background(), in)
	if err != nil || l.calls != 1 || l.dir != "/synthetic/qualification-keys" || l.maxActive != 2 || strings.Contains(gapsOf(w), "qualification keys") {
		t.Errorf("loader called %d times with %q and %d, err %v, gaps %q; want once with the settings and no gap", l.calls, l.dir, l.maxActive, err, gapsOf(w))
	}
}

func TestAnInvalidOrUnloadableQualificationRingIsAnErrorThatNamesTheSettingOnly(t *testing.T) { // AGENT-13
	in := wpEnv(wpIn(t, "ten_aa"))
	base := in.Env
	in.Env = Env{Getenv: func(n string) string {
		if n == qualsig.EnvKeyMaxActive {
			return "secret-looking-value"
		}
		return base.Getenv(n)
	}, ReadFile: base.ReadFile, ReadDir: base.ReadDir}
	if _, err := buildWritePath(context.Background(), in); err == nil || !strings.Contains(err.Error(), qualsig.EnvKeyMaxActive) || strings.Contains(err.Error(), "secret-looking-value") {
		t.Errorf("an invalid overlap: %v; want it to name the setting and not the value", err)
	}
	in = wpEnv(wpIn(t, "ten_aa"))
	in.QualKeys = (&qualLoaded{err: errors.New("open /run/keys/qualification.hmac.1.key: bad secret deadbeef")}).load
	if _, err := buildWritePath(context.Background(), in); err == nil || !strings.Contains(err.Error(), qualsig.EnvPublicKeyDir) || strings.Contains(err.Error(), "deadbeef") || strings.Contains(err.Error(), "/run/keys") {
		t.Errorf("an unloadable ring: %v; want the setting named and no path or key", err)
	}
}

// With no Execution parts, the whole side is the one gap "execution: not configured" and no error.
func TestWithNoExecutionPartsTheWritePathIsTheOneGap(t *testing.T) {
	in := wpIn(t, "ten_aa")
	in.Parts = nil
	w, err := buildWritePath(context.Background(), in)
	if err != nil || !strings.HasPrefix(gapsOf(w), "execution: not configured") {
		t.Errorf("gaps %q, err %v; want execution: not configured first", gapsOf(w), err)
	}
}

// The seam the Surfaces take gives the same ports the write path built.
func TestThePortsComeFromTheWritePathAndOnlyWhenComplete(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa"))
	st := sideStub{}
	in.Seams = writePathSeams{Dispatcher: st, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	w, err := buildWritePath(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	var _ func(Components) orchestrator.WritePorts = w.Ports
	if wp := w.Ports(Components{}); wp.Executor != nil {
		t.Errorf("Bindings is a gap, so the ports are incomplete and must be the zero WritePorts: %+v", wp)
	}
}

func TestTheSurfacesSeamIsTheWritePathsUnlessSomeoneGaveOne(t *testing.T) {
	w := &writePath{}
	if got := surfaceSeamsWith(SurfaceSeams{}, w); got.Write == nil {
		t.Error("no Write given: the Surfaces must take the write path's ports")
	}
	own := func(Components) orchestrator.WritePorts { return orchestrator.WritePorts{Journal: tenantJournal{}} }
	got := surfaceSeamsWith(SurfaceSeams{Write: own}, w)
	if got.Write == nil || got.Write(Components{}).Journal == nil {
		t.Error("a Write that was given must stay")
	}
	if got := surfaceSeamsWith(SurfaceSeams{}, nil); got.Write != nil {
		t.Error("no write path: no Write is invented")
	}
}

// The process names the write path's gaps in /readyz as fixed text with no value (A788): with no Execution settings the side is the one gap, and the gateway's runner is not built.
func TestTheProcessNamesTheWritePathGapsInReadyz(t *testing.T) {
	var sink strings.Builder
	var log []string
	p, err := mcProcess(t, envMap{}, mcWorkerDeps(&log, nil, false), &sink)
	if err != nil || p == nil || p.Surfaces == nil {
		t.Fatalf("process %v, error %v", p, err)
	}
	defer p.Close()
	_, body := mcReadyz(p)
	for _, want := range []string{"execution: not configured", "execution: verifier not built", "execution: bindings not built"} {
		if !strings.Contains(body, want) {
			t.Errorf("body %s; want it to name %q", body, want)
		}
	}
}

type wpTrust struct{ sideStub }

func (wpTrust) Decide(context.Context, orchestrator.Session, string, orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	return orchestrator.Decision{}, nil
}

// The Trust adapter of the composition is the write path's Bindings (it implements both ports): with it, and every other seam, no gap is left and the ports are complete once the Journal exists.
func TestTheTrustPortIsTheBindingsAndNothingIsLeftWhenEverySeamIsGiven(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa"))
	st := sideStub{}
	in.Seams = writePathSeams{Dispatcher: st, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	in.Components.Ports.Trust = wpTrust{}
	w, err := buildWritePath(context.Background(), in)
	if err != nil || len(w.Gaps()) != 0 {
		t.Fatalf("gaps %q, err %v; want none", gapsOf(w), err)
	}
	if wp := w.Ports(Components{Records: nil}); wp.Executor != nil {
		t.Errorf("no Record reader means no Journal and so the zero ports: %+v", wp)
	}
	if w.side.Bindings == nil {
		t.Error("the Bindings were not taken from the Trust port")
	}
}

// A2010, A2012-style (REQ-SEC-005; INV-29): the core holds the PUBLIC keys of the qualification identity and no private key. A process that is still given the signing directory of the ops process
// (NOEMA_QUALIFICATION_KEY_DIR, the old shared HMAC ring and now the Ed25519 seeds) refuses to start, naming the setting and no value: a stack that was not migrated fails loudly and never reads a
// secret.
func TestTheCoreRefusesTheQualificationSigningDirectory(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa"))
	base := in.Env
	in.Env = Env{Getenv: func(n string) string {
		if n == "NOEMA_QUALIFICATION_KEY_DIR" {
			return "/run/qualification-keys/SYNTHETIC-DO-NOT-LEAK"
		}
		return base.Getenv(n)
	}, ReadFile: base.ReadFile, ReadDir: base.ReadDir}
	l := &qualLoaded{}
	in.QualKeys = l.load
	_, err := buildWritePath(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "NOEMA_QUALIFICATION_KEY_DIR") || strings.Contains(err.Error(), "SYNTHETIC-DO-NOT-LEAK") || l.calls != 0 {
		t.Fatalf("the core was given the signing directory: err %v, loader calls %d", err, l.calls)
	}
}
