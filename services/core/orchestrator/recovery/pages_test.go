package recovery_test

// STM-05 (REQ-STM-001, REQ-RCV-003, REQ-SEC-004; INV-07, INV-12, AGENT-16): a row that rests with a person keeps its place at the front of the list for good, so a pass reads on behind it. SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
)

var pagesEpoch = time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)

// pages is the reader as recoverypg answers: the oldest move first, so many at once, and only what is after the place. The age of a row is in its ID. Rows share a time in pairs.
type pages struct {
	w     *world
	calls int
	fail  int  // the call that fails, from 1
	stuck bool // the reader does not look at the place
}

func (p *pages) Idle(ctx context.Context, tenant string, idle int64, limit int, after recovery.Place) ([]recovery.Candidate, error) {
	p.calls++
	if p.calls == p.fail {
		return nil, errors.New("synthetic: the list cannot be read")
	}
	if p.stuck {
		after = recovery.Place{}
	}
	all, err := p.w.Idle(ctx, tenant, idle, limit, after)
	if err != nil || ctx.Err() != nil {
		return nil, errors.Join(err, ctx.Err())
	}
	slices.SortFunc(all, func(a, b recovery.Candidate) int { return strings.Compare(a.Investigation.ID, b.Investigation.ID) })
	for i := range all {
		all[i].MovedAt = pagesEpoch.Add(time.Duration(i/2) * time.Second)
	}
	all = slices.DeleteFunc(all, func(c recovery.Candidate) bool {
		return after != recovery.Place{} && (c.MovedAt.Before(after.MovedAt) || c.MovedAt.Equal(after.MovedAt) && c.Investigation.ID <= after.InvestigationID)
	})
	return all[:min(limit, len(all))], nil
}

// resumes stands in the runner's place: it does what the test says with each investigation.
type resumes func(ctx context.Context, id string) error

func (f resumes) RecoverWrite(ctx context.Context, _ orchestrator.Session, _ orchestrator.Turn, inv orchestrator.Investigation, _ orchestrator.Decision) (orchestrator.Result, error) {
	return orchestrator.Result{}, f(ctx, inv.ID)
}

// stored puts n investigations of the tenant in the store, inv_<name>01 the oldest, that each stopped after its write was sent.
func (w *world) stored(tenant, name string, n int) {
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("%s%02d", name, i)
		w.rows["inv_"+id] = &row{tenant: tenant, principal: principal, role: string(session.RoleEndUser), authn: authnRef, issuer: issuer, corr: "corr_" + id, recev: "recev_" + id,
			inv: orchestrator.Investigation{ID: "inv_" + id, State: "AWAITING_VERIFICATION", Version: 6}, decision: orchestrator.Decision{ID: decisionID, Outcome: "ALLOW", GrantIDs: []string{"grt_" + id}, IntentRef: intentRef}}
	}
}

func pass(t *testing.T, cfg recovery.Config, r recovery.Reader, w *world, f resumes) *recovery.Activity {
	t.Helper()
	a, err := recovery.New(cfg, r, w, w, w, f)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func empty() *world {
	w := newWorld()
	clear(w.rows)
	return w
}

func seenOnce(t *testing.T, rep recovery.Report, want int) {
	t.Helper()
	ids := map[string]bool{}
	for _, i := range rep.Items {
		ids[i.InvestigationID] = true
	}
	if len(ids) != want || len(rep.Items) != want {
		t.Errorf("%d items about %d investigations, want %d, each once: %+v", len(rep.Items), len(ids), want, rep.Items)
	}
}

// The oldest rows rest with a person. The one behind them, whose write was sent, is found in the same pass, however many they are.
func TestRowsThatRestWithAPersonDoNotHideARecoverableOne(t *testing.T) {
	for _, blockers := range []int{0, 2, 3, 4, 6, 7} {
		w := empty()
		w.stored(tenantA, "A", blockers)
		w.stored(tenantA, "Z", 1)
		a := pass(t, recovery.Config{IdleMS: 60000, Batch: 3, RunTimeoutMS: 30000}, &pages{w: w}, w, func(_ context.Context, id string) error {
			if id == "inv_Z01" {
				return nil
			}
			return orchestrator.ErrOutcomeUnknown
		})
		rep, err := a.Recover(tctx(), tenantA)
		if err != nil || outcomeOf(rep, "inv_Z01") != recovery.Resumed || rep.Unfinished {
			t.Errorf("%d at rest: %+v, %v; want the dispatched write looked at", blockers, rep, err)
		}
		seenOnce(t, rep, blockers+1)
	}
}

// AGENT-16: the batch is still the most a pass resumes. What it resumed has moved, so the next pass finds the rest.
func TestAPassResumesNoMoreThanTheBatch(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 3)
	w.stored(tenantA, "Z", 5)
	resumed := 0
	a := pass(t, recovery.Config{IdleMS: 60000, Batch: 2, RunTimeoutMS: 30000}, &pages{w: w}, w, func(_ context.Context, id string) error {
		if id < "inv_Z" {
			return orchestrator.ErrOutcomeUnknown
		}
		resumed++
		w.rows[id].inv.State = "COMPLETED"
		return nil
	})
	for n, want := range []struct {
		resumed    int
		unfinished bool
	}{{2, true}, {4, true}, {5, false}} {
		rep, err := a.Recover(tctx(), tenantA)
		if err != nil || resumed != want.resumed || rep.Unfinished != want.unfinished {
			t.Fatalf("pass %d: %d resumed, %+v, %v; want %+v", n+1, resumed, rep, err, want)
		}
	}
}

