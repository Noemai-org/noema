package main

// BEN-39 P6b (REQ-API-001, REQ-INP-002, REQ-AUD-003; INV-12, INV-30, AGENT-10; A161 for Mode 2; SYNTHETIC): an admitted proposal's run is started like a Mode 1
// turn's, on the same one bounded pool: the investigation is made (or found) for the Record's PROPOSAL_RECEIVED through the tenant's proposal store, as the
// verified agent session's principal with the end-user role, and RunProposal is run once; the reply is RECEIVED at once and the agent reads the rest by
// status. The state is read from the verified Record of the proposal's own correlation. No time.Now: the only waiting is on channels.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

type fakeProposalRunner struct {
	mu      sync.Mutex
	turns   []orchestrator.ProposalTurn
	sess    []orchestrator.Session
	invs    []orchestrator.Investigation
	held    []bool // whether the run hold was held when each run began
	hold    *fakeRunHold
	hadDL   bool
	started chan struct{}
	block   chan struct{}
	err     error
	decide  bool   // the run records a decision: it calls decided, as the orchestrator does once Trust's decision is recorded
	heldOn  []bool // whether the run hold was still held when the run went on past the decision (A1727)
}

func (r *fakeProposalRunner) ResumeProposal(ctx context.Context, s orchestrator.Session, t orchestrator.ProposalTurn, inv orchestrator.Investigation, decided func()) (orchestrator.Result, error) {
	r.mu.Lock()
	r.turns, r.sess, r.invs = append(r.turns, t), append(r.sess, s), append(r.invs, inv)
	r.held = append(r.held, r.hold != nil && r.hold.isHeld())
	_, r.hadDL = ctx.Deadline()
	r.mu.Unlock()
	if r.decide {
		if decided != nil {
			decided()
		}
		r.mu.Lock()
		r.heldOn = append(r.heldOn, r.hold != nil && r.hold.isHeld())
		r.mu.Unlock()
	}
	if r.started != nil {
		r.started <- struct{}{}
	}
	if r.block != nil {
		<-r.block
	}
	return orchestrator.Result{}, r.err
}

// fakeRunHold is the run hold: err is what Hold answers (proposalgateway.ErrInFlight for a run held elsewhere).
type fakeRunHold struct {
	mu       sync.Mutex
	err      error
	tenants  []string
	keys     []string
	held     int
	releases int
	hadDL    bool
}

func (h *fakeRunHold) Hold(ctx context.Context, tenantID, key string) (func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tenants, h.keys = append(h.tenants, tenantID), append(h.keys, key)
	_, h.hadDL = ctx.Deadline()
	if h.err != nil {
		return nil, h.err
	}
	h.held++
	return sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.held--
		h.releases++
	}), nil
}

func (h *fakeRunHold) isHeld() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.held > 0
}

type fakeRows struct {
	rows        []chain.Row
	err         error
	tenant, cor string
	hadDL       bool
}

func (f *fakeRows) Rows(ctx context.Context, tenantID, correlationID string) ([]chain.Row, error) {
	f.tenant, f.cor = tenantID, correlationID
	_, f.hadDL = ctx.Deadline()
	return f.rows, f.err
}

func agentOf(tenant string) understanding.AgentSession {
	return understanding.AgentSession{Session: understanding.Session{TenantID: tenant, PrincipalID: "usr_synth1", AuthnRef: "ses_" + strings.Repeat("b", 32),
		PrincipalType: "end_user", AssertedBy: "noema-poc-idp"}, AgentID: "agt_SYNTH01", DelegationRef: "dlg_SYNTH01", Facts: understanding.AllAgentFacts()}
}

func runOf(corr string) proposalgateway.RunRequest {
	return proposalgateway.RunRequest{CorrelationID: corr, ProposalID: "prp_SYNTH01", ProposalReceivedRef: "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV", RequestID: reqUID, IntentRef: "int_SYNTH01@1"}
}

type proposalWorld struct {
	st   *fakeStarter
	pr   *fakeProposalRunner
	rows *fakeRows
	hold *fakeRunHold
	f    *failures
	s    *turnStarter
	runs *proposalRuns
}

