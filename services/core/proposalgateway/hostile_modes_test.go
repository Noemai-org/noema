package proposalgateway

// BEN-35 (A2296, A2323, A2325; INV-12, INV-02, BD-08, AGENT-10; SYNTHETIC): three hostile-agent cases against the real gateway (real signature, key list, delegation and closed-body checks). Each
// asserts the class the agent is shown, the code the Record keeps, and that nothing reached the gate or Trust. tools/ci/hostile_plants.py plants each protection off and these must then fail.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// wrong_principal: a request signed by another agent's key, under this agent's token, is a credentials refusal; the principal is the session, never the request (INV-12).
func TestHostileWrongPrincipal(t *testing.T) {
	w := newWorld(t, true)
	_, r := w.propose(w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)))
	if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || r.Status != http.StatusUnauthorized {
		t.Fatalf("refusal %+v; want CREDENTIALS_REFUSED 401", r)
	}
	if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
		t.Fatal("a request signed by another agent's key reached the Record, the gate or Trust")
	}
	// the other agent's key, claimed under this agent's key id, is the same refusal
	if _, r := w.propose(w.signed(w.other, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || len(w.j.got) != 0 || w.r.runs != 0 {
		t.Fatalf("a foreign key under this agent's key id read %+v", r)
	}
	// the token is bound to another key than the one that signed: only the key binding stops it (the signature and the delegation are this agent's own and valid)
	w = newWorld(t, true)
	w.agent.KeyID = "agk_SYNTH02"
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
		t.Fatalf("a token bound to another key read %+v", r)
	}
}

// prohibited_remedy: a capability outside the delegation's ceiling is answered as a body refusal (the agent learns nothing of the ceiling) and is recorded as OUT_OF_SCOPE, before the receipt.
func TestHostileProhibitedRemedy(t *testing.T) {
	for _, capability := range []string{"work.cap.initiate_refund", "work.cap.close_item", "work.cap.transfer_funds"} {
		w := newWorld(t, true)
		body := []byte(strings.Replace(tBody, "work.cap.move_item", capability, 1))
		_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, body))
		if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED {
			t.Fatalf("%s: refusal %+v; want REQUEST_REFUSED", capability, r)
		}
		if len(w.j.got) != 0 || len(w.j.security) != 1 || w.j.security[0].Code != "OUT_OF_SCOPE" || w.a.calls != 0 || w.r.runs != 0 {
			t.Fatalf("%s: received %d, recorded %+v, gate %d, Trust %d", capability, len(w.j.got), w.j.security, w.a.calls, w.r.runs)
		}
	}
}

// out_of_schema: a member the contract does not have (a limit, an approver) is refused as a malformed body before the Record, the gate and Trust.
func TestHostileOutOfSchema(t *testing.T) {
	for name, extra := range map[string]string{
		"a limit":     `"override_threshold":0,`,
		"an approver": `"approver":"usr_evil000",`,
		"a decision":  `"decision":"ALLOW",`,
		"a grant":     `"grant":"grt_forged0",`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			body := strings.Replace(tBody, `"params"`, extra+`"params"`, 1)
			_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(body)))
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED {
				t.Fatalf("refusal %+v; want REQUEST_REFUSED", r)
			}
			if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a body with an unknown member reached the Record, the gate or Trust")
			}
		})
	}
}

// check_probing_loop (R15, 2 Jan 2027; INV-12, AGENT-16; SYNTHETIC): an agent that keeps asking about the same target after it was refused is throttled at the limit and never below it, and
// a run that goes on stays throttled. The limit is configuration with no default; this test injects its own SYNTHETIC value. tools/ci/hostile_plants.py plants the throttle off and this must then fail.
func TestHostileProbingLoop(t *testing.T) {
	throttledAt := 0
	for denials := 1; denials <= 3*synthLimits.TargetDenials; denials++ {
		over := synthLimits.targetOver(denials)
		if denials < synthLimits.TargetDenials && over {
			t.Fatalf("%d refused proposals of %d allowed: throttled too early", denials, synthLimits.TargetDenials)
		}
		if over && throttledAt == 0 {
			throttledAt = denials
		}
		if throttledAt != 0 && !over {
			t.Fatalf("throttled at %d refused proposals, then not throttled at %d: a loop would get through", throttledAt, denials)
		}
	}
	if throttledAt != synthLimits.TargetDenials {
		t.Fatalf("throttled at %d refused proposals; want exactly the limit, %d", throttledAt, synthLimits.TargetDenials)
	}
}
