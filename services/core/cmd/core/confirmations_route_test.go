package main

// TRU-12 (A341): POST /v1/confirmations/{confirmation_request_id} (PERD 39.2; REQ-TRU-009, INV-12, INV-25, EC-U04). Body {request_id, response: ACCEPT|DECLINE}. The approver's identity and
// role come from the verified session only. The STORE owns CONFIRMATION_RECEIVED: the route calls the store's one Answer method, which records the answer and appends the event in one
// transaction; the route appends nothing itself. FIRST ANSWER WINS: a second answer is 409, the identical first answer again returns the stored result. Fakes are SYNTHETIC.
// Safer readings (listed in the PR): a refused reply (not eligible, wrong request, expired) is not recorded; a customer session may answer only a SELF request; a second answer is
// IDEMPOTENCY_CONFLICT.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

const (
	confTenant    = "ten_aa"
	confRequestID = "cfr_01ARZ3NDEKTSV4RRFFQ69G5FAV"
	confRequester = "prn_req"
)

type confRequests struct {
	kind      string // the requester's actor kind the stored intent says (AGENT, or none for a person's intent)
	kindErr   error
	kindCalls int
	kindAt    string // tenant/request the kind was read for
	req       confirm.Request
	expires   time.Time // the store's expiry at full precision; zero means req.ExpiresAt seconds
	expired   bool      // the store's own verdict (A607, A612)
	found     bool
	err       error
	calls     int
	tenant    string
	id        string
	// TRU-15: what the store also reads with the request: when it was made and the decision of its approval packet.
	requestedAt time.Time
	decisionID  string
}

func (f *confRequests) Lookup(_ context.Context, tenant, id string) (confirm.StoredRequest, bool, error) {
	f.calls++
	f.tenant, f.id = tenant, id
	at := f.expires
	if at.IsZero() {
		at = time.Unix(f.req.ExpiresAt, 0).UTC()
	}
	return confirm.StoredRequest{Request: f.req, ExpiresAt: at, Expired: f.expired, RequestedAt: f.requestedAt, DecisionID: f.decisionID}, f.found, f.err
}

func (f *confRequests) RequesterKind(_ context.Context, tenant, id string) (string, error) {
	f.kindCalls++
	f.kindAt = tenant + "/" + id
	return f.kind, f.kindErr
}

// confAnswers is a SYNTHETIC store with the first-answer-wins rule: one answer per request; the same approver with the same response again returns the stored event ID.
type confAnswers struct {
	err   error
	got   []ConfirmationAnswerInput
	first *ConfirmationAnswerInput
	event string
	calls int
	noDL  bool
}

func (f *confAnswers) Answer(ctx context.Context, a ConfirmationAnswerInput) (string, error) {
	f.calls++
	if _, ok := ctx.Deadline(); !ok {
		f.noDL = true
	}
	if f.err != nil {
		return "", f.err
	}
	if f.first != nil {
		if f.first.ApproverID == a.ApproverID && f.first.Response == a.Response {
			return f.event, nil
		}
		return "", ErrConfirmationAnswered
	}
	f.first, f.event = &a, "cfe_01ARZ3NDEKTSV4RRFFQ69G5FAV"
	f.got = append(f.got, a)
	return f.event, nil
}

func confRequest(requirement string) *confRequests {
	return &confRequests{found: true, req: confirm.Request{ID: confRequestID, Requirement: requirement, RequesterID: confRequester, ExpiresAt: apiEpoch.Unix() + 120,
		Binding: confirm.BindingInput{PrincipalID: confRequester, IntentHash: "sha256:a", CapabilityID: "cap.x", TargetRef: "tgt_1", ParamsHash: "sha256:b", EvidenceSetHash: "sha256:c", PlanHash: "sha256:d", PolicyVersion: "pol_1"}}}
}

func confAPI(t *testing.T, iss *edgetest.Issuer, clk *clock.Manual, rq ConfirmationRequests, rc ConfirmationAnswers) http.Handler {
	t.Helper()
	return confAPIWith(t, iss, clk, rq, rc, confGate(rq))
}