func newProposalWorld(t *testing.T, c startConfig) *proposalWorld {
	t.Helper()
	w := &proposalWorld{st: &fakeStarter{created: true}, pr: &fakeProposalRunner{}, rows: &fakeRows{}, hold: &fakeRunHold{}, f: &failures{}}
	w.pr.hold = w.hold
	w.s = newStarter(t, c, &fakeStarter{}, &fakeRunner{}, w.f) // the Mode 1 store is never asked for a proposal
	runs, err := newProposalRuns(w.s, fakeStores{by: map[string]*fakeStarter{tenA: w.st}}, w.pr, w.rows, w.hold, clock.NewManual(viewNow), c.Start)
	if err != nil {
		t.Fatal(err)
	}
	w.runs = runs
	return w
}

func TestAProposalRunsOnceAsTheAgentSessionsPrincipal(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.started = make(chan struct{}, 1)
	v, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA))
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED || v.DecisionID != "" {
		t.Fatalf("%+v %v", v, err)
	}
	<-w.pr.started
	if w.st.calls != 1 || !w.st.hadDL || w.st.req.InvestigationID != invA || w.st.req.CorrelationID != corrA || w.st.req.InputReceivedRef != "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV" {
		t.Fatalf("started %+v (calls %d, deadline %v)", w.st.req, w.st.calls, w.st.hadDL)
	}
	want := orchestrator.Session{TenantID: tenA, PrincipalID: "usr_synth1", Role: string(session.RoleEndUser), AuthnRef: "ses_" + strings.Repeat("b", 32), PrincipalType: "end_user", AssertedBy: "noema-poc-idp"}
	if w.st.sess != want {
		t.Fatalf("the store's session %+v; want %+v", w.st.sess, want)
	}
	w.s.Shutdown()
	if len(w.pr.turns) != 1 || w.pr.sess[0] != want || !w.pr.hadDL {
		t.Fatalf("runs %+v %+v", w.pr.turns, w.pr.sess)
	}
	if got := w.pr.turns[0]; got != (orchestrator.ProposalTurn{InvestigationID: invA, CorrelationID: corrA, ProposalReceivedRef: "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV", RequestID: reqUID, IntentRef: "int_SYNTH01@1"}) {
		t.Fatalf("turn %+v", got)
	}
}

func TestAProposalWhoseInvestigationMovedIsNotRunAgain(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.st.version = 3
	w.rows.rows = []chain.Row{decided("REJECT")}
	v, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA))
	w.s.Shutdown()
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION || len(w.pr.turns) != 0 || w.rows.cor != corrA || w.rows.tenant != tenA {
		t.Fatalf("%+v %v; runs %d", v, err, len(w.pr.turns))
	}
}

func TestAProposalInFlightIsNotQueuedTwice(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 2))
	w.pr.started, w.pr.block = make(chan struct{}, 2), make(chan struct{})
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	<-w.pr.started
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	close(w.pr.block)
	w.s.Shutdown()
	if len(w.pr.turns) != 1 {
		t.Fatalf("%d runs; want 1", len(w.pr.turns))
	}
}

func TestAProposalIsRefusedBeforeTheStoreUnlessItsSessionIsAnEndUsers(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(*understanding.AgentSession, *proposalgateway.RunRequest)
	}{
		"an operator":              {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.PrincipalType = "operator" }},
		"no principal type":        {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.PrincipalType = "" }},
		"no issuer":                {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.AssertedBy = "" }},
		"an issuer off pattern":    {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.AssertedBy = "Noema IdP" }},
		"no principal":             {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.PrincipalID = "" }},
		"facts missing":            {func(a *understanding.AgentSession, _ *proposalgateway.RunRequest) { a.Facts = a.Facts[1:] }},
		"a correlation not minted": {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.CorrelationID = "corr_SYNTH01" }},
		"no received event":        {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.ProposalReceivedRef = "" }},
		"no request id":            {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.RequestID = "" }},
		"no intent":                {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.IntentRef = "" }},
		"a later intent version":   {func(_ *understanding.AgentSession, q *proposalgateway.RunRequest) { q.IntentRef = "int_SYNTH01@2" }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newProposalWorld(t, cfg(1, 1))
			a, q := agentOf(tenA), runOf(corrA)
			c.mutate(&a, &q)
			if _, err := w.runs.Run(t.Context(), a, q); !errors.Is(err, ErrStartTurn) {
				t.Fatalf("%v; want ErrStartTurn", err)
			}
			w.s.Shutdown()
			if w.st.calls != 0 || len(w.pr.turns) != 0 {
				t.Fatalf("store %d runs %d", w.st.calls, len(w.pr.turns))
			}
		})
	}
}