// REQ-SEC-004: the time of a pass is each tenant's own share. A tenant whose rows use theirs up ends its list there, which is no failure, and the next tenant's rows are looked at.
func TestATenantThatUsesUpItsTimeLeavesTheOthersTheirs(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 9)
	w.stored(tenantB, "B", 1)
	a := pass(t, recovery.Config{IdleMS: 60000, Batch: 2, RunTimeoutMS: 1000}, &pages{w: w}, w, func(ctx context.Context, id string) error {
		if id == "inv_A03" {
			<-ctx.Done() // a source that does not answer
			return ctx.Err()
		}
		if id == "inv_B01" {
			return nil
		}
		return orchestrator.ErrOutcomeUnknown
	})
	reps, err := a.StartupPass(tctx(), []string{tenantA, tenantB})
	if err != nil {
		t.Fatalf("the pass failed: %v", err)
	}
	if rep := reps[tenantA]; !rep.Unfinished || len(rep.Items) != 3 || outcomeOf(rep, "inv_A03") != recovery.Failed {
		t.Errorf("the slow tenant: %+v", rep)
	}
	if rep := reps[tenantB]; rep.Unfinished || outcomeOf(rep, "inv_B01") != recovery.Resumed {
		t.Errorf("the other tenant: %+v", rep)
	}
}

// A shutdown ends the pass with its own error, as before: it is never taken for a tenant that used up its share.
func TestAPassThatIsStoppedSaysSo(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 4)
	ctx, stop := context.WithCancel(tctx())
	a := pass(t, recovery.Config{IdleMS: 60000, Batch: 2, RunTimeoutMS: 30000}, &pages{w: w}, w, func(context.Context, string) error { stop(); return orchestrator.ErrOutcomeUnknown })
	if _, err := a.Recover(ctx, tenantA); !errors.Is(err, context.Canceled) {
		t.Errorf("%v; want the cancellation", err)
	}
}

// INV-16: a later page that cannot be read fails the pass as the first one does; it is never the end of the list.
func TestALaterPageThatCannotBeReadIsAnError(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 5)
	a := pass(t, recovery.Config{IdleMS: 60000, Batch: 2, RunTimeoutMS: 30000}, &pages{w: w, fail: 2}, w, func(context.Context, string) error { return orchestrator.ErrOutcomeUnknown })
	if _, err := a.Recover(tctx(), tenantA); err == nil {
		t.Error("no error")
	}
}

// A reader that gives the same page for ever is asked no more than twice, and nothing is resumed a second time.
func TestAReaderThatDoesNotReadOnEndsThePass(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 5)
	r := &pages{w: w, stuck: true}
	a := pass(t, recovery.Config{IdleMS: 60000, Batch: 2, RunTimeoutMS: 30000}, r, w, func(context.Context, string) error { return orchestrator.ErrOutcomeUnknown })
	rep, err := a.Recover(tctx(), tenantA)
	if err != nil || r.calls > 2 || !rep.Unfinished {
		t.Errorf("%d reads, %+v, %v", r.calls, rep, err)
	}
	seenOnce(t, rep, 2)
}

// deadlines keeps until when each read of the list has.
type deadlines struct {
	recovery.Reader
	at []time.Time
}

