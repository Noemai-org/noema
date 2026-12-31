package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/orchestrator/held/decidestore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// EnvHeldReasonMax is the most characters of the operator's words on a decision on a held action: the enterprise's value, with no default (AGENT-16). It is optional as a whole: without it the process serves
// no decision route, and with a value that is not a whole positive number it does not start.
const EnvHeldReasonMax = "NOEMA_OPS_HELD_REASON_MAX"

var heldMaxRe = regexp.MustCompile(`\A[1-9][0-9]{0,5}\z`)

// heldReasonMaxOf reads the bound. 0 and no error: the setting is absent, so the route is not served.
func heldReasonMaxOf(env Env) (int, error) {
	raw := env.Getenv(EnvHeldReasonMax)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if !heldMaxRe.MatchString(raw) || err != nil {
		return 0, fmt.Errorf("ops: %s must be a whole positive number of characters", EnvHeldReasonMax)
	}
	return n, nil
}

// heldDecider is the opslistener.HeldDecider of the ops process (UI-08; O9 of docs#485; REQ-TRU-017, REQ-SEC-001; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08; EC-E16). The token is verified for this
// tenant and this exact decision (the action, the version shown, the decision, a hash of the words, the attestation), the permission it needs is checked (an override has its own), every decision that
// is not a read needs a STEP_UP sign-in, and the token is spent in the transaction that records the decision: both happen or neither does, so a refused decision burns no token. The operator is the token's
// and nobody else (INV-12). Nothing is dispatched here: an override releases the hold to Trust, which decides afresh.
type heldDecider struct {
	verifier *operator.Verifier
	logins   modestore.Logins
	store    *decidestore.Store
	clock    clock.Clock
	timeout  time.Duration
}

var _ opslistener.HeldDecider = (*heldDecider)(nil)

// Decide implements opslistener.HeldDecider.
func (h *heldDecider) Decide(ctx context.Context, tenantID, bearerToken string, d opslistener.HeldDecision) (opslistener.HeldDecided, error) {
	if h == nil || h.verifier == nil || h.logins == nil || h.store == nil || h.clock == nil || h.timeout <= 0 {
		return opslistener.HeldDecided{}, errors.New("ops: the held decider is not configured")
	}
	sum := sha256.Sum256([]byte(d.Reason))
	v, err := h.verifier.VerifyHeld(bearerToken, tenantID, operator.HeldAction{Ref: d.Ref, Version: d.Version, Decision: d.Decision, ReasonHash: "sha256:" + hex.EncodeToString(sum[:]), Observed: d.Observed})
	if err != nil {
		return opslistener.HeldDecided{}, err
	}
	perm, _ := operator.HeldPermission(d.Decision)
	if !slices.Contains(v.Operator.Permissions, perm) {
		return opslistener.HeldDecided{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not take this decision"}
	}
	if d.Decision != string(held.Recheck) && v.Operator.Assurance != modes.AssuranceStepUp {
		return opslistener.HeldDecided{}, &modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "this decision needs a fresh sign-in"}
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	res, err := h.write(ctx, v.Operator, d)
	switch {
	case errors.Is(err, decidestore.ErrNotFound):
		return opslistener.HeldDecided{}, opslistener.ErrHeldNotFound
	case err != nil:
		return opslistener.HeldDecided{}, err
	}
	return opslistener.HeldDecided{HoldRef: res.HoldRef, Decision: string(res.Kind), EventID: res.EventID, DecidedAt: res.DecidedAt, FreshDecision: res.NeedsFreshDecision}, nil
}

func (h *heldDecider) write(ctx context.Context, op modes.Operator, d opslistener.HeldDecision) (res decidestore.Result, err error) {
	login, err := h.logins.For(op.TenantID)
	if err != nil {
		return decidestore.Result{}, fmt.Errorf("ops: no admin login for the tenant: %w", err)
	}
	tx, err := login.Begin(ctx)
	if err != nil {
		return decidestore.Result{}, fmt.Errorf("ops: begin: %w", err)
	}
	defer func() {
		if err != nil {
			rb, stop := context.WithTimeout(context.WithoutCancel(ctx), h.timeout)
			defer stop()
			_ = tx.Rollback(rb) // the first error is the one that matters
		}
	}()
	if err = modestore.SpendToken(ctx, tx, op, h.clock.Now().UTC()); err != nil {
		return decidestore.Result{}, err
	}
	req := held.Request{Kind: held.Kind(d.Decision), Version: d.Version, Reason: d.Reason, Observed: held.Observed(d.Observed)}
	if res, err = h.store.Decide(ctx, tx, op.TenantID, op.PrincipalID, d.Ref, req); err != nil {
		return decidestore.Result{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return decidestore.Result{}, fmt.Errorf("ops: commit: %w", err)
	}
	return res, nil
}

// heldRouteOf is the decision route of the process: none without the operator settings or without the bound of the words, and then a nil interface, as modeRouteOf says. The bound is returned beside it for the
// listener's own configuration.
func heldRouteOf(env Env, clk clock.Clock, s settings, ps pools, app *chain.Appender) (opslistener.HeldDecider, int, error) {
	max, err := heldReasonMaxOf(env)
	if err != nil {
		return nil, 0, err
	}
	if s.modes == nil || max == 0 {
		return nil, 0, nil
	}
	ver, err := operatorVerifier(env, clk, s.modes)
	if err != nil {
		return nil, 0, err
	}
	return &heldDecider{verifier: ver, logins: modeLogins{p: ps}, store: &decidestore.Store{Appender: app, Clock: clk, ReasonMax: max, Mask: redaction.New().MaskIdentifiers}, clock: clk, timeout: s.switchTimeout}, max, nil
}