func TestAProposalOfATenantWithNoStoreOrAStoreErrorRunsNothing(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	if _, err := w.runs.Run(t.Context(), agentOf(tenB), runOf(corrA)); !errors.Is(err, ErrNoStoreForTenant) {
		t.Fatalf("another tenant: %v", err)
	}
	w.st.err = errors.New("SYNTHETIC: the store is down")
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err == nil {
		t.Fatal("a store error was accepted")
	}
	w.s.Shutdown()
	if len(w.pr.turns) != 0 {
		t.Fatalf("%d runs", len(w.pr.turns))
	}
}

func TestAProposalOnAFullOrClosedPoolIsRefused(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.started, w.pr.block = make(chan struct{}, 3), make(chan struct{})
	release := sync.OnceFunc(func() { close(w.pr.block) })
	t.Cleanup(release) // registered after the pool's Shutdown, so it runs first: a failing assertion never leaves the worker blocked
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	<-w.pr.started // the worker holds the first
	second := runOf(corrB)
	second.ProposalReceivedRef = "recev_01ARZ3NDEKTSV4RRFFQ69G5FAW"
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), second); err != nil {
		t.Fatal(err) // the queue holds the second
	}
	q := runOf("corr_01ARZ3NDEKTSV4RRFFQ69G5FAX")
	q.ProposalReceivedRef = "recev_01ARZ3NDEKTSV4RRFFQ69G5FAX"
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), q); !errors.Is(err, ErrStartBusy) {
		t.Fatalf("a full queue: %v", err)
	}
	release()
	w.s.Shutdown()
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), q); !errors.Is(err, ErrStartClosed) {
		t.Fatalf("after the shutdown: %v", err)
	}
}

func TestAFailedProposalRunIsReported(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.err = errors.New("SYNTHETIC: refused")
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	w.s.Shutdown()
	if len(w.f.invs) != 1 || w.f.invs[0] != invA {
		t.Fatalf("failures %v", w.f.invs)
	}
}

func TestAProposalsStateIsReadFromItsOwnCorrelation(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.rows.rows = []chain.Row{decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("ACHIEVED")}
	v, err := w.runs.State(t.Context(), agentOf(tenA), corrB, "prp_SYNTH01")
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED || w.rows.tenant != tenA || w.rows.cor != corrB || !w.rows.hadDL {
		t.Fatalf("%+v %v (%s %s)", v, err, w.rows.tenant, w.rows.cor)
	}
	w.rows.err = errors.New("SYNTHETIC: the Record cannot be read")
	if _, err := w.runs.State(t.Context(), agentOf(tenA), corrB, "prp_SYNTH01"); err == nil {
		t.Fatal("an unreadable Record was read as progress")
	}
	w.rows.err, w.rows.rows = nil, []chain.Row{viewRow("DECISION_MADE", "{")}
	if _, err := w.runs.State(t.Context(), agentOf(tenA), corrB, "prp_SYNTH01"); err == nil {
		t.Fatal("a decision outside the contract was read as progress")
	}
	w.rows.rows = nil
	if _, err := w.runs.State(t.Context(), agentOf(tenB), corrA, "prp_SYNTH01"); err != nil || w.rows.tenant != tenB || w.rows.cor != corrA {
		t.Fatalf("another tenant's read: %v (%s %s)", err, w.rows.tenant, w.rows.cor)
	}
	if _, err := w.runs.State(t.Context(), agentOf(tenA), "corr_SYNTH01", "prp_SYNTH01"); !errors.Is(err, ErrStartTurn) {
		t.Fatalf("a correlation not minted: %v", err)
	}
}

