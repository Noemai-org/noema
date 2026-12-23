package main

// AMB-05 (REQ-AMB-006, REQ-EXE-006; INV-12, INV-30, AGENT-16): the timer of a waiting investigation is registered on the core's worker, started when the wait begins, started again for every waiting
// investigation when the process starts, and never the reason a run fails. All data is SYNTHETIC.

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/workflows"
)

func (w *resWorld) start(c workflowClient) {
	w.t.Helper()
	w.lapses.Start(clzCtx(w.t), c, escStartCfg(), time.Second)
	w.lapses.mu.Lock()
	done := w.lapses.done
	w.lapses.mu.Unlock()
	<-done
}

// The move to AWAITING_CLARIFICATION, and no other, starts the timer of that wait, after the move is on the Record.
func TestAMB05TheTimerStartsWhenAnInvestigationBeginsToWait(t *testing.T) {
	w := newResWorld(t)
	c := &escStartRecorder{}
	w.start(c)
	w.ask()
	if len(c.calls) != 1 {
		t.Fatalf("%d starts; want one, for the wait alone", len(c.calls))
	}
	got := c.calls[0]
	want := workflows.LapseInput{TenantID: clzTenant, InvestigationID: resInv, ActivityTimeout: 30 * time.Second, MaxRounds: lapseRounds}
	if got.name != workflows.LapseWorkflowName || len(got.args) != 1 || got.args[0] != want || got.opts.ID != "lapse_"+clzTenant+"_"+resInv+"_3" || got.opts.TaskQueue != "noema-core" ||
		got.opts.WorkflowIDReusePolicy != enumspb.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE || got.opts.WorkflowExecutionErrorWhenAlreadyStarted || got.opts.RetryPolicy != nil {
		t.Errorf("started %+v", got)
	}
	// Each later wait has its own timer: the one before may be asleep until a time that is no longer the next.
	q := w.lastQuestion()
	w.clk.Advance(time.Hour)
	w.post(q.ClarificationId, "opt_1")
	if len(c.calls) != 2 || c.calls[1].opts.ID == got.opts.ID {
		t.Errorf("%d starts after the resume; want a second one of its own", len(c.calls))
	}
}

// INV-30: a start that was lost is made again when the process starts, from the rows of Postgres, under the id the first start has, so a timer that still runs is found and not doubled.
func TestAMB05ARestartStartsTheTimerOfEveryWaitingInvestigation(t *testing.T) {
	w := newResWorld(t)
	w.ask() // no client yet: this start is lost
	if !strings.Contains(w.warned.String(), "part=no_worker") {
		t.Errorf("the lost start was not logged: %s", w.warned.String())
	}
	c := &escStartRecorder{}
	w.start(c)
	if len(c.calls) != 1 || c.calls[0].opts.ID != "lapse_"+clzTenant+"_"+resInv+"_3" {
		t.Fatalf("starts %+v; want the one waiting investigation", c.calls)
	}
	w.start(c)
	if len(c.calls) != 1 {
		t.Errorf("a second Start made %d starts", len(c.calls))
	}
	w.lapses.Stop()
	w.lapses.Stop()
	(*clarificationLapses)(nil).Stop()
}

// The wait is on the Record whether or not Temporal answers: a failed start is a WARN with fixed words and the move stands.
func TestAMB05AFailedStartNeverFailsTheMove(t *testing.T) {
	w := newResWorld(t)
	w.start(&escStartRecorder{err: errors.New("synthetic-secret-address refused")})
	w.ask()
	if w.state() != "AWAITING_CLARIFICATION" || !strings.Contains(w.warned.String(), "part=not_started") || strings.Contains(w.warned.String(), "synthetic-secret-address") {
		t.Errorf("state %s, log %s", w.state(), w.warned.String())
	}
}

