package proposalgateway

// BEN-39 P7b after the merge with P6: the BO2 merge decision 4 (AGENT-20, the safer reading of A1510 item 2 against A1518; A1683; REQ-SEC-001, REQ-SEC-003,
// REQ-AUD-001; INV-12, AGENT-13; SYNTHETIC data throughout, AGENT-25). A SECURITY_EVENT over the agent's limit may be dropped (A1510), but a request whose
// signature verified is never answered with an evaluated result while that result is not in the Record (A1518: a refused proposal cannot be re-evaluated into
// an ALLOW by replaying it). So while the agent's signed class is over its limit, every further request the agent's key signed is refused before it is
// evaluated, as the agent's rate refuses (REQUEST_RATE_LIMITED, TRY_LATER, 429), and nothing is received, admitted or run; a signed refusal whose event the
// limit drops is answered the same way. The unsigned class is apart (A1683): a stolen token that fills it blocks none of the agent's signed requests, and an
// unsigned refusal is answered as it is.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func (j *journal) SecurityLimited(_ context.Context, tenantID, agentID string, _ time.Time) (bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.overAsked = append(j.overAsked, tenantID+"|"+agentID)
	return j.signedOver, j.overErr
}

func isAgentRate(r *Refusal) bool {
	return r != nil && r.Code == "REQUEST_RATE_LIMITED" && r.Status == http.StatusTooManyRequests && r.Class == contracts.ErrorsV5AgentReasonClassTRYLATER
}

// Over the signed class's limit, a request the agent's key signed is refused before it is evaluated: a good proposal, a body naming an identity, a capability
// outside the delegation, a revoked delegation and a status read are all the agent's rate, and nothing is received, rejected at the gate, admitted, run or
// recorded.
func TestOverTheSignedLimitEverySignedRequestIsRefusedBeforeItIsEvaluated(t *testing.T) {
	for name, mk := range map[string]func(w *world) Inbound{
		"a good proposal": func(w *world) Inbound { return w.good() },
		"a body naming an identity": func(w *world) Inbound {
			return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, withIdentity("principal_id", "usr_SYNTH09"))
		},
		"another body fault": func(w *world) Inbound { return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(`{}`)) },
		"a capability outside scope": func(w *world) Inbound {
			return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1)))
		},
		"a revoked delegation": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return w.good()
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			w.j.signedOver = true
			if _, r := w.propose(mk(w)); !isAgentRate(r) {
				t.Fatalf("refusal %+v; want REQUEST_RATE_LIMITED as TRY_LATER 429", r)
			}
			if len(w.j.got) != 0 || len(w.a.rejects) != 0 || w.a.calls != 0 || w.r.runs != 0 || len(w.audit.got) != 0 {
				t.Fatalf("over the limit: %d received, %d gate refusals, %d admitted, %d run, %d events; want none", len(w.j.got), len(w.a.rejects), w.a.calls, w.r.runs, len(w.audit.got))
			}
			if len(w.j.overAsked) != 1 || w.j.overAsked[0] != tTenant+"|agt_SYNTH01" {
				t.Fatalf("the signed class was read for %v; want once for the session's agent", w.j.overAsked)
			}
		})
	}
	w := newWorld(t, true)
	w.j.signedOver = true
	w.j.found[tTenant+"|usr_SYNTH01|agt_SYNTH01|prp_MINE01"] = Receipt{ProposalID: "prp_MINE01", CorrelationID: "corr_MINE01", EventID: "evt_MINE01", DelegationRef: "dlg_SYNTH01"}
	if _, r := w.status(signedStatus(w, nil), "prp_MINE01"); !isAgentRate(r) || w.r.states != 0 || len(w.audit.got) != 0 {
		t.Fatalf("a status read over the limit: %+v, %d states read, %d events", r, w.r.states, len(w.audit.got))
	}
}

