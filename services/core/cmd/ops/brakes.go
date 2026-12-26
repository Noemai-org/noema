package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// brakeClearer is the opslistener.BrakeClearer of the ops process (EXE-12; REQ-EXE-008, REQ-AUD-001; INV-03, INV-12; A1959, A2165). The token is verified against this tenant and this scope, or the
// tenant's own switch (A2268). Whether the person may clear, and has a fresh sign-in (STEP_UP), is read from it here and decided by the control plane, so with no step-up policy nobody clears (AGENT-16). The
// token is spent in the transaction that clears and records who did it.
type brakeClearer struct {
	verifier *operator.Verifier
	brakes   *controlplane.Switch
}

var _ opslistener.BrakeClearer = (*brakeClearer)(nil)

// Clear implements opslistener.BrakeClearer. A person who is known and may not clear is recorded as a refused clear; when the Record cannot take that, the caller learns of the fault and not of the refusal.
func (b *brakeClearer) Clear(ctx context.Context, tenantID, correlationID, bearerToken string, scope brake.Scope) error {
	if b == nil || b.verifier == nil || b.brakes == nil {
		return errors.New("ops: the brake clearer is not configured")
	}
	v, err := b.verifier.VerifyBrakeClear(bearerToken, tenantID, string(scope.Kind), scope.Key)
	if err != nil {
		return err
	}
	caller := controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: strings.TrimPrefix(v.Operator.PrincipalID, "operator:"), Person: &controlplane.Person{TokenID: v.Operator.TokenID,
		MayClear: slices.Contains(v.Operator.Permissions, operator.PermissionBrakeClear), FreshSignIn: v.Operator.Assurance == modes.AssuranceStepUp}}
	if scope.Kind == brake.Tenant {
		err = b.brakes.Clear(ctx, tenantID, correlationID, caller)
	} else {
		err = b.brakes.Disengage(ctx, tenantID, correlationID, scope, caller)
	}
	switch err { // the refusal itself and not one joined with a fault: a refusal the Record could not take is the fault
	case controlplane.ErrNotPermitted:
		return &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not release what was stopped"}
	case controlplane.ErrStepUpRequired:
		return &modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "a release needs a fresh sign-in"}
	case controlplane.ErrTokenReplayed:
		return &modes.Refusal{Code: modes.CodeTokenReplayed, Reason: "the operator token has been used"}
	}
	return err
}

// brakeClearsOf is the clearer of the process: none without the operator settings, and then a nil interface, as modeRouteOf says.
func brakeClearsOf(env Env, clk clock.Clock, s settings, sw *controlplane.Switch) (opslistener.BrakeClearer, error) {
	if s.modes == nil {
		return nil, nil
	}
	ver, err := operatorVerifier(env, clk, s.modes)
	if err != nil {
		return nil, err
	}
	return &brakeClearer{verifier: ver, brakes: &controlplane.Switch{Logins: sw.Logins, Appender: sw.Appender, Timeout: sw.Timeout, Clock: clk}}, nil
}
