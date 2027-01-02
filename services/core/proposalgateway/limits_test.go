package proposalgateway

// BEN-39 P7 (A1490 §1.3 "No probing": per-agent rate limits and per-target repeated-denial throttling; A1512 threat table; A1490 D9; cases 32 and 33; AGENT-16): the
// agent-edge limits are configuration with no default. A missing or non-positive value is no setting, and the journal then refuses every receipt (fail closed). The
// comparisons are at the limit, and the windows count back from the proposal's own time on the clock interface. Every number here is SYNTHETIC, not the Founders'.

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	platformids "github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// synthLimits are SYNTHETIC test values (AGENT-25), never the Founders'.
var synthLimits = Limits{AgentRequests: 3, AgentWindow: 10 * time.Minute, TargetDenials: 2, DenialWindow: 30 * time.Minute, SecurityEvents: 4, SecurityWindow: 15 * time.Minute}

func TestEveryAgentEdgeLimitIsRequiredWithNoDefault(t *testing.T) {
	if err := synthLimits.Valid(); err != nil {
		t.Fatalf("a full SYNTHETIC set: %v", err)
	}
	if err := (Limits{}).Valid(); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no setting at all: %v; want ErrLimitsNotSet", err)
	}
	for name, mutate := range map[string]func(*Limits){
		"no agent request count":   func(l *Limits) { l.AgentRequests = 0 },
		"a negative request count": func(l *Limits) { l.AgentRequests = -1 },
		"no agent window":          func(l *Limits) { l.AgentWindow = 0 },
		"a negative agent window":  func(l *Limits) { l.AgentWindow = -time.Second },
		"no denial count":          func(l *Limits) { l.TargetDenials = 0 },
		"a negative denial count":  func(l *Limits) { l.TargetDenials = -1 },
		"no denial window":         func(l *Limits) { l.DenialWindow = 0 },
		"a negative denial window": func(l *Limits) { l.DenialWindow = -time.Second },
	} {
		l := synthLimits
		mutate(&l)
		if err := l.Valid(); !errors.Is(err, ErrLimitsNotSet) {
			t.Errorf("%s: %v; want ErrLimitsNotSet", name, err)
		}
	}
}

// Case 33: the agent is over its rate when its recorded requests in the window reach the limit (a limit of 3 takes three and refuses the fourth).
func TestTheAgentIsOverItsRateAtTheLimitAndNotBelowIt(t *testing.T) {
	if synthLimits.agentOver(2) {
		t.Error("two of three: over")
	}
	if !synthLimits.agentOver(3) || !synthLimits.agentOver(4) {
		t.Error("three or four of three: not over")
	}
}

// Case 32: the principal is throttled on a target when its refused proposals for it in the window reach the limit.
func TestThePrincipalIsThrottledOnATargetAtTheLimitAndNotBelowIt(t *testing.T) {
	if synthLimits.targetOver(1) {
		t.Error("one of two: throttled")
	}
	if !synthLimits.targetOver(2) || !synthLimits.targetOver(3) {
		t.Error("two or three of two: not throttled")
	}
}

// The windows count back from the proposal's own time (the gateway's clock, INV-21), each by its own setting.
func TestTheWindowsCountBackFromTheProposalsTime(t *testing.T) {
	at := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	if got := synthLimits.agentSince(at); !got.Equal(at.Add(-10 * time.Minute)) {
		t.Errorf("the agent window starts %v; want ten minutes before", got)
	}
	if got := synthLimits.denialSince(at); !got.Equal(at.Add(-30 * time.Minute)) {
		t.Errorf("the denial window starts %v; want thirty minutes before", got)
	}
}

// lazyPool is a pool that never connects unless asked: every case below must stop before the database.
func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://synthetic@127.0.0.1:1/synthetic?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func lazyJournal(t *testing.T, l Limits) *RecordJournal {
	clk := clock.NewManual(t0)
	p := lazyPool(t)
	return &RecordJournal{Append: map[string]*pgxpool.Pool{"ten_aa": p}, Read: map[string]*pgxpool.Pool{"ten_aa": p}, Timeout: time.Second, Limits: l,
		Appender: &chain.Appender{Clock: clk, IDs: platformids.New(clk, nil)}}
}

func TestTheJournalRefusesEveryReceiptWithoutItsLimits(t *testing.T) {
	r := Received{TenantID: "ten_aa", CorrelationID: "corr_SYNTH01", Actor: "end_user:usr_SYNTH01", PrincipalID: "usr_SYNTH01", At: t0,
		Payload: contracts.RecordEventV6ProposalReceivedPayload{AgentId: "agt_SYNTH01", RequestId: "0b1c2d3e-4f50-4617-8899-aabbccddeeff", TargetRef: "work.item:IT-7"}}
	if _, err := lazyJournal(t, Limits{}).Receive(context.Background(), r); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no limits: %v; want ErrLimitsNotSet before the Record is touched", err)
	}
	r.At = time.Time{}
	if _, err := lazyJournal(t, synthLimits).Receive(context.Background(), r); !errors.Is(err, errNoReceiptTime) {
		t.Fatalf("no time: %v; want errNoReceiptTime before the Record is touched", err)
	}
	// A status read is not a receipt: it does not need the limits.
	if _, err := lazyJournal(t, Limits{}).Find(context.Background(), "ten_aa", "usr_SYNTH01", "agt_SYNTH01", "prp_SYNTH01"); errors.Is(err, ErrLimitsNotSet) {
		t.Fatal("a status read was refused for the receipt limits")
	}
}

// The receipt carries the gateway's own time (the clock interface), which the windows count back from.
func TestTheReceiptCarriesTheClocksTime(t *testing.T) {
	w := newWorld(t, true)
	w.clk.Advance(7 * time.Second)
	if _, r := w.propose(w.good()); r != nil {
		t.Fatalf("%+v", r)
	}
	if len(w.j.got) != 1 || !w.j.got[0].At.Equal(t0.Add(7*time.Second)) {
		t.Fatalf("received %+v; want At on the gateway's clock", w.j.got)
	}
}

// Cases 32 and 33 reach the agent as coarse classes: the flood is retryable (TRY_LATER), the throttle is NOT_PERMITTED, the class T11's RATE_LIMITED has, so a
// throttled target reads like any limit and names no control. Nothing is admitted or run.
func TestTheLimitsAnswerWithCoarseClassesAndNothingIsAdmitted(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		class  contracts.ErrorsV5AgentReasonClass
		status int
		code   string
	}{
		"the agent's rate":    {ErrRateLimited, contracts.ErrorsV5AgentReasonClassTRYLATER, http.StatusTooManyRequests, "REQUEST_RATE_LIMITED"},
		"the denial throttle": {ErrThrottled, contracts.ErrorsV5AgentReasonClassNOTPERMITTED, http.StatusForbidden, "RATE_LIMITED"},
		"no limits":           {ErrLimitsNotSet, contracts.ErrorsV5AgentReasonClassUNDETERMINED, http.StatusServiceUnavailable, "RECORD_INTEGRITY_FAILURE"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			w.j.err = tc.err
			_, r := w.propose(w.good())
			if r == nil || r.Class != tc.class || r.Status != tc.status || r.Code != tc.code {
				t.Fatalf("refusal %+v; want %s %d %s", r, tc.class, tc.status, tc.code)
			}
			if w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a limited proposal was admitted or run")
			}
		})
	}
}