func TestNewProposalRunsRefusesAnIncompleteComposition(t *testing.T) {
	s := newStarter(t, cfg(1, 1), &fakeStarter{}, &fakeRunner{}, &failures{})
	stores := fakeStores{by: map[string]*fakeStarter{}}
	for name, build := range map[string]func() (*proposalRuns, error){
		"no starter": func() (*proposalRuns, error) {
			return newProposalRuns(nil, stores, &fakeProposalRunner{}, &fakeRows{}, &fakeRunHold{}, clock.NewManual(viewNow), 1)
		},
		"no stores": func() (*proposalRuns, error) {
			return newProposalRuns(s, nil, &fakeProposalRunner{}, &fakeRows{}, &fakeRunHold{}, clock.NewManual(viewNow), 1)
		},
		"no runner": func() (*proposalRuns, error) {
			return newProposalRuns(s, stores, nil, &fakeRows{}, &fakeRunHold{}, clock.NewManual(viewNow), 1)
		},
		"no hold": func() (*proposalRuns, error) {
			return newProposalRuns(s, stores, &fakeProposalRunner{}, &fakeRows{}, nil, clock.NewManual(viewNow), 1)
		},
		"no rows": func() (*proposalRuns, error) {
			return newProposalRuns(s, stores, &fakeProposalRunner{}, nil, &fakeRunHold{}, clock.NewManual(viewNow), 1)
		},
		"no deadline": func() (*proposalRuns, error) {
			return newProposalRuns(s, stores, &fakeProposalRunner{}, &fakeRows{}, &fakeRunHold{}, clock.NewManual(viewNow), 0)
		},
	} {
		if r, err := build(); err == nil || r != nil {
			t.Errorf("%s: built", name)
		}
	}
}

// BEN-39 P6b item 7 (A1679: a stuck RECEIVED must resolve; INV-03, AGENT-08): a proposal whose investigation moved but whose Record holds no decision (its
// run died, or a port failed, after the investigation was made) is resumed by the retry from the state the store holds, under the proposal's run hold, which
// the run keeps until it ends. The hold is what tells a live run from a dead one across processes: a dead run's session, and its lock, end with it.
func TestAStuckProposalIsResumedFromItsStoredStateUnderItsRunHold(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.st.version, w.st.state = 2, "EVALUATING" // moved, and the Record holds no decision (w.rows is empty): the run that moved it is gone
	v, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA))
	w.s.Shutdown()
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED {
		t.Fatalf("%+v %v", v, err)
	}
	if len(w.pr.invs) != 1 || w.pr.invs[0] != (orchestrator.Investigation{ID: invA, State: "EVALUATING", Version: 2}) {
		t.Fatalf("resumed %+v; want one resume from the stored EVALUATING at version 2", w.pr.invs)
	}
	if len(w.hold.keys) != 1 || w.hold.keys[0] != "run|recev_01ARZ3NDEKTSV4RRFFQ69G5FAV" || w.hold.tenants[0] != tenA || !w.hold.hadDL {
		t.Fatalf("hold %v %v (deadline %v); want the proposal's run hold in its tenant", w.hold.tenants, w.hold.keys, w.hold.hadDL)
	}
	if !w.pr.held[0] || w.hold.releases != 1 || w.hold.isHeld() {
		t.Fatalf("held during the run %v, releases %d; want held for the run and released after it", w.pr.held, w.hold.releases)
	}
}

// A run that another run holds (in this process or another) is not made again, and is no failure: the holder runs it.
func TestAProposalRunHeldElsewhereIsNotMadeAgain(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.st.version, w.st.state = 1, "INTERPRETING"
	w.hold.err = proposalgateway.ErrInFlight
	v, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA))
	w.s.Shutdown()
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED || len(w.pr.invs) != 0 || len(w.f.invs) != 0 {
		t.Fatalf("%+v %v; runs %d, failures %v", v, err, len(w.pr.invs), w.f.invs)
	}
}

// Under the hold the Record is read again: a proposal decided while its run waited in the queue, or by a run that ended before this one took the hold, is not
// evaluated again (one decision per proposal; INV-03).
func TestAProposalDecidedBeforeItsRunTookTheHoldIsNotEvaluatedAgain(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.rows.rows = []chain.Row{decided("REJECT")}
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	w.s.Shutdown()
	if len(w.pr.invs) != 0 || w.hold.releases != 1 || w.rows.cor != corrA {
		t.Fatalf("runs %d, releases %d, read %q", len(w.pr.invs), w.hold.releases, w.rows.cor)
	}
}

