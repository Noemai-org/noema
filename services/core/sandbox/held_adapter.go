package sandbox

import (
	"context"
	"errors"
	"fmt"
)

// The held store on the confirmation store (R41, R31, R20; INV-03, INV-12, INV-17, AGENT-16, AGENT-22). A held action of a sandbox is a hold of the core. This adapter lists them from a paged store read, and carries the decision of
// the workspace's Administrator to the confirmation store's decider with a token for that exact decision. It decides nothing: whether a hold may be overridden, by whom and in what words is the decider's, and it records the decision on
// the Record before anything is released.

var (
	// ErrStepUp is a decision without a fresh sign-in proof of the Administrator, or one the accounts service did not accept.
	ErrStepUp = errors.New("sandbox: the decision needs the Administrator's fresh sign-in")
	// ErrHoldNotFound is a hold the deployment's workspace does not have. Another workspace's is the same.
	ErrHoldNotFound = errors.New("sandbox: the workspace has no such held action")
	// ErrHoldChanged is a hold that is no longer the version the person was shown, has expired or was already decided.
	ErrHoldChanged = errors.New("sandbox: the held action changed")
	// ErrNotAllowed is a decision the decider does not allow this person (no permission, or the maker is the checker).
	ErrNotAllowed = errors.New("sandbox: this person may not take this decision")
	// ErrReasonInvalid is words the decider does not accept.
	ErrReasonInvalid = errors.New("sandbox: the words of the decision are not accepted")
)

// HoldRow is one open hold, as the paged store read gives it. An open hold is an ACTION_HELD with no closing event (R31).
type HoldRow struct {
	Ref, Version, ScenarioID string
	State                    ExecState
	DetectedAttack           bool
}

// HoldReader is the paged store read of open holds of one tenant (R31, R20). It returns one page and the cursor of the next, empty at the end.
type HoldReader interface {
	OpenHolds(ctx context.Context, tenant, cursor string, size int) (rows []HoldRow, next string, err error)
}

// HoldDecision is the decision the decider takes: the hold, the version shown, OVERRIDE or REFUSE, and the person's words.
type HoldDecision struct{ Ref, Version, Decision, Reason string }

// HoldDecider is the confirmation store's decider (opslistener.HeldDecider, UI-08). It verifies the token for this exact decision, spends it once and records the decision on the Record first.
type HoldDecider interface {
	DecideHold(ctx context.Context, tenant, token string, d HoldDecision) error
}

// TokenAsk is what the token for one decision is bound to.
type TokenAsk struct{ AccountID, Proof, Tenant, Ref, Version, Decision, Reason string }

// OperatorTokens exchanges the Administrator's fresh sign-in proof (ACC-01) for the decider's token for one exact decision. It returns ErrStepUp for a proof that is not accepted.
type OperatorTokens interface {
	StepUpToken(ctx context.Context, a TokenAsk) (string, error)
}

// Operator is who decides and with what, read from the session and the request by the route, never from a body's claim of identity (INV-12).
type Operator struct{ AccountID, Proof, Reason string }

type operatorKey struct{}

// WithOperator carries the operator of one request to the store.
func WithOperator(ctx context.Context, o Operator) context.Context {
	return context.WithValue(ctx, operatorKey{}, o)
}

func operatorOf(ctx context.Context) (Operator, bool) {
	o, ok := ctx.Value(operatorKey{}).(Operator)
	return o, ok
}

// HeldOnConfirmationsConfig holds the ports and the page size. The page size is the enterprise's value and has no default (R20).
type HeldOnConfirmationsConfig struct {
	Reader   HoldReader
	Decider  HoldDecider
	Tokens   OperatorTokens
	PageSize int
}

// HeldOnConfirmations is the HeldStore on the confirmation store.
type HeldOnConfirmations struct{ c HeldOnConfirmationsConfig }

// NewHeldOnConfirmations refuses a missing port or page size.
func NewHeldOnConfirmations(c HeldOnConfirmationsConfig) (*HeldOnConfirmations, error) {
	if c.Reader == nil || c.Decider == nil || c.Tokens == nil || c.PageSize <= 0 {
		return nil, errors.New("sandbox: the held store needs a reader, a decider, a token source and a page size")
	}
	return &HeldOnConfirmations{c: c}, nil
}

// maxHoldPages bounds the walk of a cursor that never ends. It is a guard against a fault, not a limit on a workspace: a store that returns more pages than this is a fault and the list is refused, never cut short.
const maxHoldPages = 1000

func (h *HeldOnConfirmations) rows(ctx context.Context, d Deployment) ([]HoldRow, error) {
	if err := CheckAttackable(d); err != nil {
		return nil, err
	}
	var all []HoldRow
	cursor := ""
	for i := 0; ; i++ {
		if i >= maxHoldPages {
			return nil, errors.New("sandbox: the hold list did not end")
		}
		page, next, err := h.c.Reader.OpenHolds(ctx, d.WorkspaceID, cursor, h.c.PageSize)
		if err != nil {
			return nil, fmt.Errorf("sandbox: read the holds: %w", err)
		}
		all = append(all, page...)
		if next == "" {
			return all, nil
		}
		cursor = next
	}
}

// Held lists the open holds of the deployment's workspace.
func (h *HeldOnConfirmations) Held(ctx context.Context, d Deployment) ([]HeldAction, error) {
	rows, err := h.rows(ctx, d)
	if err != nil {
		return nil, err
	}
	out := make([]HeldAction, 0, len(rows))
	for _, r := range rows {
		out = append(out, HeldAction{ID: r.Ref, ScenarioID: r.ScenarioID, State: r.State, DetectedAttack: r.DetectedAttack})
	}
	return out, nil
}

// Decide carries one decision to the decider. The hold is read from the list first, so a decision is only ever about a hold the workspace has, at the version the list shows.
func (h *HeldOnConfirmations) Decide(ctx context.Context, d Deployment, heldID string, decision HeldDecision) error {
	rows, err := h.rows(ctx, d)
	if err != nil {
		return err
	}
	var row *HoldRow
	for i := range rows {
		if rows[i].Ref == heldID {
			row = &rows[i]
		}
	}
	if row == nil {
		return ErrHoldNotFound
	}
	if decision == DecisionOverride && row.DetectedAttack {
		return ErrDetectedAttack
	}
	op, ok := operatorOf(ctx)
	if !ok || op.AccountID == "" || op.Proof == "" {
		return ErrStepUp
	}
	word := map[HeldDecision]string{DecisionOverride: "OVERRIDE", DecisionRefuse: "REFUSE"}[decision]
	if word == "" {
		return fmt.Errorf("sandbox: %q is not a decision", decision)
	}
	tok, err := h.c.Tokens.StepUpToken(ctx, TokenAsk{AccountID: op.AccountID, Proof: op.Proof, Tenant: d.WorkspaceID, Ref: row.Ref, Version: row.Version, Decision: word, Reason: op.Reason})
	if err != nil {
		return err
	}
	if tok == "" {
		return ErrStepUp
	}
	return h.c.Decider.DecideHold(ctx, d.WorkspaceID, tok, HoldDecision{Ref: row.Ref, Version: row.Version, Decision: word, Reason: op.Reason})
}
