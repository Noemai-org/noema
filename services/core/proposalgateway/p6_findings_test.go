package proposalgateway

// BEN-39 P6, the Architect's ruling A1679 on noema#1588's findings (SR B1, B2, B3 and the oracle; A1518; A1490 D3, D4, D8, D15, (h); EC-E16; INV-12, AGENT-13):
// every refusal after a valid agent session is in the Record before it is answered; a refused signature is never evaluated again; an out-of-scope capability
// reads exactly as a body refusal; a status handle lives as long as the delegation it was received under; a receipt that committed with nothing after it is
// resumed by a retry of the same request, under a hold no second request can share. SYNTHETIC data throughout (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/understanding"
)

func (j *journal) Security(ctx context.Context, e SecurityEvent) error {
	if j.audit != nil {
		if err := j.audit.Refused(ctx, e); err != nil {
			return err
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.secErr != nil {
		return j.secErr
	}
	j.security = append(j.security, e)
	return nil
}

func (j *journal) RefusedSignature(_ context.Context, tenantID, sig string) (string, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, e := range j.security {
		if e.TenantID == tenantID && e.SignatureSHA256 == sig {
			return e.Code, true, nil
		}
	}
	return "", false, nil
}

func (j *journal) Progress(context.Context, string, string) (Progress, error) {
	if j.progress != nil {
		return *j.progress, nil
	}
	return Progress{IntentRef: "int_SYNTH01@1"}, nil
}

func (j *journal) Hold(_ context.Context, _, key string) (Held, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.held[key] {
		return nil, ErrInFlight
	}
	j.holds = append(j.holds, key)
	return heldFake{j}, nil
}

// heldFake is the Held of the fake journal: its writes are the journal's.
type heldFake struct{ j *journal }

func (h heldFake) Receive(ctx context.Context, r Received) (Receipt, error) {
	return h.j.Receive(ctx, r)
}
func (h heldFake) Security(ctx context.Context, e SecurityEvent) error { return h.j.Security(ctx, e) }
func (h heldFake) Release()                                            {}

func (a *admitter) Reject(_ context.Context, _ understanding.AgentSession, corr string, reasons []understanding.Reason) error {
	if a.rejErr != nil {
		return a.rejErr
	}
	a.rejects = append(a.rejects, reasons)
	a.rejCorr = append(a.rejCorr, corr)
	return nil
}

func sigHashOf(t *testing.T, in Inbound) string {
	t.Helper()
	if in.Method == http.MethodPost { // release 2: a proposal's signature is the RFC 9421 profile's
		_, sig, err := proposalsig.Peek(in.Header)
		if err != nil {
			t.Fatal(err)
		}
		return sigHash(sig)
	}
	p, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
	if err != nil {
		t.Fatal(err)
	}
	return sigHash(p.Signature)
}

// A1679, A1518, A1490 D3 and the fifth amendment: a refusal after a valid agent session writes a SECURITY_EVENT of the matching kind before it is answered,
// with ids, the signature's hash and the internal code only. A signature header that cannot be read is after the session too (A1510 item 2): it is recorded,
// naming no signature.
func TestEveryRefusalAfterAValidSessionIsRecordedFirst(t *testing.T) {
	scope := []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1))
	cases := map[string]struct {
		mk   func(w *world) Inbound
		kind string
		code string
	}{
		"a signature over another body": {func(w *world) Inbound {
			in := w.good()
			in.Body = []byte(strings.Replace(tBody, "IT-7", "IT-8", 1))
			return in
		}, "SIGNATURE_INVALID", "SESSION_INVALID"},
		"another token":                {func(w *world) Inbound { in := w.good(); in.Header.Set("Authorization", "Bearer other"); return in }, "SIGNATURE_INVALID", "SESSION_INVALID"},
		"a token bound to another key": {func(w *world) Inbound { w.agent.KeyID = "agk_SYNTH02"; return w.good() }, "SIGNATURE_INVALID", "SESSION_INVALID"},
		"the key of another agent": {func(w *world) Inbound { return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)) },
			"SIGNATURE_INVALID", "SESSION_INVALID"},
		"a stale signature": {func(w *world) Inbound { in := w.good(); w.clk.Advance(window + 2*skew); return in }, "SIGNATURE_INVALID", "SESSION_INVALID"},
		"a key the list does not hold": {func(w *world) Inbound {
			w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
			return w.good()
		}, "CREDENTIAL_REVOKED", "SESSION_INVALID"},
		"an INVALID list": {func(w *world) Inbound { w.write("not a list"); return w.good() }, "CREDENTIAL_REVOKED", "SESSION_INVALID"},
		"a revoked delegation": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return w.good()
		}, "DELEGATION_INVALID", "SESSION_INVALID"},
		"an expired delegation": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["expires_at"] = "2026-06-01T12:00:00Z" })
			return w.good()
		}, "DELEGATION_INVALID", "SESSION_INVALID"},
		"a capability outside the delegation": {func(w *world) Inbound { return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, scope) },
			"DELEGATION_INVALID", "OUT_OF_SCOPE"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			in := tc.mk(w)
			if _, r := w.propose(in); r == nil {
				t.Fatal("answered")
			}
			if len(w.j.security) != 1 {
				t.Fatalf("%d security events; want one", len(w.j.security))
			}
			e := w.j.security[0]
			if e.Kind != tc.kind || e.Code != tc.code || e.TenantID != tTenant || e.CorrelationID != "corr_SYNTH01" || e.PrincipalKind+":"+e.PrincipalID != "end_user:usr_SYNTH01" ||
				e.AgentID != "agt_SYNTH01" || e.SignatureSHA256 != sigHashOf(t, in) {
				t.Fatalf("event %+v; want kind %s code %s", e, tc.kind, tc.code)
			}
			if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a refused request reached the receipt, the gate or Trust")
			}
		})
	}
	for name, mk := range map[string]func(w *world) Inbound{
		"no signature header": func(w *world) Inbound { in := w.good(); in.Header.Del(proposalsig.SignatureHeader); return in },
		"two signature headers": func(w *world) Inbound {
			in := w.good()
			in.Header.Add(proposalsig.SignatureHeader, in.Header.Get(proposalsig.SignatureHeader))
			return in
		},
	} {
		w := newWorld(t, true)
		if _, r := w.propose(mk(w)); r == nil || len(w.j.security) != 1 || w.j.security[0].Kind != "SIGNATURE_INVALID" || w.j.security[0].SignatureSHA256 != "" {
			t.Fatalf("%s: refusal %+v, events %+v; want a refusal and one SIGNATURE_INVALID naming no signature (A1510 item 2)", name, r, w.j.security)
		}
	}
	// A Record that cannot take the event makes the answer UNDETERMINED: never a refusal the Record does not hold (EC-E16).
	w := newWorld(t, true)
	w.j.secErr = errors.New("SYNTHETIC: the Record is unavailable")
	if _, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, scope)); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED ||
		r.Status != http.StatusServiceUnavailable {
		t.Fatalf("refusal %+v; want UNDETERMINED 503", r)
	}
}

