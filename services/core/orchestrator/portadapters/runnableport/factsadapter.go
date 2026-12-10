package runnableport

// The orchestrator's side of the runnable facts (A1081; REQ-AG-001, REQ-STM-001; INV-12, INV-14). Trust reads the facts (trust/intakeadapters.GraphFacts, which names no orchestrator
// type); this adapter gives the answer the shape the runnable evaluation takes.

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnable"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// GraphFactsReader is what FactsAdapter needs of the Trust side.
type GraphFactsReader interface {
	Read(ctx context.Context, q intake.RunnableQuery) (predicate.Scope, predicate.Env, error)
}

// FactsAdapter implements the Facts side of Adapter over the Trust side's reader.
type FactsAdapter struct{ Graph GraphFactsReader }

type facts struct {
	scope predicate.Scope
	env   predicate.Env
}

func (f facts) Scope() predicate.Scope { return f.scope }
func (f facts) Env() predicate.Env     { return f.env }

// FactsOf gives the facts of one runnable question. A fact that cannot be read is an error, never a guess.
func (a FactsAdapter) FactsOf(ctx context.Context, q intake.RunnableQuery) (runnable.Facts, error) {
	if a.Graph == nil {
		return nil, errors.New("runnableport: no facts reader")
	}
	scope, env, err := a.Graph.Read(ctx, q)
	if err != nil {
		return nil, err
	}
	return facts{scope: scope, env: env}, nil
}
