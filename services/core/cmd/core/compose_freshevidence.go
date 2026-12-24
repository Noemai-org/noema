package main

// A1258: the steps of the escalation graph are each decided on a fresh read, and a step that fails to read its facts names the class of the failure (a fixed vocabulary, never text).

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnableport"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// freshEvidence reads the transaction and the case lists again through the Evidence adapter of the session's tenant and seals a new snapshot for the intent (the same code path as the first
// read, so no new source and no change to the evidence plan).
type freshEvidence struct{ evidence orchestrator.Evidence }

var errNoFreshEvidence = errors.New("cmd/core: no Evidence adapter to read afresh with")

func (f freshEvidence) Refresh(ctx context.Context, s intake.Session, intentRef string) error {
	if f.evidence == nil {
		return errNoFreshEvidence
	}
	_, err := f.evidence.Read(ctx, orchestrator.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Role: s.Role}, intentRef)
	return err
}

// classedRunnable names the class of a failure of the Runnable port, from a fixed vocabulary. An unknown failure stays unnamed.
type classedRunnable struct{ inner intake.Runnable }

func (c classedRunnable) Runnable(ctx context.Context, q intake.RunnableQuery) ([]string, error) {
	ids, err := c.inner.Runnable(ctx, q)
	if err == nil {
		return ids, nil
	}
	return nil, classed{class: classOf(err), err: err}
}

type classed struct {
	class string
	err   error
}

func (c classed) Error() string        { return c.err.Error() }
func (c classed) Unwrap() error        { return c.err }
func (c classed) FailureClass() string { return c.class }

func classOf(err error) string {
	for _, k := range []struct {
		target error
		class  string
	}{
		{intakesources.ErrNoSource, "FACT_NO_SOURCE"}, {intakesources.ErrListItem, "FACT_LIST_ITEM"}, {intakesources.ErrIntent, "FACT_INTENT"},
		{intakesources.ErrNoSnapshot, "FACT_NO_SNAPSHOT"}, {intakesources.ErrList, "FACT_LIST"}, {intakesources.ErrListPayload, "FACT_LIST_PAYLOAD"},
		{intakesources.ErrBadAnswer, "FACT_BAD_ANSWER"}, {intakesources.ErrStore, "FACT_STORE"}, {runnableport.ErrFactNotInSnapshot, "NOT_EVALUABLE_FACT_NOT_IN_SNAPSHOT"}, {runnableport.ErrPredicateRefused, "NOT_EVALUABLE_PREDICATE_REFUSED"},
		{runnableport.ErrPredicateNotBoolean, "NOT_EVALUABLE_PREDICATE_NOT_BOOLEAN"}, {runnableport.ErrPredicateUnknown, "NOT_EVALUABLE_PREDICATE_UNKNOWN"}, {runnableport.ErrStepOther, "NOT_EVALUABLE_OTHER"},
		{runnableport.ErrNotEvaluable, "NOT_EVALUABLE"},
		{runnableport.ErrNoGraph, "NO_GRAPH"}, {context.DeadlineExceeded, "DEADLINE"},
	} {
		if errors.Is(err, k.target) {
			return k.class
		}
	}
	return "RUNNABLE_OTHER"
}
