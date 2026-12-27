package actions_test

// UI-08 approvals (REQ-TRU-009, REQ-SEC-001, INV-12, INV-25, INV-21; A2305, A2021, AGENT-07): the approval token comes from the enterprise's identity provider after a fresh step-up sign-in, bound to the
// packet the approver saw, and Trust only verifies it. This is the composed proof, with nothing of the check faked: the console's real sign-in client and action manager, the real SYNTHETIC provider
// (console/oidc/idptest), the console's real core client, and, at the far end of a real TLS connection, the REAL verifier of trust/approval with the provider's public key and the REAL evidence check
// of trust/confirm, in the order the core's confirmation route runs them. What the stand-in route does not do is the route's own session check: the approver it expects is the test's own. The real route behind the real edge, with the session token
// the provider signs at the same step-up, is proved in cmd/core (console_session_token_e2e_test.go). The once-only id of the token is kept in a set here, standing for the unique column the store keeps (A832).
// Every key, token, person and hash is SYNTHETIC.

import (
	"crypto/ecdsa"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/approval"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

const (
	approverOne = "usr_appone"
	approverTwo = "usr_apptwo"
	decisionID  = "dec_01A"
	requestID   = "cfr_01A"
)

type route struct {
	mu          sync.Mutex
	verify      *approval.Verifier
	clk         clock.Clock
	req         confirm.Request
	requestedAt time.Time
	session     string // the approver the edge would have authenticated: the test's own
	used        map[string]bool
	calls, ok   int
	auth, ck    []string
	drop        bool // a core that takes the answer and never says so
}

func (r *route) handler(w http.ResponseWriter, q *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	r.auth, r.ck = append(r.auth, q.Header.Get("Authorization")), append(r.ck, q.Header.Get("Cookie"))
	if r.drop {
		if hj, ok := w.(http.Hijacker); ok {
			c, _, _ := hj.Hijack()
			_ = c.Close()
		}
		return
	}
	refuse := func() {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"APPROVER_NOT_ELIGIBLE","message":"x","retryable":false,"correlation_id":"corr_1"}}`))
	}
	ap, err := r.verify.Verify(q.Header.Get("X-Noema-Approval-Token")) // trust/approval: signature, issuer, audience, time
	if err != nil {
		refuse()
		return
	}
	pol := confirm.EvidencePolicy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}} // SYNTHETIC test policy
	if _, err := confirm.CheckEvidence(pol, r.req, r.requestedAt, confirm.Expected{TenantID: tenant, ApproverID: r.session, DecisionID: decisionID, PacketHash: r.req.Binding.PacketHash}, ap, r.clk.Now()); err != nil {
		refuse()
		return
	}
	if r.used[ap.JTI] { // the unique column of A832
		refuse()
		return
	}
	r.used[ap.JTI] = true
	r.ok++
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte(`{"schema_version":"1.0","state":"received"}`))
}

type stepWorld struct {
	clk *clock.Manual
	p   *idptest.Provider
	rt  *route
	oc  *oidc.Client
	cc  *coreclient.Client
	m   *actions.Manager
	hb  *http.Client
}

func newStepWorld(t *testing.T) *stepWorld {
	t.Helper()
	clk := clock.NewManual(t0)
	p := idptest.New(idptest.Options{Alg: "ES256", Tenant: tenant, Lifetime: 4 * time.Minute, Now: clk.Now})
	t.Cleanup(p.Close)
	for name, sub := range map[string]string{"one": approverOne, "two": approverTwo} {
		p.AddPerson(name, idptest.Person{Subject: sub, Groups: []string{"noema-approvers"}, Tenant: tenant, AuthAgo: 20 * time.Minute, AMR: []string{"pwd", "hwk"}})
	}
	v, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{p.ApproverKid: p.ApproverPublic()}, Issuer: p.Issuer(), MaxLifetime: 5 * time.Minute, Skew: 30 * time.Second, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	bind := confirm.BindingInput{PrincipalID: "usr_requester", IntentHash: packetHash, CapabilityID: "syn.cap.correction", TargetRef: "tgt_1", ParamsHash: packetHash, EvidenceSetHash: packetHash, PlanHash: packetHash, PolicyVersion: "pv_1", PacketHash: packetHash}
	rt := &route{verify: v, clk: clk, requestedAt: t0.Add(-time.Minute), session: approverOne, used: map[string]bool{},
		req: confirm.Request{ID: requestID, Binding: bind, Requirement: "MAKER_CHECKER", RequesterID: "usr_requester"}}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(rt.handler))
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	cc, err := coreclient.New(coreclient.Config{BaseURL: srv.URL, Roots: pool, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	oc, err := oidc.New(oidc.Config{Issuer: p.Issuer(), ClientID: p.ClientID, ClientSecret: p.ClientSecret, RedirectURI: "https://console.example.invalid/cb", AuthorizeURL: p.AuthorizeURL(), TokenURL: p.TokenURL(),
		Alg: "ES256", GroupsClaim: "groups", TenantID: tenant, Keys: p.KeysJSON(), MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, PendingTTL: 4 * time.Minute, MaxPending: 8, Timeout: 5 * time.Second, HTTP: p.HTTPClient(), Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	m, err := actions.New(actions.Config{Clock: clk, SignIn: oc, Ops: &fakeOps{}, Core: cc, TenantID: tenant, Pending: 5 * time.Minute, FreshAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}, MaxPending: 3})
	if err != nil {
		t.Fatal(err)
	}
	hb := p.HTTPClient()
	hb.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &stepWorld{clk: clk, p: p, rt: rt, oc: oc, cc: cc, m: m, hb: hb}
}

// pick plays the browser: it opens the provider's authorisation URL, picks the named SYNTHETIC person and returns the state and the code of the redirect.
func (w *stepWorld) pick(t *testing.T, authURL, person string) (state, code string) {
	t.Helper()
	resp, err := w.hb.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, e := resp.Body.Read(buf)
		b.Write(buf[:n])
		if e != nil {
			break
		}
	}
	resp.Body.Close()
	i := strings.Index(b.String(), "/authorize/pick?ticket=")
	if resp.StatusCode != 200 || i < 0 {
		t.Fatalf("the provider answered %d: %s", resp.StatusCode, b.String())
	}
	ticket := b.String()[i+len("/authorize/pick?ticket="):]
	ticket = ticket[:strings.Index(ticket, "&")]
	resp, err = w.hb.Get(w.p.Server.URL + "/authorize/pick?ticket=" + ticket + "&person=" + url.QueryEscape(person))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("no redirect: %d %v", resp.StatusCode, err)
	}
	return loc.Query().Get("state"), loc.Query().Get("code")
}

// answer runs the whole answer: start, step-up at the provider, callback, confirmation.
func (w *stepWorld) answer(t *testing.T, subject, response string) (actions.Outcome, error) {
	t.Helper()
	bind, err := confirm.BindingHash(w.rt.req.Binding)
	if err != nil {
		t.Fatal(err)
	}
	s, err := w.m.Start(t.Context(), subject, "sess-"+subject, actions.Start{Kind: operatoraction.ApprovalAnswer, RequestID: requestID, Response: response, PacketHash: packetHash, BindingHash: bind, DecisionID: decisionID})
	if err != nil || s.RefusedCode != "" {
		t.Fatalf("start: %+v %v", s, err)
	}
	person := "one"
	if subject == approverTwo {
		person = "two"
	}
	state, code := w.pick(t, s.RedirectTo, person)
	if _, err := w.m.Callback(t.Context(), s.CookieValue, state, code); err != nil {
		t.Fatalf("callback: %v", err)
	}
	return w.m.Confirm(t.Context(), "sess-"+subject)
}

func TestAnApproversStepUpTokenForTheirPacketIsAcceptedByTheRealVerifierAndOnlyTheSessionTokenIsSentAsAnIdentity(t *testing.T) { // A2305
	for _, resp := range []string{"ACCEPT", "DECLINE"} {
		w := newStepWorld(t)
		out, err := w.answer(t, approverOne, resp)
		if err != nil || out.Approval == nil || !out.Approval.Recorded || w.rt.ok != 1 || w.rt.calls != 1 {
			t.Fatalf("%s: %+v %v (route: %d calls, %d accepted)", resp, out, err, w.rt.calls, w.rt.ok)
		}
		if !strings.HasPrefix(w.rt.auth[0], "Bearer ") || strings.Count(w.rt.auth[0], ".") != 2 || w.rt.ck[0] != "" { // the session token the provider signed at the step-up, and no cookie
			t.Errorf("%s: the console sent Authorization %q Cookie %q", resp, w.rt.auth[0], w.rt.ck[0])
		}
	}
}

func TestATokenThatIsNotForThisPacketTenantApproverOrMomentIsRefusedByTheRealVerifier(t *testing.T) { // A2305, INV-12, INV-25
	other := "sha256:" + strings.Repeat("c", 64)
	for name, mut := range map[string]func(w *stepWorld){
		"another packet hash":    func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["packet_hash"] = other }) },
		"another binding hash":   func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["binding_hash"] = other }) },
		"another decision":       func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["decision_id"] = "dec_other" }) },
		"another tenant":         func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["tenant_id"] = "ten_other1" }) },
		"another approver":       func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["sub"] = approverTwo }) },
		"the console's audience": func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["aud"] = w.p.ClientID }) },
		"another issuer": func(w *stepWorld) {
			w.p.MutateApproval(func(c map[string]any) { c["iss"] = "https://elsewhere.invalid" })
		},
		"a login before the asked": func(w *stepWorld) {
			w.p.MutateApproval(func(c map[string]any) { c["auth_time"] = t0.Add(-2 * time.Minute).Unix() })
		},
		"a factor not allowed": func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["amr"] = []string{"pwd", "sms"} }) },
		"no possession factor": func(w *stepWorld) { w.p.MutateApproval(func(c map[string]any) { c["amr"] = []string{"pwd"} }) },
	} {
		w := newStepWorld(t)
		mut(w)
		out, err := w.answer(t, approverOne, "ACCEPT")
		if err != nil || out.Approval == nil || out.Approval.Recorded || out.Approval.Code != "NOT_ELIGIBLE" || w.rt.ok != 0 {
			t.Errorf("%s: %+v %v (accepted %d)", name, out.Approval, err, w.rt.ok)
		}
	}
}

func TestTheConsolesOwnIDTokenIsNotAnApprovalTokenAndIsRefusedByTheRealVerifier(t *testing.T) { // A2305
	w := newStepWorld(t)
	bind, _ := confirm.BindingHash(w.rt.req.Binding)
	act, err := operatoraction.New(operatoraction.ApprovalAnswer, tenant, "ota_AAAAAAAAAAAAAAAAAAAAAA", operatoraction.ApprovalAnswerParams(requestID, "ACCEPT", packetHash))
	if err != nil {
		t.Fatal(err)
	}
	id, raw, err := w.oc.BeginApproval(act.Hash(), oidc.ApprovalBinding{PacketHash: packetHash, BindingHash: bind, DecisionID: decisionID})
	if err != nil {
		t.Fatal(err)
	}
	state, code := w.pick(t, raw, "one")
	done, err := w.oc.CompleteAction(t.Context(), id, state, code)
	if err != nil || done.Token == "" || done.Approval == "" || done.Token == done.Approval {
		t.Fatalf("%+v %v", done, err)
	}
	a, err := w.cc.Answer(t.Context(), done.Session, done.Token, requestID, "ACCEPT")
	if err != nil || a.Recorded || a.Code != "NOT_ELIGIBLE" || w.rt.ok != 0 {
		t.Fatalf("the ID token was taken for an approval: %+v %v", a, err)
	}
	if a, err := w.cc.Answer(t.Context(), done.Session, done.Approval, requestID, "ACCEPT"); err != nil || !a.Recorded {
		t.Fatalf("the approval token of the same sign-in: %+v %v", a, err)
	}
}

func TestAReplayedOnceOnlyIdIsRefusedByTheCoresUniqueColumn(t *testing.T) { // A832, A2305
	w := newStepWorld(t)
	w.p.MutateApproval(func(c map[string]any) { c["jti"] = "jti_fixed" })
	if out, err := w.answer(t, approverOne, "ACCEPT"); err != nil || !out.Approval.Recorded {
		t.Fatalf("the first: %+v %v", out.Approval, err)
	}
	w.clk.Advance(time.Second)
	out, err := w.answer(t, approverOne, "ACCEPT")
	if err != nil || out.Approval == nil || out.Approval.Recorded || out.Approval.Code != "NOT_ELIGIBLE" || w.rt.ok != 1 {
		t.Fatalf("the replay: %+v %v (accepted %d)", out.Approval, err, w.rt.ok)
	}
}

func TestATokenThatExpiredBeforeItWasSentIsRefusedByTheRealVerifier(t *testing.T) { // INV-21
	w := newStepWorld(t)
	bind, _ := confirm.BindingHash(w.rt.req.Binding)
	s, err := w.m.Start(t.Context(), approverOne, "sess", actions.Start{Kind: operatoraction.ApprovalAnswer, RequestID: requestID, Response: "ACCEPT", PacketHash: packetHash, BindingHash: bind, DecisionID: decisionID})
	if err != nil {
		t.Fatal(err)
	}
	state, code := w.pick(t, s.RedirectTo, "one")
	if _, err := w.m.Callback(t.Context(), s.CookieValue, state, code); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(4*time.Minute + 40*time.Second) // past the token's four minutes and the verifier's skew, inside the action's five
	out, err := w.m.Confirm(t.Context(), "sess")
	if err != nil || out.Approval == nil || out.Approval.Recorded || out.Approval.Code != "NOT_ELIGIBLE" || w.rt.ok != 0 {
		t.Fatalf("%+v %v", out.Approval, err)
	}
}

func TestAnAnswerWhoseResponseIsLostIsCouldNotConfirmAndIsNeverSentAgain(t *testing.T) { // AGENT-07, INV-07
	w := newStepWorld(t)
	w.rt.drop = true
	out, err := w.answer(t, approverOne, "ACCEPT")
	if !errors.Is(err, actions.ErrNotConfirmed) || out.Approval != nil {
		t.Fatalf("%+v %v", out.Approval, err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess-"+approverOne); !errors.Is(err, actions.ErrNoAction) || w.rt.calls != 1 {
		t.Errorf("a second confirmation: %v, %d calls", err, w.rt.calls)
	}
}

func TestAnotherPersonsSignInCannotAnswerForThisApprover(t *testing.T) { // INV-12
	w := newStepWorld(t)
	bind, _ := confirm.BindingHash(w.rt.req.Binding)
	s, err := w.m.Start(t.Context(), approverOne, "sess", actions.Start{Kind: operatoraction.ApprovalAnswer, RequestID: requestID, Response: "ACCEPT", PacketHash: packetHash, BindingHash: bind, DecisionID: decisionID})
	if err != nil {
		t.Fatal(err)
	}
	state, code := w.pick(t, s.RedirectTo, "two") // the provider signs in someone else
	if _, err := w.m.Callback(t.Context(), s.CookieValue, state, code); !errors.Is(err, actions.ErrSignIn) || w.rt.calls != 0 {
		t.Fatalf("%v, %d calls", err, w.rt.calls)
	}
}
