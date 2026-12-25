package main

// BEN-39 P7 (REQ-TRU-012; INV-12, AGENT-16; A1497 item 2: the per-principal rate limit is connected in production before any agent route exists; A648): Trust is built with
// T11's rate check, never without it. The limit is the capability descriptor's (pack data), read from the pack of the session's tenant that declares it (A1161); the single-pack
// source reads its one pack. A composition without the limits does not build Trust (fail closed); no number is written here. No database is dialled. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// rateLimitsStub is a SYNTHETIC TenantRateLimits that declares no limit and records what it was asked.
type rateLimitsStub struct{ asked []string }

func (s *rateLimitsStub) RateOf(tenant, capability string) (int, bool, error) {
	s.asked = append(s.asked, tenant+"|"+capability)
	return 0, false, nil
}

func TestTrustIsBuiltWithTheRateCheckOverTheGivenLimits(t *testing.T) {
	limits := &rateLimitsStub{}
	a := fullAdapters()
	a.RateLimits = limits
	p, closer, err := buildT(t, trustEnv(t), emptyRecord{}, a, &loaded{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if p.Service == nil || p.Service.Rates == nil {
		t.Fatal("Trust was built without T11's rate check (REQ-TRU-012, A1497 item 2)")
	}
	if ar, ok := p.Service.Rates.(trustport.AgentRates); !ok {
		t.Fatalf("Rates is %T, want the production adapter for agents' writes (A1726)", p.Service.Rates)
	} else if _, ok := ar.Rates.(*trustport.Rates); !ok {
		t.Fatalf("the agents' Rates is %T, want the production adapter", ar.Rates)
	}
	got, err := p.Service.Rates.Exceeded(t.Context(), intake.RateQuery{TenantID: "ten_aa", PrincipalID: "usr_SYNTH01", CapabilityID: "work.cap.synthetic", ProposedByAgent: true})
	if err != nil || got {
		t.Fatalf("%v, %v; want not over the rate for a capability with no limit", got, err)
	}
	if len(limits.asked) != 1 || limits.asked[0] != "ten_aa|work.cap.synthetic" {
		t.Fatalf("the limits were asked %v; want the session's tenant and the capability", limits.asked)
	}
}

func TestTrustIsNotBuiltWithoutTheRateLimits(t *testing.T) {
	a := fullAdapters()
	a.RateLimits = nil
	if _, closer, err := buildT(t, trustEnv(t), emptyRecord{}, a, &loaded{}); err == nil || !strings.Contains(err.Error(), "RateLimits") {
		closer()
		t.Fatalf("error %v; want one naming RateLimits", err)
	}
	var typedNil *rateLimitsStub
	a.RateLimits = typedNil
	if err := checkTrustAdapters(a); err == nil || !strings.Contains(err.Error(), "RateLimits") {
		t.Fatalf("a typed nil: %v; want one naming RateLimits", err)
	}
}

func TestTheSinglePackSourceGivesTheRateOfItsOnePack(t *testing.T) {
	a, _ := adaptersAt(t, fixturePack, envMap{EnvTrustEscalationGraph: syntheticEscalationGraph})
	if a.RateLimits == nil {
		t.Fatal("the pack source gave no rate limits")
	}
	p := mustPack(t)
	id := firstPackID("cap.create_escalation_case")
	wantLimit, wantDeclared := p.RatePerPrincipalPerHour(id)
	if !wantDeclared {
		t.Fatalf("the fixture pack declares no rate for %s: the test needs one", id)
	}
	limit, declared, err := a.RateLimits.RateOf("ten_any", id)
	if err != nil || limit != wantLimit || declared != wantDeclared {
		t.Fatalf("%d/%v %v; want the pack's own %d/%v", limit, declared, err, wantLimit, wantDeclared)
	}
}

func TestTheRoutedWiringReadsTheRateFromTheTenantsOwnPack(t *testing.T) {
	rt, _ := routedPorts(t)
	a := trustWired{Routed: rt}.fill(TrustAdapters{RateLimits: trustport.OnePackLimits{Pack: mustPack(t)}})
	if a.RateLimits == nil {
		t.Fatal("no rate limits after the routed fill")
	}
	if _, _, err := a.RateLimits.RateOf("ten_bb", routeAcctCap); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("a tenant the routes do not bind: %v; want errPackRouteUnknown (the single pack must not answer it)", err)
	}
	id := firstPackID("cap.create_escalation_case")
	want, wantDeclared, wantErr := rt.router.RateOf("ten_aa", id)
	limit, declared, err := a.RateLimits.RateOf("ten_aa", id)
	if err != nil || wantErr != nil || limit != want || declared != wantDeclared || !declared {
		t.Fatalf("%d/%v %v; want the tenant's own pack's %d/%v (%v)", limit, declared, err, want, wantDeclared, wantErr)
	}
}

// declaredLimits is a SYNTHETIC TenantRateLimits that declares a limit for every capability, so the count is read.
type declaredLimits struct{}

func (declaredLimits) RateOf(string, string) (int, bool, error) { return 1, true, nil }

// The count is read as the session's tenant's own Trust login, the one set the composition opened: a tenant with no login is ErrNoPool, and a tenant with one is
// asked through it (here it cannot connect: the SYNTHETIC address refuses, and that is an error, never "not over the rate").
func TestTheRateIsCountedAsTheTenantsOwnTrustLogin(t *testing.T) {
	a := fullAdapters()
	a.RateLimits = declaredLimits{}
	p, closer, err := buildT(t, trustEnv(t), emptyRecord{}, a, &loaded{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	q := intake.RateQuery{PrincipalID: "usr_SYNTH01", CapabilityID: "work.cap.synthetic", ProposedByAgent: true} // an agent's write: the count is read (A1726)
	q.TenantID = "ten_zz"
	if got, err := p.Service.Rates.Exceeded(t.Context(), q); got || !errors.Is(err, trustport.ErrNoPool) {
		t.Fatalf("a tenant with no login: %v, %v; want ErrNoPool", got, err)
	}
	q.TenantID = "ten_aa"
	if got, err := p.Service.Rates.Exceeded(t.Context(), q); got || err == nil || errors.Is(err, trustport.ErrNoPool) {
		t.Fatalf("the tenant's own login: %v, %v; want the login asked (an error that is not ErrNoPool)", got, err)
	}
}

// A1726 (noema#1590; "a Mode 2 PR does not change Mode 1"): before BEN-39 P7 production composed no Rates port, so T11's rate never ran. The composed port limits
// an agent's write only: for a person's write (a query that names no agent) the limits are not asked, nothing is counted and the answer is "not over the rate",
// whatever the pack declares. Turning T11 on for Mode 1 is its own pull request with a GW1 replay (A1726), not this one.
func TestA1726APersonsWriteIsNotRateCheckedByTheComposedPort(t *testing.T) {
	limits := &rateLimitsStub{}
	a := fullAdapters()
	a.RateLimits = limits
	p, closer, err := buildT(t, trustEnv(t), emptyRecord{}, a, &loaded{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	person := intake.RateQuery{TenantID: "ten_aa", PrincipalID: "usr_SYNTH01", CapabilityID: "work.cap.synthetic"}
	if got, err := p.Service.Rates.Exceeded(t.Context(), person); got || err != nil || len(limits.asked) != 0 {
		t.Fatalf("a person's write: %v, %v, limits asked %v; want not over the rate and nothing asked (A1726)", got, err, limits.asked)
	}
	a.RateLimits = declaredLimits{}
	p2, closer2, err := buildT(t, trustEnv(t), emptyRecord{}, a, &loaded{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer2()
	if got, err := p2.Service.Rates.Exceeded(t.Context(), person); got || err != nil {
		t.Fatalf("a person's write with a declared limit: %v, %v; want not over the rate and no count read (A1726)", got, err)
	}
}
