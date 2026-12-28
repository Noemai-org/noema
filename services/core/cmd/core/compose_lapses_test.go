package main

// AMB-05 (REQ-AMB-006, REQ-EXE-006; INV-12, INV-30, AGENT-16): the timer of a waiting investigation is registered on the core's worker, started when the wait begins, started again for every waiting
// investigation when the process starts, and never the reason a run fails. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/workflows"
)

func (w *resWorld) start(c workflowClient) {
	w.t.Helper()
	w.lapses.Start(clzCtx(w.t), c, timerStartCfg(), time.Second)
	w.lapses.mu.Lock()
	done := w.lapses.done
	w.lapses.mu.Unlock()
	<-done
}

// The move to AWAITING_CLARIFICATION, and no other, starts the timer of that wait, after the move is on the Record.
func TestAMB05TheTimerStartsWhenAnInvestigationBeginsToWait(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	c := &timerStartRecorder{}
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
	t.Parallel()
	w := newResWorld(t)
	w.ask() // no client yet: this start is lost
	if !strings.Contains(w.warned.String(), "part=no_worker") {
		t.Errorf("the lost start was not logged: %s", w.warned.String())
	}
	c := &timerStartRecorder{}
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
	t.Parallel()
	w := newResWorld(t)
	w.start(&timerStartRecorder{err: errors.New("synthetic-secret-address refused")})
	w.ask()
	if w.state() != "AWAITING_CLARIFICATION" || !strings.Contains(w.warned.String(), "part=not_started") || strings.Contains(w.warned.String(), "synthetic-secret-address") {
		t.Errorf("state %s, log %s", w.state(), w.warned.String())
	}
}

