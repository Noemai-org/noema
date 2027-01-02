package main

// REC-07 (REQ-AUD-007, REQ-SEC-001; INV-12, INV-17, INV-21; A2241, A2301 to A2306): the operator action that gives anchorcorrect.Correct its one production caller. The route (opslistener) hands this adapter
// the person's own token; the verifier proves the token is for exactly this correction, the corrector checks the permission and the fresh step-up sign-in, and the Record comes first: the token is spent and
// the ANCHOR_CORRECTED event is appended in one transaction before the signed correction is put in the store. The tenant is the route's, never the body's.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorcorrect"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

var _ opslistener.AnchorCorrector = (*anchorCorrector)(nil)

type anchorCorrector struct {
	verifier  *operator.Verifier
	corrector anchorcorrect.Corrector // its Recorder is set per request, from the token
	recorder  anchorcorrect.PersonRecorder
	timeout   time.Duration
}

func (a *anchorCorrector) Correct(ctx context.Context, tenantID, bearer string, req opslistener.AnchorCorrection) (opslistener.AnchorCorrectionResult, error) {
	if a == nil || a.verifier == nil || a.timeout <= 0 {
		return opslistener.AnchorCorrectionResult{}, errors.New("ops: the anchor correction is not configured")
	}
	v, err := a.verifier.VerifyCorrect(bearer, tenantID, req.WrongKey, req.WrongVersionID, req.Reason)
	if err != nil {
		return opslistener.AnchorCorrectionResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	actor := anchorcorrect.Actor{PrincipalID: strings.TrimPrefix(v.Operator.PrincipalID, "operator:"), TenantID: tenantID, Permissions: v.Operator.Permissions, Assurance: string(v.Operator.Assurance)}
	c := a.corrector
	rec := &spendingRecorder{person: a.recorder, tokenID: v.Operator.TokenID}
	c.Recorder = rec
	res, err := c.Correct(ctx, actor, anchorcorrect.Request{WrongKey: req.WrongKey, WrongVersionID: req.WrongVersionID, Reason: req.Reason})
	if err != nil {
		return opslistener.AnchorCorrectionResult{}, answerOf(err, rec)
	}
	return opslistener.AnchorCorrectionResult{Key: res.Key, VersionID: res.VersionID}, nil
}

// spendingRecorder is the corrector's Recorder for one request: it spends the person's token and appends the event in one transaction, and keeps whether the token had been spent already, because
// the corrector reports every Record failure as one error.
type spendingRecorder struct {
	person   anchorcorrect.PersonRecorder
	tokenID  string
	replayed bool
}

func (r *spendingRecorder) RecordCorrection(ctx context.Context, actor anchorcorrect.Actor, c anchor.Correction) error {
	err := r.person.RecordCorrectionSpending(ctx, actor, c, r.tokenID)
	r.replayed = errors.Is(err, anchorcorrect.ErrTokenReplayed)
	return err
}

// answerOf turns the corrector's errors into the route's: a refusal the person can read, a request or a missing anchor, the recorded-and-not-stored answer, or a fault.
func answerOf(err error, rec *spendingRecorder) error {
	switch {
	case errors.Is(err, anchorcorrect.ErrNotAuthorised):
		return &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not correct an anchor"}
	case errors.Is(err, anchorcorrect.ErrNotStepUp):
		return &modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "a correction needs a fresh sign-in"}
	case errors.Is(err, anchorcorrect.ErrRequest):
		return opslistener.ErrCorrectionRequest
	case errors.Is(err, anchorcorrect.ErrNoSuchAnchor):
		return opslistener.ErrCorrectionNoAnchor
	case errors.Is(err, anchorcorrect.ErrNotStored):
		return opslistener.ErrCorrectionNotStored
	case errors.Is(err, anchorcorrect.ErrNotRecorded) && rec.replayed:
		return &modes.Refusal{Code: modes.CodeTokenReplayed, Reason: "the operator token has been used"}
	}
	return err
}
