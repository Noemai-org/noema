package orchestrator

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// ContinueWithMessage runs a plain-text follow-up in the investigation it belongs to (INP-01, A1973; REQ-INP-004, REQ-INT-004; US-11, PUS-08). t is the follow-up's own recorded input in that
// investigation (Turn.Follows), s the session that sent it, and inv what the store holds after the caller took the investigation for this message: INTERPRETING when it waited for an answer,
// EVALUATING when it waited for a confirmation or a time. The message is interpreted alone and saved as the next version of the intent; everything is then read again and Trust decides on that
// version, so nothing decided on the earlier one is used. priorRef is the version before the message: when the message cannot be understood in EVALUATING, that version is evaluated afresh, so what
// the person was asked is asked again. Any other state is ErrNotResumable and nothing moves.
func (w *WriteRunner) ContinueWithMessage(ctx context.Context, s Session, t Turn, inv Investigation, priorRef string) (Result, error) {
	if err := w.admit(ctx, s, t); err != nil {
		return Result{}, err
	}
	if inv.ID != t.InvestigationID || !t.Follows || priorRef == "" {
		return Result{}, ErrBadTurn
	}
	if inv.State != "INTERPRETING" && inv.State != "EVALUATING" {
		return Result{Investigation: inv}, fmt.Errorf("%w: %s", ErrNotResumable, inv.State)
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	ctx = WithTurnID(ctx, t.RequestID)
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: inv}, w: w}
	in, err := w.p.Interpreter.Interpret(ctx, s, t)
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: interpret: %w", err)
	}
	switch in.Kind {
	case GateFailed:
		if u.inv.State == "INTERPRETING" {
			return u.finish("REJECTED_AT_GATE")
		}
		return u.evaluate(priorRef)
	case NeedsClarification:
		return u.askUnresolved(in.IntentRef)
	case Admitted:
	default:
		return u.result(""), fmt.Errorf("%w: interpretation kind %q", ErrBadPortAnswer, in.Kind)
	}
	if u.inv.State == "INTERPRETING" {
		if err := u.move("EVALUATING"); err != nil {
			return u.result(""), err
		}
	}
	return u.evaluate(in.IntentRef)
}