// A1518, SR B1: a body that fails the contract after its signature verified is the gate's refusal, recorded (INTENT_REJECTED_AT_GATE, SHAPE) before it is
// answered; a status read with a body likewise. If the Record cannot take it the answer is UNDETERMINED.
func TestABodyRefusalAfterAVerifiedSignatureIsRecordedFirst(t *testing.T) {
	w := newWorld(t, true)
	bad := strings.Replace(tBody, `{"queue":"REVIEW"}`, `{"queue":"REVIEW","queue":"OTHER"}`, 1)
	if _, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(bad))); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED {
		t.Fatalf("refusal %+v", r)
	}
	if len(w.a.rejects) != 1 || !slices.Equal(w.a.rejects[0], []understanding.Reason{understanding.ReasonShape}) || w.a.rejCorr[0] != "corr_SYNTH01" {
		t.Fatalf("gate refusals %v %v; want one SHAPE on the request's correlation", w.a.rejects, w.a.rejCorr)
	}
	in := w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_MINE01", []byte(`{}`))
	if _, r := w.g.Status(context.Background(), in, "prp_MINE01", "corr_SYNTH01"); r == nil || len(w.a.rejects) != 2 {
		t.Fatalf("a status read with a body: %+v, %d recorded", r, len(w.a.rejects))
	}
	w = newWorld(t, true)
	w.a.rejErr = errors.New("SYNTHETIC: the Record is unavailable")
	if _, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(bad))); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED {
		t.Fatalf("refusal %+v; want UNDETERMINED", r)
	}
}

