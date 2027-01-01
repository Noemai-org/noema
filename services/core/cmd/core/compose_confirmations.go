package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	idgen "github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// compose_confirmations.go wires the confirmation route (REQ-TRU-009; INV-11, INV-12, INV-25, AGENT-16; A341, A724): the store is trustpg2.Requests over each tenant's own Trust login,
// its Record events are appended by RecordEvents over the core-trust appender in the answer's own transaction (the Record first), and the store's calls are bounded by a required setting.

// EnvConfirmationTimeout bounds one call of the confirmation store, in whole milliseconds. Required, no default (AGENT-16).
const EnvConfirmationTimeout = "NOEMA_CONFIRMATION_TIMEOUT_MS"

// confirmationStores is one store per tenant: a tenant with no login has none and finds nothing (INV-11).
type confirmationStores map[string]trustpg2.Requests

// Lookup finds the request for this tenant only; a tenant with no store answers not found, never another tenant's row.
func (s confirmationStores) Lookup(ctx context.Context, tenant, requestID string) (confirm.StoredRequest, bool, error) {
	r, ok := s[tenant]
	if !ok {
		return confirm.StoredRequest{}, false, nil
	}
	return r.Lookup(ctx, tenant, requestID)
}

// IntentOf reads the correlation and intent reference of a request in the tenant's own store; a tenant with no store finds nothing.
func (s confirmationStores) IntentOf(ctx context.Context, tenant, requestID string) (string, string, bool, error) {
	r, ok := s[tenant]
	if !ok {
		return "", "", false, nil
	}
	return r.IntentOf(ctx, tenant, requestID)
}

// Answer records the answer in the tenant's own store; the identity, roles and kind are the session's (INV-12). The store's conflicts are mapped to the route's errors.
func (s confirmationStores) Answer(ctx context.Context, a ConfirmationAnswerInput) (string, error) {
	r, ok := s[a.TenantID]
	if !ok {
		return "", errors.New("cmd/core: no confirmation store for this tenant")
	}
	id, err := r.Answer(ctx, trustpg2.AnswerInput{TenantID: a.TenantID, RequestID: a.RequestID, ApproverID: a.ApproverID, Roles: a.Roles, Response: a.Response, ApproverKind: a.ApproverKind, ApprovalJTI: a.ApprovalJTI, Approval: a.Approval, StandingLabel: a.StandingLabel})
	return id, mapConfirmationError(err)
}

// NoteRefusal records a refusal in the tenant's own store, once for each principal and request (A1789). A tenant with no store records nothing.
func (s confirmationStores) NoteRefusal(ctx context.Context, f ConfirmationRefusal) (bool, error) {
	r, ok := s[f.TenantID]
	if !ok {
		return false, errors.New("cmd/core: no confirmation store for this tenant")
	}
	ok, err := r.NoteRefusal(ctx, trustpg2.RefusalInput{TenantID: f.TenantID, RequestID: f.RequestID, PrincipalID: f.PrincipalID, PrincipalKind: f.PrincipalKind, Reason: confirm.RefusalApproverNotEligible})
	return ok, mapConfirmationError(err)
}

// mapConfirmationError maps the store's already-answered, expired, replayed-token, self-approval and principal-with-a-colon errors to the route's; any other error is passed on unchanged.
func mapConfirmationError(err error) error {
	switch {
	case errors.Is(err, trustpg2.ErrAlreadyAnswered):
		return fmt.Errorf("%w", ErrConfirmationAnswered)
	case errors.Is(err, trustpg2.ErrRequestExpired):
		return fmt.Errorf("%w", ErrConfirmationExpired)
	case errors.Is(err, trustpg2.ErrApprovalReplayed):
		return fmt.Errorf("%w", ErrApprovalReplayed)
	case errors.Is(err, trustpg2.ErrSelfApproval):
		return fmt.Errorf("%w", ErrConfirmationSelfApproval)
	case errors.Is(err, trustpg2.ErrPrincipalForm): // a colon is one of these
		return fmt.Errorf("%w", ErrConfirmationPrincipalForm)
	}
	return err
}