// AGENT-16, A803: the times are the shipped pack's; a tenant whose packs state none has no timer and is refused, never given another tenant's.
func TestAMB05TheTimesAreThePacksAndATenantWithNoneIsRefused(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	for who, rules := range map[string]lapse.Rules{"reader": w.lapses.tenants[clzTenant].reader.Rules, "writer": w.lapses.tenants[clzTenant].writer.Rules} {
		if rule, err := rules(clzCtx(t), clzTenant, ""); err != nil || rule.OptionsTTL != 10*time.Minute || rule.DormantAfter != 30*time.Minute || rule.ExpireAfter != 72*time.Hour {
			t.Errorf("%s: rule %+v, %v", who, rule, err)
		}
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

// A1972 (AGENT-16): with pack sets the times of a wait are those of the pack that declares its intent, and the shortest of the tenant's packs when none does. A tenant with one pack that states usable
// times keeps its timer for that pack's intents; an intent whose own pack states none is an error, never another pack's times.
func TestAMB05TheTimesOfAWaitAreItsIntentsPacks(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	v := w.in.clar.Verified
	long, short := clzPack(t, v, nil), clzPack(t, v, func(s string) string {
		return strings.NewReplacer(`"clarification_expiry_ms": 259200000`, `"clarification_expiry_ms": 172800000`, `"clarification_dormancy_ms": 1800000`, `"clarification_dormancy_ms": 1200000`).Replace(s)
	})
	none, err := trustpack.LoadVerified(v.Pack, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		second *trustpack.Pack
		want   map[string]string
	}{
		"two packs":           {short, map[string]string{"node.a": "30m0s 72h0m0s", "node.b": "20m0s 48h0m0s", "": "20m0s 48h0m0s", "node.other": "20m0s 48h0m0s"}},
		"one pack with times": {none, map[string]string{"node.a": "30m0s 72h0m0s", "node.b": "none", "": "none"}},
	} {
		in := w.in.clar
		in.Router = &packRouter{tenants: map[string]tenantRoutes{clzTenant: {packs: map[string]routedPack{"a@1": {Pack: long}, "b@1": {Pack: c.second}}, nodes: map[string]string{"node.a": "a@1", "node.b": "b@1"}}}}
		l, err := buildLapses(w.clk, in, w.in.rec)
		if err != nil {
			t.Fatal(err)
		}
		tl, ok := l.tenants[clzTenant]
		if !ok || len(l.tenants) != 1 {
			t.Errorf("%s: %d tenants with a timer; want the one with a usable pack", name, len(l.tenants))
			continue
		}
		for node, want := range c.want {
			got := "none"
			if r, err := tl.reader.Rules(clzCtx(t), clzTenant, node); err == nil {
				got = r.DormantAfter.String() + " " + r.ExpireAfter.String()
			}
			if got != want {
				t.Errorf("%s, intent %q: %s; want %s", name, node, got, want)
			}
		}
	}
}

// AGENT-16: a pack that states no dormancy above zero states none; the zero is not a time that passes at once.
func TestAMB05ADormancyOfZeroIsNoTime(t *testing.T) {
	t.Parallel()
	v := newResWorld(t).in.clar.Verified
	if d, err := dormancyOf(v); err != nil || d != 30*time.Minute {
		t.Fatalf("the pack's own: %s, %v", d, err)
	}
	limits := map[string][]byte{}
	for path, raw := range v.Limits {
		limits[path] = []byte(strings.Replace(string(raw), `"clarification_dormancy_ms": 1800000`, `"clarification_dormancy_ms": 0`, 1))
	}
	v.Limits = limits
	if d, err := dormancyOf(v); err == nil || d != 0 {
		t.Errorf("zero: %s, %v; want an error", d, err)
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

// REQ-EXE-006: the timer runs on the one worker of the core, over the composed ports, and is all that the composition registers there (A2309: a handoff starts no workflow).
func TestAMB05TheTimerIsRegisteredOnTheCoresWorker(t *testing.T) {
	t.Parallel()
	w := newResWorld(t)
	l, more := lapsesOf(w.c)
	r := &lapseRegistry{}
	registerWorker(r, more...)
	if !reflect.DeepEqual(r.names, []string{workflows.LapseWorkflowName}) || len(r.acts) != 1 {
		t.Fatalf("registered %v and %d activities", r.names, len(r.acts))
	}
	if a, ok := r.acts[0].(*workflows.LapseActivities); !ok || a.Reader != workflows.LapseReader(l) || a.Applier != workflows.LapseApplier(l) {
		t.Errorf("activities %+v", r.acts[0])
	}
	if l, more := lapsesOf(Components{}); l != nil || len(more) != 0 {
		t.Errorf("no route: %v, %d", l, len(more))
	}
}

// The process composition itself, with every setting and seam: the messages route continues its investigations and the timer is on the worker that was started (A1172's composition).
func TestAMB05TheWholeCoreContinuesAnAnswerAndRunsTheTimer(t *testing.T) {
	t.Parallel()
	e := fullEnv(t)
	clk := clock.NewManual(clzNow)
	d := productionDeps()
	d.StandingStart = noStandingStart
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
	if p.Components.Messages == nil {
		t.Fatalf("the core has no messages route; its gaps: %v", p.Surfaces.Gaps)
	}
	a, ok := p.Components.Messages.Options.(*answerContinuation)
	if !ok || a.lapses.tenants[fullTenant].writer.Store == nil {
		t.Errorf("the route's options are %T", p.Components.Messages.Options)
	}
	if !strings.Contains(strings.Join(log, ","), "workflow:"+workflows.LapseWorkflowName) {
		t.Errorf("the worker registered %v", log)
	}
}

// timerStartRecorder is a Temporal client that records the starts and answers with err. It fails nothing by itself and decides nothing.
type timerStartRecorder struct {
	calls []timerStartCall
	err   error
}

type timerStartCall struct {
	opts client.StartWorkflowOptions
	name any
	args []any
}

type timerStartedRun struct {
	client.WorkflowRun
	id, run string
}

func (r timerStartedRun) GetID() string    { return r.id }
func (r timerStartedRun) GetRunID() string { return r.run }

func (s *timerStartRecorder) ExecuteWorkflow(_ context.Context, o client.StartWorkflowOptions, wf interface{}, args ...interface{}) (client.WorkflowRun, error) {
	s.calls = append(s.calls, timerStartCall{opts: o, name: wf, args: args})
	if s.err != nil {
		return nil, s.err
	}
	return timerStartedRun{id: o.ID, run: "run_1"}, nil
}

func timerStartCfg() *WorkerConfig {
	return &WorkerConfig{Address: "temporal:7233", Namespace: "noema", TaskQueue: "noema-core", ActivityTimeout: 30 * time.Second}
}