// confSubjects remembers the subject of each SYNTHETIC session token, so confPost can send the approval token that the default gate accepts for that approver.
var confSubjects sync.Map

// confGate is the SYNTHETIC gate the route tests run under (A1810: an approver's ACCEPT needs a gate). Its verifier accepts the token "sub:<approver>" that confPost sends and returns the
// approval that is right for the stored request, so the tests of eligibility, first-answer-wins, expiry and logging keep judging what they always judged. Nothing here is shipped.
func confGate(rq ConfirmationRequests) *ApprovalEvidence {
	f, ok := rq.(*confRequests)
	if !ok {
		return nil
	}
	if f.req.Binding.PacketHash == "" {
		f.req.Binding.PacketHash = "sha256:" + strings.Repeat("e", 64)
	}
	if f.decisionID == "" {
		f.decisionID = "dec_synth01"
	}
	if f.requestedAt.IsZero() {
		f.requestedAt = apiEpoch.Add(-time.Minute)
	}
	return &ApprovalEvidence{Policy: confirm.EvidencePolicy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}}, Verify: func(token string) (confirm.VerifiedApproval, error) {
		sub, found := strings.CutPrefix(token, "sub:")
		if !found {
			return confirm.VerifiedApproval{}, errors.New("synthetic: not a test token")
		}
		h, err := confirm.BindingHash(f.req.Binding)
		if err != nil {
			return confirm.VerifiedApproval{}, err
		}
		return confirm.VerifiedApproval{BindingHash: h, TenantID: confTenant, SubjectID: sub, DecisionID: f.decisionID, PacketHash: f.req.Binding.PacketHash, AuthTime: apiEpoch.Add(-30 * time.Second), AMR: []string{"hwk"}, JTI: "jti_" + sub}, nil
	}}
}

// confAPIWith is confAPI with the approval-evidence gate of TRU-15 (nil: no gate).
func confAPIWith(t *testing.T, iss *edgetest.Issuer, clk *clock.Manual, rq ConfirmationRequests, rc ConfirmationAnswers, ev *ApprovalEvidence) http.Handler {
	t.Helper()
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: rq, Answers: rc, Clock: clk, Timeout: time.Second, Decode: nil, Evidence: ev}
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	return h
}

func confToken(iss *edgetest.Issuer, role session.Role, sub string) string {
	c := edgetest.Good(apiEpoch, role)
	c.Aud, c.Tenant, c.Sub = apiAud, confTenant, sub
	tok := "Bearer " + iss.Token(apiKid, c)
	confSubjects.Store(tok, sub)
	return tok
}