// A1683: the signed class is the only one read, and only for a request the agent's key signed. A request it did not sign is refused as before
// (SESSION_INVALID, its unsigned event appended), whatever the signed class holds; and a full unsigned class, which a stolen token alone can fill, leaves the
// agent's signed requests evaluated as usual.
func TestTheUnsignedClassNeverBlocksTheAgentsSignedRequests(t *testing.T) {
	w := newWorld(t, true)
	w.j.signedOver = true
	in := w.signed(w.other, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody)) // a stolen token, not the agent's key
	if _, r := w.propose(in); r == nil || r.Code != "SESSION_INVALID" {
		t.Fatalf("an unsigned request over the signed limit: %+v; want SESSION_INVALID as before", r)
	}
	w.oneEvent(t, in, "SIGNATURE_INVALID", "SESSION_INVALID")
	if len(w.j.overAsked) != 0 {
		t.Fatalf("the signed class was read for an unsigned request: %v", w.j.overAsked)
	}
	w = newWorld(t, true)
	w.audit.err = ErrSecurityEventsLimited // the unsigned class is full: its event is dropped and its refusal stands
	if _, r := w.propose(w.signed(w.other, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))); r == nil || r.Code != "SESSION_INVALID" {
		t.Fatalf("an unsigned refusal over its limit: %+v; want SESSION_INVALID unchanged", r)
	}
	w.audit.err = nil
	if _, r := w.propose(w.good()); r != nil || w.r.runs != 1 {
		t.Fatalf("the agent's signed request after the unsigned class filled: %+v, %d run; want it run", r, w.r.runs)
	}
}

// A signed refusal whose SECURITY_EVENT the limit drops (two requests of the agent read the class below its limit at once) is not answered with its evaluated
// result: it is the agent's rate, so a replay of the signature is a first answer, never a re-evaluation of a refusal the Record does not hold (A1518).
func TestASignedRefusalWhoseEventIsDroppedIsAnsweredAsTheAgentsRate(t *testing.T) {
	for name, mk := range map[string]func(w *world) Inbound{
		"a revoked delegation": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return w.good()
		},
		"a body naming an identity": func(w *world) Inbound {
			return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, withIdentity("tenant_id", "ten_SYNTH02"))
		},
		"a request id reused":  func(w *world) Inbound { w.j.err = ErrConflict; return w.good() },
		"a replayed signature": func(w *world) Inbound { w.j.err = ErrReplayed; return w.good() },
	} {
		w := newWorld(t, true)
		w.audit.err = ErrSecurityEventsLimited
		if _, r := w.propose(mk(w)); !isAgentRate(r) || w.a.calls != 0 || w.r.runs != 0 {
			t.Fatalf("%s with its event dropped: %+v; want REQUEST_RATE_LIMITED and nothing admitted", name, r)
		}
	}
	w := newWorld(t, true)
	w.audit.err = ErrSecurityEventsLimited
	if _, r := w.status(signedStatus(w, nil), "prp_UNKNOWN"); !isAgentRate(r) {
		t.Fatalf("an unknown handle with its event dropped: %+v; want REQUEST_RATE_LIMITED", r)
	}
}

// A1518 first: a signature the Record already refused is answered with its recorded refusal, over the limit too; and a Record that cannot say whether the
// agent is over its limit is UNDETERMINED (EC-E16), never an evaluation.
func TestTheLimitReadComesAfterARecordedRefusalAndFailsClosed(t *testing.T) {
	w := newWorld(t, true)
	w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
	in := w.good()
	_, first := w.propose(in)
	if first == nil || len(w.j.security) != 1 {
		t.Fatalf("first: %+v", first)
	}
	w.list(nil)
	w.j.signedOver = true
	if _, r := w.propose(in); r == nil || *r != *first {
		t.Fatalf("a recorded refusal over the limit: %+v; want the recorded %+v", r, first)
	}
	w = newWorld(t, true)
	w.j.overErr = errors.New("SYNTHETIC: the Record is unavailable")
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED || r.Status != http.StatusServiceUnavailable || len(w.j.got) != 0 {
		t.Fatalf("the limit unread: %+v, %d received; want UNDETERMINED 503 and nothing received", r, len(w.j.got))
	}
}

// SecurityLimited fails closed before the Record: no journal, no limits, no time, no Record login for the tenant.
func TestSecurityLimitedFailsClosedBeforeTheRecord(t *testing.T) {
	var nilJournal *RecordJournal
	if _, err := nilJournal.SecurityLimited(context.Background(), tTenant, "agt_SYNTH01", t0); err == nil {
		t.Fatal("a nil journal read a limit")
	}
	j := &RecordJournal{Timeout: time.Second}
	if _, err := j.SecurityLimited(context.Background(), tTenant, "agt_SYNTH01", t0); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no limits: %v; want ErrLimitsNotSet", err)
	}
	j.Limits = synthLimits
	if _, err := j.SecurityLimited(context.Background(), tTenant, "agt_SYNTH01", time.Time{}); !errors.Is(err, errNoReceiptTime) {
		t.Fatalf("no time: %v", err)
	}
	if _, err := j.SecurityLimited(context.Background(), tTenant, "agt_SYNTH01", t0); err == nil {
		t.Fatal("a tenant with no Record login read a limit")
	}
}
