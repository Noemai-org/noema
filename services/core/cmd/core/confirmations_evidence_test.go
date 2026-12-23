package main

// TRU-15 (A1774, A1755; REQ-TRU-009, INV-12, INV-25, AGENT-16; SYNTHETIC): the human approval channel judges an ACCEPT by a separate approval token carried in one request header, never by the
// session alone and never on the agent API. With no policy in the pack every approval is refused. A DECLINE needs no token. Fakes and values are SYNTHETIC and are never shipped.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

const (
	aePacket   = "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	aeDecision = "dec_synth01"
	aeApprover = "prn_apr"
	aeToken    = "synthetic-approval-token"
)

var aePolicy = confirm.EvidencePolicy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"hwk", "otp"}, PossessionAMR: []string{"hwk"}}

// aeRequests is a stored request that carries a packet, a decision and a request time.
func aeRequests(t *testing.T) *confRequests {
	t.Helper()
	rq := confRequest("MAKER_CHECKER")
	rq.req.Binding.PacketHash = aePacket
	rq.decisionID = aeDecision
	rq.requestedAt = apiEpoch.Add(-time.Minute)
	return rq
}

// aeGood is the approval the verifier returns for aeRequests: the binding of the stored request, the session's tenant and approver, and a login after the request and inside the age.
func aeGood(t *testing.T, rq *confRequests) confirm.VerifiedApproval {
	t.Helper()
	h, err := confirm.BindingHash(rq.req.Binding)
	if err != nil {
		t.Fatal(err)
	}
	return confirm.VerifiedApproval{BindingHash: h, TenantID: confTenant, SubjectID: aeApprover, DecisionID: aeDecision, PacketHash: aePacket,
		AuthTime: apiEpoch.Add(-30 * time.Second), AMR: []string{"hwk", "otp"}, JTI: "jti_synth01"}
}

type aeRig struct {
	h    http.Handler
	iss  *edgetest.Issuer
	rq   *confRequests
	rc   *confAnswers
	seen []string
}

func newAeRig(t *testing.T, pol confirm.EvidencePolicy, mutate func(*confirm.VerifiedApproval), verifyErr error) *aeRig {
	t.Helper()
	r := &aeRig{iss: edgetest.NewIssuer(t), rq: aeRequests(t), rc: &confAnswers{}}
	ap := aeGood(t, r.rq)
	if mutate != nil {
		mutate(&ap)
	}
	ev := &ApprovalEvidence{Policy: pol, Verify: func(token string) (confirm.VerifiedApproval, error) {
		r.seen = append(r.seen, token)
		if verifyErr != nil {
			return confirm.VerifiedApproval{}, verifyErr
		}
		return ap, nil
	}}
	r.h = confAPIWith(t, r.iss, clock.NewManual(apiEpoch), r.rq, r.rc, ev)
	return r
}

func (r *aeRig) post(token, response string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, confPath, strings.NewReader(confAnswer(confRequestID, response)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", confToken(r.iss, session.RoleApprover, aeApprover))
	if token != "" {
		req.Header.Set(ApprovalTokenHeader, token)
	}
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	return rec
}

func TestAnAcceptWithAGoodTokenIsRecordedWithItsOnceOnlyIDAndAssurance(t *testing.T) {
	r := newAeRig(t, aePolicy, nil, nil)
	if rec := r.post(aeToken, "ACCEPT"); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(r.rc.got) != 1 || r.rc.got[0].ApprovalJTI != "jti_synth01" || r.rc.got[0].Assurance != confirm.AssuranceStepUp {
		t.Fatalf("answers %+v", r.rc.got)
	}
	if len(r.seen) != 1 || r.seen[0] != aeToken {
		t.Fatalf("the verifier saw %v", r.seen)
	}
}

func TestAnAcceptWithNoTokenIsRefusedAndNeverReachesTheStore(t *testing.T) {
	r := newAeRig(t, aePolicy, nil, nil)
	if rec := r.post("", "ACCEPT"); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if r.rc.calls != 0 {
		t.Fatalf("the store was called %d times", r.rc.calls)
	}
}

func TestATokenTheVerifierRefusesIsRefused(t *testing.T) {
	r := newAeRig(t, aePolicy, nil, errors.New("approval: invalid token"))
	if rec := r.post(aeToken, "ACCEPT"); rec.Code != http.StatusForbidden || r.rc.calls != 0 {
		t.Fatalf("status %d, store calls %d", rec.Code, r.rc.calls)
	}
}

// A1774: with no policy in the pack, every approval is refused, even one whose token is perfect.
func TestWithNoPolicyEveryApprovalIsRefused(t *testing.T) {
	for _, pol := range []confirm.EvidencePolicy{{}, {MaxAge: time.Minute}, {MaxAge: time.Minute, AllowedAMR: []string{"hwk"}}, {AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}}} {
		r := newAeRig(t, pol, nil, nil)
		if rec := r.post(aeToken, "ACCEPT"); rec.Code != http.StatusForbidden || r.rc.calls != 0 {
			t.Fatalf("policy %+v: status %d, store calls %d", pol, rec.Code, r.rc.calls)
		}
	}
}

