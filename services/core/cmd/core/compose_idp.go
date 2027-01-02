package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// compose_idp.go mounts the adapter to the enterprise's identity provider (TRU-RELEASE-2b; A2029, A2022, A1787; REQ-SEC-001, REQ-TRU-017 (b) and (d)): as the session Authenticator of the edge and as the
// real standing source of the approval path. Its settings are all given or none (AGENT-16: there is no default for any of them, and the bound on reusing an answer least of all). Some of them is an error and
// the core does not start; none is the core as before, with no real source, so a real tenant in ASSISTED or GOVERNED stops it from starting (checkStandingAtStart). SYNTHETIC tenants keep the synthetic source.

// The settings. EnvIdpMaxAnswerAge and EnvIdpAnswerTimeout are Go durations ("0s" asks the provider every time); the files are read once at start.
const (
	EnvIdpIssuer         = "NOEMA_IDP_ISSUER"
	EnvIdpAudience       = "NOEMA_IDP_AUDIENCE"
	EnvIdpAlg            = "NOEMA_IDP_ALG"             // ES256 or RS256
	EnvIdpTenants        = "NOEMA_IDP_TENANTS"         // the tenants this deployment serves, comma separated
	EnvIdpKeysFile       = "NOEMA_IDP_KEYS_FILE"       // the provider's public keys, a JWKS document
	EnvIdpDirectoryURL   = "NOEMA_IDP_DIRECTORY_URL"   // https, or loopback http
	EnvIdpCredentialFile = "NOEMA_IDP_CREDENTIAL_FILE" // the service credential of the directory: a file, never a value in the environment
	EnvIdpTenantClaim    = "NOEMA_IDP_TENANT_CLAIM"
	EnvIdpGroupsClaim    = "NOEMA_IDP_GROUPS_CLAIM"
	EnvIdpGroupRolesFile = "NOEMA_IDP_GROUP_ROLES_FILE" // a JSON object from group to role
	EnvIdpAnswerTimeout  = "NOEMA_IDP_ANSWER_TIMEOUT"
	EnvIdpMaxAnswerAge   = "NOEMA_IDP_MAX_ANSWER_AGE"
)

var idpEnv = []string{EnvIdpIssuer, EnvIdpAudience, EnvIdpAlg, EnvIdpTenants, EnvIdpKeysFile, EnvIdpDirectoryURL, EnvIdpCredentialFile, EnvIdpTenantClaim, EnvIdpGroupsClaim, EnvIdpGroupRolesFile,
	EnvIdpAnswerTimeout, EnvIdpMaxAnswerAge}

// syntheticSessionEnv are the settings of the synthetic IdP's verifier that cannot stand beside an enterprise provider: two identity sources at once would leave open which one a token is judged by.
var syntheticSessionEnv = []string{edge.EnvKeyFile, edge.EnvKid, edge.EnvAudience, edge.EnvTenants}

// buildIDP builds the adapter from the environment, or returns nil and no error when none of its settings is given. Some of them, or a wrong value, is an error that names the variable and never a file's content.
func buildIDP(env Env, clk clock.Clock) (*oidcidp.Authority, error) {
	var missing []string
	for _, n := range idpEnv {
		if env.Getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) == len(idpEnv) {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("the identity provider configuration is incomplete, missing: %s", strings.Join(missing, ", "))
	}
	for _, n := range syntheticSessionEnv {
		if env.Getenv(n) != "" {
			return nil, fmt.Errorf("%s is set beside the identity provider configuration: one source of sessions only", n)
		}
	}
	if err := refuseSyntheticIdentityOutsideTestAndBench(env); err != nil { // A2239: the synthetic login service's identity stands only in the test and bench profiles
		return nil, err
	}
	read := func(name string) ([]byte, error) {
		raw, err := env.ReadFile(env.Getenv(name))
		if err != nil {
			return nil, fmt.Errorf("%s: cannot read the file: %w", name, err)
		}
		return raw, nil
	}
	limitsRaw, err := env.ReadFile(env.Getenv(edge.EnvLimitsFile))
	if env.Getenv(edge.EnvLimitsFile) == "" || err != nil {
		return nil, fmt.Errorf("%s: the session limits file (the clock skew) is required beside the identity provider configuration", edge.EnvLimitsFile)
	}
	limits, err := session.LoadLimits(strings.NewReader(string(limitsRaw)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", edge.EnvLimitsFile, err)
	}
	credRaw, err := read(EnvIdpCredentialFile)
	if err != nil {
		return nil, err
	}
	credential := strings.TrimSpace(string(credRaw))
	if credential == "" {
		return nil, fmt.Errorf("%s: the file holds no credential", EnvIdpCredentialFile)
	}
	rolesRaw, err := read(EnvIdpGroupRolesFile)
	if err != nil {
		return nil, err
	}
	roles := map[string]session.Role{}
	if err := json.Unmarshal(rolesRaw, &roles); err != nil {
		return nil, fmt.Errorf("%s: not a JSON object from group to role", EnvIdpGroupRolesFile)
	}
	answerTimeout, err := time.ParseDuration(env.Getenv(EnvIdpAnswerTimeout))
	if err != nil {
		return nil, fmt.Errorf("%s: not a duration", EnvIdpAnswerTimeout)
	}
	maxAge, err := time.ParseDuration(env.Getenv(EnvIdpMaxAnswerAge))
	if err != nil {
		return nil, fmt.Errorf("%s: not a duration", EnvIdpMaxAnswerAge)
	}
	tenants := strings.Split(env.Getenv(EnvIdpTenants), ",")
	for _, t := range tenants {
		if t != strings.TrimSpace(t) {
			return nil, fmt.Errorf("%s: a tenant has surrounding whitespace", EnvIdpTenants)
		}
	}
	dir, err := oidcidp.NewHTTPDirectory(env.Getenv(EnvIdpDirectoryURL), nil, func(context.Context) (string, error) { return credential, nil })
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvIdpDirectoryURL, err)
	}
	a, err := oidcidp.New(oidcidp.Config{Issuer: env.Getenv(EnvIdpIssuer), Audience: env.Getenv(EnvIdpAudience), Alg: env.Getenv(EnvIdpAlg), Tenants: tenants, MaxLifetime: session.CeilingLifetime,
		Skew: limits.ClockSkew, Clock: clk, Mapping: oidcidp.GroupMapping{TenantClaim: env.Getenv(EnvIdpTenantClaim), GroupsClaim: env.Getenv(EnvIdpGroupsClaim), Roles: roles}, Directory: dir,
		MaxAnswerAge: maxAge, AnswerTimeout: answerTimeout})
	if err != nil {
		return nil, fmt.Errorf("identity provider configuration: %w", err)
	}
	keys, err := read(EnvIdpKeysFile)
	if err != nil {
		return nil, err
	}
	if err := a.LoadKeys(keys); err != nil {
		return nil, fmt.Errorf("%s: %w", EnvIdpKeysFile, err)
	}
	return a, nil
}

// idpOrNone is buildIDP with the real clock, for the standing source, which is composed where no clock is passed.
func idpOrNone(env Env) (*oidcidp.Authority, error) { return buildIDP(env, clock.System{}) }

// idpStanding is the real standing source over the adapter: Noema's own suspensions first, then the provider's answer (standing.Real). With no provider configured it is nil, a named gap.
func idpStanding(env Env, susp standing.Suspensions) (confirm.StandingSource, error) {
	a, err := idpOrNone(env)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}
	r, err := standing.NewReal(a, susp)
	if err != nil {
		return nil, err
	}
	return r, nil
}
