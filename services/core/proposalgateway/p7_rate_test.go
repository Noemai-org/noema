package proposalgateway

// BEN-39 P7, the Architect's ruling A1725 on noema#1590 (A1510; A1490 §1.3 "No probing", D9; case 33; EC-E16; SYNTHETIC data throughout, AGENT-25): after a valid
// agent session the agent's rate is checked first, before settle, so every request that reaches settle counts, a body that fails the contract included. At the
// limit the answer is REQUEST_RATE_LIMITED and nothing is appended; below it the recorded refusal stands.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// rateAsk is one question the gateway put to the Journal's rate check.
type rateAsk struct {
	tenant, agent, actor string
	at                   time.Time
}

func (j *journal) AgentRate(_ context.Context, tenantID, agentID, actor string, at time.Time) error {
	j.mu.Lock()
	j.rateAsked = append(j.rateAsked, rateAsk{tenantID, agentID, actor, at})
	rate := j.rate
	j.mu.Unlock()
	if rate == nil {
		return nil
	}
	return rate()
}

// badBody is a SYNTHETIC body that fails the contract (a member repeated, D3 step 4) under a signature that verifies.
var badBody = []byte(strings.Replace(tBody, `{"queue":"REVIEW"}`, `{"queue":"REVIEW","queue":"OTHER"}`, 1))

// overAfter makes the fake Record answer the agent's rate as the Record would: what the agent's requests appended (gate refusals, receipts and SECURITY_EVENTs)
// has reached n.
func overAfter(w *world, n int) {
	w.j.rate = func() error {
		w.j.mu.Lock()
		defer w.j.mu.Unlock()
		if len(w.a.rejects)+len(w.j.got)+len(w.j.security) >= n {
			return ErrRateLimited
		}
		return nil
	}
}

// A1725, red test of the ruling: n+1 signed bodies that fail the contract. The first n are the gate's recorded refusal (INTENT_REJECTED_AT_GATE, the refusal
// stands); the (n+1)th is REQUEST_RATE_LIMITED and appends nothing. A check moved after settle appends the (n+1)th gate refusal and is caught here.
func TestA1725TheAgentsRateIsCheckedFirstAndCountsBodiesThatFailTheContract(t *testing.T) {
	const n = 3 // SYNTHETIC, not the Founders' value (A1490 D16)
	w := newWorld(t, true)
	overAfter(w, n)
	for i := 0; i < n; i++ {
		_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, badBody))
		if r == nil || r.Code == "REQUEST_RATE_LIMITED" || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED {
			t.Fatalf("bad body %d below the limit: %+v; want the gate's refusal", i+1, r)
		}
	}
	_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, badBody))
	if r == nil || r.Code != "REQUEST_RATE_LIMITED" || r.Status != http.StatusTooManyRequests || r.Class != contracts.ErrorsV5AgentReasonClassTRYLATER {
		t.Fatalf("bad body %d at the limit: %+v; want REQUEST_RATE_LIMITED, 429, TRY_LATER (A1725)", n+1, r)
	}
	if len(w.a.rejects) != n || len(w.j.security) != 0 || len(w.j.got) != 0 {
		t.Fatalf("at the limit %d gate refusals, %d events, %d receipts were appended; want %d, 0, 0 (A1510: nothing appended)", len(w.a.rejects), len(w.j.security), len(w.j.got), n)
	}
	if len(w.j.rateAsked) != n+1 {
		t.Fatalf("the rate was asked %d times; want once for each of the %d requests", len(w.j.rateAsked), n+1)
	}
	want := rateAsk{tenant: tTenant, agent: "agt_SYNTH01", actor: "end_user:usr_SYNTH01", at: t0}
	if got := w.j.rateAsked[n]; got.tenant != want.tenant || got.agent != want.agent || got.at != want.at || !strings.HasSuffix(got.actor, ":usr_SYNTH01") {
		t.Fatalf("asked %+v; want the session's tenant, agent and principal at the gateway's time", got)
	}
}

