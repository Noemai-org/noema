package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// wire_gateway_start.go is the production Start of the Input Gateway (EDG-01, STM-01; REQ-INP-002, REQ-INP-003, REQ-API-001; INV-12, INV-30, AGENT-10, AGENT-16; ruling A330 for the
// settings, A168 for the redelivery; interim, relayed, not yet committed). The gateway calls Start for every delivery of an admitted input, after INPUT_RECEIVED is in the Record
// (inputgateway README). Start makes the investigation of that recorded input, or finds the one an earlier Start made (investigations.Store.Start, unique per tenant and input), and
// hands the run to ONE bounded pool of workers; the gateway then answers 202 at once. The investigation is run once: a delivery that finds an investigation that already moved, or a
// run that is in flight in this process, runs nothing. Every call has a deadline and the pool is drained on shutdown.

// The settings of the investigation workers (A330: NOEMA_<AREA>_<WHAT>[_MS], no default in code). All four or none: a partial set is an error that names the missing one.
const (
	// EnvInvestigationWorkers is how many investigations run at once: the size of the one worker pool. A whole positive number.
	EnvInvestigationWorkers = "NOEMA_INVESTIGATION_WORKERS"
	// EnvInvestigationQueue is how many accepted turns may wait for a worker. A whole positive number. A full queue refuses the turn (the gateway answers 503) and the client retries.
	EnvInvestigationQueue = "NOEMA_INVESTIGATION_QUEUE"
	// EnvInvestigationRunTimeoutMS bounds one investigation's run, in whole milliseconds.
	EnvInvestigationRunTimeoutMS = "NOEMA_INVESTIGATION_RUN_TIMEOUT_MS"
	// EnvInvestigationStartTimeoutMS bounds the store call that makes or finds the investigation, in whole milliseconds.
	EnvInvestigationStartTimeoutMS = "NOEMA_INVESTIGATION_START_TIMEOUT_MS"

	// maxPoolSetting keeps a count a size a channel and a pool can be made of; it is structural, not a policy number.
	maxPoolSetting = 1 << 16
)

var (
	// ErrStartBusy marks a turn the pool could not take: the queue is full. Nothing ran and nothing is left in flight, so the client's retry is run.
	ErrStartBusy = errors.New("cmd/core: the investigation queue is full")
	// ErrStartClosed marks a turn that arrived after the shutdown began.
	ErrStartClosed = errors.New("cmd/core: the investigation workers are shut down")
	// ErrStartTurn marks a turn the Start refuses before it asks anything: no principal kind, or a correlation the core did not mint.
	ErrStartTurn = errors.New("cmd/core: the turn cannot start an investigation")

	errNoSeam = errors.New("cmd/core: the Input Gateway needs the orchestrator seam: set " + EnvInvestigationWorkers + ", " + EnvInvestigationQueue + ", " + EnvInvestigationRunTimeoutMS + " and " + EnvInvestigationStartTimeoutMS)
)

// startIssuerRe is the contract's asserted_by pattern (intent-object.v2, ruling A163), the same as the store's and migration 0039's.
var startIssuerRe = regexp.MustCompile(`\A[a-z][a-z0-9_-]*\z`)

// turnRunner is the run of one investigation: orchestrator.WriteRunner (a read takes its read arrows; an allowed write walks the write path).
type turnRunner interface {
	RunWrite(ctx context.Context, s orchestrator.Session, t orchestrator.Turn) (orchestrator.Result, error)
}

// investigationStarter is the investigation store of one tenant (investigations.Store).
type investigationStarter interface {
	Start(ctx context.Context, sess orchestrator.Session, r investigations.StartRequest) (orchestrator.Investigation, bool, error)
}

// startStores gives the starter of one tenant, or an error: never another tenant's (INV-12).
type startStores interface {
	StarterFor(tenantID string) (investigationStarter, error)
}

// recorderStarts is startStores over the orchestrator's Recorder, which holds one investigation store per tenant over that tenant's own login.
type recorderStarts struct{ rec *orchestratorRecorder }

