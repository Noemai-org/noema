package main

// compose_escalation.go wires the escalation of a recorded ESCALATE disposition (A1255, items 1 and 2; REQ-TRU-010, REQ-EXE-006, REQ-RCV-002, REQ-VER-001; INV-03, INV-12, INV-14,
// INV-30; AGENT-08, AGENT-16; A503, A891, A1254 B1): the queue of the case from the pack's priority routing for the phase the clocks give (never a constant), the start of the workflow once
// per disposition decision with the create grant Trust issued for it, and the verification of each write by its key. Trust decides every grant; this file carries answers and decides nothing.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"go.temporal.io/api/serviceerror"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/priorityrouting"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// ErrEscalationNotReady is returned while the escalation's parts (the Temporal client and Trust's step decision) are not built: nothing is started and the run reports it.
var ErrEscalationNotReady = errors.New("cmd/core: the escalation is not ready to start")

// ErrEscalationQueue is returned when the phase of the case's clocks cannot be computed or the pack's routing has no entry for it: no queue is guessed (A660).
var ErrEscalationQueue = errors.New("cmd/core: the escalation queue cannot be named from the pack's routing")

// lateEscalation is the orchestrator.Escalation the runner is given before the worker exists: it forwards to the real one once the composition has built it.
type lateEscalation struct {
	mu   sync.RWMutex
	impl orchestrator.Escalation
}

func (l *lateEscalation) set(e orchestrator.Escalation) {
	l.mu.Lock()
	l.impl = e
	l.mu.Unlock()
}

// Start implements orchestrator.Escalation.
func (l *lateEscalation) Start(ctx context.Context, s orchestrator.Session, e orchestrator.EscalationRequest) error {
	l.mu.RLock()
	impl := l.impl
	l.mu.RUnlock()
	if impl == nil {
		return ErrEscalationNotReady
	}
	return impl.Start(ctx, s, e)
}

// escalationQueues names the queue of an escalation case: the phase of the clocks that apply to the correlation's admitted intent node, read over the correlation's sealed snapshot at the
// service clock (the code of T12: trust/clocks.Evaluate), then the pack's priority routing entry for that phase. The most severe phase of the clocks that apply is the case's. A node with
// no clock, a phase the pack's routing does not list and every read that fails are errors (A660), never a constant.
type escalationQueues struct {
	scopes trustport.RouteScopes
	clocks intake.Clocks
	clock  clock.Clock
	table  *priorityrouting.Table
}

var _ orchestrator.EscalationQueues = escalationQueues{}

var phaseSeverity = []clocks.Phase{clocks.Breached, clocks.AtRisk, clocks.Running, clocks.NotStarted}

// QueueFor implements orchestrator.EscalationQueues. The decision id is the run's own (the orchestrator checked it); the phase is read from the Record's rows by correlation, as T12 reads it.
func (q escalationQueues) QueueFor(ctx context.Context, s orchestrator.Session, _ string) (string, error) {
	if q.scopes == nil || q.clocks == nil || q.clock == nil || q.table == nil {
		return "", ErrEscalationQueue
	}
	corr := telemetry.CorrelationFrom(ctx)
	sc, err := q.scopes.ScopeFor(ctx, s.TenantID, corr, intake.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Role: s.Role})
	if err != nil {
		return "", fmt.Errorf("%w: the scope: %w", ErrEscalationQueue, err)
	}
	cq := intake.ClockQuery{TenantID: s.TenantID, IntentNode: sc.IntentNode, SnapshotID: sc.EvidenceSnapshotID}
	set, err := q.clocks.Applicable(ctx, cq)
	if err != nil {
		return "", fmt.Errorf("%w: the clocks: %w", ErrEscalationQueue, err)
	}
	if len(set.Clocks) == 0 {
		return "", fmt.Errorf("%w: no clock applies to the intent node", ErrEscalationQueue)
	}
	now := q.clock.Now().Unix()
	seen := map[clocks.Phase]bool{}
	for _, c := range set.Clocks {
		st, err := clocks.Evaluate(c.Clock, c.Anchor, now, set.AtRisk)
		if err != nil {
			return "", fmt.Errorf("%w: a clock: %w", ErrEscalationQueue, err)
		}
		seen[st.Phase] = true
	}
	for _, p := range phaseSeverity {
		if !seen[p] {
			continue
		}
		e, ok := q.table.Lookup(string(p))
		if !ok {
			return "", fmt.Errorf("%w: the routing lists no entry for the phase", ErrEscalationQueue)
		}
		return e.OwnerQueue, nil
	}
	return "", ErrEscalationQueue
}

// stepDecider is Trust's decision of one step of the escalation graph, with the session the investigation recorded (trustport.RouteSessionHandoff).
type stepDecider interface {
	DecideStep(ctx context.Context, r trustport.StepRequest) (trustport.RouteResult, error)
}

// escalationStarter is the part of the starter the adapter uses.
type escalationStarter interface {
	Start(ctx context.Context, r EscalationStart) (StartedEscalation, error)
}

