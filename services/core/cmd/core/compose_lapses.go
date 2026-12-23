package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse/pgread"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// The timer of a question that waits for its answer is not built yet (AMB-05).

var errNoLapses = errors.New("cmd/core: the tenant has no clarification timer")

const lapseRounds = 1

type tenantLapses struct {
	reader pgread.Reader
	writer investigations.Lapses
}

type clarificationLapses struct {
	tenants map[string]tenantLapses
	mu      sync.Mutex
	done    chan struct{}
}

func buildLapses(clock.Clock, clarificationsIn, *orchestratorRecorder) (*clarificationLapses, error) {
	return &clarificationLapses{}, nil
}

func (l *clarificationLapses) NextLapse(context.Context, string, string) (workflows.LapseDue, error) {
	return workflows.LapseDue{}, nil
}

func (l *clarificationLapses) ApplyLapse(context.Context, string, string, string) (workflows.LapseApplied, error) {
	return workflows.LapseApplied{}, nil
}

func (l *clarificationLapses) CatchUp(context.Context, string, string) error { return nil }

func (l *clarificationLapses) Start(context.Context, workflowClient, *WorkerConfig, time.Duration) {
	l.done = make(chan struct{})
	close(l.done)
}

func (l *clarificationLapses) Stop() {}

func lapsesOf(c Components) (*clarificationLapses, []func(registry)) {
	if c.Messages == nil {
		return nil, nil
	}
	return c.Messages.lapses, nil
}