// A1725: at the limit no request of the agent is evaluated or appended, whatever it is: a proposal that verifies is not received or admitted, a refusal after
// the session writes no SECURITY_EVENT, a refused signature's replay is not answered from the Record, and a status read is not read. A Record that cannot answer
// the rate is UNDETERMINED, never "below the limit".
func TestA1725AtTheLimitNothingOfTheAgentIsEvaluatedOrAppended(t *testing.T) {
	scope := []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1))
	w := newWorld(t, true)
	w.j.rate = func() error { return ErrRateLimited }
	for name, in := range map[string]Inbound{
		"a proposal that verifies":            w.good(),
		"a capability outside the delegation": w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, scope),
		"the key of another agent":            w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)),
	} {
		if _, r := w.propose(in); r == nil || r.Code != "REQUEST_RATE_LIMITED" {
			t.Fatalf("%s at the limit: %+v; want REQUEST_RATE_LIMITED", name, r)
		}
	}
	if _, r := w.g.Status(context.Background(), w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_SYNTH01", []byte(`{}`)), "prp_SYNTH01", "corr_SYNTH01"); r == nil ||
		r.Code != "REQUEST_RATE_LIMITED" {
		t.Fatalf("a status read at the limit: %+v; want REQUEST_RATE_LIMITED", r)
	}
	if len(w.j.got) != 0 || len(w.j.holds) != 0 || len(w.j.security) != 0 || len(w.a.rejects) != 0 || w.a.calls != 0 || w.r.runs+w.r.states != 0 || w.j.findArgs != nil {
		t.Fatal("a request at the limit was held, received, recorded, admitted, run or read")
	}
	w = newWorld(t, true)
	w.j.rate = func() error { return context.DeadlineExceeded }
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED || len(w.j.got) != 0 {
		t.Fatalf("a rate the Record cannot answer: %+v; want UNDETERMINED and nothing received", r)
	}
}

// A1725, "after a valid agent session": a request whose Authorization header fails has no session; it is refused unrecorded, as before, and the rate is not
// asked for it.
func TestA1725ARequestWithNoSessionIsNotRateChecked(t *testing.T) {
	w := newWorld(t, true)
	w.j.rate = func() error { return ErrRateLimited }
	in := w.good()
	in.Header.Add("Authorization", "Bearer x")
	if _, r := w.propose(in); r == nil || r.Code == "REQUEST_RATE_LIMITED" || len(w.j.rateAsked) != 0 {
		t.Fatalf("no session: %+v, asked %d; want the credentials refusal and no rate question", r, len(w.j.rateAsked))
	}
}

// A1725, AGENT-16: the Record's rate check is never "below the limit" without its limits, the gateway's time or a journal; each is refused before the Record is
// touched.
func TestA1725TheRecordsRateCheckNeedsItsLimitsAndTheTime(t *testing.T) {
	ctx := context.Background()
	if err := lazyJournal(t, Limits{}).AgentRate(ctx, "ten_aa", "agt_SYNTH01", "end_user:usr_SYNTH01", t0); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no limits: %v; want ErrLimitsNotSet", err)
	}
	if err := lazyJournal(t, synthLimits).AgentRate(ctx, "ten_aa", "agt_SYNTH01", "end_user:usr_SYNTH01", time.Time{}); !errors.Is(err, errNoReceiptTime) {
		t.Fatalf("no time: %v; want errNoReceiptTime", err)
	}
	var none *RecordJournal
	if err := none.AgentRate(ctx, "ten_aa", "agt_SYNTH01", "end_user:usr_SYNTH01", t0); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no journal: %v; want ErrLimitsNotSet", err)
	}
	if err := lazyJournal(t, synthLimits).AgentRate(ctx, "ten_zz", "agt_SYNTH01", "end_user:usr_SYNTH01", t0); err == nil {
		t.Fatal("a tenant with no Record login: nil; want an error")
	}
}
