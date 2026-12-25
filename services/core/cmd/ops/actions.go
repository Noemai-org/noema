package main

// The person's own token path of the ops process (UI-08 slice 2; REQ-TRU-017, REQ-SEC-001, REQ-OPS-002; INV-12, INV-16; AGENT-16; A2021, A2022, A2023, A2025). The settings of the enterprise's identity
// provider are all given or none. With none, no person's act is accepted: a stop still works with the certificate alone and a release is refused for every caller (A2023). The check of the token is the
// console's one fixed-algorithm check (console/oidc), taken with the tenant of the route; the permissions are the enterprise's groups, mapped by the same file the console reads (console/access).

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/cmd/ops/opsmodes"
	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// The settings of the person's token path: all required together, none with a default, the three-part fresh-login policy included (A2138.2).
const (
	EnvOIDCIssuer             = "NOEMA_OPS_OIDC_ISSUER"
	EnvOIDCClientID           = "NOEMA_OPS_OIDC_CLIENT_ID"
	EnvOIDCAlg                = "NOEMA_OPS_OIDC_ALG"
	EnvOIDCKeysFile           = "NOEMA_OPS_OIDC_KEYS_FILE"
	EnvOIDCGroupsClaim        = "NOEMA_OPS_OIDC_GROUPS_CLAIM"
	EnvOIDCPermissionMapFile  = "NOEMA_OPS_OIDC_PERMISSION_MAP_FILE"
	EnvOIDCMaxLifetimeSeconds = "NOEMA_OPS_OIDC_MAX_LIFETIME_SECONDS"
	EnvOIDCSkewSeconds        = "NOEMA_OPS_OIDC_SKEW_SECONDS"
	EnvOIDCFreshMaxAgeSeconds = "NOEMA_OPS_OIDC_FRESH_MAX_AGE_SECONDS"
	EnvOIDCFreshAllowedAMR    = "NOEMA_OPS_OIDC_FRESH_ALLOWED_AMR"
	EnvOIDCFreshPossessionAMR = "NOEMA_OPS_OIDC_FRESH_POSSESSION_AMR"
	maxPublicFile             = 1 << 20
)

type actionSettings struct {
	issuer, clientID, alg, keysFile, groupsClaim, permissionMap string
	maxLifetime, skew, freshMaxAge                              time.Duration
	allowedAMR, possessionAMR                                   []string
}

