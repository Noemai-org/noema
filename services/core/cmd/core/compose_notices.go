package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/notices"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

// compose_notices.go pulls the notices an enterprise's sources sent to the relay (OUT-04; REQ-API-008, REQ-RCV-004; INV-12, INV-19, INV-20, INV-30; EC-S16, EC-S21, EC-X17, EC-E07). The core dials out and
// opens no route for them. A notice goes into the inbox once and then only asks for a fresh evaluation of an investigation that waits on its subject (wait_continuation.go): nothing it says is taken as true.

// The settings of the notices. None given means that no notice is pulled, and the log says so; some given and one missing or invalid stops the start.
const (
	EnvNoticeRelayURL       = "NOEMA_NOTICE_RELAY_URL"
	EnvNoticeRelayTokenFile = "NOEMA_NOTICE_RELAY_TOKEN_FILE" // #nosec G101 -- the name of an environment variable, not its value; no secret is held here
	EnvNoticeSourcesFile    = "NOEMA_NOTICE_SOURCES_FILE"
	EnvNoticeTimeoutMS      = "NOEMA_NOTICE_TIMEOUT_MS" // of one request to the relay
	EnvNoticePollMS         = "NOEMA_NOTICE_POLL_MS"    // between two pulls
	EnvNoticePage           = "NOEMA_NOTICE_PAGE"       // deliveries asked for at once, and subjects looked at in one pass
	EnvNoticeMaxBytes       = "NOEMA_NOTICE_MAX_BYTES"  // of one answer of the relay; it must hold the largest single delivery the relay keeps
)

const relayTokenMaxBytes = 4096 // the shape of a token file, not a policy

// noticeRelay is the client (notices.Relay).
type noticeRelay interface {
	Pull(ctx context.Context, after int64, limit int) ([]notices.Delivery, error)
}

// noticePuller pulls, keeps and settles notices on one goroutine.
type noticePuller struct {
	relay   noticeRelay
	sources notices.Sources
	waits   *waitContinuation
	ids     chain.IDSource
	clock   clock.Clock
	log     *slog.Logger
	page    int
	poll    time.Duration

	after int64            // the place in the relay's order that every tenant is past; it starts at the beginning in every process, and a delivery taken before is found in the inbox
	taken map[string]int64 // each tenant's own place: the last of its deliveries this process kept, which is beyond after while another tenant cannot keep one
	seen  int64            // the last delivery read, so that what is asked for again is counted once
	limit int              // the page asked for now: a smaller one after an answer that was too large

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// pass pulls what is new and then settles what is open. A relay that is down does not stop the second part.
func (p *noticePuller) pass(ctx context.Context) {
	counts := map[string]int{}
	p.pull(ctx, counts)
	for _, tenant := range p.waits.tenants() {
		if err := p.settle(ctx, tenant); err != nil && ctx.Err() == nil {
			p.warn("the open notices were not settled", err)
		}
	}
	if p.log != nil && len(counts) > 0 {
		attrs := make([]any, 0, len(counts))
		for _, k := range slices.Sorted(maps.Keys(counts)) {
			attrs = append(attrs, slog.Int(strings.ToLower(k), counts[k]))
		}
		p.log.Info("notices pulled", attrs...)
	}
}

// pull takes pages until one is not full. A tenant that cannot keep a delivery keeps nothing more in this pull, so its order stands, and every other tenant goes on. The place moves past a delivery only
// once the inbox has it or it is known to be none, so the next pull asks again from the first one that was not kept.
func (p *noticePuller) pull(ctx context.Context, counts map[string]int) {
	stuck := map[string]bool{}
	for at := p.after; ctx.Err() == nil; {
		asked := p.limit
		page, err := p.relay.Pull(ctx, at, asked)
		if errors.Is(err, notices.ErrTooLarge) && asked > 1 {
			p.limit = asked / 2
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				p.warn("the relay gave no notices", err)
			}
			return
		}
		for _, d := range page {
			p.take(ctx, d, stuck, counts)
			if ctx.Err() != nil {
				return
			}
			at, p.seen = d.Seq, max(p.seen, d.Seq)
			if len(stuck) == 0 {
				p.after = d.Seq
			}
		}
		p.limit = p.page
		if len(page) < asked {
			return
		}
	}
}