// SR's oracle finding on noema#1588, D15 (no probing): a capability outside the delegation and a body outside the contract give the same status, the same
// class and the same envelope; the internal codes stay in the Record and the log.
func TestAnOutOfScopeCapabilityReadsExactlyAsABodyRefusal(t *testing.T) {
	w := newWorld(t, true)
	_, scope := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1))))
	_, shape := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(strings.Replace(tBody, "IT-7", "", 1))))
	if scope == nil || shape == nil || scope.Status != shape.Status || scope.Class != shape.Class {
		t.Fatalf("out of scope %+v, a body refusal %+v: they differ", scope, shape)
	}
	a, _ := json.Marshal(Envelope(scope, "corr_SYNTH01"))
	b, _ := json.Marshal(Envelope(shape, "corr_SYNTH01"))
	if string(a) != string(b) {
		t.Fatalf("envelopes %s and %s differ", a, b)
	}
	if len(w.j.security) == 0 || w.j.security[0].Code != "OUT_OF_SCOPE" {
		t.Fatalf("recorded %+v; want the code OUT_OF_SCOPE kept internally", w.j.security)
	}
}

// A1518: a signature that was refused is answered with its recorded refusal and never evaluated again, even after the list would admit it; nothing more is recorded.
func TestARefusedSignatureIsNeverEvaluatedAgain(t *testing.T) {
	w := newWorld(t, true)
	w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
	in := w.good()
	_, r1 := w.propose(in)
	if r1 == nil || len(w.j.security) != 1 {
		t.Fatalf("first: %+v, %d events", r1, len(w.j.security))
	}
	w.list(nil) // the key is listed again
	if _, r := w.propose(in); r == nil || *r != *r1 || len(w.j.got) != 0 || len(w.j.security) != 1 {
		t.Fatalf("the replay read %+v (first %+v), %d received, %d events; want the recorded refusal and nothing new", r, r1, len(w.j.got), len(w.j.security))
	}
}

