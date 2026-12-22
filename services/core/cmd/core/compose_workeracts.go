package main

// compose_workeracts.go builds the activities of the Temporal worker from what the composition holds (STM-01, STM-04; A1047; REQ-EXE-006, REQ-TRU-002, REQ-AG-001; INV-03, INV-12, INV-30,
// AGENT-08, AGENT-16): the grant executor over each tenant's own Controller, the case read-back over the case client, and the route issuer over Trust's own route decision (the intake's
// continuation entry, the admitted scope of the correlation, the runnable steps of the pack's graph and the session the investigation recorded). A missing part leaves the activities nil, and
// the worker stays the plain gap. The worker decides nothing: Trust does, and the activities only carry its answer.

import (
	"context"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"log/slog"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnable"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnableport"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/workflows"
)

var errNoWorkerTenant = errors.New("cmd/core: the worker has no Controller for this tenant")

// tenantGrantExecutor routes ExecuteGrant to that tenant's own Controller (INV-11).
type tenantGrantExecutor map[string]workflows.GrantExecutor

func (t tenantGrantExecutor) ExecuteGrant(ctx context.Context, tenantID, grantID string) (workflows.GrantRun, error) {
	e, ok := t[tenantID]
	if !ok {
		return workflows.GrantRun{}, errNoWorkerTenant
	}
	return e.ExecuteGrant(ctx, tenantID, grantID)
}

// routeDecider is the cmd/core RouteDecider over Trust's session hand-off.
type routeDecider struct{ next stepDecider }

// DecideRoute asks Trust for the route step as a step of the escalation that follows the disposition the workflow names (A534, A539): the disposition travels with the request, like the create's
// and the evidence's, so the intake verifies it and the route is decided as a write of the plan (A1257). A route that names no case is no request (INV-01).
func (r routeDecider) DecideRoute(ctx context.Context, d RouteDecision) (RouteDecisionResult, error) {
	if d.CaseID == "" {
		return RouteDecisionResult{}, trustport.ErrRouteRequest
	}
	res, err := r.next.DecideStep(ctx, trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: d.TenantID, CorrelationID: d.CorrelationID, CaseID: d.CaseID, OwnerQueue: d.OwnerQueue, CapabilityID: d.CapabilityID},
		DispositionDecisionID: d.DispositionDecisionID})
	if err != nil {
		return RouteDecisionResult{}, err
	}
	return RouteDecisionResult{Outcome: res.Outcome, DecisionID: res.DecisionID, GrantIDs: res.GrantIDs}, nil
}

// tenantSessions routes SessionByCorrelation to the orchestrator's own store of the tenant.
type tenantSessions struct{ rec *orchestratorRecorder }

func (t tenantSessions) SessionByCorrelation(ctx context.Context, tenantID, correlationID string) (investigations.RecordedSession, error) {
	s, ok := t.rec.stores[tenantID]
	if !ok {
		return investigations.RecordedSession{}, errNoWorkerTenant
	}
	return s.SessionByCorrelation(ctx, tenantID, correlationID)
}