// escalationStart is the orchestrator.Escalation: it asks Trust for the action decision on the create capability that follows the disposition (A503) and starts the workflow with the
// grant that decision issued. The workflow id derives from the disposition decision id, so a second start finds the first and starts nothing.
type escalationStart struct {
	trust   stepDecider
	create  string // the capability of the first write, by the pack's binding
	starter escalationStarter
	timeout time.Duration
}

var _ orchestrator.Escalation = escalationStart{}

// Start implements orchestrator.Escalation.
func (e escalationStart) Start(ctx context.Context, s orchestrator.Session, r orchestrator.EscalationRequest) error {
	if e.trust == nil || e.create == "" || e.starter == nil || e.timeout <= 0 {
		return ErrEscalationNotReady
	}
	corr := telemetry.CorrelationFrom(ctx)
	if corr == "" || r.DispositionDecisionID == "" || r.Queue == "" {
		return fmt.Errorf("%w: the request does not name its correlation, disposition or queue", ErrEscalationStart)
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.timeout)
		defer cancel()
	}
	grant := r.CreateGrantID // A2315: Trust was asked before a process stopped, and its answer stands; one that expired meanwhile is voided and decided again by the workflow (redecide.go)
	if grant == "" {
		var err error
		if grant, err = firstGrant(ctx, e.trust, e.create, s.TenantID, corr, r.DispositionDecisionID); err != nil {
			return err
		}
	}
	_, err := e.starter.Start(ctx, EscalationStart{Session: s, CorrelationID: corr, DispositionDecisionID: r.DispositionDecisionID, CreateGrantID: grant, PlannedQueue: r.Queue, InvestigationID: r.InvestigationID})
	var already *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(err, &already) {
		return nil // the escalation of this disposition was started before: nothing is started twice
	}
	return err
}

// firstGrant asks Trust for the action decision on the first write of the handoff and gives its grant.
func firstGrant(ctx context.Context, trust stepDecider, create, tenantID, corr, dispositionID string) (string, error) {
	res, err := trust.DecideStep(ctx, trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: tenantID, CorrelationID: corr, CapabilityID: create}, DispositionDecisionID: dispositionID})
	if err != nil {
		return "", fmt.Errorf("cmd/core: Trust's decision on the create: %w", err)
	}
	switch {
	case res.Outcome != string(contracts.EnumsV1DecisionOutcomeALLOW):
		return "", fmt.Errorf("Trust did not allow the create (outcome %s, reasons %s, stopped at %s): %w", res.Outcome, strings.Join(res.Reasons, " "), res.StoppedAt, ErrEscalationStart)
	case res.DecisionID == "" || len(res.GrantIDs) != 1 || !strings.HasPrefix(res.GrantIDs[0], "grt_") || len(res.GrantIDs[0]) == len("grt_"):
		return "", fmt.Errorf("%w: an ALLOW for the create must carry a decision and exactly one grant", ErrEscalationStart)
	}
	return res.GrantIDs[0], nil
}

// evidenceGrantIssuer asks Trust for the grant of the investigation-evidence write: the case read back and the sealed snapshot's hash as the packet (A1255, item 2d).
type evidenceGrantIssuer struct {
	trust      stepDecider
	capability string
}

var _ workflows.EvidenceGrantIssuer = evidenceGrantIssuer{}

// IssueEvidenceGrant implements workflows.EvidenceGrantIssuer. Anything but an ALLOW with a decision and exactly one grant is no grant (INV-01).
func (i evidenceGrantIssuer) IssueEvidenceGrant(ctx context.Context, req workflows.RouteGrantRequest) (string, error) {
	for name, v := range map[string]string{"tenant": req.TenantID, "correlation": req.CorrelationID, "case": req.CaseID, "capability": i.capability} {
		if v == "" {
			return "", fmt.Errorf("%w: the request does not name its %s", ErrRouteGrantRefused, name)
		}
	}
	res, err := i.trust.DecideStep(ctx, trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: req.TenantID, CorrelationID: req.CorrelationID, CaseID: req.CaseID, CapabilityID: i.capability},
		WithEvidencePacket: true, DispositionDecisionID: req.DispositionDecisionID})
	if err != nil {
		return "", fmt.Errorf("worker: Trust evidence decision: %w", err)
	}
	switch {
	case res.Outcome != string(contracts.EnumsV1DecisionOutcomeALLOW):
		return "", fmt.Errorf("%w: the outcome is not ALLOW", ErrRouteGrantRefused)
	case res.DecisionID == "" || len(res.GrantIDs) != 1 || !strings.HasPrefix(res.GrantIDs[0], "grt_") || len(res.GrantIDs[0]) == len("grt_"):
		return "", fmt.Errorf("%w: an ALLOW must carry exactly one grant", ErrRouteGrantRefused)
	}
	return res.GrantIDs[0], nil
}

// grantVerifier asks Outcome for the verdict of one write by its key, as the session the investigation recorded (INV-12). The verifier waits out the write's settle window (A1254, B1).
type grantVerifier struct {
	sessions trustport.RouteSessions
	verifier orchestrator.Verifier
}

