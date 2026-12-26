package main

// A2160 (OD-P-315): an evaluation of an ended wait that keeps failing is run again as often as the pack says, writes nothing to a target, and then goes to ESCALATING with one operator alert
// (REQ-RES-005, REQ-STM-001, REQ-AUD-001; INV-07, INV-12, INV-30; AGENT-16). PostgreSQL and the Record chain are real; the runner is a double. SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const rpFault = "synthetic: the source cannot be read"

// keepsFailing is a wait that ended and whose evaluation fails every time, for a pack that states n repeats.
func keepsFailing(t *testing.T, n int) *wtWorld {
	t.Helper()
	w := failedOnce(t)
	w.runner.then = func(wtCall) error { return errors.New(rpFault) }
	w.states(w.cont, n)
	return w
}

func (w *wtWorld) states(c *waitContinuation, n int) {
	c.repeats = func(string, string) int { return n }
}

// recorded lists the payloads of one event type of the conversation, in order.
func (w *wtWorld) recorded(event string) string {
	w.t.Helper()
	var s string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT coalesce(string_agg(object_ref || ' ' || payload::text, '; ' ORDER BY seq), '') FROM record_event WHERE event_type = $1`, event).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

func rpAlert(n int) string {
	return fmt.Sprintf(`%s {"reason": "EVALUATION_REPEATS_FAILED", "repeats": %d}`, resInv, n)
}

// check compares what one investigation has come to.
func (w *wtWorld) check(when, state string, evaluations, repeats, alerts int) {
	w.t.Helper()
	if got := w.state(); got != state || len(w.runner.made()) != evaluations || w.count("INVESTIGATION_RESUMED") != repeats || w.count("OPS_ALERT_RAISED") != alerts {
		w.t.Fatalf("%s: state %s, %d evaluations, %d repeats, %d alerts; want %s, %d, %d, %d (events %v, failures %s)", when, got, len(w.runner.made()), w.count("INVESTIGATION_RESUMED"),
			w.count("OPS_ALERT_RAISED"), state, evaluations, repeats, alerts, w.events(), w.failed.all())
	}
	decided := 0
	for _, e := range w.events() { // INV-07: neither a repeat nor the escalation grants or writes to a target
		if strings.Contains(e, "GRANT") || e == "DISPATCH_ATTEMPTED" || e == "RECEIPT" {
			w.t.Fatalf("%s: events %v", when, w.events())
		}
		if e == "DECISION_MADE" {
			decided++
		}
	}
	// A2315: ESCALATING is entered by one ESCALATE of Trust for the failure itself, and nothing is decided before. While the move could not be kept, the one decision may stand ahead of it.
	if want := map[bool]int{true: 1}[state == "ESCALATING"]; decided != want && !(w.ahead && decided == 1) {
		w.t.Fatalf("%s: %d decisions, want %d: %v", when, decided, want, w.events())
	}
	if decided == 1 && w.decisions() != rfDecision {
		w.t.Fatalf("%s: decided %s", when, w.decisions())
	}
}

// With no number in the pack the first repeat that failed is the last. The world's own pack states none, and it is the pack that is read here.
func TestA2160WithNoNumberTheFirstFailedRepeatEscalates(t *testing.T) {
	w := failedOnce(t)
	w.runner.then = func(wtCall) error { return errors.New(rpFault) }
	w.check("the evaluation failed", "EVALUATING", 1, 0, 0)
	w.round()
	w.check("the first repeat failed", "ESCALATING", 2, 1, 1)
	if got := w.recorded("OPS_ALERT_RAISED"); got != rpAlert(1) {
		t.Errorf("the alert says %s", got)
	}
}

// The pack's number, the log of each repeat, and one alert however many rounds follow. ESCALATED is not reached: no handoff was delivered (A1850).
func TestA2160ThePacksNumberOfRepeatsThenESCALATINGWithOneAlert(t *testing.T) {
	for _, n := range []int{1, 3} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w := keepsFailing(t, n)
			log := &bytes.Buffer{}
			w.cont.log = slog.New(slog.NewTextHandler(log, nil))
			since := w.clk.Now().Format(time.RFC3339)
			for k := 1; k < n; k++ {
				w.round()
				w.check(fmt.Sprint("repeat ", k), "EVALUATING", 1+k, k, 0)
			}
			w.round()
			w.check("the last repeat", "ESCALATING", 1+n, n, 1)
			for k := 1; k <= n; k++ {
				if strings.Count(log.String(), fmt.Sprintf("investigation_id=%s since=%s repeat=%d\n", resInv, since, k)) != 1 {
					t.Errorf("repeat %d is not said once: %s", k, log)
				}
			}
			if strings.Count(log.String(), "\n") != n+1 || !strings.Contains(log.String(), fmt.Sprintf("investigation_id=%s since=%s repeats=%d\n", resInv, since, n)) {
				t.Errorf("the escalation is not said once: %s", log)
			}
			if strings.Contains(log.String(), "synthetic") || strings.Contains(log.String(), clzTenant) {
				t.Errorf("the log says a fault's text or a tenant: %s", log)
			}
			if got := w.recorded("OPS_ALERT_RAISED"); got != rpAlert(n) {
				t.Errorf("the alert says %s", got)
			}
			if got := w.recorded("INVESTIGATION_RESUMED"); !strings.HasSuffix(got, fmt.Sprintf(`%s {"repeat": %d, "state_version": 4, "investigation_id": "%s"}`, resInv, n, resInv)) {
				t.Errorf("the repeats say %s", got)
			}
			ends, err := newEscalationEnds(w.in.rec)
			if err != nil {
				t.Fatal(err)
			}
			if moved, err := ends.EndEscalation(clzCtx(t), workflows.EndRequest{TenantID: clzTenant, CorrelationID: w.about().CorrelationID, InvestigationID: resInv}); moved || err != nil {
				t.Errorf("ESCALATED with no handoff delivered: %v, %v", moved, err)
			}
			w.round()
			w.cont.resume(clzCtx(t))
			w.cont.wg.Wait()
			w.check("later rounds", "ESCALATING", 1+n, n, 1)
		})
	}
}

// The fault passes before the number is reached: the evaluation ends as any other, nobody is told, and the next wait counts its own repeats from the start.
func TestA2160AFaultThatPassesInTimeGoesOnNormally(t *testing.T) {
	w := keepsFailing(t, 2)
	w.round()
	w.waitsAfterRepeat()
	w.check("the second repeat ended", "WAITING", 3, 2, 0)
	if moved, err := w.cont.begin(clzCtx(t), clzTenant, w.about(), investigations.CauseDeadline, ""); err != nil || !moved {
		t.Fatal(moved, err)
	}
	w.cont.wg.Wait()
	w.round()
	w.check("the next wait's first repeat", "EVALUATING", 5, 3, 0)
	w.round()
	w.check("the next wait's second repeat", "ESCALATING", 6, 4, 1)
	if got := w.recorded("OPS_ALERT_RAISED"); got != rpAlert(2) {
		t.Errorf("the alert says %s", got)
	}
}

// waitsAfterRepeat has the next repeat work, and every evaluation after it fail.
func (w *wtWorld) waitsAfterRepeat() {
	w.again()
	w.round()
	w.runner.then = func(wtCall) error { return errors.New(rpFault) }
}

// INV-30: the count is the Record's. A process that stopped between two repeats, or after a repeat was recorded and before it ran, starts no count again.
func TestA2160TheCountOutlivesTheProcess(t *testing.T) {
	w := keepsFailing(t, 3)
	w.round()
	next := w.process()
	w.states(next, 3)
	w.runner.then = func(wtCall) error { return errors.New(rpFault) }
	next.resume(clzCtx(t)) // a start runs what is owed at once
	next.wg.Wait()
	w.check("after the first restart", "EVALUATING", 3, 2, 0)
	w.clk.Advance(next.run + time.Second)
	if run, err := next.claim(clzCtx(t), clzTenant, w.about(), claimStill); err != nil || !run {
		t.Fatal(run, err) // the third repeat is recorded, and the process stops here
	}
	last := w.process()
	w.states(last, 3)
	last.resume(clzCtx(t))
	last.wg.Wait()
	w.check("a start while the last repeat may still run elsewhere", "EVALUATING", 3, 3, 0)
	w.cont = last
	w.round()
	w.check("once it cannot", "ESCALATING", 3, 3, 1)
}

// REQ-STM-001: two workers make one repeat, and one escalation.
func TestA2160TwoWorkersMakeOneRepeatAndOneEscalation(t *testing.T) {
	w := keepsFailing(t, 2)
	other := w.process()
	w.states(other, 2)
	both := func() {
		w.clk.Advance(w.cont.run + time.Second)
		var wg sync.WaitGroup
		for _, c := range []*waitContinuation{w.cont, other} {
			wg.Add(1)
			go func() { defer wg.Done(); c.pass(clzCtx(t)); c.wg.Wait() }()
		}
		wg.Wait()
	}
	both()
	w.check("the first repeat", "EVALUATING", 2, 1, 0)
	both()
	w.check("the last repeat", "ESCALATING", 3, 2, 1)
	both()
	w.check("afterwards", "ESCALATING", 3, 2, 1)
}

// INV-12: another tenant's login finds no such investigation, and nothing is counted, moved or said.
func TestA2160AnotherTenantRepeatsAndEscalatesNothing(t *testing.T) {
	w := keepsFailing(t, 1)
	w.clk.Advance(w.cont.run + time.Second)
	for _, how := range []claimKind{claimOwed, claimStill, claimEnded} {
		if run, err := w.cont.claim(clzCtx(t), "ten_bb", w.about(), how); run || !errors.Is(err, investigations.ErrNoInvestigation) {
			t.Errorf("claim %v: %v, %v", how, run, err)
		}
		if run, err := w.cont.claim(clzCtx(t), "ten_cc", w.about(), how); run || !errors.Is(err, ErrNoStoreForTenant) {
			t.Errorf("claim %v by a tenant that is not served: %v, %v", how, run, err)
		}
	}
	w.check("another tenant", "EVALUATING", 1, 0, 0)
}

// REQ-API-008: notices that arrive while the evaluation fails, a repeated one among them, neither count as repeats nor start the count again.
func TestA2160ANoticeDoesNotChangeTheCount(t *testing.T) {
	w := keepsFailing(t, 2)
	w.round()
	for range 2 {
		wtEvent(w, 1)
		w.puller.pass(clzCtx(t))
		w.puller.waits.wg.Wait()
	}
	w.check("after the notices", "EVALUATING", 2, 1, 0)
	w.round()
	w.check("the last repeat", "ESCALATING", 3, 2, 1)
}

// EC-E16: the store that is away is the one that would keep the escalation. Nothing is claimed while it is, each round tries again, and the escalation is recorded, once, when it answers.
func TestA2160TheEscalationIsRecordedOnceTheStoreAnswers(t *testing.T) {
	for name, how := range map[string]func(*investigations.Store){"the Record takes nothing": noRecord, "the login is refused": noLogin} {
		t.Run(name, func(t *testing.T) {
			w := keepsFailing(t, 1)
			w.ahead = name == "the Record takes nothing" // from the orchestrator; Trust's own login still writes, and its decision waits for the move
			entered, held := make(chan struct{}), make(chan struct{})
			w.runner.then = func(wtCall) error { close(entered); <-held; return errors.New(rpFault) }
			w.clk.Advance(w.cont.run + time.Second)
			w.cont.pass(clzCtx(t))
			<-entered
			mend := w.breaks(clzTenant, how)
			close(held)
			w.cont.wg.Wait()
			w.check("the store went away during the last repeat", "EVALUATING", 2, 1, 0)
			said := strings.Count(w.failed.all(), "synthetic") + strings.Count(w.failed.all(), "closed pipe")
			for range 2 {
				w.round()
			}
			w.check("while it is away", "EVALUATING", 2, 1, 0)
			if now := strings.Count(w.failed.all(), "synthetic") + strings.Count(w.failed.all(), "closed pipe"); now < said+2 {
				t.Errorf("the rounds that could not record it are not reported: %s", w.failed.all())
			}
			mend()
			w.round()
			w.check("once it answers", "ESCALATING", 2, 1, 1)
		})
	}
}

// INV-30: a repeat that cannot be counted is not made: it would be one more than the pack allows once the store answers.
func TestA2160ARepeatThatCannotBeRecordedIsNotRun(t *testing.T) {
	w := keepsFailing(t, 1)
	mend := w.breaks(clzTenant, noRecord)
	w.round()
	w.check("the Record takes nothing", "EVALUATING", 1, 0, 0)
	if len(w.cont.slots) != 0 {
		t.Errorf("%d places held", len(w.cont.slots))
	}
	mend()
	w.again()
	w.round()
	w.check("the store answers", "WAITING", 2, 1, 0)
}

// INV-07: a conversation that spent a grant while its last repeat ran is recovery's or a person's; it is not said to have failed without a write.
func TestA2160AnEvaluationThatSpentAGrantIsNotEscalatedHere(t *testing.T) {
	w := keepsFailing(t, 1)
	w.runner.then = func(wtCall) error { w.append("GRANT_SPENT", "grt_synth01", nil); return errors.New(rpFault) }
	w.round()
	w.round()
	if w.state() != "EVALUATING" || w.count("OPS_ALERT_RAISED") != 0 || w.count("INVESTIGATION_RESUMED") != 1 {
		t.Errorf("state %s, events %v", w.state(), w.events())
	}
}

// REQ-STM-001: a person's message that moved the row during the last repeat has it: the repeat's failure escalates nothing.
func TestA2160AMoveDuringTheLastRepeatWins(t *testing.T) {
	w := keepsFailing(t, 1)
	w.runner.then = func(c wtCall) error { w.waitAgain(c.inv.Version, time.Time{}); return errors.New(rpFault) }
	w.round()
	w.check("the row moved", "WAITING", 2, 1, 0)
}

// REQ-STM-001: what a round read a moment ago may be over. The row that is locked decides: an evaluation of an earlier version, and an investigation that waits, get no repeat and no escalation.
func TestA2160OnlyTheEvaluationThatStandsIsRepeated(t *testing.T) {
	asks := func(w *wtWorld, a investigations.About) {
		w.clk.Advance(w.cont.run + time.Second)
		for _, how := range []claimKind{claimOwed, claimStill, claimEnded} {
			if run, err := w.cont.claim(clzCtx(t), clzTenant, a, how); run || err != nil {
				t.Errorf("claim %v: %v, %v", how, run, err)
			}
		}
	}
	w := keepsFailing(t, 1)
	earlier := w.about()
	earlier.Investigation.Version--
	asks(w, earlier)
	w.check("an earlier version", "EVALUATING", 1, 0, 0)
	w = newWtWorld(t)
	w.waits()
	asks(w, w.about())
	w.check("it waits", "WAITING", 0, 0, 0)
}

// The core that is stopping leaves the escalation to the next start's rounds, so a stop is never held longer than a run.
func TestA2160AProcessThatStopsLeavesTheEscalationToTheNext(t *testing.T) {
	w := keepsFailing(t, 1)
	entered, held := make(chan struct{}), make(chan struct{})
	w.runner.then = func(wtCall) error { close(entered); <-held; return errors.New(rpFault) }
	w.clk.Advance(w.cont.run + time.Second)
	w.cont.pass(clzCtx(t))
	<-entered
	stopped := make(chan struct{})
	go func() { w.cont.Shutdown(); close(stopped) }()
	for {
		if _, err := w.cont.place(); errors.Is(err, errWaitShut) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(held)
	<-stopped
	w.check("the process stopped", "EVALUATING", 2, 1, 0)
	w.cont = w.process()
	w.states(w.cont, 1)
	w.round()
	w.check("the next one", "ESCALATING", 2, 1, 1)
}

// AGENT-16, INV-12, A1972: the number is the one of the pack that declares the intent; for an intent no pack declares it is the least any pack of the tenant states, and none is the least. No tenant is
// given another's.
func TestA2160TheNumberIsTheIntentsPacksOwn(t *testing.T) {
	v := tiVerified(t)
	with := func(n int) func(string) string {
		return func(s string) string {
			return strings.Replace(s, "{", fmt.Sprintf(`{"failed_evaluation_repeats": %d, `, n), 1)
		}
	}
	five, two, none := clzPack(t, v, with(5)), clzPack(t, v, with(2)), clzPack(t, v, nil)
	nodes := map[string]string{"node.a": "a@1", "node.b": "b@1"}
	router := &packRouter{tenants: map[string]tenantRoutes{
		"ten_both": {packs: map[string]routedPack{"a@1": {Pack: five}, "b@1": {Pack: two}}, nodes: nodes},
		"ten_one":  {packs: map[string]routedPack{"a@1": {Pack: five}, "b@1": {Pack: none}}, nodes: nodes},
		"ten_raw":  {packs: map[string]routedPack{"a@1": {Pack: five}, "b@1": {}}, nodes: nodes}}}
	of := repeatLimits(clarificationsIn{Router: router, Verified: v})
	for _, c := range []struct {
		tenant, node string
		want         int
	}{{"ten_both", "node.a", 5}, {"ten_both", "node.b", 2}, {"ten_both", "", 2}, {"ten_both", "node.other", 2}, {"ten_one", "node.a", 5}, {"ten_one", "node.b", 0}, {"ten_one", "", 0},
		{"ten_raw", "node.a", 5}, {"ten_raw", "node.b", 0}, {"ten_raw", "", 0}, {"ten_other", "node.a", 0}} {
		if got := of(c.tenant, c.node); got != c.want {
			t.Errorf("%s %q: %d repeats; want %d", c.tenant, c.node, got, c.want)
		}
	}
	single := packload.Pack{Pack: five.PackBytes(), Limits: five.LimitsFiles()}
	if got := repeatLimits(clarificationsIn{Verified: single})("ten_any", "node.a"); got != 5 {
		t.Errorf("one verified pack: %d", got)
	}
	if got := repeatLimits(clarificationsIn{})("ten_any", ""); got != 0 {
		t.Errorf("no pack: %d", got)
	}
}

// The composed core asks with the tenant and the node of the investigation's latest admitted intent, and has the packs' numbers.
func TestA2160TheCoreAsksForTheNodeOfTheIntent(t *testing.T) {
	w := failedOnce(t)
	if w.cont.repeats == nil {
		t.Fatal("the composed continuation has no number to ask for")
	}
	asked := make(chan string, 8)
	w.cont.repeats = func(tenant, node string) int { asked <- tenant + " " + node; return 3 }
	w.round()
	var node string
	if err := w.admin.QueryRow(context.Background(), `SELECT intent_node FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 ORDER BY version DESC LIMIT 1`, clzTenant, ansIntent).Scan(&node); err != nil || node == "" {
		t.Fatal(node, err)
	}
	if got := <-asked; got != clzTenant+" "+node {
		t.Errorf("asked for %q; want the node %q", got, node)
	}
}
