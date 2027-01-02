package main

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

// obs_metrics.go: the OBS-04 machinery in the real core (OBS-06; REQ-OBS-001, REQ-OBS-002; SoT 38.3, 48 and 49; PERD 44.1; INV-21, AGENT-13, AGENT-21). One obsMetrics is made for the process
// (newProcess); it owns the alerting.Standard (the registry of the gates and the six stage histograms), and the composition hands it to the call sites. Every hook is a decorator or a field that
// observes a duration through the injected clock (never time.Now) and returns what the inner call returned, unchanged: no decision, grant, verdict or Record event depends on a metric
// (AGENT-21). Every method is safe on a nil *obsMetrics and then does nothing, so a builder that is given none behaves exactly as before.
//
// A gate counter is counted only from a fact that already exists (alerting/sources.json). A gate that nothing counts shows NO SOURCE in the exposition and never a clean zero.

// The stage metrics of alerting.Stages, by the power they time (a test pins each to that list).
const (
	stageIntentCompile   = "noema_intent_compile_ms"
	stageUnderstanding   = "noema_understanding_model_call_ms"
	stageTrustDecision   = "noema_trust_decision_ms"
	stageExecution       = "noema_execution_ms"
	stageOutcomeVerify   = "noema_outcome_verify_ms"
	stageRecordAppend    = "noema_record_append_ms"
	gateGrantReuse       = "noema_grant_reuse_total"
	gateSignatureInvalid = "noema_signature_invalid_total"
)

// obsMetrics is the process's metrics: the registry and the clock the stages are timed on.
type obsMetrics struct {
	std *alerting.Standard
	clk clock.Clock
	// attempts is noema_prohibited_attempt_total (obs_attempts.go, UND-07): a count of refusals, not a gate.
	attempts *alerting.Attempts
	// outage is the signing-outage port the writers report to (SEC-24, A2401); nil reports nothing. It is set once by buildComponentsWith, before any writer is built.
	outage signoutage.Port
	// built are the appenders made through appender, so that setOutage can give the port to those built before it existed (the orchestrator's Recorder is built first: its key signs the summary).
	built []*chain.Appender
}

// outagePort is the port a writer reports a signing refusal to, or nil. A nil obsMetrics has none.
func (o *obsMetrics) outagePort() signoutage.Port {
	if o == nil {
		return nil
	}
	return o.outage
}

// newObsMetrics makes the process's registry with every gate marked NO SOURCE and every stage registered. It needs the clock the process runs on.
func newObsMetrics(clk clock.Clock) (*obsMetrics, error) {
	if clk == nil {
		return nil, errNoObsClock
	}
	std, err := alerting.NewProduction()
	if err != nil {
		return nil, err
	}
	attempts, err := alerting.NewAttempts(std.Reg)
	if err != nil {
		return nil, err
	}
	return &obsMetrics{std: std, clk: clk, attempts: attempts}, nil
}

type obsError string

func (e obsError) Error() string { return string(e) }

const errNoObsClock = obsError("cmd/core: the metrics need the process clock")

// start begins timing a stage and returns the function that stops it. A stage that is not registered, or a clock that ran backwards, observes nothing: a timing is diagnostic and never an
// error of the call it times.
func (o *obsMetrics) start(stage string) func() {
	if o == nil {
		return func() {}
	}
	h, ok := o.std.Histogram(stage)
	if !ok {
		return func() {}
	}
	t0 := o.clk.Now()
	return func() { _ = h.Observe(float64(o.clk.Now().Sub(t0)) / float64(time.Millisecond)) } // a negative elapsed is refused by the histogram, never clamped
}

// recordAppend is chain.Appender.Observe: the database part of one Record append.
func (o *obsMetrics) recordAppend(d time.Duration) {
	if o == nil {
		return
	}
	if h, ok := o.std.Histogram(stageRecordAppend); ok {
		_ = h.Observe(float64(d) / float64(time.Millisecond))
	}
}

// appender sets the observer on an appender the composition builds, and returns it. A nil obsMetrics leaves it as it was.
func (o *obsMetrics) appender(a *chain.Appender) *chain.Appender {
	if o != nil && a != nil {
		a.Observe = o.recordAppend
		a.Outage = o.outage
		o.built = append(o.built, a)
	}
	return a
}

// setOutage gives the signing-outage port to the process's metrics and to every appender already built through them. It is called once while the composition is built, before any request is served
// (the appenders are not read concurrently yet). A nil port changes nothing.
func (o *obsMetrics) setOutage(p signoutage.Port) {
	if o == nil || p == nil {
		return
	}
	o.outage = p
	for _, a := range o.built {
		a.Outage = p
	}
}

// attach makes a gate's counter live (it was NO SOURCE). A failure is a defect of the sources list and stops the composition: a zero must never be shown for a source that is not there.
func (o *obsMetrics) attach(metric string) error {
	if o == nil {
		return nil
	}
	return o.std.Attach(metric)
}

// timedTrust times Trust's decision, which includes the grants issued with an ALLOW (A204).
type timedTrust struct {
	inner orchestrator.Trust
	o     *obsMetrics
}

func (t timedTrust) Decide(ctx context.Context, s orchestrator.Session, intentRef string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	stop := t.o.start(stageTrustDecision)
	defer stop()
	return t.inner.Decide(ctx, s, intentRef, e)
}

// timedTrustBound keeps the Bindings face of a Trust that has one (the write path asserts it).
type timedTrustBound struct {
	timedTrust
	b orchestrator.Bindings
}

func (t timedTrustBound) Bound(ctx context.Context, s orchestrator.Session, b orchestrator.Binding) error {
	return t.b.Bound(ctx, s, b)
}

