package main

// obs_observe.go: the scheduled Record observer. STUB: the red commit; the green commit replaces it.

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

const EnvMetricsObserveInterval = "NOEMA_METRICS_OBSERVE_INTERVAL_MS"

type observeChainReader func(ctx context.Context, tenantID string) ([]chain.Row, error)

type recordObserver struct{}

func observeInterval(env Env) (time.Duration, bool, error) { return 0, false, nil }

func newRecordObserver(o *obsMetrics, tenants []string, read observeChainReader, every time.Duration, onError func(tenantID string, err error)) *recordObserver {
	return &recordObserver{}
}

func (r *recordObserver) Pass(ctx context.Context) int { return 0 }

func (r *recordObserver) Run(ctx context.Context) error { return nil }