// A hold or a Record read that fails runs nothing and is reported (no silent failure); the next retry tries again.
func TestARunWhoseHoldOrRecordCannotBeReadRunsNothingAndIsReported(t *testing.T) {
	for name, set := range map[string]func(*proposalWorld){
		"the hold":   func(w *proposalWorld) { w.hold.err = errors.New("SYNTHETIC: the database is down") },
		"the Record": func(w *proposalWorld) { w.rows.err = errors.New("SYNTHETIC: the Record cannot be read") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newProposalWorld(t, cfg(1, 1))
			set(w)
			if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
				t.Fatal(err)
			}
			w.s.Shutdown()
			if len(w.pr.invs) != 0 || len(w.f.invs) != 1 || w.f.invs[0] != invA || w.hold.isHeld() {
				t.Fatalf("runs %d, failures %v, held %v", len(w.pr.invs), w.f.invs, w.hold.isHeld())
			}
		})
	}
}

// A full queue leaves the investigation at RECEIVED: the retry of the same proposal runs it (A1679).
func TestAProposalRefusedOnAFullQueueRunsOnItsRetry(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.pr.started, w.pr.block = make(chan struct{}, 3), make(chan struct{})
	release := sync.OnceFunc(func() { close(w.pr.block) })
	t.Cleanup(release)
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		t.Fatal(err)
	}
	<-w.pr.started
	second := runOf(corrB)
	second.ProposalReceivedRef = "recev_01ARZ3NDEKTSV4RRFFQ69G5FAW"
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), second); err != nil {
		t.Fatal(err)
	}
	q := runOf("corr_01ARZ3NDEKTSV4RRFFQ69G5FAX")
	q.ProposalReceivedRef = "recev_01ARZ3NDEKTSV4RRFFQ69G5FAX"
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), q); !errors.Is(err, ErrStartBusy) {
		t.Fatalf("a full queue: %v", err)
	}
	release()
	<-w.pr.started
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), q); err != nil {
		t.Fatalf("the retry: %v", err)
	}
	<-w.pr.started
	w.s.Shutdown()
	if len(w.pr.turns) != 3 || w.pr.turns[2].ProposalReceivedRef != "recev_01ARZ3NDEKTSV4RRFFQ69G5FAX" {
		t.Fatalf("runs %+v", w.pr.turns)
	}
}

// Q7 (A1513 item 3) through the status read: the reading time is the composition's clock, never the wall's.
func TestAProposalsStatusReadsAGrantThatExpiredUnspentAsNotExecuted(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.rows.rows = []chain.Row{decided("ALLOW"), granted(viewNow.Add(-time.Second))}
	v, err := w.runs.State(t.Context(), agentOf(tenA), corrA, "prp_SYNTH01")
	w.s.Shutdown()
	if err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressNOTEXECUTED {
		t.Fatalf("%+v %v; want NOT_EXECUTED", v, err)
	}
}

// A1727: #1589 must not hold a connection for a whole run. The run hold covers the Record's re-read and Trust's decision only: once the decision is recorded
// the hold is released, and the write path goes on without it (a second run then reads the decision on the Record and does nothing; the grant is single use).
func TestTheRunHoldEndsWhenTheDecisionIsRecordedNotWithTheRun(t *testing.T) {
	w := newProposalWorld(t, cfg(1, 1))
	w.st.version, w.st.state = 2, "EVALUATING"
	w.pr.decide = true
	if _, err := w.runs.Run(t.Context(), agentOf(tenA), runOf(corrA)); err != nil {
		w.s.Shutdown()
		t.Fatal(err)
	}
	w.s.Shutdown()
	if len(w.pr.held) != 1 || !w.pr.held[0] {
		t.Fatalf("held when the run began %v; want held (one run per proposal)", w.pr.held)
	}
	if len(w.pr.heldOn) != 1 || w.pr.heldOn[0] {
		t.Fatalf("held after the decision %v; want released once the decision is recorded (A1727)", w.pr.heldOn)
	}
	if w.hold.releases != 1 || w.hold.isHeld() {
		t.Fatalf("releases %d, held %v; want released exactly once", w.hold.releases, w.hold.isHeld())
	}
}
