package main

import (
	"context"

	"log/slog"

	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/notices"
	"github.com/Noemai-org/noema/services/core/orchestrator"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	EnvNoticeRelayURL       = "NOEMA_NOTICE_RELAY_URL"
	EnvNoticeRelayTokenFile = "NOEMA_NOTICE_RELAY_TOKEN_FILE"
	EnvNoticeSourcesFile    = "NOEMA_NOTICE_SOURCES_FILE"
	EnvNoticeTimeoutMS      = "NOEMA_NOTICE_TIMEOUT_MS"
	EnvNoticePollMS         = "NOEMA_NOTICE_POLL_MS"
	EnvNoticePage           = "NOEMA_NOTICE_PAGE"
	EnvNoticeMaxBytes       = "NOEMA_NOTICE_MAX_BYTES"
)

const relayTokenMaxBytes = 4096

type noticeRelay interface {
	Pull(ctx context.Context, after int64, limit int) ([]notices.Delivery, error)
}

type noticePuller struct {
	relay   noticeRelay
	sources notices.Sources
	waits   *waitContinuation
	ids     chain.IDSource
	clock   clock.Clock
	log     *slog.Logger
	page    int
	poll    time.Duration

	after int64
	limit int

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *noticePuller) pass(ctx context.Context) { return }

func (p *noticePuller) pull(ctx context.Context, counts map[string]int) { return }

func (p *noticePuller) keep(ctx context.Context, d notices.Delivery) (_ string, _ error) { return }

func (p *noticePuller) settle(ctx context.Context, tenant string) (_ error) { return }

func (p *noticePuller) warn(what string, err error) { return }

func noticeClass(err error) (_ string) { return }

func (p *noticePuller) Start(ctx context.Context) { return }

func (p *noticePuller) Stop() { return }

func buildNotices(env Env, clk clock.Clock, ids chain.IDSource, w *waitContinuation, logger *slog.Logger) (_ *noticePuller, _ error) {
	return
}

func missingOf(env Env, names ...string) (_ []string) { return }

type waitSurface struct {
	waits   *waitContinuation
	notices *noticePuller

	cancel context.CancelFunc
	done   chan struct{}
}

func buildWaitSurface(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, c Components, rec *orchestratorRecorder, runner *orchestrator.WriteRunner, logger *slog.Logger) (_ *waitSurface, _ []string, _ error) {
	return
}

func (s *waitSurface) Start(ctx context.Context) { return }

func (s *waitSurface) Stop() { return }