func (r recorderStarts) StarterFor(tenantID string) (investigationStarter, error) {
	st, err := r.rec.For(tenantID)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// startConfig is the parsed settings of the pool.
type startConfig struct {
	Workers, Queue int
	Run, Start     time.Duration
}

func wholePositive(env Env, setting string, max int64) (int64, error) {
	raw := env.Getenv(setting)
	if !readTimeoutRe.MatchString(raw) {
		return 0, fmt.Errorf("cmd/core: %s must be a whole positive number", setting)
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || n > max {
		return 0, fmt.Errorf("cmd/core: %s must be a whole positive number", setting) // never echoes the value
	}
	return n, nil
}

// parseStartConfig reads the four settings. None given is (zero, false, nil); some given is an error naming the first missing one; an invalid one names itself, never its value.
func parseStartConfig(env Env) (startConfig, bool, error) {
	all := []string{EnvInvestigationWorkers, EnvInvestigationQueue, EnvInvestigationRunTimeoutMS, EnvInvestigationStartTimeoutMS}
	given := 0
	for _, s := range all {
		if env.Getenv(s) != "" {
			given++
		}
	}
	if given == 0 {
		return startConfig{}, false, nil
	}
	for _, s := range all {
		if env.Getenv(s) == "" {
			return startConfig{}, false, fmt.Errorf("cmd/core: the investigation workers need %s as well: all four settings or none", s)
		}
	}
	workers, err := wholePositive(env, EnvInvestigationWorkers, maxPoolSetting)
	if err != nil {
		return startConfig{}, false, err
	}
	queue, err := wholePositive(env, EnvInvestigationQueue, maxPoolSetting)
	if err != nil {
		return startConfig{}, false, err
	}
	run, err := wholePositive(env, EnvInvestigationRunTimeoutMS, maxReadTimeoutMS)
	if err != nil {
		return startConfig{}, false, err
	}
	start, err := wholePositive(env, EnvInvestigationStartTimeoutMS, maxReadTimeoutMS)
	if err != nil {
		return startConfig{}, false, err
	}
	return startConfig{Workers: int(workers), Queue: int(queue), Run: time.Duration(run) * time.Millisecond, Start: time.Duration(start) * time.Millisecond}, true, nil
}

type startJob struct {
	key     string
	session orchestrator.Session
	turn    orchestrator.Turn
	// do, when set, is the job's run in place of RunWrite (BEN-39 P6b: a proposal's RunProposal on the same one pool); turn.InvestigationID names it for the failure report.
	do     func(ctx context.Context) error
	follow *followJob // set for a follow-up (INP-01)
}

// turnStarter is the Start of the gateway over one bounded pool. It holds no state that outlives the process: what has run is read from the investigation's own row.
type turnStarter struct {
	cfg    startConfig
	stores startStores
	runner turnRunner
	failed func(investigationID string, err error)
	follow *followUps // the follow-up path (INP-01), set once by the composition before the route is served

	mu       sync.Mutex
	closed   bool
	queue    chan startJob
	inflight map[string]struct{}
	wg       sync.WaitGroup
}

// newTurnStarter starts the workers. failed is told of every run that ends in an error or a panic (no silent failure); it is called from a worker and must not block. The runs
// are not cancelled by ctx: a shutdown drains them, each bounded by the run timeout.
func newTurnStarter(ctx context.Context, cfg startConfig, stores startStores, runner turnRunner, failed func(string, error)) (*turnStarter, error) {
	switch {
	case stores == nil || runner == nil || failed == nil:
		return nil, errors.New("cmd/core: the investigation starter needs the stores, the runner and a failure report")
	case cfg.Workers < 1 || cfg.Queue < 1 || cfg.Run <= 0 || cfg.Start <= 0:
		return nil, errors.New("cmd/core: the investigation starter needs its four settings")
	}
	s := &turnStarter{cfg: cfg, stores: stores, runner: runner, failed: failed, queue: make(chan startJob, cfg.Queue), inflight: map[string]struct{}{}}
	base := context.WithoutCancel(ctx)
	for i := 0; i < cfg.Workers; i++ {
		s.wg.Add(1)
		go s.work(base)
	}
	return s, nil
}

func (s *turnStarter) work(base context.Context) {
	defer s.wg.Done()
	for j := range s.queue {
		s.run(base, j)
		s.mu.Lock()
		delete(s.inflight, j.key)
		s.mu.Unlock()
	}
}

func (s *turnStarter) run(base context.Context, j startJob) {
	defer func() {
		if recover() != nil {
			s.failed(j.turn.InvestigationID, errors.New("cmd/core: the investigation run panicked")) // the value is not kept: it can hold request data
		}
	}()
	ctx, cancel := context.WithTimeout(base, s.cfg.Run)
	defer cancel()
	if j.do != nil {
		if err := j.do(ctx); err != nil {
			s.failed(j.turn.InvestigationID, err)
		}
		return
	}
	if j.follow != nil {
		if err := s.runFollowUp(ctx, j); err != nil {
			s.failed(j.turn.InvestigationID, err)
		}
		return
	}
	if _, err := s.runner.RunWrite(ctx, j.session, j.turn); err != nil {
		s.failed(j.turn.InvestigationID, err)
	}
}

// Start is the gateway's seam. It returns nil when the investigation is running, has run, or is being run by this process; an error means the turn is not accepted and the
// gateway answers 503 (a retry is a redelivery, which Start handles the same way).
func (s *turnStarter) Start(ctx context.Context, t inputgateway.Turn) error {
	principalType, ok := session.PrincipalTypeOf(string(session.RoleEndUser))
	if !ok {
		return fmt.Errorf("%w: the end-user role has no principal type", ErrStartTurn)
	}
	if t.PrincipalKind != chain.StoredKind(principalType) { // the turn's kind is the one the Record stores (gatewayIdentity; A1072)
		// The start route is mounted for end-user sessions only (rolesEndUser). The run's role is that constant, never a value derived from the principal type: the pack's roles
		// (the end user's wire value, ops, approver, audit) and the principal types (end_user, operator, approver, auditor) differ, and Trust's technical authority (T6) reads the role (INV-12, A205 Q5).
		return fmt.Errorf("%w: the start route takes end-user sessions only", ErrStartTurn)
	}
	invID, err := investigationIDOf(t.CorrelationID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrStartTurn, err)
	}
	if !startIssuerRe.MatchString(t.AssertedBy) {
		// A584, A592, INV-12: a session without a verified issuer, or one off the contract's asserted_by pattern, is not a session: fail closed before the store is asked.
		return fmt.Errorf("%w: the session has no valid verified issuer", ErrStartTurn)
	}
	if s.isClosed() {
		return ErrStartClosed
	}
	store, err := s.stores.StarterFor(t.TenantID)
	if err != nil {
		return err
	}
	// A514 (amended), INV-12: the session carries the verified reference, the principal type of the edge's mapping and the verified issuer of the authenticated session.
	sess := orchestrator.Session{TenantID: t.TenantID, PrincipalID: t.PrincipalID, Role: string(session.RoleEndUser), AuthnRef: t.SessionID, PrincipalType: principalType, AssertedBy: t.AssertedBy}
	// t.SessionID is the authenticated session's reference, put on the identity by the edge's session middleware (gatewayIdentity): the store writes it with the role as the investigation's
	// recorded session (A441, INV-12). It is never read from the request body.
	turn := orchestrator.Turn{InvestigationID: invID, CorrelationID: t.CorrelationID, Text: t.Text, InputReceivedRef: t.Input.EventID, RequestID: t.RequestID, PackRef: t.PackRef}
	if t.ConversationRef == invID {
		return s.startFollowUp(ctx, sess, t, turn) // the gateway recorded it in the conversation it names (INP-01)
	}
	sctx, cancel := context.WithTimeout(ctx, s.cfg.Start)
	defer cancel()
	inv, _, err := store.Start(sctx, sess, investigations.StartRequest{InvestigationID: invID, CorrelationID: t.CorrelationID, InputReceivedRef: t.Input.EventID})
	if err != nil {
		return fmt.Errorf("cmd/core: the investigation cannot be started: %w", err)
	}
	if inv.Version > 0 {
		return nil // it has moved: it was run, or is being run, and a run is never made twice
	}
	_, err = s.enqueue(startJob{key: t.TenantID + "/" + t.Input.EventID, session: sess, turn: turn})
	return err
}

// submit hands one job to the pool unless the same key is in flight in this process: nil when it is taken or already running, ErrStartBusy when the pool has no
// room and ErrStartClosed after the shutdown began. It is Start's hand-over, for a caller that has made or found the investigation itself (BEN-39 P6b).
func (s *turnStarter) submit(job startJob) error {
	_, err := s.enqueue(job)
	return err
}

// enqueue gives the job to the pool. taken is false, with no error, when the same input is already in this process.
func (s *turnStarter) enqueue(job startJob) (taken bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false, ErrStartClosed
	}
	if _, running := s.inflight[job.key]; running {
		return false, nil
	}
	select {
	case s.queue <- job:
		s.inflight[job.key] = struct{}{}
		return true, nil
	default:
		return false, ErrStartBusy
	}
}