// take keeps one delivery for its tenant, unless the tenant has it or is stuck, and counts what it was. A tenant that cannot keep it is stuck from here on. The tenant is the one configured for the source.
func (p *noticePuller) take(ctx context.Context, d notices.Delivery, stuck map[string]bool, counts map[string]int) {
	n, misfit := p.sources.Read(d)
	if misfit != "" {
		if d.Seq > p.seen {
			counts[string(misfit)]++
		}
		return
	}
	if stuck[n.TenantID] || d.Seq <= p.taken[n.TenantID] {
		return
	}
	got, err := p.keep(ctx, n)
	if err != nil {
		stuck[n.TenantID] = true
		if ctx.Err() == nil {
			p.warn("a notice was not kept", err)
		}
		return
	}
	if p.taken == nil {
		p.taken = map[string]int64{}
	}
	p.taken[n.TenantID] = d.Seq
	counts[got]++
}

// keep puts one notice in the inbox of its tenant and says what it was.
func (p *noticePuller) keep(ctx context.Context, n notices.Notice) (string, error) {
	store, err := p.waits.stores.For(n.TenantID)
	if err != nil {
		return "", err
	}
	id, err := p.ids.ID("ibe")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, p.waits.run)
	defer cancel()
	got, err := store.Accept(ctx, n.TenantID, id, investigations.Inbound{Source: n.Source, EventID: n.EventID, EventType: n.EventType, SubjectRef: n.SubjectRef, BodyHash: n.BodyHash, OccurredAt: n.OccurredAt}, p.clock.Now())
	return string(got), err
}

// settle asks for one fresh evaluation of each investigation that waits on a subject with open notices, however many there are, and closes the notices once nothing about the subject is left to reach. A run
// that is under way may have read the source before the notice came, so its notice waits for the run's end, and no longer than a run can last.
func (p *noticePuller) settle(ctx context.Context, tenant string) error {
	store, err := p.waits.stores.For(tenant)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, p.waits.run)
	defer cancel()
	open, err := store.OpenEvents(ctx, tenant, p.page)
	if err != nil {
		return err
	}
	for _, n := range open {
		left := false
		for _, a := range n.Waiting {
			moved, err := p.waits.begin(ctx, tenant, a, investigations.CauseNotice, n.Latest)
			switch {
			case errors.Is(err, errWaitBusy), errors.Is(err, errWaitShut):
				return nil // no place is free: this one and the rest keep their turn
			case errors.Is(err, errWaitSpent):
			case err != nil:
				p.waits.failed(a.Investigation.ID, err)
				left = true
			case !moved:
				left = true // something else moved it: the next pass reads what it is now
			}
		}
		now := p.clock.Now()
		if left || (n.Busy && now.Sub(n.ReceivedAt) <= p.waits.run) {
			continue
		}
		if err := store.Settle(ctx, tenant, n.SubjectRef, n.Latest, now); err != nil {
			return err
		}
	}
	return nil
}

// warn names what failed and the class of the error, never its text.
func (p *noticePuller) warn(what string, err error) {
	if p.log != nil {
		p.log.Warn("notices: "+what, "class", noticeClass(err))
	}
}

func noticeClass(err error) string {
	switch {
	case errors.Is(err, notices.ErrTooLarge):
		return "too_large"
	case errors.Is(err, notices.ErrRefused):
		return "refused"
	case errors.Is(err, notices.ErrAnswer):
		return "not_in_form"
	}
	return fmt.Sprintf("%T", err)
}

// Start pulls at once and then at every poll, until Stop. It is safe on nil and starts once.
func (p *noticePuller) Start(ctx context.Context) {
	if p == nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done != nil {
		cancel()
		return
	}
	p.cancel, p.done = cancel, make(chan struct{})
	go func(done chan struct{}) {
		defer close(done)
		for {
			p.pass(ctx)
			if waitFor(ctx, p.poll) != nil {
				return
			}
		}
	}(p.done)
}

// Stop ends the pulling and waits for it. It is safe on nil, with no start, and more than once.
func (p *noticePuller) Stop() {
	if p == nil {
		return
	}
	p.mu.Lock()
	cancel, done := p.cancel, p.done
	p.mu.Unlock()
	if done != nil {
		cancel()
		<-done
	}
}