// composeWorkerActivities builds the activities, or returns nil when a part is missing. A part that is given and cannot be applied is an error that names it.
func composeWorkerActivities(env Env, d composeDeps, c Components, parts TrustParts, side *executionSide) (*workflows.EscalateActivities, stepDecider, error) {
	if side == nil || len(side.Controllers) == 0 || parts.Service == nil || d.Pack == nil || c.PolicyFacts == nil || len(c.TrustLogins) == 0 || d.LoadKeys == nil {
		return nil, nil, nil
	}
	rec, _ := c.Ports.Recorder.(*orchestratorRecorder)
	if rec == nil {
		return nil, nil, nil
	}
	reader, _, err := casesource.ReadBack(env.Getenv)
	if err != nil {
		return nil, nil, err
	}
	if reader == nil {
		return nil, nil, nil
	}
	timeout, err := recorderSettingMS(env, EnvTrustDBTimeout)
	if err != nil {
		return nil, nil, nil
	}
	pack, err := d.Pack(env)
	if err != nil || pack == nil {
		return nil, nil, nil
	}
	pools, err := trustpg.NewPools(c.TrustLogins)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the worker: the Trust logins are not usable")
	}
	scopes, err := trustport.NewRouteScopeReader(txLogins{pools}, timeout)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the worker: the route scopes: %w", err)
	}
	// A1257: the steps this decider asks about are the escalation plan's, so what may run now is read from the escalation graph (the pack's, by the configured id), and not from the
	// graph of the intent node, which names the investigation's own steps.
	escGraph := env.Getenv(EnvTrustEscalationGraph)
	if escGraph == "" {
		return nil, nil, fmt.Errorf("cmd/core: the worker: %s is not set", EnvTrustEscalationGraph)
	}
	escGraphs := runnableport.PackGraphs{Pack: pack, GraphID: func(string) (string, bool) { return escGraph, true }}
	escConditions := func(ctx context.Context, tenantID, node string) ([]string, error) {
		g, err := escGraphs.GraphOf(ctx, tenantID, node)
		if err != nil {
			return nil, err
		}
		return graphConditions(g), nil
	}
	escStepConditions := func(ctx context.Context, tenantID, node, capabilityID string) ([]string, error) {
		g, err := escGraphs.GraphOf(ctx, tenantID, node)
		if err != nil {
			return nil, err
		}
		return graphConditions(runnableport.StepGraph(g, capabilityID)), nil
	}
	escFacts, err := intakeadapters.NewGraphFacts(pack.PackBytes(), escConditions, c.PolicyFacts)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the worker: the escalation facts: %w", err)
	}
	escFacts = escFacts.WithStepConditions(escStepConditions)
	if err := plugIntentNodeRunnable(parts.Service, pack, c.PolicyFacts); err != nil {
		return nil, nil, err
	}
	if c.packRoutes != nil && parts.Service.Runnable != nil { // a node of another pack of the tenant's set is asked of its own pack (GW1, A1359)
		routed, err := routedNodeRunnables(c.packRoutes, c.packFacts, parts.Service.Runnable)
		if err != nil {
			return nil, nil, err
		}
		parts.Service.Runnable = routed
	}
	decider := trustport.RouteSessionHandoff{Sessions: tenantSessions{rec}, Next: trustport.RouteDecider{Trust: parts.Service, Scopes: scopes, Runnable: classedRunnable{runnableport.Adapter{Graphs: escGraphs, Facts: runnableport.FactsAdapter{Graph: escFacts}}}, Fresh: freshEvidence{c.Ports.Evidence}, Stopped: routeStopped(c.AccessLog)}}
	issuer, err := newRouteGrantIssuer(routeDecider{decider})
	if err != nil {
		return nil, nil, err
	}
	exec := tenantGrantExecutor{}
	for tenant, ctl := range side.Controllers {
		exec[tenant] = loggedExecutor{inner: bridge.GrantExecutor{Controller: ctl}, log: c.AccessLog}
	}
	acts := &workflows.EscalateActivities{Executor: exec, Reader: reader, Issuer: issuer, Evidence: evidenceGrantIssuer{trust: decider}}
	if rec != nil && side.Verifier != nil {
		acts.Verifier = loggedVerifier{inner: grantVerifier{sessions: tenantSessions{rec}, verifier: side.Verifier}, log: c.AccessLog}
	}
	ends, err := newEscalationEnds(rec) // RCV-06 gap 4 (A1434): every end of a case hands its investigation off
	if err != nil {
		return nil, nil, err
	}
	acts.Ends = ends
	return acts, decider, nil
}

// graphConditions is every predicate of a graph: node preconditions and edge conditions.
func graphConditions(g runnable.Graph) []string {
	var out []string
	for _, n := range g.Nodes {
		out = append(out, n.Preconditions...)
	}
	for _, e := range g.Edges {
		if e.Condition != "" {
			out = append(out, e.Condition)
		}
	}
	return out
}

// loggedExecutor reports, once per grant run that did not end in an acknowledged receipt, where the escalation stopped, in the one line Trust's stops use (A1310, which the job's log filter
// already reads): the void reason, the receipt state, the transport class and the raw code, all a fixed vocabulary of the controller, or, for a run that failed, the error's layers and
// type (never its message). It changes nothing in the run. A nil logger reports nothing.
type loggedExecutor struct {
	inner workflows.GrantExecutor
	log   *slog.Logger
}