func (s *turnStarter) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// Shutdown stops taking turns, lets the queued and running ones finish (each is bounded by the run timeout) and returns. Safe to call more than once.
func (s *turnStarter) Shutdown() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.queue)
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// closeInReverse returns a function that runs the closers last to first, once.
func closeInReverse(closers ...func()) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			for i := len(closers) - 1; i >= 0; i-- {
				closers[i]()
			}
		})
	}
}

// gatewayService is the Input Gateway with its Start, its pools and its readiness. Open is true from the end of buildGatewayService until Close.
type gatewayService struct {
	Gateway *inputgateway.Gateway
	closeFn func()
	open    atomic.Bool
	starter *turnStarter // the one bounded pool of investigation workers, for the follow-up path (INP-01) and Mode 2's runs (BEN-39 P6b, wire_proposals_compose.go); nil without them
}

// Close stops reporting ready, then closes in reverse of opening: the gateway's per-tenant pools, then the workers (drained). Safe to call more than once.
func (g *gatewayService) Close() {
	if g == nil {
		return
	}
	g.open.Store(false)
	g.closeFn()
}

// Ready reports whether the gateway and its pools are open; the reason names the gateway.
func (g *gatewayService) Ready() (bool, string) {
	if g == nil || g.Gateway == nil {
		return false, "gateway is not configured"
	}
	if !g.open.Load() {
		return false, "gateway is not open"
	}
	return true, ""
}