// The N13 cases and the rest of the evidence check, through the route (REQ-TRU-009).
func TestEveryWrongApprovalIsRefusedAtTheRoute(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*confirm.VerifiedApproval)
	}{
		{"a factor an agent can complete in the open browser (password)", func(a *confirm.VerifiedApproval) { a.AMR = []string{"hwk", "pwd"} }},
		{"no possession factor", func(a *confirm.VerifiedApproval) { a.AMR = []string{"otp"} }},
		{"a login from before the request (an old approval)", func(a *confirm.VerifiedApproval) { a.AuthTime = apiEpoch.Add(-2 * time.Minute) }},
		{"a login older than the pack allows", func(a *confirm.VerifiedApproval) { a.AuthTime = apiEpoch.Add(-10 * time.Minute) }},
		{"a token for another action", func(a *confirm.VerifiedApproval) { a.BindingHash = "sha256:other" }},
		{"a token for another decision", func(a *confirm.VerifiedApproval) { a.DecisionID = "dec_other" }},
		{"a token for another packet", func(a *confirm.VerifiedApproval) { a.PacketHash = "sha256:other" }},
		{"a token of another person", func(a *confirm.VerifiedApproval) { a.SubjectID = "prn_other" }},
		{"a token of another tenant", func(a *confirm.VerifiedApproval) { a.TenantID = "ten_other" }},
		{"no once-only id", func(a *confirm.VerifiedApproval) { a.JTI = "" }},
	}
	for _, c := range cases {
		r := newAeRig(t, aePolicy, c.mutate, nil)
		if rec := r.post(aeToken, "ACCEPT"); rec.Code != http.StatusForbidden || r.rc.calls != 0 {
			t.Errorf("%s: status %d, store calls %d", c.name, rec.Code, r.rc.calls)
		}
	}
}

// A replayed approval: the store's unique once-only id refuses a token that already approved another request (A832).
func TestAReplayedTokenIsRefused(t *testing.T) {
	r := newAeRig(t, aePolicy, nil, nil)
	r.rc.err = ErrApprovalReplayed
	if rec := r.post(aeToken, "ACCEPT"); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

// A DECLINE grants nothing, so it needs no token and the verifier is never asked.
func TestADeclineNeedsNoToken(t *testing.T) {
	r := newAeRig(t, confirm.EvidencePolicy{}, nil, nil)
	if rec := r.post("", "DECLINE"); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(r.seen) != 0 || len(r.rc.got) != 1 || r.rc.got[0].ApprovalJTI != "" {
		t.Fatalf("seen %v, answers %+v", r.seen, r.rc.got)
	}
}

// confSetupNoGate is a route with the settings unset: no gate is composed.
func confSetupNoGate(t *testing.T, requirement string) (http.Handler, *edgetest.Issuer, *confAnswers) {
	t.Helper()
	iss, rc := edgetest.NewIssuer(t), &confAnswers{}
	return confAPIWith(t, iss, clock.NewManual(apiEpoch), confRequest(requirement), rc, nil), iss, rc
}

// A1810: whether a token is required follows the REQUEST (it needs an approver), never whether a gate is composed. An approver approval with no gate composed is refused: unset settings mean no
// approver approval is accepted, not that the check is skipped.
func TestAnApproverApprovalWithNoGateComposedIsRefused(t *testing.T) {
	for _, requirement := range []string{"MAKER_CHECKER", "ROLE:approver"} {
		h, iss, rc := confSetupNoGate(t, requirement)
		rec := confPost(h, confToken(iss, session.RoleApprover, aeApprover), confPath, confAnswer(confRequestID, "ACCEPT"))
		if rec.Code != http.StatusForbidden || rc.calls != 0 {
			t.Errorf("%s: status %d, store calls %d, want 403 and none", requirement, rec.Code, rc.calls)
		}
	}
}

// A DECLINE grants nothing, so it needs no gate either.
func TestAnApproverDeclineWithNoGateComposedIsRecorded(t *testing.T) {
	h, iss, rc := confSetupNoGate(t, "MAKER_CHECKER")
	if rec := confPost(h, confToken(iss, session.RoleApprover, aeApprover), confPath, confAnswer(confRequestID, "DECLINE")); rec.Code != http.StatusAccepted || len(rc.got) != 1 {
		t.Fatalf("status %d, answers %d", rec.Code, len(rc.got))
	}
}

// The end user's confirmation of their own intent keeps its own path with no approver token (A1810): with a gate composed, or not, it is not asked for a token, the verifier is never called,
// and nothing is recorded as an approver's assurance.
func TestTheRequestersOwnConfirmationNeedsNoApproverToken(t *testing.T) {
	h, iss, rc := confSetupNoGate(t, "SELF")
	if rec := confPost(h, confToken(iss, session.RoleEndUser, confRequester), confPath, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusAccepted || len(rc.got) != 1 || rc.got[0].ApprovalJTI != "" || rc.got[0].Assurance != "" {
		t.Fatalf("no gate: status %d, answers %+v", rec.Code, rc.got)
	}
	r := &aeRig{iss: edgetest.NewIssuer(t), rq: confRequest("SELF"), rc: &confAnswers{}}
	r.rq.decisionID, r.rq.requestedAt = aeDecision, apiEpoch.Add(-time.Minute)
	r.h = confAPIWith(t, r.iss, clock.NewManual(apiEpoch), r.rq, r.rc, &ApprovalEvidence{Policy: aePolicy, Verify: func(string) (confirm.VerifiedApproval, error) {
		t.Error("the verifier was asked about a requester's own confirmation")
		return confirm.VerifiedApproval{}, errors.New("must not be called")
	}})
	req := httptest.NewRequest(http.MethodPost, confPath, strings.NewReader(confAnswer(confRequestID, "ACCEPT")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", confToken(r.iss, session.RoleEndUser, confRequester))
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || len(r.rc.got) != 1 || r.rc.got[0].ApprovalJTI != "" || r.rc.got[0].Assurance != "" {
		t.Fatalf("with a gate: status %d, answers %+v", rec.Code, r.rc.got)
	}
}

// The token travels on the human approval channel only: no other file of the core reads the header (A1774).
func TestOnlyTheConfirmationRouteReadsTheApprovalHeader(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "confirmations_route.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "ApprovalTokenHeader") {
			t.Errorf("%s reads the approval header", f)
		}
	}
}
