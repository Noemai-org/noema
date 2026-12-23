package trustport_test

// BEN-39 P7 (REQ-TRU-012; INV-12, INV-14; A1497 item 2, A648): the rate check asks the limit of the session's own tenant, because each tenant is bound to its own pack set
// (A1161). A limit that cannot be read is an error, never "not over the rate", and a declared limit is never answered without the tenant's own login. No database is read:
// every case here stops before the count. SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// tenantLimits is a SYNTHETIC TenantRateLimits that records what it was asked.
type tenantLimits struct {
	asked    []string
	limit    int
	declared bool
	err      error
}

func (l *tenantLimits) RateOf(tenant, capability string) (int, bool, error) {
	l.asked = append(l.asked, tenant+"|"+capability)
	return l.limit, l.declared, l.err
}

func tenantRates(t *testing.T, l trustport.TenantRateLimits) *trustport.Rates {
	t.Helper()
	r, err := trustport.NewTenantRates(trustport.PoolsOf(nil), l, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTheRateCheckAsksTheLimitOfTheSessionsOwnTenant(t *testing.T) {
	l := &tenantLimits{}
	got, err := tenantRates(t, l).Exceeded(tctx(t), intake.RateQuery{TenantID: "ten_aa", PrincipalID: "usr_a", CapabilityID: rcap})
	if err != nil || got {
		t.Fatalf("a capability with no declared limit: %v, %v; want false and no error", got, err)
	}
	if len(l.asked) != 1 || l.asked[0] != "ten_aa|"+rcap {
		t.Fatalf("asked %v; want the session's tenant and the capability, once", l.asked)
	}
}

func TestALimitThatCannotBeReadIsAnErrorNeverNotOverTheRate(t *testing.T) {
	cause := errors.New("SYNTHETIC: the tenant's pack does not declare the capability")
	got, err := tenantRates(t, &tenantLimits{err: cause, declared: false}).Exceeded(tctx(t), intake.RateQuery{TenantID: "ten_aa", PrincipalID: "usr_a", CapabilityID: rcap})
	if got || !errors.Is(err, cause) {
		t.Fatalf("%v, %v; want false and the read's error", got, err)
	}
}

func TestADeclaredLimitIsCountedOnlyAsTheTenantsOwnLogin(t *testing.T) {
	got, err := tenantRates(t, &tenantLimits{limit: 1, declared: true}).Exceeded(tctx(t), intake.RateQuery{TenantID: "ten_aa", PrincipalID: "usr_a", CapabilityID: rcap})
	if got || !errors.Is(err, trustport.ErrNoPool) {
		t.Fatalf("%v, %v; want false and ErrNoPool (no login for the tenant)", got, err)
	}
}

func TestNewTenantRatesRefusesAMissingPart(t *testing.T) {
	for name, build := range map[string]func() (*trustport.Rates, error){
		"no pools": func() (*trustport.Rates, error) { return trustport.NewTenantRates(nil, &tenantLimits{}, time.Second) },
		"no limits": func() (*trustport.Rates, error) {
			return trustport.NewTenantRates(trustport.PoolsOf(nil), nil, time.Second)
		},
		"no timeout": func() (*trustport.Rates, error) {
			return trustport.NewTenantRates(trustport.PoolsOf(nil), &tenantLimits{}, 0)
		},
		"one pack, no limits": func() (*trustport.Rates, error) {
			return trustport.NewRates(trustport.PoolsOf(nil), nil, time.Second)
		},
	} {
		if r, err := build(); r != nil || !errors.Is(err, trustport.ErrConfig) {
			t.Errorf("%s: %v, %v; want ErrConfig", name, r, err)
		}
	}
}

func TestOnePackLimitsAnswerTheDescriptorsLimitForEveryTenant(t *testing.T) {
	one := trustport.OnePackLimits{Pack: limitsFake{rcap: 3}}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		if n, declared, err := one.RateOf(tenant, rcap); n != 3 || !declared || err != nil {
			t.Errorf("%s: %d, %v, %v; want 3, declared", tenant, n, declared, err)
		}
		if n, declared, err := one.RateOf(tenant, rcap2); n != 0 || declared || err != nil {
			t.Errorf("%s: an undeclared capability reads %d, %v, %v", tenant, n, declared, err)
		}
	}
	if _, declared, err := (trustport.OnePackLimits{}).RateOf("ten_aa", rcap); declared || !errors.Is(err, trustport.ErrConfig) {
		t.Fatalf("no pack: %v, %v; want ErrConfig", declared, err)
	}
}