// buildGatewayService builds the investigation workers, then the gateway over their Start. With none of the settings it returns no service and no error. A settings error is
// returned before any pool is opened. If the gateway cannot be built the workers are shut down. The composition's call (see status/EDG-01-wire-gateway.md):
//
//	svc, err := buildGatewayService(ctx, env, clk, ids, components.Records, components.Obs, recorderStarts{rec}, writeRunner, logFailed)
//
// stores is recorderStarts{rec} over buildRecorder's value, runner the *orchestrator.WriteRunner, failed a logger that records the investigation ID and the error class only.
func buildGatewayService(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, records reconstruct.TenantDBs, procObs *obsMetrics, stores startStores, runner turnRunner, failed func(string, error), packs ...func(tenantID, declared string) error) (*gatewayService, error) {
	cfg, configured, err := parseStartConfig(env)
	if err != nil {
		return nil, err
	}
	var starter *turnStarter
	var start func(context.Context, inputgateway.Turn) error
	if configured {
		if starter, err = newTurnStarter(ctx, cfg, stores, runner, failed); err != nil {
			return nil, err
		}
		start = starter.Start
	}
	g, closePools, err := buildGateway(ctx, env, clk, ids, records, procObs, start, packs...)
	if err != nil {
		if starter != nil {
			starter.Shutdown()
		}
		return nil, err
	}
	if g == nil {
		if starter != nil {
			starter.Shutdown()
			return nil, errors.New("cmd/core: the investigation workers are configured and the Input Gateway is not")
		}
		return nil, nil
	}
	svc := &gatewayService{Gateway: g, starter: starter, closeFn: closeInReverse(starter.Shutdown, closePools)}
	svc.open.Store(true)
	return svc, nil
}

// withGatewayServiceReadiness is the /readyz check of inner plus the gateway service: inner's own reason first, then the gateway until it and its pools are open.
func withGatewayServiceReadiness(inner readiness, g *gatewayService) readiness {
	return func() (bool, string) {
		if ok, reason := inner(); !ok {
			return false, reason
		}
		return g.Ready()
	}
}