func (l loggedExecutor) ExecuteGrant(ctx context.Context, tenantID, grantID string) (workflows.GrantRun, error) {
	run, err := l.inner.ExecuteGrant(ctx, tenantID, grantID)
	switch {
	case l.log == nil:
	case err != nil:
		logUnrecorded(l.log, "ERROR", "execute_grant", refusalWords(err), err)
	case !run.Acknowledged():
		logUnrecorded(l.log, "NOT_ACKNOWLEDGED", "execute_grant", []string{run.Void, run.State, run.TransportClass, run.RawCode}, nil)
	}
	return run, err
}

// loggedVerifier reports each verification the escalation asks for, in the same fixed vocabulary: the verdict, or, for a refusal, the NAME of the sentinel that ends it (A1316), then the layers and
// type of the error; never its message (A1310, A1257b, AGENT-13).
type loggedVerifier struct {
	inner workflows.GrantVerifier
	log   *slog.Logger
}

func (l loggedVerifier) VerifyGrant(ctx context.Context, req workflows.VerifyRequest) (string, error) {
	verdict, err := l.inner.VerifyGrant(ctx, req)
	if l.log != nil {
		if err != nil {
			logUnrecorded(l.log, "ERROR", "verify_read", []string{req.GrantID, sentinelName(err)}, err)
		} else {
			logUnrecorded(l.log, "VERDICT", "verify_read", []string{req.GrantID, verdict}, nil)
		}
	}
	return verdict, err
}

var refusalWordsRe = regexp.MustCompile(`^[A-Za-z ,:'-]{1,160}$`)

// refusalWords is the plan source's own reason for a refusal, when the error is one and the reason is plain words (a fixed sentence of the source, with no value in it); otherwise nothing.
func refusalWords(err error) []string {
	var named interface{ PlanReason() string } // the planner's own fixed vocabulary of why a plan is refused
	if errors.As(err, &named) && refusalWordsRe.MatchString(strings.ReplaceAll(named.PlanReason(), "_", " ")) {
		return []string{named.PlanReason()}
	}
	if !errors.Is(err, errPlanRefused) {
		return nil
	}
	_, reason, ok := strings.Cut(err.Error(), errPlanRefused.Error()+": ")
	if !ok || !refusalWordsRe.MatchString(reason) {
		return nil
	}
	return []string{reason}
}

// sentinels are the refusals of the verification path, each with the fixed name the log carries. The name is the Go identifier of the sentinel, so a refusal reads as what it is and never as the
// type of a bare errors.New.
var sentinels = []struct {
	err  error
	name string
}{
	{ErrOutcomeBinding, "ErrOutcomeBinding"}, {ErrTargetEntity, "ErrTargetEntity"}, {ErrNoOutcomeForTenant, "ErrNoOutcomeForTenant"},
	{request.ErrBinding, "request.ErrBinding"}, {request.ErrPlanStep, "request.ErrPlanStep"}, {request.ErrIncomplete, "request.ErrIncomplete"}, {request.ErrMismatch, "request.ErrMismatch"},
	{request.ErrState, "request.ErrState"}, {request.ErrAckMissing, "request.ErrAckMissing"}, {request.ErrReceiptNotVerified, "request.ErrReceiptNotVerified"}, {request.ErrReceiptUnsigned, "request.ErrReceiptUnsigned"},
	{outcomeverifier.ErrDefinition, "verifier.ErrDefinition"}, {outcomeverifier.ErrAlreadyVerified, "verifier.ErrAlreadyVerified"},
}

// sentinelName is the name of the first sentinel the error wraps, or "none" when it wraps none; the settle window, which is not a sentinel value, is named by its type.
func sentinelName(err error) string {
	for _, s := range sentinels {
		if errors.Is(err, s.err) {
			return s.name
		}
	}
	var open *outcomeverifier.ErrSettleWindowOpen
	if errors.As(err, &open) {
		return "verifier.ErrSettleWindowOpen"
	}
	return "none"
}
