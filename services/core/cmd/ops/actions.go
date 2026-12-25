package main

// The person's own token path of the ops process (UI-08 slice 2; REQ-TRU-017, REQ-SEC-001, REQ-OPS-002; INV-12, INV-16; AGENT-16; A2021, A2022, A2023, A2025). The settings of the enterprise's identity
// provider are all given or none. With none, no person's act is accepted: a stop still works with the certificate alone and a release is refused for every caller (A2023). The check of the token is the
// console's one fixed-algorithm check (console/oidc), taken with the tenant of the route; the permissions are the enterprise's groups, mapped by the same file the console reads (console/access).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// The settings of the person's token path. All but the two factor lists are required together; the factor lists are both or neither.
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
	required := []string{EnvOIDCIssuer, EnvOIDCClientID, EnvOIDCAlg, EnvOIDCKeysFile, EnvOIDCGroupsClaim, EnvOIDCPermissionMapFile, EnvOIDCMaxLifetimeSeconds, EnvOIDCSkewSeconds, EnvOIDCFreshMaxAgeSeconds}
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
	if !any && amrA == "" && amrP == "" {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("ops: the person token settings are all given or none, and these are missing: %v", missing)
	}
	if (amrA == "") != (amrP == "") {
		return nil, fmt.Errorf("ops: %s and %s are both given or neither", EnvOIDCFreshAllowedAMR, EnvOIDCFreshPossessionAMR)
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
	if amrA != "" {
		var err error
		if s.allowedAMR, err = factors(amrA, EnvOIDCFreshAllowedAMR); err != nil {
			return nil, err
		}
		if s.possessionAMR, err = factors(amrP, EnvOIDCFreshPossessionAMR); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// tokenReader is operator.IDTokenReader over the console's one check of an ID token.
type tokenReader struct{ v *oidc.Verifier }

func (t tokenReader) Read(token, nonce, tenantID string) (operator.IDClaims, error) {
	id, err := t.v.Verify(token, nonce, tenantID)
	if err != nil {
		if oidc.Reason(err) == oidc.ReasonNonce {
			return operator.IDClaims{}, operator.ErrNotForThisRequest // authentic, for this tenant, and bound to another action
		}
		return operator.IDClaims{}, err
	}
	return operator.IDClaims{Subject: id.Subject, Groups: id.Groups, AMR: id.AMR, AuthTime: id.AuthTime, ExpiresAt: id.ExpiresAt}, nil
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
	std, err := operator.NewStandard(operator.StandardConfig{Reader: tokenReader{v}, Permissions: groups.Permissions, Clock: clk,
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

// ChangeVerified implements opslistener.VerifiedModeChanger: the operator is what a verified token proved; the once-only ID is spent in the change's own transaction by the store.
func (m *modeChanger) ChangeVerified(ctx context.Context, correlationID, tenantID string, op modes.Operator, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	if m == nil || m.store == nil || op.TenantID != tenantID {
		return opslistener.ModeChange{}, errors.New("ops: the mode changer is not configured")
	}
	r, err := modes.RequestOf(req)
	if err != nil {
		return opslistener.ModeChange{}, &modes.Refusal{Code: modes.CodeInvalid, Reason: "the request is not a mode change"}
	}
	res, err := m.store.Set(ctx, correlationID, op, r)
	if err != nil {
		return opslistener.ModeChange{}, err
	}
	capped := make([]string, 0, len(res.CappedBy))
	for _, c := range res.CappedBy {
		capped = append(capped, string(c))
	}
	return opslistener.ModeChange{Version: res.Config.Version, Change: string(res.Direction), EffectiveMode: res.Effective.String(), CappedBy: capped}, nil
}

var _ opslistener.VerifiedModeChanger = (*modeChanger)(nil)
var _ opslistener.ModeViews = (*modeChanger)(nil)

// Preview implements opslistener.ModeViews: the decision's own answer, in the wire words.
func (m *modeChanger) Preview(ctx context.Context, tenantID string, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	if m == nil || m.store == nil {
		return opsview.ModePreview{}, errors.New("ops: the mode changer is not configured")
	}
	r, err := modes.RequestOf(req)
	if err != nil {
		return opsview.ModePreview{}, err
	}
	p, err := m.store.Preview(ctx, tenantID, r)
	if err != nil {
		return opsview.ModePreview{}, err
	}
	return previewOf(p), nil
}

func previewOf(p modestore.Preview) opsview.ModePreview {
	out := opsview.ModePreview{Seen: p.Seen, Before: p.Before.String(), BeforeEffective: p.BeforeEffective.String(), Change: string(p.Change), After: p.After.String(), AfterEffective: p.AfterEffective.String(),
		CappedBy: []string{}, FreshLoginRequired: p.FreshLoginRequired}
	for _, c := range p.CappedBy {
		out.CappedBy = append(out.CappedBy, string(c))
	}
	if p.Refusal != nil {
		out.Refusal = &opsview.Refusal{Code: string(p.Refusal.Code)} // the code only: the sentence is the core's, and what a person reads is the console's
	}
	return out
}

// Facts implements opslistener.ModeViews: the facts of each capability the pack declares, read the way the decision reads them.
func (m *modeChanger) Facts(ctx context.Context, tenantID string) (opsview.FactsAnswer, error) {
	if m == nil || m.store == nil || m.clock == nil {
		return opsview.FactsAnswer{}, errors.New("ops: the mode changer is not configured")
	}
	out := opsview.FactsAnswer{AsOf: m.clock.Now().UTC().Format(time.RFC3339), Capabilities: []opsview.Facts{}}
	if m.lister == nil {
		return out, nil
	}
	for _, c := range m.lister.Capabilities() {
		f, err := m.store.Facts(ctx, tenantID, c.ID)
		if err != nil {
			return opsview.FactsAnswer{}, err
		}
		out.Capabilities = append(out.Capabilities, factsOf(c.Label, f, m.clock.Now()))
	}
	return out, nil
}

func factsOf(label string, f modestore.Facts, now time.Time) opsview.Facts {
	out := opsview.Facts{CapabilityID: f.CapabilityID, Label: label, Synthetic: f.Synthetic, CapPack: f.Caps.Pack.String(), CapTier: f.Caps.Tier.String(), CapPolicy: f.Caps.Policy.String(),
		EvidenceNeeded: !f.Synthetic, EvidenceMet: f.GovernedRefusal == nil, RealStanding: f.RealStanding, KillSwitchOn: f.KillSwitchOn,
		SettingMode: modes.Off.String(), Effective: f.Effective.String(), CappedBy: []string{}}
	for _, c := range f.CappedBy {
		out.CappedBy = append(out.CappedBy, string(c))
	}
	if c := f.Current; c != nil {
		out.SettingVersion, out.SettingMode, out.ChangedBy, out.ChangedAt = c.Version, c.Requested().String(), c.ChangedBy, c.ChangedAt.UTC().Format(time.RFC3339)
		if !c.Window.NotBefore.IsZero() {
			out.NotBefore = c.Window.NotBefore.UTC().Format(time.RFC3339)
		}
		if !c.Window.NotAfter.IsZero() {
			out.NotAfter = c.Window.NotAfter.UTC().Format(time.RFC3339)
		}
	}
	if f.Connector != nil {
		out.ConnectorKnown, out.ConnectorID, out.ConnectorFound, out.ConnectorTier = true, f.Connector.ConnectorID, f.Connector.Found, f.Connector.Tier
		if f.Connector.Found {
			out.ConnectorUntil = f.Connector.ValidUntil.UTC().Format(time.RFC3339)
			out.ConnectorExpiry = !now.Before(f.Connector.ValidUntil)
		}
	}
	return out
}
