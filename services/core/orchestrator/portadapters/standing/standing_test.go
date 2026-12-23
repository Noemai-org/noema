package standing_test

// TRU-24 (REQ-TRU-017 (b), (d), REQ-SEC-004; INV-17, INV-12, INV-03; A1787; SYNTHETIC): the standing sources. The real source asks the customer's identity provider (an Authority, which is also an
// Authenticator: P6) and Noema's own suspensions; the synthetic source (bench and synthetic tenants only) asks the suspensions and labels itself; the router picks one by the tenant's class and never
// falls back. Every doubt is "not in force": a missing part, an error, a deadline, a panic, an odd value.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

// authority is a SYNTHETIC identity provider adapter: an Authenticator that also says whether a principal is in force.
type authority struct {
	mu     sync.Mutex
	in     map[string]bool // "tenant/principal" -> in force
	err    error
	block  bool
	panics bool
	asked  []string
}

func (a *authority) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, errors.New("synthetic: not used here")
}

func (a *authority) InForce(c context.Context, tenant, principal string) (bool, error) {
	a.mu.Lock()
	a.asked = append(a.asked, tenant+"/"+principal)
	a.mu.Unlock()
	if a.panics {
		panic("synthetic adapter panic")
	}
	if a.block {
		<-c.Done()
		return false, c.Err()
	}
	if a.err != nil {
		return false, a.err
	}
	return a.in[tenant+"/"+principal], nil
}

type susp struct {
	set map[string]bool // "tenant/principal"
	err error
}

func (s *susp) Suspended(_ context.Context, tenant, principal string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	return s.set[tenant+"/"+principal], nil
}

func inForce(ids ...string) *authority {
	a := &authority{in: map[string]bool{}}
	for _, id := range ids {
		a.in[id] = true
	}
	return a
}

func standingOf(t *testing.T, src confirm.StandingSource, tenant, principal string) (confirm.Standing, error) {
	t.Helper()
	return src.Standing(ctx(t), tenant, principal)
}

func TestTheRealSourceNeedsTheIdentityProviderAndTheSuspensions(t *testing.T) { // A1787: no part is optional
	if _, err := standing.NewReal(nil, &susp{}); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("no identity provider: %v", err)
	}
	var typedNil *authority
	if _, err := standing.NewReal(typedNil, &susp{}); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("a typed nil identity provider: %v", err)
	}
	if _, err := standing.NewReal(inForce(), nil); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("no suspensions: %v", err)
	}
	if _, err := standing.NewSynthetic(nil); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("a synthetic source with no suspensions: %v", err)
	}
	if _, err := standing.NewRouter(nil, nil, nil); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("a router with no classes: %v", err)
	}
}