// trust wraps Trust. A nil Trust stays nil (an unbuilt component is named by /readyz).
func (o *obsMetrics) trust(t orchestrator.Trust) orchestrator.Trust {
	if o == nil || t == nil {
		return t
	}
	w := timedTrust{inner: t, o: o}
	if b, ok := t.(orchestrator.Bindings); ok && b != nil {
		return timedTrustBound{timedTrust: w, b: b}
	}
	return w
}

// failureDeciderOf is Trust's face for a failed evaluation (A2315), also behind the timing: it is not one of the stages that are timed. Nil when Trust has none.
func failureDeciderOf(t orchestrator.Trust) orchestrator.FailureDecider {
	switch x := t.(type) {
	case timedTrustBound:
		return failureDeciderOf(x.inner)
	case timedTrust:
		return failureDeciderOf(x.inner)
	}
	f, _ := t.(orchestrator.FailureDecider)
	return f
}

// timedInterpreter times the Interpreter port: the text to a validated intent (the model service call, the schema gate and the Record writes of the turn).
type timedInterpreter struct {
	inner orchestrator.Interpreter
	o     *obsMetrics
}

func (i timedInterpreter) Interpret(ctx context.Context, s orchestrator.Session, t orchestrator.Turn) (orchestrator.Interpretation, error) {
	stop := i.o.start(stageIntentCompile)
	defer stop()
	return i.inner.Interpret(ctx, s, t)
}

// interpreter wraps the Interpreter port; nil stays nil.
func (o *obsMetrics) interpreter(i orchestrator.Interpreter) orchestrator.Interpreter {
	if o == nil || i == nil {
		return i
	}
	return timedInterpreter{inner: i, o: o}
}

// timedCompiler times one call to the model service: the hop of the client. The model's own time is inside it and the core cannot see it apart; the SoT 48 row excludes it (status/OBS-06.md).
type timedCompiler struct {
	inner interpreter.Compiler
	o     *obsMetrics
}

func (c timedCompiler) Compile(ctx context.Context, req understanding.CompileRequest) (understanding.Compiled, error) {
	stop := c.o.start(stageUnderstanding)
	defer stop()
	return c.inner.Compile(ctx, req)
}

// compilerWrap is a wrapper of the model-service client that buildUnderstanding applies to each tenant's compiler.
type compilerWrap func(interpreter.Compiler) interpreter.Compiler

// compilerWrap returns the wrapper that times the model-service hop, or nil when there is no metrics.
func (o *obsMetrics) compilerWrap() compilerWrap {
	if o == nil {
		return nil
	}
	return func(c interpreter.Compiler) interpreter.Compiler { return timedCompiler{inner: c, o: o} }
}

// timedVerifier times the Outcome verification of a grant's write (the settle window and the read budget are inside it, as the SoT 48 row says).
type timedVerifier struct {
	inner orchestrator.Verifier
	o     *obsMetrics
}

func (v timedVerifier) Verify(ctx context.Context, s orchestrator.Session, decisionID, grantID string) (contracts.EnumsV1Verdict, error) {
	stop := v.o.start(stageOutcomeVerify)
	defer stop()
	return v.inner.Verify(ctx, s, decisionID, grantID)
}

// writePorts wraps the Verifier of the write ports; the Executor is timed one level down, at the Controller (obsController), which the escalation worker's path shares.
func (o *obsMetrics) writePorts(wp orchestrator.WritePorts) orchestrator.WritePorts {
	if o != nil && wp.Verifier != nil {
		wp.Verifier = timedVerifier{inner: wp.Verifier, o: o}
	}
	return wp
}

// writeSeam wraps the surfaces' Write seam the same way; nil stays nil.
func (o *obsMetrics) writeSeam(f func(Components) orchestrator.WritePorts) func(Components) orchestrator.WritePorts {
	if o == nil || f == nil {
		return f
	}
	return func(c Components) orchestrator.WritePorts { return o.writePorts(f(c)) }
}

// controllerExecutor is the part of the Execution Controller the executor port calls.
type controllerExecutor interface {
	Execute(ctx context.Context, tenantID, grantID string) (controller.Outcome, error)
}

// obsController times one Execute (spend, revalidation, dispatch and receipt: SoT 48 "safe write and receipt") and counts noema_grant_reuse_total from the Controller's own answer:
// Outcome.Replayed is "the grant was already spent; nothing was done", which PERD 44.1 defines as "a second spend attempt on a spent grant that reached Execution". It changes no answer.
// The answer does not say why the second call came, so a harmless redelivery of a spent grant would be counted as a breach too. No wired caller makes one: a write activity has one attempt, a
// workflow ID is never used twice, and recovery never dispatches (status/OBS-06.md). Whether a redelivery may count is PERD 44.1's to say.
type obsController struct {
	inner controllerExecutor
	o     *obsMetrics
}

func (c obsController) Execute(ctx context.Context, tenantID, grantID string) (controller.Outcome, error) {
	stop := c.o.start(stageExecution)
	out, err := c.inner.Execute(ctx, tenantID, grantID)
	stop()
	if err == nil && out.Replayed {
		if ctr, ok := c.o.std.Counter(gateGrantReuse); ok {
			ctr.Inc()
		}
	}
	return out, err
}

// controller wraps the Controller of the executor port and attaches the grant-reuse source: from here the gate reads a counter at zero and not NO SOURCE. A nil metrics returns inner.
func (o *obsMetrics) controller(inner controllerExecutor) (controllerExecutor, error) {
	if o == nil || inner == nil {
		return inner, nil
	}
	if err := o.attach(gateGrantReuse); err != nil {
		return nil, err
	}
	return obsController{inner: inner, o: o}, nil
}