// buildConfirmations builds the route's config. Without the bound, the logins or the appender it is a named gap; a bound that is present and invalid is the error (no value in it).
func buildConfirmations(env Env, clk clock.Clock, gen *idgen.Generator, logins map[string]*pgxpool.Pool, app *chain.Appender, log *slog.Logger) (*confirmationRouteConfig, string, error) {
	if env.Getenv(EnvConfirmationTimeout) == "" {
		return nil, "confirmations: " + EnvConfirmationTimeout + " missing", nil
	}
	timeout, err := recorderSettingMS(env, EnvConfirmationTimeout)
	if err != nil {
		return nil, "", err
	}
	if len(logins) == 0 || app == nil || gen == nil || clk == nil {
		return nil, "confirmations: the Trust logins, the appender or the clock are not built", nil
	}
	// A2276: an answer is stored only for a request Trust signed, so the route needs what verifies it: Trust's public key directory and the rotation overlap. Without them the route is a named gap.
	verifier, verr := newRequestVerifier(env)
	if verr != nil {
		return nil, "confirmations: " + verr.Error(), nil
	}
	stores := confirmationStores{}
	for tenant, pool := range logins {
		stores[tenant] = trustpg2.Requests{Pool: pool, IDs: gen, Events: trustpg2.RecordEvents{Appender: app}, Verifier: verifier}
	}
	cfg := &confirmationRouteConfig{Requests: kindStores{confirmationStores: stores, Timeout: timeout}, Answers: stores, Clock: clk, Timeout: timeout, Logger: log, Refusals: stores}
	router, _, err := composeStanding(env, logins, timeout)
	if err != nil {
		return nil, "", err
	}
	if router != nil { // nil is "no source": the route refuses every answer (A1787)
		cfg.Standing, cfg.Labels = router, router
	}
	return cfg, "", nil
}

// buildConfirmationRoute sets Components.Confirmations over the tenants' Trust logins and the core-trust appender, on whichever path builds Trust. Without the appender key, the bound or the
// logins the route is not built and /readyz names it; an invalid setting is the error. It sets nothing when the route is already set.
func buildConfirmationRoute(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, logins map[string]*pgxpool.Pool, logger *slog.Logger, start standingStartCheck, routeStart routeStartCheck, procObs *obsMetrics, c *Components) error {
	gen, ok := ids.(*idgen.Generator)
	if !ok || c.Confirmations != nil {
		return nil
	}
	var app *chain.Appender
	ring, _, err := decisionSigningRing(env)
	if err != nil {
		return err
	}
	if ring != nil {
		app = procObs.appender(&chain.Appender{Clock: clk, IDs: ids, Signers: map[string]chain.Signer{trustRecordIdentity: ring}}) // SEC-24: reports a signing refusal to the outage tracker
	}
	cfg, why, err := buildConfirmations(env, clk, gen, logins, app, logger)
	if err != nil {
		return err
	}
	c.Confirmations = cfg
	if cfg == nil { // A2276: a route that cannot verify what Trust signed is not built; /readyz says which of the two key settings is missing
		c.ConfirmationsUnbuilt = missingConfirmationKeySettings(env)
		// A2136: the route is not built; a real tenant needs it, and the core does not start without it
		if routeStart == nil {
			routeStart = checkConfirmationRouteAtStart
		}
		if err := routeStart(ctx, env, logins, why); err != nil {
			return err
		}
	}
	if cfg != nil && cfg.Standing != nil { // A1787: the core does not start with a real tenant in ASSISTED or GOVERNED and no real source
		router, pg, err := composeStanding(env, logins, cfg.Timeout)
		if err != nil {
			return err
		}
		if start == nil {
			start = func(ctx context.Context, router *standing.Router, pg *standing.Pg, logins map[string]*pgxpool.Pool, timeout time.Duration) error {
				if err := checkStandingAtStart(ctx, router, pg, logins, timeout); err != nil {
					return err
				}
				return checkSyntheticIdentityAtStart(ctx, env, pg, logins, timeout) // A2239 and SR2 on noema#1865
			}
		}
		if err := start(ctx, router, pg, logins, cfg.Timeout); err != nil {
			return err
		}
	}
	return nil
}

// missingConfirmationKeySettings names the settings, of the two that the verification of Trust's request signatures needs (A2276), that the deployment does not hold. Fixed names, never a value.
func missingConfirmationKeySettings(env Env) []string {
	var out []string
	for _, n := range []string{EnvGrantPublicKeyDir, EnvGrantKeyMaxActive} {
		if env.Getenv(n) == "" {
			out = append(out, n)
		}
	}
	return out
}