func loadActionSettings(env Env) (*actionSettings, error) {
	required := []string{EnvOIDCIssuer, EnvOIDCClientID, EnvOIDCAlg, EnvOIDCKeysFile, EnvOIDCGroupsClaim, EnvOIDCPermissionMapFile, EnvOIDCMaxLifetimeSeconds, EnvOIDCSkewSeconds, EnvOIDCFreshMaxAgeSeconds, EnvOIDCFreshAllowedAMR, EnvOIDCFreshPossessionAMR}
	var missing []string
	any := false
	for _, n := range required {
		if env.Getenv(n) == "" {
			missing = append(missing, n)
		} else {
			any = true
		}
	}
	amrA, amrP := env.Getenv(EnvOIDCFreshAllowedAMR), env.Getenv(EnvOIDCFreshPossessionAMR)
	if !any {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("ops: the person token settings are all given or none, and these are missing: %v", missing)
	}
	s := &actionSettings{issuer: env.Getenv(EnvOIDCIssuer), clientID: env.Getenv(EnvOIDCClientID), alg: env.Getenv(EnvOIDCAlg), keysFile: env.Getenv(EnvOIDCKeysFile),
		groupsClaim: env.Getenv(EnvOIDCGroupsClaim), permissionMap: env.Getenv(EnvOIDCPermissionMapFile)}
	if s.alg != "ES256" && s.alg != "RS256" {
		return nil, fmt.Errorf("ops: %s must be ES256 or RS256", EnvOIDCAlg)
	}
	if !issuerRe.MatchString(s.issuer) {
		return nil, fmt.Errorf("ops: %s must be printable text with no space", EnvOIDCIssuer)
	}
	for _, d := range []struct {
		name string
		to   *time.Duration
		zero bool
	}{{EnvOIDCMaxLifetimeSeconds, &s.maxLifetime, false}, {EnvOIDCSkewSeconds, &s.skew, true}, {EnvOIDCFreshMaxAgeSeconds, &s.freshMaxAge, false}} {
		raw := env.Getenv(d.name)
		n, err := strconv.Atoi(raw)
		ok := (wholeRe.MatchString(raw) || (d.zero && skewRe.MatchString(raw))) && err == nil
		if !ok {
			return nil, fmt.Errorf("ops: %s must be a whole number of seconds%s", d.name, map[bool]string{true: ", zero or more", false: ", positive"}[d.zero])
		}
		*d.to = time.Duration(n) * time.Second
	}
	if s.maxLifetime > session.CeilingLifetime || s.freshMaxAge > session.CeilingLifetime {
		return nil, fmt.Errorf("ops: %s and %s are at most the 15 minute ceiling of the session tokens", EnvOIDCMaxLifetimeSeconds, EnvOIDCFreshMaxAgeSeconds)
	}
	if s.skew >= s.maxLifetime {
		return nil, fmt.Errorf("ops: %s must be below %s", EnvOIDCSkewSeconds, EnvOIDCMaxLifetimeSeconds)
	}
	var err error
	if s.allowedAMR, err = factors(amrA, EnvOIDCFreshAllowedAMR); err != nil {
		return nil, err
	}
	if s.possessionAMR, err = factors(amrP, EnvOIDCFreshPossessionAMR); err != nil {
		return nil, err
	}
	for _, f := range s.possessionAMR {
		if !slices.Contains(s.allowedAMR, f) {
			return nil, fmt.Errorf("ops: every factor of %s must also be in %s", EnvOIDCFreshPossessionAMR, EnvOIDCFreshAllowedAMR)
		}
	}
	return s, nil
}

// buildActions makes the verifier of a person's act from the settings: the provider's keys and its one algorithm, and the enterprise's map of groups to permissions.
func buildActions(env Env, clk clock.Clock, s *actionSettings) (*operator.Standard, error) {
	if env.ReadFile == nil {
		return nil, errors.New("ops: the key reader is not configured")
	}
	keys, err := env.ReadFile(s.keysFile)
	if err != nil || len(keys) > maxPublicFile {
		return nil, fmt.Errorf("ops: %s cannot be read within the bound", EnvOIDCKeysFile)
	}
	mapDoc, err := env.ReadFile(s.permissionMap)
	if err != nil || len(mapDoc) > maxPublicFile {
		return nil, fmt.Errorf("ops: %s cannot be read within the bound", EnvOIDCPermissionMapFile)
	}
	groups, err := access.Load(bytes.NewReader(mapDoc))
	if err != nil {
		return nil, fmt.Errorf("ops: %s: %w", EnvOIDCPermissionMapFile, err)
	}
	v, err := oidc.NewVerifier(oidc.VerifierConfig{Issuer: s.issuer, ClientID: s.clientID, Alg: s.alg, GroupsClaim: s.groupsClaim, Keys: keys, MaxLifetime: s.maxLifetime, Skew: s.skew, Clock: clk})
	if err != nil {
		return nil, fmt.Errorf("ops: the person token settings are not usable: %w", err)
	}
	std, err := operator.NewStandard(operator.StandardConfig{Reader: opsmodes.TokenReader{V: v}, Permissions: groups.Permissions, Clock: clk,
		Policy: operator.Policy{MaxAge: s.freshMaxAge, AllowedAMR: s.allowedAMR, PossessionAMR: s.possessionAMR}})
	if err != nil {
		return nil, fmt.Errorf("ops: the person token settings are not usable: %w", err)
	}
	return std, nil
}

// actionVerifierOf is the verifier of the process: none without the settings. It returns a nil interface then, never an interface that holds a nil pointer: the listener reads a nil Actions as "no person's
// act is accepted".
func actionVerifierOf(env Env, clk clock.Clock, s settings) (opslistener.ActionVerifier, error) {
	if s.actions == nil {
		return nil, nil
	}
	std, err := buildActions(env, clk, s.actions)
	if err != nil {
		return nil, err
	}
	return std, nil
}
