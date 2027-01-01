package web_test

// UI-08 slice 4 (REQ-TRU-009, REQ-SEC-001, REQ-SEC-004; INV-12, INV-25, AGENT-21; A1901 item 4, A1905, A2022): an approver answers a request that is waiting, with their own fresh sign-in bound to the exact
// packet they were shown, and the answer goes once to the core's confirmation route. The console writes nothing itself and takes no identity from the request. The core is a recording fake here; the
// real route is the core's own and is tested there. SYNTHETIC.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/derive"
	"github.com/Noemai-org/noema/services/core/console/web"
)

type recordingCore struct {
	mu    sync.Mutex
	calls []struct{ session, token, request, response string }
	ans   coreclient.Answer
	err   error
}

func (c *recordingCore) Answer(_ context.Context, sess, tok, req, resp string) (coreclient.Answer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, struct{ session, token, request, response string }{sess, tok, req, resp})
	return c.ans, c.err
}

func answerRig(t *testing.T, rows []derive.ApprovalFacts, core *recordingCore) *rig {
	t.Helper()
	f := &fakeAC{approvals: rows}
	var cc actions.Core // a nil *recordingCore is not a nil Core
	if core != nil {
		cc = core
	}
	return newRigWith(t, rigOpts{actions: true, ops: newOps(), reads: newReads(), core: cc, mutate: func(c *web.Config) { c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = f, f, packetLabels, 100 }})
}

const (
	declineAA1 = `{"kind":"approval.answer","request_id":"cfr_aa1","response":"DECLINE"}`
	acceptAA1  = `{"kind":"approval.answer","request_id":"cfr_aa1","response":"ACCEPT"}`
)

func TestAnApproverAnswersAWaitingRequestWithAFreshLoginAndTheCoreIsAskedOnceWithTheirOwnToken(t *testing.T) {
	core := &recordingCore{ans: coreclient.Answer{Recorded: true}}
	row := approvalRow(t, "cfr_aa1", nil)
	r := answerRig(t, []derive.ApprovalFacts{row}, core)
	b := r.browser()
	b.signIn("approver-person")
	a, cb := b.act(declineAA1, "approver-person")
	if !a.Fresh || cb.StatusCode != 303 || !strings.Contains(cb.Header.Get("Location"), "kind=approval.answer") {
		t.Fatalf("fresh %v, callback %d %q", a.Fresh, cb.StatusCode, cb.Header.Get("Location"))
	}
	if len(core.calls) != 0 {
		t.Fatal("the core was asked before the confirmation")
	}
	out := resultOf(t, b.post("/console/v1/actions/confirm", ""))
	if out.Kind != "approval.answer" || out.Result != "APPLIED" || out.Refused != nil {
		t.Fatalf("%+v", out)
	}
	if len(core.calls) != 1 || core.calls[0].request != "cfr_aa1" || core.calls[0].response != "DECLINE" || strings.Count(core.calls[0].token, ".") != 2 {
		t.Fatalf("the core was asked %+v", core.calls)
	}
	// A2305: what the core is sent is the provider's approver token for the packet that was shown (the hash of the stored text, the request's binding hash and its decision), never the ID token
	c := tokenClaims(t, core.calls[0].token)
	if c["aud"] != "approver" || c["packet_hash"] != row.PacketHash || c["binding_hash"] != row.BindingHash || c["decision_id"] != "dec_9F1" || c["sub"] != "usr_appone" {
		t.Fatalf("the approval token's claims: %v", c)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(core.calls) != 1 {
		t.Errorf("a second confirmation: %d, %d calls", res.StatusCode, len(core.calls))
	}
	if strings.Contains(r.logs.String(), core.calls[0].token) || strings.Contains(b.sessionJSON().Body, core.calls[0].token) {
		t.Error("the token is in a log or in the page")
	}
}

// A request that is not waiting (answered, expired, another tenant's, one that does not exist) gets one refusal in plain words and no sign-in is asked.
func TestARequestThatIsNotWaitingIsRefusedBeforeAnySignInIsAsked(t *testing.T) {
	core := &recordingCore{ans: coreclient.Answer{Recorded: true}}
	answered := approvalRow(t, "cfr_aa1", func(a *derive.ApprovalFacts) { a.Response = "ACCEPT" })
	expired := approvalRow(t, "cfr_aa2", func(a *derive.ApprovalFacts) { a.Expired = true })
	r := answerRig(t, []derive.ApprovalFacts{answered, expired}, core)
	b := r.browser()
	b.signIn("approver-person")
	var texts []string
	for _, body := range []string{acceptAA1, `{"kind":"approval.answer","request_id":"cfr_aa2","response":"ACCEPT"}`, `{"kind":"approval.answer","request_id":"cfr_zz9","response":"ACCEPT"}`} {
		res, a := b.start(body)
		if res.StatusCode != 200 || a.Result != "REFUSED" || a.Refused == nil || a.RedirectTo != nil {
			t.Fatalf("%s: %d %s", body, res.StatusCode, res.Body)
		}
		texts = append(texts, a.Refused.Code)
	}
	if texts[0] != "NOT_WAITING" || texts[1] != "REQUEST_EXPIRED" || texts[2] != "NOT_WAITING" {
		t.Errorf("the codes: %v", texts)
	}
	if len(core.calls) != 0 {
		t.Error("the core was asked")
	}
}

func TestOnlyAnApproverStartsAnAnswerAndTheBodyIsClosed(t *testing.T) {
	core := &recordingCore{ans: coreclient.Answer{Recorded: true}}
	r := answerRig(t, []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil)}, core)
	for _, person := range []string{"ops-person", "audit-person"} {
		b := r.browser()
		b.signIn(person)
		if res := b.post("/console/v1/actions", declineAA1); res.StatusCode != 404 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
	}
	b := r.browser()
	b.signIn("approver-person")
	for name, body := range map[string]string{
		"a tenant":                               `{"kind":"approval.answer","request_id":"cfr_aa1","response":"ACCEPT","tenant_id":"ten_other1"}`,
		"an approver":                            `{"kind":"approval.answer","request_id":"cfr_aa1","response":"ACCEPT","approver":"usr_x"}`,
		"no request":                             `{"kind":"approval.answer","response":"ACCEPT"}`,
		"no answer":                              `{"kind":"approval.answer","request_id":"cfr_aa1"}`,
		"a lower answer":                         `{"kind":"approval.answer","request_id":"cfr_aa1","response":"accept"}`,
		"a bad request":                          `{"kind":"approval.answer","request_id":"../x","response":"ACCEPT"}`,
		"a mode member":                          `{"kind":"approval.answer","request_id":"cfr_aa1","response":"ACCEPT","mode":"GOVERNED"}`,
		"a handoff":                              `{"kind":"approval.answer","request_id":"cfr_aa1","response":"ACCEPT","handoff_ref":"hof_w1"}`,
		"a mode for ops":                         `{"kind":"mode.change","capability_id":"tst.cap.example_write","mode":"OFF"}`,
		"an answer to a request on another kind": `{"kind":"brake.engage","request_id":"cfr_aa1"}`,
	} {
		if res := b.post("/console/v1/actions", body); res.StatusCode != 404 {
			t.Errorf("%s: %d %s", name, res.StatusCode, res.Body)
		}
	}
	if len(core.calls) != 0 {
		t.Error("the core was asked")
	}
}

