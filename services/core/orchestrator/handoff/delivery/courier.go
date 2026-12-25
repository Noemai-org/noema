package delivery

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// ErrConfig is returned for a courier built without what it needs, or a round asked for without a tenant, a limit or a deadline.
var ErrConfig = errors.New("handoff/delivery: the courier is not configured")

// Answer is Trust's answer: an ALLOW with its one grant, or how the delivery ended because there is none.
type Answer struct {
	DecisionID, GrantID string
	Ended               Status
}

// Trust asks for the grant of the delivery of one handoff.
type Trust interface {
	Ask(ctx context.Context, h Handoff) (Answer, error)
}

// Execution spends one grant, or stores that nothing is known of an attempt that can no longer be in flight. It says on the Record what happened.
type Execution interface {
	Execute(ctx context.Context, tenantID, grantID string) error
	// RecoverGrant returns how many receipts it stored: 0 when it found no attempt of the grant without one.
	RecoverGrant(ctx context.Context, tenantID, grantID string) (int, error)
}

// Outcome verifies the write of one grant. A write whose settle window is open is no error: the next round asks again.
type Outcome interface {
	Verify(ctx context.Context, h Handoff) error
}

// Report counts what a round did.
type Report struct{ Asked, Executed, Recovered, Verified, Alerts int }

// Courier does what is due for the handoffs of one tenant.
type Courier struct {
	Store     *Store
	Trust     Trust
	Execution Execution
	Outcome   Outcome
	Clock     clock.Clock

	mu    sync.Mutex
	after string // where the next round starts, so that handoffs that fail each time never keep the others waiting
}

// SweepDue does the one thing that is due for each of at most limit handoffs. One that fails does not stop the others: its error is returned with what was done, and the next rounds look at the handoffs
// after it first.
func (c *Courier) SweepDue(ctx context.Context, tenantID string, limit int) (Report, error) {
	if _, deadline := ctx.Deadline(); c.Store == nil || c.Store.Pool == nil || c.Store.Rec == nil || c.Store.RollbackTimeout <= 0 || c.Trust == nil || c.Execution == nil || c.Outcome == nil || c.Clock == nil ||
		tenantID == "" || limit <= 0 || !deadline {
		return Report{}, ErrConfig
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	due, err := c.Store.Due(ctx, tenantID, c.after, limit)
	if err != nil {
		return Report{}, err
	}
	var rep Report
	var errs []error
	c.after = ""
	for i, h := range due {
		if ctx.Err() != nil { // the rest of the page was not looked at: the next round starts there
			errs = append(errs, ctx.Err())
			break
		}
		if err := c.one(ctx, h, &rep); err != nil {
			errs = append(errs, fmt.Errorf("handoff/delivery: %s: %w", h.Ref, err))
		}
		if i+1 < len(due) || len(due) == limit {
			c.after = h.InvestigationID
		} else {
			c.after = ""
		}
	}
	return rep, errors.Join(errs...)
}

func (c *Courier) one(ctx context.Context, h Handoff, rep *Report) error {
	step, status := Next(h.Progress, c.Clock.Now())
	switch step {
	case Ask:
		return c.ask(ctx, h, rep)
	case Execute:
		return c.execute(ctx, h.TenantID, h.GrantID, rep)
	case Recover:
		rep.Recovered++
		if stored, err := c.Execution.RecoverGrant(ctx, h.TenantID, h.GrantID); err != nil || stored > 0 {
			return err
		}
		return c.end(ctx, h, Unknown, rep) // nothing will ever say more of this grant: End raises it unless a receipt was stored meanwhile
	case Verify:
		rep.Verified++
		return c.Outcome.Verify(ctx, h)
	case Alert:
		return c.end(ctx, h, status, rep)
	}
	return nil
}

// ask has Trust decide, stores the grant, and only then has it executed. A stored grant that is another worker's is executed instead: Execution spends it once, whoever asks.
func (c *Courier) ask(ctx context.Context, h Handoff, rep *Report) error {
	a, err := c.Trust.Ask(ctx, h)
	rep.Asked++
	switch {
	case err != nil:
		return err
	case a.Ended != "":
		return c.end(ctx, h, a.Ended, rep)
	case a.DecisionID == "" || a.GrantID == "":
		return errors.New("Trust's answer carries neither a grant nor a reason")
	}
	grant, err := c.Store.Choose(ctx, h.TenantID, h.Ref, a.DecisionID, a.GrantID)
	if err != nil || grant == "" {
		return err
	}
	return c.execute(ctx, h.TenantID, grant, rep)
}

func (c *Courier) execute(ctx context.Context, tenantID, grantID string, rep *Report) error {
	rep.Executed++
	return c.Execution.Execute(ctx, tenantID, grantID)
}

func (c *Courier) end(ctx context.Context, h Handoff, status Status, rep *Report) error {
	raised, err := c.Store.End(ctx, h, status)
	if raised {
		rep.Alerts++
	}
	return err
}