// buildNotices reads the settings. With no continuation there is nothing a notice could ask for.
func buildNotices(env Env, clk clock.Clock, ids chain.IDSource, w *waitContinuation, logger *slog.Logger) (*noticePuller, error) {
	missing := missingOf(env, EnvNoticeRelayURL, EnvNoticeRelayTokenFile, EnvNoticeSourcesFile, EnvNoticeTimeoutMS, EnvNoticePollMS, EnvNoticePage, EnvNoticeMaxBytes)
	if len(missing) == 7 {
		if logger != nil && w != nil {
			logger.Warn("notices: none is pulled, because no relay is configured; a waiting investigation is evaluated again when its time comes")
		}
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("cmd/core: %s is missing: the notices need every one of their settings", missing[0])
	}
	timeout, err := wholeMillis(env, EnvNoticeTimeoutMS)
	if err != nil {
		return nil, err
	}
	poll, err := wholeMillis(env, EnvNoticePollMS)
	if err != nil {
		return nil, err
	}
	page, err := wholePositive(env, EnvNoticePage, maxPoolSetting)
	if err != nil {
		return nil, err
	}
	size, err := wholePositive(env, EnvNoticeMaxBytes, 1<<31)
	if err != nil {
		return nil, err
	}
	token, err := keyfiles.ReadFile(env.Getenv(EnvNoticeRelayTokenFile), relayTokenMaxBytes)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: %w", EnvNoticeRelayTokenFile, err)
	}
	relay, err := notices.NewRelay(notices.Settings{URL: env.Getenv(EnvNoticeRelayURL), Token: strings.TrimSpace(string(token)), Timeout: timeout, Page: int(page), MaxBytes: size})
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: %w", EnvNoticeRelayURL, err)
	}
	raw, err := env.ReadFile(env.Getenv(EnvNoticeSourcesFile))
	if err != nil {
		return nil, &wireError{text: "cmd/core: " + EnvNoticeSourcesFile + " cannot be read", cause: err}
	}
	sources, err := notices.ReadSources(raw)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: %w", EnvNoticeSourcesFile, err)
	}
	if w == nil {
		return nil, errors.New("cmd/core: the notices need the investigations that wait for them, and those are not built")
	}
	for _, s := range sources {
		if _, err := w.stores.For(s.TenantID); err != nil {
			return nil, fmt.Errorf("cmd/core: %s names a tenant this core does not serve", EnvNoticeSourcesFile)
		}
	}
	return &noticePuller{relay: relay, sources: sources, waits: w, ids: ids, clock: clk, log: logger, page: int(page), limit: int(page), poll: poll}, nil
}

func missingOf(env Env, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return env.Getenv(n) != "" })
}

// waitSurface is what ends a wait without a person: the continuation, and the notices when they are configured. Nil does nothing.
type waitSurface struct {
	waits   *waitContinuation
	notices *noticePuller

	cancel context.CancelFunc
	done   chan struct{}
}

func buildWaitSurface(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, c Components, rec *orchestratorRecorder, runner *orchestrator.WriteRunner, logger *slog.Logger) (*waitSurface, []string, error) {
	w, gaps, err := buildWaitContinuation(ctx, env, clk, c, rec, runner, surfaceRunFailed(logger))
	if err != nil {
		return nil, nil, err
	}
	if w != nil {
		w.log = logger
	}
	p, err := buildNotices(env, clk, ids, w, logger)
	if err != nil || w == nil {
		return nil, gaps, err
	}
	return &waitSurface{waits: w, notices: p}, gaps, nil
}

// Start runs again what a stopped process owes, in the background, then makes a round each time a run's time has passed, and starts the pulling.
func (s *waitSurface) Start(ctx context.Context) {
	if s == nil || s.done != nil {
		return
	}
	ctx, s.cancel = context.WithCancel(ctx)
	s.done = make(chan struct{})
	go func(done chan struct{}) {
		defer close(done)
		s.waits.resume(ctx)
		for waitFor(ctx, s.waits.run) == nil {
			s.waits.pass(ctx)
		}
	}(s.done)
	s.notices.Start(ctx)
}

// Stop ends the pulling and the rounds, then waits for the evaluations that run. It is safe on nil and with no start.
func (s *waitSurface) Stop() {
	if s == nil {
		return
	}
	if s.done != nil {
		s.cancel()
		<-s.done
	}
	s.notices.Stop()
	s.waits.Shutdown()
}