// INV-12: the sign-in of another person never answers for this approver, and nothing is sent.
func TestAnotherPersonsSignInDoesNotAnswerForTheApprover(t *testing.T) {
	core := &recordingCore{ans: coreclient.Answer{Recorded: true}}
	r := answerRig(t, []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil)}, core)
	b := r.browser()
	b.signIn("approver-person")
	_, cb := b.act(declineAA1, "ops-person")
	failed(t, cb)
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(core.calls) != 0 {
		t.Errorf("%d, %d calls", res.StatusCode, len(core.calls))
	}
}

func TestTheCoresAnswerIsToldInPlainWordsAndASilentCoreIsNeverCalledDone(t *testing.T) {
	for name, c := range map[string]struct {
		ans  coreclient.Answer
		err  error
		code string
	}{
		"expired":             {coreclient.Answer{Code: "REQUEST_EXPIRED"}, nil, "REQUEST_EXPIRED"},
		"answered before":     {coreclient.Answer{Code: "ANSWERED_BEFORE"}, nil, "ANSWERED_BEFORE"},
		"not eligible":        {coreclient.Answer{Code: "NOT_ELIGIBLE"}, nil, "NOT_ELIGIBLE"},
		"no evidence":         {coreclient.Answer{Code: "EVIDENCE_REQUIRED"}, nil, "EVIDENCE_REQUIRED"},
		"a code nobody knows": {coreclient.Answer{Code: "SOMETHING"}, nil, "NOT_PERMITTED"},
	} {
		core := &recordingCore{ans: c.ans, err: c.err}
		r := answerRig(t, []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil)}, core)
		b := r.browser()
		b.signIn("approver-person")
		b.act(acceptAA1, "approver-person")
		out := resultOf(t, b.post("/console/v1/actions/confirm", ""))
		if out.Result != "REFUSED" || out.Refused == nil || string(out.Refused.Code) != c.code || out.Refused.Text == "" || strings.ContainsAny(string(out.Refused.Text), "_") {
			t.Errorf("%s: %+v", name, out)
		}
	}
	core := &recordingCore{err: errors.New("timeout")}
	r := answerRig(t, []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil)}, core)
	b := r.browser()
	b.signIn("approver-person")
	b.act(acceptAA1, "approver-person")
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 503 || strings.Contains(res.Body, "timeout") || !strings.Contains(res.Body, "may have been") {
		t.Errorf("a silent core: %d %s", res.StatusCode, res.Body)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(core.calls) != 1 {
		t.Errorf("never sent again: %d, %d calls", res.StatusCode, len(core.calls))
	}
}

func TestWithNoCoreSetUpAnAnswerIsRefusedInPlainWords(t *testing.T) {
	r := answerRig(t, []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil)}, nil)
	b := r.browser()
	b.signIn("approver-person")
	res, a := b.start(declineAA1)
	if res.StatusCode != 200 || a.Result != "REFUSED" || a.Refused == nil || a.Refused.Code != "NOT_SET_UP" || a.RedirectTo != nil {
		t.Errorf("%d %s", res.StatusCode, res.Body)
	}
}

func tokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// A2305: the sign-in is told which request the approver token must be bound to. A request with no stored binding hash (or a malformed one) cannot be answered: no sign-in is asked and the core is not.
func TestARequestWithNoStoredBindingHashIsNotAnsweredAndNoSignInIsAsked(t *testing.T) {
	core := &recordingCore{ans: coreclient.Answer{Recorded: true}}
	for name, bad := range map[string]string{"none": "", "not a hash": "sha256:xyz"} {
		r := answerRig(t, []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", func(a *derive.ApprovalFacts) { a.BindingHash = bad })}, core)
		b := r.browser()
		b.signIn("approver-person")
		if res := b.post("/console/v1/actions", acceptAA1); res.StatusCode != 503 || len(core.calls) != 0 {
			t.Errorf("%s: %d %s, %d calls", name, res.StatusCode, res.Body, len(core.calls))
		}
	}
}
