package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// handoffArrivals is one round of the handoffs that arrived (EXE-18; REQ-TRU-010, REQ-VER-004; INV-04, INV-12, INV-30; A1869, A1879, A1891), on the cadence, deadline and page of the Outcome watch:
// Outcome verifies what can be verified on its own login, then the orchestrator moves the investigations whose handoff was verified from ESCALATING to ESCALATED on its own. It sends nothing. The
// zero value is a composition with no orchestrator recorder: it does nothing, and /readyz names that gap already.
type handoffArrivals struct {
	Verifiers map[string]*handoff.Verifier
	Ends      escalationEnds
}

func newHandoffArrivals(rec *orchestratorRecorder, pools map[string]*pgxpool.Pool, app *chain.Appender, delivers []string, rollback time.Duration) (handoffArrivals, error) {
	if rec == nil {
		return handoffArrivals{}, nil
	}
	ends, err := newEscalationEnds(rec)
	if err != nil {
		return handoffArrivals{}, err
	}
	a := handoffArrivals{Verifiers: make(map[string]*handoff.Verifier, len(pools)), Ends: ends}
	for tenant, pool := range pools {
		a.Verifiers[tenant] = &handoff.Verifier{Pool: pool, Rec: app, Delivers: delivers, RollbackTimeout: rollback}
	}
	return a, nil
}

// SweepDue is one tenant's round. A verification or a move that fails does not stop the others: what was verified in an earlier round still moves its investigation, and the errors are joined. A
// tenant with no verifier is an error, never another tenant's round.
func (a handoffArrivals) SweepDue(ctx context.Context, tenantID string, limit int) error {
	if a.Verifiers == nil {
		return nil
	}
	v, ok := a.Verifiers[tenantID]
	if !ok {
		return errNoGovernedTenant
	}
	_, verr := v.SweepDue(ctx, tenantID, limit)
	store, err := a.Ends.rec.For(tenantID)
	if err != nil {
		return errors.Join(verr, err)
	}
	due, err := store.ListHandedOff(ctx, tenantID, limit)
	errs := []error{verr, err}
	for _, d := range due {
		_, err := a.Ends.EndEscalation(ctx, endRequest{TenantID: tenantID, CorrelationID: d.CorrelationID, InvestigationID: d.InvestigationID})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// errArchetypeConflict stops the build: two served packs bind one capability to different kinds of action, and nobody can say which is right (INV-19).
var errArchetypeConflict = errors.New("cmd/core: two served packs bind one capability to different archetypes")

// delivererSource gives the capabilities whose achieved verdict proves that a matter reached a person with nobody opening it (A2048): the ones a served pack binds to the creation of a work item.
type delivererSource func() ([]string, error)

func deliverersOfServed(env Env, src PackSource, sets map[string]packset.Set) delivererSource {
	return func() ([]string, error) {
		packs, err := servedPacks(env, src, sets)
		if err != nil {
			return nil, err
		}
		raws := make([][]byte, len(packs))
		for i, p := range packs {
			raws[i] = p.PackBytes()
		}
		return deliverersOf(raws)
	}
}

// deliverersOf reads them from the packs, in a stable order.
func deliverersOf(packs [][]byte) ([]string, error) {
	kindOf := map[string]packdoc.Archetype{}
	for _, raw := range packs {
		kinds, err := packdoc.Archetypes(raw)
		if err != nil {
			return nil, fmt.Errorf("cmd/core: a served pack's archetype bindings: %w", err)
		}
		declared, err := declaredIDsOf(raw)
		if err != nil {
			return nil, err
		}
		for _, id := range declared {
			if have, twice := kindOf[id]; twice && have != kinds[id] {
				return nil, errArchetypeConflict
			}
			kindOf[id] = kinds[id]
		}
	}
	var out []string
	for id, kind := range kindOf {
		if kind == packdoc.CreateWorkItem {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

// declaredIDsOf is the capabilities the pack declares.
func declaredIDsOf(raw []byte) ([]string, error) {
	var f struct {
		Capabilities []struct {
			ID string `json:"capability_id"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("cmd/core: a served pack's capabilities cannot be read")
	}
	out := make([]string, 0, len(f.Capabilities))
	for _, c := range f.Capabilities {
		out = append(out, c.ID)
	}
	return out, nil
}