func (d *deadlines) Idle(ctx context.Context, tenant string, idle int64, limit int, after recovery.Place) ([]recovery.Candidate, error) {
	at, _ := ctx.Deadline()
	d.at = append(d.at, at)
	return d.Reader.Idle(ctx, tenant, idle, limit, after)
}

// AGENT-16: how long a tenant's pass reads on is made of the settings, a batch of runs, and no number of its own; and never more than its caller has.
func TestAPassReadsOnForTheTimeOfABatchOfRuns(t *testing.T) {
	for _, c := range []struct{ caller, want time.Duration }{{time.Hour, 2 * time.Minute}, {time.Minute, time.Minute}} {
		w := empty()
		w.stored(tenantA, "A", 5)
		r := &deadlines{Reader: &pages{w: w}}
		a := pass(t, recovery.Config{IdleMS: 60000, Batch: 4, RunTimeoutMS: 30000}, r, w, func(context.Context, string) error { return orchestrator.ErrOutcomeUnknown })
		ctx, cancel := context.WithTimeout(context.Background(), c.caller)
		if _, err := a.Recover(ctx, tenantA); err != nil {
			t.Fatal(err)
		}
		cancel()
		end, _ := ctx.Deadline()
		if len(r.at) != 2 || !r.at[0].Equal(end) || end.Sub(r.at[1]) > c.caller-c.want || end.Sub(r.at[1]) < c.caller-c.want-20*time.Second {
			t.Errorf("caller %v, until %v: the reads had until %v; want about %v for the second", c.caller, end, r.at, c.want)
		}
	}
}

// A batch that is filled by the very last row of the list leaves nothing behind.
func TestABatchThatEndsWithTheListIsFinished(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 1)
	w.stored(tenantA, "Z", 2)
	a := pass(t, recovery.Config{IdleMS: 60000, Batch: 2, RunTimeoutMS: 30000}, &pages{w: w}, w, func(_ context.Context, id string) error {
		if id < "inv_Z" {
			return orchestrator.ErrOutcomeUnknown
		}
		return nil
	})
	if rep, err := a.Recover(tctx(), tenantA); err != nil || rep.Unfinished || len(rep.Items) != 3 {
		t.Errorf("%+v, %v", rep, err)
	}
}

// silent is a verifier whose source gives the first ask no answer before its time is up.
type silent struct {
	*world
	asked int
}

func (v *silent) Verify(ctx context.Context, s orchestrator.Session, a, b string) (contracts.EnumsV1Verdict, error) {
	if v.asked++; v.asked == 1 {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return v.world.Verify(ctx, s, a, b)
}

// INV-07, AGENT-07: a resume that the end of the tenant's share cuts short, after its write was sent, is Failed and never skipped or finished: the row stays where it was and has no verdict. The next pass
// takes it up again and looks at the write; neither pass sends one.
func TestAResumeCutShortByTheShareIsTakenUpByTheNextPass(t *testing.T) {
	w := empty()
	w.stored(tenantA, "A", 1)
	w.stored(tenantA, "Z", 1)
	w.rows["inv_A01"].inv.State = "PLANNED" // its grant is not spent: it rests with a person, on the first page
	w.spent["grt_Z01"] = true
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	v := &silent{world: w}
	run, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: w, Evidence: w, Trust: w, Explainer: w, Recorder: w, Admissions: w},
		orchestrator.WritePorts{Executor: w, Verifier: v, Journal: w, Bindings: w}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	a, err := recovery.New(recovery.Config{IdleMS: 60000, Batch: 1, RunTimeoutMS: 2000}, &pages{w: w}, w, w, w, run)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		outcome    recovery.Outcome
		state      orchestrator.State
		unfinished bool
	}{{recovery.Failed, "AWAITING_VERIFICATION", true}, {recovery.Resumed, "COMPLETED", true}} {
		rep, err := a.Recover(tctx(), tenantA)
		if got := w.rows["inv_Z01"].inv.State; err != nil || outcomeOf(rep, "inv_Z01") != want.outcome || got != want.state || rep.Unfinished != want.unfinished {
			t.Fatalf("%+v, %v, the row %s; want %+v", rep, err, got, want)
		}
	}
	if decide, execute, _ := w.counts(); v.asked != 2 || decide != 0 || execute != 0 {
		t.Errorf("%d looks, %d decisions, %d writes; want the write looked at twice and none sent", v.asked, decide, execute)
	}
}
