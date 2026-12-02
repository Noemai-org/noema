package workflows_test

// AMB-05 (REQ-AMB-006, US-11; INV-30, AGENT-16): the minimal Temporal timer of a clarification. The workflow sleeps until the next lapse Postgres says is due, asks the write
// activity to apply it (which re-reads Postgres and applies only what is still due), and goes round again until nothing more is due. Workflow code does no I/O and reads no wall
// clock; it never decides a lapse. These tests run in the Temporal test environment, whose clock is simulated: no test waits. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"

	"github.com/Noemai-org/noema/services/core/workflows"
)

const (
	lapseInv   = "inv_AA11"
	lapseStart = 1_000 // a SYNTHETIC offset, seconds
)

// lapseScript answers the reads in order and records every call and the simulated time at which it happened.
type lapseScript struct {
	mu      sync.Mutex
	dues    []workflows.LapseDue
	applied []workflows.LapseApplied
	readErr error
	calls   []string
	times   []time.Time
	now     func() time.Time
}

func (s *lapseScript) NextLapse(_ context.Context, tenantID, inv string) (workflows.LapseDue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, "read:"+tenantID+"|"+inv)
	s.times = append(s.times, s.now())
	if s.readErr != nil {
		return workflows.LapseDue{}, s.readErr
	}
	if len(s.dues) == 0 {
		return workflows.LapseDue{}, nil
	}
	d := s.dues[0]
	s.dues = s.dues[1:]
	return d, nil
}

func (s *lapseScript) ApplyLapse(_ context.Context, tenantID, inv, action string) (workflows.LapseApplied, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, "apply:"+tenantID+"|"+inv+"|"+action)
	s.times = append(s.times, s.now())
	if len(s.applied) == 0 {
		return workflows.LapseApplied{Action: action, Applied: true}, nil
	}
	a := s.applied[0]
	s.applied = s.applied[1:]
	return a, nil
}

func (s *lapseScript) count(prefix string) int {
	n := 0
	for _, c := range s.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func runLapse(t *testing.T, s *lapseScript, in workflows.LapseInput) (workflows.LapseResult, time.Time, time.Time, error) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(log.NewStructuredLogger(slog.New(slog.DiscardHandler)))
	env := suite.NewTestWorkflowEnvironment()
	start := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	env.SetStartTime(start)
	s.now = env.Now
	env.RegisterWorkflowWithOptions(workflows.ClarificationLapse, workflowOptionsNamed(workflows.LapseWorkflowName))
	env.RegisterActivity(&workflows.LapseActivities{Reader: s, Applier: s})
	env.ExecuteWorkflow(workflows.LapseWorkflowName, in)
	if !env.IsWorkflowCompleted() {
		t.Fatal("the workflow did not complete")
	}
	end := env.Now()
	if err := env.GetWorkflowError(); err != nil {
		return workflows.LapseResult{}, start, end, err
	}
	var res workflows.LapseResult
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	return res, start, end, nil
}

func lapseIn() workflows.LapseInput {
	return workflows.LapseInput{TenantID: tenantID, InvestigationID: lapseInv, ActivityTimeout: timeout, MaxRounds: 6}
}

func at(base time.Time, d time.Duration) time.Time { return base.Add(d) }

func TestTheTimerSleepsUntilEachLapseIsDueAndAppliesItThroughTheActivity(t *testing.T) {
	base := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	s := &lapseScript{dues: []workflows.LapseDue{
		{Action: "GO_DORMANT", DueAt: at(base, 30*time.Minute)},
		{Action: "EXPIRE", DueAt: at(base, 72*time.Hour)},
	}}
	res, _, end, err := runLapse(t, s, lapseIn())
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != workflows.LapseStatusExpired || len(res.Applied) != 2 || res.Applied[0] != "GO_DORMANT" || res.Applied[1] != "EXPIRE" {
		t.Fatalf("result %+v; want EXPIRED after GO_DORMANT and EXPIRE", res)
	}
	if end.Before(at(base, 72*time.Hour)) {
		t.Errorf("the workflow ended at %v, before the last lapse was due (%v): it did not sleep", end, at(base, 72*time.Hour))
	}
	for i, c := range s.calls {
		if strings.HasPrefix(c, "apply:") && s.times[i].Before(at(base, 30*time.Minute)) {
			t.Errorf("%s at %v: applied before its due time", c, s.times[i])
		}
	}
}