func TestTheRealSourceShowsAPrincipalInForceOnlyWhenTheProviderSaysSo(t *testing.T) { // REQ-TRU-017 (b)
	idp := inForce("ten_a/prn_1")
	src, err := standing.NewReal(idp, &susp{set: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := standingOf(t, src, "ten_a", "prn_1"); err != nil || s != confirm.StandingActive {
		t.Fatalf("in force: %v %v", s, err)
	}
	if s, err := standingOf(t, src, "ten_a", "prn_2"); err != nil || s != confirm.StandingRevoked {
		t.Fatalf("unknown to the provider: %v %v", s, err)
	}
	if s, err := standingOf(t, src, "ten_b", "prn_1"); err != nil || s != confirm.StandingRevoked {
		t.Fatalf("another tenant's principal: %v %v", s, err)
	}
}

func TestASuspendedPrincipalIsNeverInForceWhateverTheProviderSays(t *testing.T) { // A1787: the operator's suspension is immediate
	idp := inForce("ten_a/prn_1")
	src, _ := standing.NewReal(idp, &susp{set: map[string]bool{"ten_a/prn_1": true}})
	if s, err := standingOf(t, src, "ten_a", "prn_1"); err != nil || s != confirm.StandingRevoked {
		t.Fatalf("%v %v", s, err)
	}
	if len(idp.asked) != 0 {
		t.Errorf("the provider was asked about a suspended principal: %v", idp.asked)
	}
	syn, _ := standing.NewSynthetic(&susp{set: map[string]bool{"ten_a/prn_1": true}})
	if s, err := standingOf(t, syn, "ten_a", "prn_1"); err != nil || s != confirm.StandingRevoked {
		t.Fatalf("synthetic: %v %v", s, err)
	}
}

func TestEveryFaultOfTheRealSourceIsNotInForce(t *testing.T) { // INV-17: an outage is never a pass
	cases := map[string]struct {
		idp  *authority
		susp *susp
	}{
		"the provider is down":      {&authority{err: errors.New("down")}, &susp{}},
		"the provider panics":       {&authority{panics: true}, &susp{}},
		"the suspension read fails": {inForce("ten_a/prn_1"), &susp{err: errors.New("db down")}},
	}
	for name, c := range cases {
		src, _ := standing.NewReal(c.idp, c.susp)
		if s, err := standingOf(t, src, "ten_a", "prn_1"); err == nil && s == confirm.StandingActive {
			t.Errorf("%s: shown in force", name)
		}
		if err := confirm.CheckStanding(ctx(t), src, "ten_a", "prn_1"); !errors.Is(err, confirm.ErrStanding) {
			t.Errorf("%s: CheckStanding: %v", name, err)
		}
	}
}

func TestASlowIdentityProviderIsCutByTheDeadline(t *testing.T) { // REQ-TRU-017: a slow source is unavailable, never a pass
	src, _ := standing.NewReal(&authority{block: true}, &susp{})
	c, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := confirm.CheckStanding(c, src, "ten_a", "prn_1")
	if !errors.Is(err, confirm.ErrStandingUnavailable) || time.Since(start) > 5*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}

func TestEmptyIdentifiersAreNotInForce(t *testing.T) { // INV-12
	src, _ := standing.NewReal(inForce("/"), &susp{})
	for _, a := range [][2]string{{"", "prn_1"}, {"ten_a", ""}, {"", ""}} {
		if s, err := src.Standing(ctx(t), a[0], a[1]); err == nil && s == confirm.StandingActive {
			t.Errorf("%q: shown in force", a)
		}
	}
}

func TestTheSyntheticSourceLabelsItself(t *testing.T) { // A1787: "revocation not tested against a real source"
	syn, _ := standing.NewSynthetic(&susp{})
	if s, err := standingOf(t, syn, "ten_a", "prn_1"); err != nil || s != confirm.StandingActive {
		t.Fatalf("%v %v", s, err)
	}
	if standing.SyntheticLabel != "revocation not tested against a real source" || syn.Label() != standing.SyntheticLabel {
		t.Fatalf("label %q", syn.Label())
	}
}

type classes struct {
	by  map[string]standing.Class
	err error
}

func (c *classes) ClassOf(_ context.Context, tenant string) (standing.Class, error) {
	if c.err != nil {
		return "", c.err
	}
	return c.by[tenant], nil
}

func TestTheRouterPicksTheSourceByTheTenantsClassAndNeverFallsBack(t *testing.T) { // A1787
	real, _ := standing.NewReal(inForce("ten_real/prn_1", "ten_syn/prn_1"), &susp{})
	syn, _ := standing.NewSynthetic(&susp{})
	cl := &classes{by: map[string]standing.Class{"ten_real": standing.ClassReal, "ten_syn": standing.ClassSynthetic, "ten_odd": "BENCHY"}}
	full, err := standing.NewRouter(cl, real, syn)
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		tenant string
		s      confirm.Standing
		label  string
	}
	for _, w := range []want{
		{"ten_real", confirm.StandingActive, ""},
		{"ten_syn", confirm.StandingActive, standing.SyntheticLabel},
		{"ten_odd", "", ""},  // an unknown class is nobody's
		{"ten_none", "", ""}, // no class row answered
	} {
		s, err := full.Standing(ctx(t), w.tenant, "prn_1")
		if err != nil || s != w.s {
			t.Errorf("%s: %q %v", w.tenant, s, err)
		}
		if l, err := full.LabelFor(ctx(t), w.tenant); err != nil || l != w.label {
			t.Errorf("%s label: %q %v", w.tenant, l, err)
		}
	}
	// a real tenant with no real source composed is not shown in force, and never answered by the synthetic source
	noReal, _ := standing.NewRouter(cl, nil, syn)
	if s, err := standingOf(t, noReal, "ten_real", "prn_1"); err != nil || s == confirm.StandingActive {
		t.Errorf("a real tenant with no real source: %q %v", s, err)
	}
	if noReal.HasReal() || !full.HasReal() {
		t.Errorf("HasReal: %v %v", noReal.HasReal(), full.HasReal())
	}
	// a synthetic tenant with no synthetic source composed is not shown in force, and never answered by the real source
	noSyn, _ := standing.NewRouter(cl, real, nil)
	if s, err := standingOf(t, noSyn, "ten_syn", "prn_1"); err != nil || s == confirm.StandingActive {
		t.Errorf("a synthetic tenant with no synthetic source: %q %v", s, err)
	}
	// the class cannot be read: an error, never a pass
	cl.err = errors.New("db down")
	if err := confirm.CheckStanding(ctx(t), full, "ten_real", "prn_1"); !errors.Is(err, confirm.ErrStandingUnavailable) {
		t.Errorf("class read failed: %v", err)
	}
}

type facts struct {
	class map[string]standing.Class
	n     map[string]int
	err   error
}

func (f *facts) ClassOf(_ context.Context, tenant string) (standing.Class, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.class[tenant], nil
}
func (f *facts) WriteModes(_ context.Context, tenant string) (int, error) { return f.n[tenant], f.err }

func TestTheCoreRefusesToStartWithARealTenantInAssistedOrGovernedAndNoRealSource(t *testing.T) { // A1787
	f := &facts{class: map[string]standing.Class{"ten_real": standing.ClassReal, "ten_syn": standing.ClassSynthetic, "ten_idle": standing.ClassReal},
		n: map[string]int{"ten_real": 1, "ten_syn": 3, "ten_idle": 0}}
	tenants := []string{"ten_idle", "ten_real", "ten_syn"}
	err := standing.CheckStart(ctx(t), f, tenants, false)
	if !errors.Is(err, standing.ErrRealSourceRequired) || !strings.Contains(err.Error(), "ten_real") || strings.Contains(err.Error(), "ten_syn") || strings.Contains(err.Error(), "ten_idle") {
		t.Fatalf("no real source: %v", err)
	}
	if err := standing.CheckStart(ctx(t), f, tenants, true); err != nil {
		t.Fatalf("with a real source: %v", err)
	}
	if err := standing.CheckStart(ctx(t), f, []string{"ten_idle", "ten_syn"}, false); err != nil {
		t.Fatalf("a real tenant with no write mode and a synthetic tenant: %v", err)
	}
	// a class or a count that cannot be read is a refusal to start, never a pass; an unknown class counts as real
	f.err = errors.New("db down")
	if err := standing.CheckStart(ctx(t), f, tenants, false); err == nil {
		t.Fatal("a failed read started the core")
	}
	f.err = nil
	f.class["ten_real"] = "BENCHY"
	if err := standing.CheckStart(ctx(t), f, tenants, false); !errors.Is(err, standing.ErrRealSourceRequired) {
		t.Fatalf("an unknown class: %v", err)
	}
}