// A1490 (h) and D8, SR B2: a status handle expires. It lives as long as the delegation it was received under (the key list's expires_at, configuration): read
// under any other delegation of the same agent and principal it is refused exactly as an unknown handle, and the attempt is recorded (case 31).
func TestAStatusHandleExpiresWithItsDelegation(t *testing.T) {
	w := newWorld(t, true)
	w.j.found[tTenant+"|usr_SYNTH01|agt_SYNTH01|prp_MINE01"] = Receipt{ProposalID: "prp_MINE01", CorrelationID: "corr_MINE01", EventID: "evt_MINE01", DelegationRef: "dlg_SYNTH01"}
	read := func(id string) *Refusal {
		_, r := w.g.Status(context.Background(), w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/"+id, nil), id, "corr_SYNTH01")
		return r
	}
	if r := read("prp_MINE01"); r != nil {
		t.Fatalf("own handle under its delegation: %+v", r)
	}
	w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH03" }) // the first delegation expired out of the list; a new one for the same key
	w.agent.DelegationRef = "dlg_SYNTH03"
	expired, unknown := read("prp_MINE01"), read("prp_UNKNOWN")
	if expired == nil || unknown == nil || *expired != *unknown || expired.Class != contracts.ErrorsV5AgentReasonClassNOTAVAILABLE {
		t.Fatalf("an expired handle %+v, an unknown one %+v; want the same NOT_AVAILABLE", expired, unknown)
	}
	if len(w.j.security) != 2 || w.j.security[0].Kind != "CROSS_SCOPE_ATTEMPT" || w.r.states != 1 {
		t.Fatalf("events %+v, states read %d", w.j.security, w.r.states)
	}
	// A repeat of the proposal under the new delegation does not reach the old handle either, and nothing is admitted.
	w.j.receipt = &Receipt{ProposalID: "prp_MINE01", CorrelationID: "corr_MINE01", EventID: "evt_MINE01", Deduplicated: true, DelegationRef: "dlg_SYNTH01"}
	if _, r := w.propose(w.good()); r == nil || *r != *unknown || w.a.calls != 0 || w.r.runs != 0 {
		t.Fatalf("a repeat under another delegation: %+v; want the unknown handle's refusal and nothing admitted", r)
	}
}

// A1679, SR B3: a receipt that committed and then failed (no admission recorded) is resumed by a retry of the same request: admitted once, from the recorded
// receipt, under the per-key hold, and answered as the original proposal. A key another request holds is PROPOSAL_IN_FLIGHT and nothing is received.
func TestAStuckReceiptIsResumedByARetryUnderTheHold(t *testing.T) {
	w := newWorld(t, true)
	w.a.err = errors.New("SYNTHETIC: the process stopped after the receipt")
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED {
		t.Fatalf("first: %+v", r)
	}
	original := w.j.got[0]
	w.a.err = nil
	w.j.progress = &Progress{} // the Record holds the receipt and nothing after it
	got, r := w.g.Propose(context.Background(), w.good(), "corr_SYNTH02")
	if r != nil || !got.Deduplicated || string(got.ProposalId) != string(original.Payload.ProposalId) || string(got.CorrelationId) != original.CorrelationID {
		t.Fatalf("the retry: %+v %+v; want the original proposal resumed", got, r)
	}
	if w.a.calls != 2 || w.r.runs != 1 || w.a.ref.CorrelationID != original.CorrelationID || w.a.ref.RawRef != "evt_SYNTH01" {
		t.Fatalf("admit %d (%+v), run %d; want the resumed admission on the original's receipt and one run", w.a.calls, w.a.ref, w.r.runs)
	}
	key := tTenant + "|usr_SYNTH01|agt_SYNTH01|0b1c2d3e-4f50-4617-8899-aabbccddeeff"
	if len(w.j.holds) != 2 || w.j.holds[0] != key || w.j.holds[1] != key {
		t.Fatalf("holds %v; want the key held for both", w.j.holds)
	}
	w.j.held = map[string]bool{key: true}
	n := len(w.j.got)
	if _, r := w.propose(w.good()); r == nil || r.Code != "PROPOSAL_IN_FLIGHT" || len(w.j.got) != n {
		t.Fatalf("a held key: %+v; want PROPOSAL_IN_FLIGHT and nothing received", r)
	}
}

// A1679: a repeat of an admitted proposal whose run never started (the state still RECEIVED) starts it with the recorded intent; a repeat of a proposal the gate
// refused answers the recorded refusal, and neither is admitted again.
func TestARepeatResumesAnUnstartedRunAndAnswersARecordedRefusal(t *testing.T) {
	w := newWorld(t, true)
	w.j.receipt = &Receipt{ProposalID: "prp_ORIG01", CorrelationID: "corr_ORIG01", EventID: "evt_ORIG01", Deduplicated: true, DelegationRef: "dlg_SYNTH01"}
	w.j.progress = &Progress{IntentRef: "int_ORIG01@1"}
	w.r.view = View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED}
	if _, r := w.propose(w.good()); r != nil || w.r.runs != 1 || w.a.calls != 0 || w.r.last.IntentRef != "int_ORIG01@1" {
		t.Fatalf("refusal %+v, runs %d (%q), admit %d; want one run of the recorded intent", r, w.r.runs, w.r.last.IntentRef, w.a.calls)
	}
	w = newWorld(t, true)
	w.j.receipt = &Receipt{ProposalID: "prp_ORIG01", CorrelationID: "corr_ORIG01", EventID: "evt_ORIG01", Deduplicated: true, DelegationRef: "dlg_SYNTH01"}
	w.j.progress = &Progress{Rejected: []string{"SLOT_INVALID"}}
	if _, r := w.propose(w.good()); r == nil || r.Code != "INTENT_INVALID" || w.r.runs != 0 || w.r.states != 0 || w.a.calls != 0 {
		t.Fatalf("refusal %+v; want the recorded gate refusal, nothing run or admitted", r)
	}
}