// AGENT-16, A803: the times are the shipped pack's; a tenant whose packs state none has no timer and is refused, never given another tenant's.
func TestAMB05TheTimesAreThePacksAndATenantWithNoneIsRefused(t *testing.T) {
	w := newResWorld(t)
	rule := w.lapses.tenants[clzTenant].reader.Config
	if rule.OptionsTTL != 10*time.Minute || rule.DormantAfter != 30*time.Minute || rule.ExpireAfter != 72*time.Hour || rule != w.lapses.tenants[clzTenant].writer.Rule {
		t.Errorf("rule %+v", rule)
	}
	in := w.in.clar
	in.Verified.Limits = nil
	l, err := buildLapses(w.clk, in, w.in.rec)
	if err != nil || len(l.tenants) != 0 || !strings.Contains(w.warned.String(), "clarification timer not built") {
		t.Fatalf("%+v, %v, log %s", l, err, w.warned.String())
	}
	if _, err := l.NextLapse(clzCtx(t), clzTenant, resInv); !errors.Is(err, errNoLapses) {
		t.Errorf("read: %v", err)
	}
	if got, err := l.ApplyLapse(clzCtx(t), clzTenant, resInv, "GO_DORMANT"); !errors.Is(err, errNoLapses) || got.Applied {
		t.Errorf("apply: %+v, %v", got, err)
	}
	if err := l.CatchUp(clzCtx(t), clzTenant, resInv); !errors.Is(err, errNoLapses) {
		t.Errorf("catch up: %v", err)
	}
}

type lapseRegistry struct {
	names []string
	acts  []any
}

func (r *lapseRegistry) RegisterWorkflowWithOptions(_ any, o workflow.RegisterOptions) {
	r.names = append(r.names, o.Name)
}
func (r *lapseRegistry) RegisterActivity(a any) { r.acts = append(r.acts, a) }

// REQ-EXE-006: the timer runs on the one worker of the core, beside the escalation and over the composed ports.
func TestAMB05TheTimerIsRegisteredOnTheCoresWorker(t *testing.T) {
	w := newResWorld(t)
	l, more := lapsesOf(w.c)
	r := &lapseRegistry{}
	registerWorker(r, &workflows.EscalateActivities{}, more...)
	if !reflect.DeepEqual(r.names, []string{workflows.EscalateWorkflowName, workflows.LapseWorkflowName}) || len(r.acts) != 2 {
		t.Fatalf("registered %v and %d activities", r.names, len(r.acts))
	}
	if a, ok := r.acts[1].(*workflows.LapseActivities); !ok || a.Reader != workflows.LapseReader(l) || a.Applier != workflows.LapseApplier(l) {
		t.Errorf("activities %+v", r.acts[1])
	}
	if l, more := lapsesOf(Components{}); l != nil || len(more) != 0 {
		t.Errorf("no route: %v, %d", l, len(more))
	}
}

// The process composition itself, with every setting and seam: the messages route continues its investigations and the timer is on the worker that was started (A1172's composition).
func TestAMB05TheWholeCoreContinuesAnAnswerAndRunsTheTimer(t *testing.T) {
	e := fullEnv(t)
	clk := clock.NewManual(clzNow)
	d := productionDeps()
	var log []string
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) {
		w, err := wire(in)
		w.PackSets = map[string]packset.Set{fullTenant: realSetBoundTo(t, "en-NG")}
		return w, err
	}
	d.Surfaces.Recovery = &sfReader{}
	d.WorkerDial = mcWorkerDeps(&log, nil, false).WorkerDial
	p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), io.Discard, d)
	if p != nil && p.Close != nil {
		t.Cleanup(p.Close)
	}
	if err != nil {
		t.Fatal(err)
	}
	a, ok := p.Components.Messages.Options.(*answerContinuation)
	if !ok || a.lapses.tenants[fullTenant].writer.Store == nil {
		t.Errorf("the route's options are %T", p.Components.Messages.Options)
	}
	if !strings.Contains(strings.Join(log, ","), "workflow:"+workflows.LapseWorkflowName) {
		t.Errorf("the worker registered %v", log)
	}
}