func confPost(h http.Handler, authz, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if authz != "" {
		req.Header.Set("Authorization", authz)
		if sub, ok := confSubjects.Load(authz); ok {
			req.Header.Set(ApprovalTokenHeader, "sub:"+sub.(string))
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func confAnswer(id, response string) string {
	return `{"request_id":"` + id + `","response":"` + response + `"}`
}

func confSetup(t *testing.T, requirement string) (http.Handler, *edgetest.Issuer, *clock.Manual, *confRequests, *confAnswers) {
	t.Helper()
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	rq, rc := confRequest(requirement), &confAnswers{}
	return confAPI(t, iss, clk, rq, rc), iss, clk, rq, rc
}

const confPath = "/v1/confirmations/" + confRequestID

// An approver's ACCEPT is handed to the store once (the store records it and appends CONFIRMATION_RECEIVED), with the session's tenant, principal and role, never read from the body (INV-12); the answer is 202 and never a grant.
func TestAnAcceptIsRecordedAsTheSessionsApprover(t *testing.T) {
	h, iss, clk, rq, rc := confSetup(t, "MAKER_CHECKER")
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(rc.got) != 1 || rc.calls != 1 {
		t.Fatalf("answers %d (calls %d), want 1", len(rc.got), rc.calls)
	}
	g := rc.got[0]
	if g.TenantID != confTenant || g.ApproverID != "prn_apr" || g.RequestID != confRequestID || g.Response != confirm.Accept || g.At != clk.Now().Unix() || len(g.Roles) != 1 || g.Roles[0] != "approver" {
		t.Errorf("answer %+v", g)
	}
	if rc.noDL {
		t.Error("the store was called without a context deadline")
	}
	if rq.tenant != confTenant || rq.id != confRequestID {
		t.Errorf("lookup asked %q %q", rq.tenant, rq.id)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get(session.CorrelationHeader) == "" {
		t.Errorf("headers %v", rec.Header())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["state"] == nil || strings.Contains(rec.Body.String(), "grant") {
		t.Errorf("body %s", rec.Body.String())
	}
}

// DECLINE is recorded as DECLINE.
func TestADeclineIsRecorded(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "DECLINE"))
	if rec.Code != http.StatusAccepted || len(rc.got) != 1 || rc.got[0].Response != confirm.Decline {
		t.Errorf("%d %s %+v", rec.Code, rec.Body.String(), rc.got)
	}
}

// A body that names an identity is refused by the edge and nothing is looked up or recorded; a body field the contract does not have is INPUT_INVALID (INV-12).
func TestBodyIdentityAndUnknownFieldsAreRefused(t *testing.T) {
	h, iss, _, rq, rc := confSetup(t, "MAKER_CHECKER")
	auth := confToken(iss, session.RoleApprover, "prn_apr")
	for name, body := range map[string]string{
		"principal_id":  `{"request_id":"` + confRequestID + `","response":"ACCEPT","principal_id":"prn_req"}`,
		"roles":         `{"request_id":"` + confRequestID + `","response":"ACCEPT","roles":["approver"]}`,
		"approver":      `{"request_id":"` + confRequestID + `","response":"ACCEPT","approver_principal_id":"prn_x"}`,
		"unknown":       `{"request_id":"` + confRequestID + `","response":"ACCEPT","note":"x"}`,
		"bad response":  confAnswer(confRequestID, "MAYBE"),
		"lower case":    confAnswer(confRequestID, "accept"),
		"no response":   `{"request_id":"` + confRequestID + `"}`,
		"no request id": `{"response":"ACCEPT"}`,
		"bad id":        confAnswer("cfr_!!", "ACCEPT"),
		"not an object": `["ACCEPT"]`,
		"trailing":      confAnswer(confRequestID, "ACCEPT") + `{}`,
		"empty":         ``,
	} {
		rec := confPost(h, auth, confPath, body)
		code, _ := errBody(t, rec)
		if rec.Code != http.StatusBadRequest || code != "INPUT_INVALID" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rq.calls != 0 || len(rc.got) != 0 {
		t.Errorf("a refused body reached the store (%d) or the Record (%d)", rq.calls, len(rc.got))
	}
}

// A forged role: the role is the session's. A customer session may answer only a SELF request; an ops or audit session never reaches the handler.
func TestAForgedApproverRoleIsRefused(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	rec := confPost(h, confToken(iss, session.RoleEndUser, "prn_other"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusForbidden || code != "APPROVER_NOT_ELIGIBLE" {
		t.Errorf("customer on maker-checker: %d %s", rec.Code, rec.Body.String())
	}
	h2, iss2, _, _, rc2 := confSetup(t, "ROLE:approver")
	rec = confPost(h2, confToken(iss2, session.RoleEndUser, "prn_other"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusForbidden || code != "APPROVER_NOT_ELIGIBLE" {
		t.Errorf("customer on ROLE:approver: %d %s", rec.Code, rec.Body.String())
	}
	for _, role := range []session.Role{session.RoleOps, session.RoleAudit} {
		if rec := confPost(h, confToken(iss, role, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", role, rec.Code)
		}
	}
	if rec := confPost(h, "", confPath, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusUnauthorized {
		t.Errorf("no session: %d", rec.Code)
	}
	if len(rc.got)+len(rc2.got) != 0 {
		t.Error("a refused reply was recorded")
	}
}

// Eligibility is trust/confirm's: self-approval under MAKER_CHECKER is refused (EC-U04); SELF is the requester only; ROLE:x needs the session's role. Only an eligible reply is recorded.
func TestEligibilityMatrix(t *testing.T) {
	type row struct {
		requirement string
		role        session.Role
		sub         string
		want        int
	}
	for _, c := range []row{
		{"MAKER_CHECKER", session.RoleApprover, confRequester, http.StatusForbidden},
		{"MAKER_CHECKER", session.RoleApprover, "prn_apr", http.StatusAccepted},
		{"SELF", session.RoleApprover, "prn_apr", http.StatusForbidden},
		{"SELF", session.RoleApprover, confRequester, http.StatusAccepted},
		{"SELF", session.RoleEndUser, confRequester, http.StatusAccepted},
		{"SELF", session.RoleEndUser, "prn_other", http.StatusForbidden},
		{"ROLE:approver", session.RoleApprover, "prn_apr", http.StatusAccepted},
		{"ROLE:treasurer", session.RoleApprover, "prn_apr", http.StatusForbidden},
		{"", session.RoleApprover, "prn_apr", http.StatusForbidden},
	} {
		h, iss, _, _, rc := confSetup(t, c.requirement)
		rec := confPost(h, confToken(iss, c.role, c.sub), confPath, confAnswer(confRequestID, "ACCEPT"))
		recorded := len(rc.got) == 1
		if rec.Code != c.want || recorded != (c.want == http.StatusAccepted) {
			t.Errorf("%+v: %d %s recorded=%v", c, rec.Code, rec.Body.String(), recorded)
		}
		if c.want == http.StatusForbidden {
			if code, _ := errBody(t, rec); code != "APPROVER_NOT_ELIGIBLE" {
				t.Errorf("%+v: code %s", c, code)
			}
		}
	}
}

// The Record comes first: when the append fails nothing else is answered but a 503 with no detail, and a retry is not hidden.
func TestAFailedAppendEndsTheRequest(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	rc := &confAnswers{err: errors.New("pgx: connection refused to postgres://record_rw:secret@db")}
	h := confAPI(t, iss, clk, confRequest("MAKER_CHECKER"), rc)
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	code, corr := errBody(t, rec)
	if rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || corr != rec.Header().Get(session.CorrelationHeader) || strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "state") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("an error answer must not be cached")
	}
}

// FIRST ANSWER WINS (A341). The identical first answer by the same approver again returns the stored result (202, idempotent) and stores nothing new.
func TestAReplayedAcceptReturnsTheStoredResult(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	auth := confToken(iss, session.RoleApprover, "prn_apr")
	var first string
	for i := 0; i < 2; i++ {
		rec := confPost(h, auth, confPath, confAnswer(confRequestID, "ACCEPT"))
		if rec.Code != http.StatusAccepted {
			t.Fatalf("call %d: %d", i, rec.Code)
		}
		if i == 0 {
			first = rec.Body.String()
		} else if rec.Body.String() != first {
			t.Errorf("replay body %s, first %s", rec.Body.String(), first)
		}
	}
	if len(rc.got) != 1 || rc.calls != 2 {
		t.Errorf("stored %d, calls %d", len(rc.got), rc.calls)
	}
}

// FIRST ANSWER WINS: a second answer to the same request is 409 IDEMPOTENCY_CONFLICT, from another approver, or from the same approver with the other response; the first stands.
func TestASecondAnswerIs409(t *testing.T) {
	for name, second := range map[string]struct{ sub, resp string }{
		"another approver, same response":  {"prn_apr2", "ACCEPT"},
		"another approver, other response": {"prn_apr2", "DECLINE"},
		"same approver, other response":    {"prn_apr", "DECLINE"},
	} {
		h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
		if rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusAccepted {
			t.Fatalf("%s: first %d", name, rec.Code)
		}
		rec := confPost(h, confToken(iss, session.RoleApprover, second.sub), confPath, confAnswer(confRequestID, second.resp))
		if code, _ := errBody(t, rec); rec.Code != http.StatusConflict || code != "IDEMPOTENCY_CONFLICT" || strings.Contains(rec.Body.String(), "state\":\"received") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		if len(rc.got) != 1 || rc.first.ApproverID != "prn_apr" || rc.first.Response != confirm.Accept {
			t.Errorf("%s: the first answer did not stand: %+v", name, rc.first)
		}
	}
}

// An ineligible second answerer is refused as ineligible (403) before the store is asked; the store is only asked about eligible replies.
func TestAnIneligibleReplyNeverReachesTheStore(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	rec := confPost(h, confToken(iss, session.RoleApprover, confRequester), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusForbidden || code != "APPROVER_NOT_ELIGIBLE" || rc.calls != 0 {
		t.Errorf("%d %s calls %d", rec.Code, rec.Body.String(), rc.calls)
	}
}

// The route appends no event itself: it has no Record port, only the store's Answer. A store that cannot answer without a deadline gets one, and a missing bound is 503.
func TestTheStoreIsCalledWithABoundedContext(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	rc := &confAnswers{}
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = confTenant
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(confirmationRouteConfig{Standing: inForce{}, Requests: confRequest("MAKER_CHECKER"), Answers: rc, Clock: clk})})
	if err != nil {
		t.Fatal(err)
	}
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || rc.calls != 0 {
		t.Errorf("no timeout configured: %d %s calls %d", rec.Code, rec.Body.String(), rc.calls)
	}
}

// The wrong request: a body that names another request than the path, or a request of this tenant that is not there, is refused and nothing is recorded. A body naming another
// request is APPROVER_NOT_ELIGIBLE (confirm.WrongRequest); an absent request is the one not-found shape.
func TestTheWrongRequestIsRefused(t *testing.T) {
	h, iss, _, rq, rc := confSetup(t, "MAKER_CHECKER")
	auth := confToken(iss, session.RoleApprover, "prn_apr")
	rec := confPost(h, auth, confPath, confAnswer("cfr_01ARZ3NDEKTSV4RRFFQ69G5FAW", "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusForbidden || code != "APPROVER_NOT_ELIGIBLE" {
		t.Errorf("mismatch: %d %s", rec.Code, rec.Body.String())
	}
	rq.found = false
	rec = confPost(h, auth, confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusNotFound || code != "NOT_FOUND_OR_NOT_AUTHORIZED" {
		t.Errorf("absent: %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{"/v1/confirmations/cfr_!!", "/v1/confirmations/inv_01ARZ3NDEKTSV4RRFFQ69G5FAV", "/v1/confirmations/cfr_" + strings.Repeat("A", 40)} {
		if rec := confPost(h, auth, p, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if len(rc.got) != 0 || rq.calls != 1 {
		t.Errorf("recorded %d, lookups %d (a malformed path must not reach the store)", len(rc.got), rq.calls)
	}
}

// A607, A612: the request's expiry is the DATABASE's verdict (confirm.StoredRequest.Expired: expires_at at or before the database's now, so a request exactly at its expiry is expired). A request
// the store reports expired is refused 409 CONFIRMATION_EXPIRED and the reply is not recorded, whatever the application's clock says.
func TestARequestTheStoreReportsExpiredIsRefusedWhateverTheApplicationClockSays(t *testing.T) {
	h, iss, _, rq, rc := confSetup(t, "MAKER_CHECKER")
	rq.expired = true // the application clock is at the start: the request is far from expiry by it
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusConflict || code != "CONFIRMATION_EXPIRED" || len(rc.got) != 0 || rc.calls != 0 {
		t.Errorf("%d %s, recorded %d, store calls %d", rec.Code, rec.Body.String(), len(rc.got), rc.calls)
	}
}

// A607: the route never rounds the application clock up against the database's expiry. The request expires at 120.9 s by the database; at 120.5 s the application clock is before it, and the
// reply is not refused (the old rule rounded the reply time up to 121 s and refused it). Only the database says a request has expired.
func TestTheRouteDoesNotRoundTheApplicationClockUpAgainstTheStoresExpiry(t *testing.T) {
	h, iss, clk, rq, rc := confSetup(t, "MAKER_CHECKER")
	rq.expires = apiEpoch.Add(120*time.Second + 900*time.Millisecond)
	rq.req.ExpiresAt = apiEpoch.Unix() + 120 // the whole-second form of the same expiry
	clk.Advance(120*1e9 + 5e8)
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if rec.Code != http.StatusAccepted || len(rc.got) != 1 {
		t.Errorf("%d %s, recorded %d", rec.Code, rec.Body.String(), len(rc.got))
	}
}

// A607 (A368 (iv)): a request that is not expired when it is read but is by the time the answer is stored is refused by the store; the route answers 409 CONFIRMATION_EXPIRED, not 503.
func TestAnAnswerTheStoreRefusesAsExpiredIsA409(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	rc.err = ErrConfirmationExpired
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusConflict || code != "CONFIRMATION_EXPIRED" {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// A store that fails or is missing is 503, never a default.
func TestAFailingOrMissingStoreIs503(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	auth := confToken(iss, session.RoleApprover, "prn_apr")
	rq := confRequest("MAKER_CHECKER")
	rq.err = errors.New("pgx: down")
	rc := &confAnswers{}
	for name, h := range map[string]http.Handler{
		"lookup fails": confAPI(t, iss, clk, rq, rc),
		"no requests":  confAPI(t, iss, clk, nil, rc),
		"no answers":   confAPI(t, iss, clk, confRequest("MAKER_CHECKER"), nil),
	} {
		rec := confPost(h, auth, confPath, confAnswer(confRequestID, "ACCEPT"))
		if code, _ := errBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || strings.Contains(rec.Body.String(), "pgx") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if len(rc.got) != 0 {
		t.Error("recorded after a failed lookup")
	}
}

// The decoder is a seam for confirmation-answer.v1: a decoder that refuses is INPUT_INVALID and nothing is looked up.
func TestTheDecoderSeamIsHonoured(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	rq, rc := confRequest("MAKER_CHECKER"), &confAnswers{}
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: rq, Answers: rc, Clock: clk, Timeout: time.Second,
		Decode: func([]byte) (ConfirmationAnswer, error) { return ConfirmationAnswer{}, errors.New("contract says no") }}
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil {
		t.Fatal(err)
	}
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusBadRequest || code != "INPUT_INVALID" || rq.calls != 0 || len(rc.got) != 0 {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// The stand-in decoder itself (the edge guard already refuses a second document, so this is the decoder's own check): one document, exactly the two members.
func TestTheStandInDecoderIsStrict(t *testing.T) {
	good := confAnswer(confRequestID, "ACCEPT")
	if a, err := decodeConfirmationAnswer([]byte(good)); err != nil || a.RequestID != confRequestID || a.Response != confirm.Accept {
		t.Fatalf("good: %+v %v", a, err)
	}
	for name, body := range map[string]string{"trailing": good + `{}`, "trailing text": good + ` x`, "unknown": `{"request_id":"` + confRequestID + `","response":"ACCEPT","x":1}`, "null": `{"request_id":null,"response":null}`} {
		if _, err := decodeConfirmationAnswer([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// The default decoder is confirmation-answer.v1's generated type (INV-12): a request ID outside the contract's form is refused even when the members are right.
func TestTheDefaultDecoderIsTheContractsType(t *testing.T) {
	for name, body := range map[string]string{"short id": confAnswer("cfr_", "ACCEPT"), "wrong prefix": confAnswer("inv_01ARZ3NDEKTSV4RRFFQ69G5FAV", "ACCEPT"), "enum": confAnswer(confRequestID, "APPROVE")} {
		if _, err := decodeConfirmationAnswer([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// A refused answer leaves one log line of fixed text per outcome, with the outcome, tenant, request ID and the session's principal only (REQ-TRU-009, INV-12; SR item). Never the body,
// the answer or a role. A body-named request ID, which the path does not carry, is never logged.
func TestARefusedAnswerLeavesOneFixedLogLine(t *testing.T) {
	const other = "cfr_01ARZ3NDEKTSV4RRFFQ69G5FAW"
	type row struct {
		name, requirement string
		role              session.Role
		sub, body         string
		advance           time.Duration
		dbExpired         bool
		preAnswer         bool
		code              int
		msg, outcome      string
	}
	for _, c := range []row{
		{name: "self-approval", requirement: "MAKER_CHECKER", role: session.RoleApprover, sub: confRequester, body: confAnswer(confRequestID, "ACCEPT"), code: 403, msg: "confirmation answer refused: not eligible", outcome: "not_eligible"},
		{name: "customer on ROLE:approver", requirement: "ROLE:approver", role: session.RoleEndUser, sub: "prn_other", body: confAnswer(confRequestID, "ACCEPT"), code: 403, msg: "confirmation answer refused: not eligible", outcome: "not_eligible"},
		{name: "not yours", requirement: "SELF", role: session.RoleEndUser, sub: "prn_other", body: confAnswer(confRequestID, "ACCEPT"), code: 403, msg: "confirmation answer refused: not eligible", outcome: "not_eligible"},
		{name: "wrong request", requirement: "MAKER_CHECKER", role: session.RoleApprover, sub: "prn_apr", body: confAnswer(other, "ACCEPT"), code: 403, msg: "confirmation answer refused: wrong request", outcome: "wrong_request"},
		{name: "expired", requirement: "MAKER_CHECKER", role: session.RoleApprover, sub: "prn_apr", body: confAnswer(confRequestID, "ACCEPT"), dbExpired: true, code: 409, msg: "confirmation answer refused: expired", outcome: "expired"},
		{name: "second answer", requirement: "MAKER_CHECKER", role: session.RoleApprover, sub: "prn_apr2", body: confAnswer(confRequestID, "DECLINE"), preAnswer: true, code: 409, msg: "confirmation answer refused: already answered", outcome: "already_answered"},
	} {
		var buf bytes.Buffer
		iss := edgetest.NewIssuer(t)
		clk := clock.NewManual(apiEpoch)
		rq, rc := confRequest(c.requirement), &confAnswers{}
		rq.expired = c.dbExpired
		e := sessionEnv(t, iss)
		e[edge.EnvTenants] = confTenant
		cfg := confirmationRouteConfig{Standing: inForce{}, Requests: rq, Answers: rc, Clock: clk, Timeout: time.Second, Evidence: confGate(rq), Logger: slog.New(slog.NewJSONHandler(&buf, nil))}
		h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
		if err != nil {
			t.Fatal(err)
		}
		if c.preAnswer {
			if rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusAccepted {
				t.Fatalf("%s: first %d", c.name, rec.Code)
			}
			if buf.Len() != 0 {
				t.Errorf("%s: an accepted answer logged: %s", c.name, buf.String())
			}
		}
		clk.Advance(c.advance)
		if rec := confPost(h, confToken(iss, c.role, c.sub), confPath, c.body); rec.Code != c.code {
			t.Fatalf("%s: %d %s", c.name, rec.Code, rec.Body.String())
		}
		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		if len(lines) != 1 || lines[0] == "" {
			t.Errorf("%s: want one log line, got %q", c.name, buf.String())
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &m); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if m["msg"] != c.msg || m["outcome"] != c.outcome || m["tenant"] != confTenant || m["request_id"] != confRequestID || m["principal_id"] != c.sub {
			t.Errorf("%s: %s", c.name, lines[0])
		}
		for _, banned := range []string{"ACCEPT", "DECLINE", "response", "roles", "role", "FAW", "customer", "approver"} {
			if strings.Contains(strings.ReplaceAll(lines[0], "ROLE:approver", ""), banned) {
				t.Errorf("%s: the log line carries %q: %s", c.name, banned, lines[0])
			}
		}
	}
}

// A request the session may not see or that is not found logs nothing here, and a nil logger is fine.
func TestAnAcceptedAnswerAndANilLoggerLogNothing(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	if rec := confPost(h, confToken(iss, session.RoleApprover, confRequester), confPath, confAnswer(confRequestID, "ACCEPT")); rec.Code != http.StatusForbidden || len(rc.got) != 0 {
		t.Errorf("nil logger: %d", rec.Code)
	}
}

// A550: the store of confirmation requests is the route's request finder (the request-by-id read), checked at compile time.
var _ ConfirmationRequests = trustpg2.Requests{}

// BEN-39 P6b item 10 (A1678, A1496, A1490; REQ-TRU-009, INV-12, INV-25): the route resolves an answer with confirm.ResolveFor and the requester's actor kind the stored intent says.
// An agent's request under SELF or any ROLE requirement is APPROVER_NOT_ELIGIBLE whoever answers, and nothing is recorded; MAKER_CHECKER goes to the approver channel as before. A
// person's request (no kind) is answered exactly as before (TestEligibilityMatrix).
func TestAnAgentsSelfOrRoleRequestIsRefusedAtTheRoute(t *testing.T) {
	for _, c := range []struct {
		requirement string
		role        session.Role
		sub         string
		want        int
	}{
		{"SELF", session.RoleEndUser, confRequester, http.StatusForbidden},
		{"SELF", session.RoleApprover, confRequester, http.StatusForbidden},
		{"ROLE:" + string(session.RoleEndUser), session.RoleEndUser, "prn_other", http.StatusForbidden},
		{"ROLE:approver", session.RoleApprover, "prn_apr", http.StatusForbidden},
		{"MAKER_CHECKER", session.RoleApprover, "prn_apr", http.StatusAccepted},
		{"MAKER_CHECKER", session.RoleApprover, confRequester, http.StatusForbidden},
	} {
		for _, response := range []string{"ACCEPT", "DECLINE"} {
			h, iss, _, rq, rc := confSetup(t, c.requirement)
			rq.kind = confirm.ActorKindAgent
			rec := confPost(h, confToken(iss, c.role, c.sub), confPath, confAnswer(confRequestID, response))
			if rec.Code != c.want || (len(rc.got) == 1) != (c.want == http.StatusAccepted) {
				t.Errorf("%+v %s: %d %s, recorded %d", c, response, rec.Code, rec.Body.String(), len(rc.got))
				continue
			}
			if code, _ := errBody(t, rec); c.want == http.StatusForbidden && code != "APPROVER_NOT_ELIGIBLE" {
				t.Errorf("%+v %s: code %s", c, response, code)
			}
			if rq.kindCalls != 1 || rq.kindAt != confTenant+"/"+confRequestID {
				t.Errorf("%+v %s: the kind was read %d times, for %q", c, response, rq.kindCalls, rq.kindAt)
			}
		}
	}
}

// The kind is the stored intent's: a kind that cannot be read, or a store that cannot read one, answers nothing (fail closed, 503), never as a person's request.
func TestARequesterKindThatCannotBeReadAnswersNothing(t *testing.T) {
	h, iss, _, rq, rc := confSetup(t, "SELF")
	rq.kindErr = errors.New("SYNTHETIC: the intent cannot be read")
	rec := confPost(h, confToken(iss, session.RoleEndUser, confRequester), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || rc.calls != 0 {
		t.Fatalf("%d %s, answered %d", rec.Code, rec.Body.String(), rc.calls)
	}
	iss = edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	rc = &confAnswers{}
	h = confAPI(t, iss, clk, confLookupOnly{confRequest("SELF")}, rc)
	rec = confPost(h, confToken(iss, session.RoleEndUser, confRequester), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || rc.calls != 0 {
		t.Fatalf("a store with no kind: %d %s, answered %d", rec.Code, rec.Body.String(), rc.calls)
	}
}

// confLookupOnly is a request store that cannot say the requester's kind.
type confLookupOnly struct{ r *confRequests }

func (c confLookupOnly) Lookup(ctx context.Context, tenant, id string) (confirm.StoredRequest, bool, error) {
	return c.r.Lookup(ctx, tenant, id)
}
