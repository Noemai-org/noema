package main

// compose_idp_profile.go (A2239, A2222, A2242; REQ-SEC-001, AGENT-16, AGENT-25): the environment profile the core runs in. The core reads it for one purpose here: the SYNTHETIC login service's identity stands
// only in the test and bench profiles. The check is on the identity, never on a number: no threshold, TTL or bound is judged here (AGENT-16). The synthetic service has two marks, either of which refuses it
// alone: its issuer is a host under the reserved ".invalid" top-level name (RFC 2606: it can never resolve, so no enterprise provider has one), and its directory is plain http on a loopback address (a real
// provider's directory is https; the adapter allows loopback http for the bench only).

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
)

// EnvProfile names the environment profile (the same variable the model service reads). It is not required by the core; only a synthetic identity provider needs it to be exactly "test" or "bench".
const EnvProfile = "NOEMA_PROFILE"

// syntheticProfiles are the only profiles in which the synthetic login service's identity stands (A2239). The match is exact: case, padding and lists do not count.
var syntheticProfiles = map[string]bool{"test": true, "bench": true}

// refuseSyntheticIdentityOutsideTestAndBench returns an error that names the setting, never its value, when the issuer or the directory address is the synthetic login service's and the profile is not test
// or bench. An unset profile is not one of them.
func refuseSyntheticIdentityOutsideTestAndBench(env Env) error {
	if syntheticProfiles[env.Getenv(EnvProfile)] {
		return nil
	}
	if syntheticIssuer(env.Getenv(EnvIdpIssuer)) {
		return fmt.Errorf("%s: the issuer is the synthetic login service's, which stands only when %s is test or bench", EnvIdpIssuer, EnvProfile)
	}
	if loopbackHTTP(env.Getenv(EnvIdpDirectoryURL)) {
		return fmt.Errorf("%s: a directory in the clear on a loopback address is the synthetic login service's, which stands only when %s is test or bench", EnvIdpDirectoryURL, EnvProfile)
	}
	return nil
}

// syntheticIssuer reports whether the issuer's host is "invalid" or under ".invalid", in any case and with or without a final dot. An issuer that cannot be parsed has no host and is left to the adapter.
func syntheticIssuer(issuer string) bool {
	u, err := url.Parse(issuer)
	if err != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return host == "invalid" || strings.HasSuffix(host, ".invalid")
}

// loopbackHTTP reports whether the address is plain http on a loopback host (the adapter's own rule of what is loopback: "localhost" or a loopback IP).
func loopbackHTTP(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil || strings.ToLower(u.Scheme) != "http" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// refuseSyntheticIdentityForARealTenant is the second half of the A2239 guard (SR2 on noema#1865; REQ-SEC-001, INV-12): where the core reads its tenants' classes at start, a core that is set to the synthetic
// login service's identity refuses to start when any tenant it serves is not of the SYNTHETIC class (an unknown class is real). It never reads a value: the error names the tenants. A core with no
// synthetic identity, or with no identity provider at all, is not judged here.
func refuseSyntheticIdentityForARealTenant(ctx context.Context, env Env, f standing.Classes, tenants []string) error {
	if !syntheticIssuer(env.Getenv(EnvIdpIssuer)) && !loopbackHTTP(env.Getenv(EnvIdpDirectoryURL)) {
		return nil
	}
	var real []string
	for _, tenant := range tenants {
		class, err := f.ClassOf(ctx, tenant)
		if err != nil {
			return fmt.Errorf("the class of tenant %s could not be read, and the synthetic login service's identity stands only for synthetic tenants: %w", tenant, err)
		}
		if class != standing.ClassSynthetic {
			real = append(real, tenant)
		}
	}
	if len(real) > 0 {
		sort.Strings(real)
		return fmt.Errorf("the synthetic login service's identity stands only for synthetic tenants; not synthetic: %s", strings.Join(real, ", "))
	}
	return nil
}

// checkSyntheticIdentityAtStart is the start-up form of refuseSyntheticIdentityForARealTenant over the tenants' Trust logins, bounded the way checkStandingAtStart is. It reads no class unless the identity is
// the synthetic login service's.
func checkSyntheticIdentityAtStart(ctx context.Context, env Env, pg *standing.Pg, logins map[string]*pgxpool.Pool, timeout time.Duration) error {
	if pg == nil {
		return nil
	}
	tenants := make([]string, 0, len(logins))
	for t := range logins {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	c, cancel := context.WithTimeout(ctx, timeout*time.Duration(len(tenants)+1))
	defer cancel()
	return refuseSyntheticIdentityForARealTenant(c, env, pg, tenants)
}