func TestALapseThePostgresReadSaysIsNoLongerDueIsNotAppliedAndTheTimerFollowsPostgres(t *testing.T) {
	base := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	s := &lapseScript{
		dues:    []workflows.LapseDue{{Action: "GO_DORMANT", DueAt: at(base, 30*time.Minute)}, {Action: "GO_DORMANT", DueAt: at(base, 50*time.Minute)}, {}},
		applied: []workflows.LapseApplied{{Action: "GO_DORMANT", Applied: false}, {Action: "GO_DORMANT", Applied: true}},
	}
	res, _, _, err := runLapse(t, s, lapseIn())
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != workflows.LapseStatusNotWaiting || len(res.Applied) != 1 {
		t.Fatalf("result %+v; want one applied lapse and NOT_WAITING", res)
	}
	if s.count("apply:") != 2 || s.count("read:") != 3 {
		t.Errorf("calls %v; want read, apply (refused), read, apply, read", s.calls)
	}
}

func TestNothingDueEndsTheTimerWithoutAnApply(t *testing.T) {
	s := &lapseScript{dues: []workflows.LapseDue{{}}}
	res, _, _, err := runLapse(t, s, lapseIn())
	if err != nil || res.Status != workflows.LapseStatusNotWaiting || s.count("apply:") != 0 {
		t.Fatalf("%+v, %v, calls %v; want NOT_WAITING and no apply", res, err, s.calls)
	}
}

func TestTheTimerStopsAtItsBoundAndSaysToRearmFromPostgres(t *testing.T) {
	base := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	var dues []workflows.LapseDue
	for i := 1; i <= 9; i++ {
		dues = append(dues, workflows.LapseDue{Action: "GO_DORMANT", DueAt: at(base, time.Duration(i)*time.Minute)})
	}
	var applied []workflows.LapseApplied
	for i := 0; i < 9; i++ {
		applied = append(applied, workflows.LapseApplied{Action: "GO_DORMANT", Applied: false})
	}
	s := &lapseScript{dues: dues, applied: applied}
	in := lapseIn()
	in.MaxRounds = 3
	res, _, _, err := runLapse(t, s, in)
	if err != nil || res.Status != workflows.LapseStatusRearm || s.count("read:") != 3 {
		t.Fatalf("%+v, %v, %d reads; want REARM after exactly 3 rounds", res, err, s.count("read:"))
	}
}

func TestAReadThatFailsEndsTheRunWithAnErrorAndNeverAGuess(t *testing.T) {
	s := &lapseScript{readErr: errors.New("synthetic: postgres is down")}
	if _, _, _, err := runLapse(t, s, lapseIn()); err == nil || s.count("apply:") != 0 {
		t.Fatalf("error %v, calls %v; want an error and no apply", err, s.calls)
	}
}

func TestTheTimerRefusesToStartWithoutWhatItNeeds(t *testing.T) {
	for name, mut := range map[string]func(*workflows.LapseInput){
		"no tenant":        func(in *workflows.LapseInput) { in.TenantID = "" },
		"no investigation": func(in *workflows.LapseInput) { in.InvestigationID = "" },
		"no timeout":       func(in *workflows.LapseInput) { in.ActivityTimeout = 0 },
		"no bound":         func(in *workflows.LapseInput) { in.MaxRounds = 0 },
	} {
		in := lapseIn()
		mut(&in)
		s := &lapseScript{}
		if _, _, _, err := runLapse(t, s, in); err == nil || len(s.calls) != 0 {
			t.Errorf("%s: error %v, calls %v; want a refusal and no call", name, err, s.calls)
		}
	}
}

func TestTheLapseActivitiesAreDeclaredAsAReadAndAOnceOnlyWrite(t *testing.T) {
	if a, ok := workflows.PolicyFor("ApplyLapse"); !ok || a.Kind != workflows.Write || a.Policy.MaximumAttempts != 1 {
		t.Errorf("ApplyLapse: %+v, %v; want a write with one attempt", a, ok)
	}
	if a, ok := workflows.PolicyFor("ReadLapseDue"); !ok || a.Kind != workflows.Read {
		t.Errorf("ReadLapseDue: %+v, %v; want a read", a, ok)
	}
}

// INV-30: the workflow file reads no wall clock and holds no I/O.
func TestTheLapseWorkflowFileReadsNoWallClockAndImportsNoIO(t *testing.T) {
	src, err := os.ReadFile("lapse.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, bad := range []string{"time.Now(", "time.Sleep(", "database/sql", "pgx", "net/http", "os.Open", "os.ReadFile"} {
		if strings.Contains(text, bad) {
			t.Errorf("lapse.go contains %q: workflow code does no I/O and reads no wall clock", bad)
		}
	}
	if !strings.Contains(text, "workflow.Sleep(") {
		t.Errorf("lapse.go never calls workflow.Sleep: the durable timer is Temporal's")
	}
}