var _ workflows.GrantVerifier = grantVerifier{}

// VerifyGrant implements workflows.GrantVerifier.
func (g grantVerifier) VerifyGrant(ctx context.Context, req workflows.VerifyRequest) (string, error) {
	if g.sessions == nil || g.verifier == nil || req.TenantID == "" || req.CorrelationID == "" || req.GrantID == "" || req.DispositionDecisionID == "" {
		return "", errors.New("cmd/core: the verification request is incomplete")
	}
	rec, err := g.sessions.SessionByCorrelation(ctx, req.TenantID, req.CorrelationID)
	if err != nil {
		return "", fmt.Errorf("cmd/core: the recorded session: %w", err)
	}
	v, err := g.verifier.Verify(ctx, orchestrator.Session{TenantID: req.TenantID, PrincipalID: rec.PrincipalID, Role: rec.PrincipalRole}, req.DispositionDecisionID, req.GrantID)
	if err != nil {
		return "", err
	}
	return string(v), nil
}

// composeEscalationQueues builds the queue port from what the composition holds: the route scope reader over the Trust logins, the Clocks input of the Trust service, the service clock and
// the pack's priority routing member. A part that is missing leaves it nil (the runner then starts no escalation) and an unusable member is the same: nothing is guessed (A660).
func composeEscalationQueues(d composeDeps, env Env, c Components, parts TrustParts, clk clock.Clock) orchestrator.EscalationQueues {
	if parts.Service == nil || parts.Service.Ports.Clocks == nil || len(c.TrustLogins) == 0 || d.Verified == nil || clk == nil {
		return nil
	}
	timeout, err := recorderSettingMS(env, EnvTrustDBTimeout)
	if err != nil {
		return nil
	}
	pools, err := trustpg.NewPools(c.TrustLogins)
	if err != nil {
		return nil
	}
	scopes, err := trustport.NewRouteScopeReader(txLogins{pools}, timeout)
	if err != nil {
		return nil
	}
	verified, err := d.Verified(env)
	if err != nil || len(verified.PriorityRouting) == 0 {
		return nil
	}
	table, err := priorityrouting.Parse(verified.PriorityRouting)
	if err != nil {
		return nil
	}
	return escalationQueues{scopes: scopes, clocks: parts.Service.Ports.Clocks, clock: clk, table: table}
}

// plugEscalationPlan gives the Trust service what it needs to treat the pack's escalation plan as one (A562, A1256): the set of the plan's write capabilities from the pack's escalation graph
// (so a step records the disposition it follows) and the Record's answer about that disposition (so T10 lets the step through for the same reason). A part that is missing leaves the
// service as it was: no step is an escalation step, and a step still escalates at T10 (fail closed).
func plugEscalationPlan(d composeDeps, env Env, c Components, parts TrustParts) error {
	if parts.Service == nil || d.Pack == nil || len(c.TrustLogins) == 0 {
		return nil
	}
	graph := env.Getenv(EnvTrustEscalationGraph)
	timeout, err := recorderSettingMS(env, EnvTrustDBTimeout)
	if graph == "" || err != nil {
		return nil
	}
	pack, err := d.Pack(env)
	if err != nil || pack == nil {
		return nil
	}
	set, err := trustpack.EscalationSetFromPack(pack, graph)
	if err != nil {
		return fmt.Errorf("cmd/core: %s: %w", EnvTrustEscalationGraph, err)
	}
	pools, err := trustpg.NewPools(c.TrustLogins)
	if err != nil {
		return nil
	}
	disp, err := trustpg.NewDispositions(pools, timeout)
	if err != nil {
		return nil
	}
	parts.Service.Escalation, parts.Service.Dispositions = set, disp
	return nil
}

// plugEscalationStarter plugs the escalation starter in once the worker is built. A starter that cannot be built is no start and no write, but it is not silent: one WARN line through the
// redactor says that the escalation stays unstarted and which part failed, in fixed words (never the error's text, AGENT-13). No worker configuration at all is the not-configured case and says nothing.
func plugEscalationStarter(late *lateEscalation, steps plannedSteps, wc workflowClient, w *WorkerConfig, werr error, logger *slog.Logger) {
	if werr != nil {
		warnEscalationUnstarted(logger, "worker_config_invalid")
		return
	}
	if w == nil {
		return
	}
	if steps.create == "" { // nothing is written that the pack's other steps could not follow
		warnEscalationUnstarted(logger, "steps_not_bound")
		return
	}
	starter, err := NewEscalationStarter(wc, w)
	if err != nil {
		warnEscalationUnstarted(logger, "starter_not_built")
		return
	}
	late.set(escalationStart{trust: steps.trust, create: steps.create, starter: starter, timeout: w.ActivityTimeout})
}

func warnEscalationUnstarted(logger *slog.Logger, part string) {
	if logger != nil {
		logger.Warn("escalation starter not built: an escalation will not start", "part", part)
	}
}
