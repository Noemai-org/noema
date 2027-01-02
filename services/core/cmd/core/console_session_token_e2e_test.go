package main

// UI-08 approvals, the console's session token (A2305, A2320 item 3 of the Founder's wave of 27 Dec 2026; REQ-TRU-009, REQ-SEC-001, INV-12, INV-25, INV-21): the SYNTHETIC bench's identity provider signs, at the
// approver's fresh step-up, both the approver's approval token and the session token the core's edge needs. This is the end-to-end proof with nothing of the check faked: the console's real sign-in client, the
// real SYNTHETIC provider (console/oidc/idptest), the console's real core client, a real TLS connection to the core's real confirmations route behind the core's real edge (edge.Load with the real session
// verifier configured with the provider's session key and the core's audience), and the real verifier of trust/approval. Only the stores behind the route are the route tests' own SYNTHETIC ones.
// This provider is the synthetic bench's. It is not production trust: a production deployment's identity provider and keys stay separate and nothing here is shipped. The core is unchanged.

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/approval"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

const cstOtherTenant = "ten_bb"

// cstRequests finds the request for the one tenant that owns it, as the store does: another tenant's session finds nothing.
type cstRequests struct{ *confRequests }

func (r cstRequests) Lookup(ctx context.Context, tenant, id string) (confirm.StoredRequest, bool, error) {
	if tenant != confTenant {
		return confirm.StoredRequest{}, false, nil
	}
	return r.confRequests.Lookup(ctx, tenant, id)
}

type cstWorld struct {
	clk *clock.Manual
	p   *idptest.Provider
	rq  *confRequests
	rc  *confAnswers
	oc  *oidc.Client
	cc  *coreclient.Client
	srv *httptest.Server
	hb  *http.Client
}

func newCstWorld(t *testing.T) *cstWorld {
	t.Helper()
	clk := clock.NewManual(apiEpoch)
	p := idptest.New(idptest.Options{Alg: "ES256", Tenant: confTenant, Lifetime: 4 * time.Minute, Now: clk.Now})
	t.Cleanup(p.Close)
	p.AddPerson("one", idptest.Person{Subject: aeApprover, Groups: []string{"noema-approvers"}, Tenant: confTenant, AuthAgo: 20 * time.Minute, AMR: []string{"pwd", "hwk"}})
	der, err := x509.MarshalPKIXPublicKey(p.SessionPublic())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	key, lim := filepath.Join(dir, "session.pub"), filepath.Join(dir, "limits.json")
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lim, []byte(`{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","clock_skew_s":60}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := envMap{edge.EnvKeyFile: key, edge.EnvKid: p.SessionKid, edge.EnvAudience: p.CoreAudience(), edge.EnvTenants: confTenant + "," + cstOtherTenant, edge.EnvLimitsFile: lim, edge.EnvMaxBody: "1024"}
	rq := aeRequests(t)
	rc := &confAnswers{}
	v, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{p.ApproverKid: p.ApproverPublic()}, Issuer: p.Issuer(), MaxLifetime: 5 * time.Minute, Skew: 30 * time.Second, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	ev := &ApprovalEvidence{Policy: confirm.EvidencePolicy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}}, Verify: v.Verify}
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: cstRequests{rq}, Answers: rc, Clock: clk, Timeout: time.Second, Evidence: ev}
	h, err := edge.Load(env.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	cc, err := coreclient.New(coreclient.Config{BaseURL: srv.URL, Roots: pool, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	oc, err := oidc.New(oidc.Config{Issuer: p.Issuer(), ClientID: p.ClientID, ClientSecret: p.ClientSecret, RedirectURI: "https://console.example.invalid/cb", AuthorizeURL: p.AuthorizeURL(), TokenURL: p.TokenURL(),
		Alg: "ES256", GroupsClaim: "groups", TenantID: confTenant, Keys: p.KeysJSON(), MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, PendingTTL: 4 * time.Minute, MaxPending: 8, Timeout: 5 * time.Second, HTTP: p.HTTPClient(), Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	hb := p.HTTPClient()
	hb.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cstWorld{clk: clk, p: p, rq: rq, rc: rc, oc: oc, cc: cc, srv: srv, hb: hb}
}

// signIn plays the approver's whole step-up: begin, the provider's page, pick the SYNTHETIC person, callback.
func (w *cstWorld) signIn(t *testing.T) oidc.Completed {
	t.Helper()
	bind, err := confirm.BindingHash(w.rq.req.Binding)
	if err != nil {
		t.Fatal(err)
	}
	act, err := operatoraction.New(operatoraction.ApprovalAnswer, confTenant, "ota_AAAAAAAAAAAAAAAAAAAAAA", operatoraction.ApprovalAnswerParams(confRequestID, "ACCEPT", aePacket))
	if err != nil {
		t.Fatal(err)
	}
	id, authURL, err := w.oc.BeginApproval(act.Hash(), oidc.ApprovalBinding{PacketHash: aePacket, BindingHash: bind, DecisionID: aeDecision})
	if err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("the provider answered %d", resp.StatusCode)
	}
	ticket := b.String()[i+len("/authorize/pick?ticket="):]
	ticket = ticket[:strings.Index(ticket, "&")]
	resp, err = w.hb.Get(w.p.Server.URL + "/authorize/pick?ticket=" + ticket + "&person=one")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("no redirect: %d %v", resp.StatusCode, err)
	}
	done, err := w.oc.CompleteAction(t.Context(), id, loc.Query().Get("state"), loc.Query().Get("code"))
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	return done
}

func TestTheConsolesStepUpSessionAndApprovalTokensAreRecordedByTheRealRouteForAcceptAndDecline(t *testing.T) { // A2305, REQ-TRU-009, INV-12
	for _, resp := range []string{"ACCEPT", "DECLINE"} {
		w := newCstWorld(t)
		done := w.signIn(t)
		if done.Session == "" || done.Approval == "" || done.Session == done.Approval || done.Session == done.Token {
			t.Fatalf("%s: the step-up gave %d, %d, %d bytes of ID, approval and session tokens", resp, len(done.Token), len(done.Approval), len(done.Session))
		}
		a, err := w.cc.Answer(t.Context(), done.Session, done.Approval, confRequestID, resp)
		if err != nil || !a.Recorded || len(w.rc.got) != 1 {
			t.Fatalf("%s: %+v %v (stored %d)", resp, a, err, len(w.rc.got))
		}
		got := w.rc.got[0]
		if got.ApproverID != aeApprover || got.TenantID != confTenant || got.ApproverKind != "approver" || got.Response != confirm.Response(resp) {
			t.Errorf("%s: the identity came from the session token: %+v", resp, got)
		}
		if resp == "ACCEPT" && (got.ApprovalJTI == "" || got.Assurance != confirm.AssuranceStepUp) {
			t.Errorf("the accept carries no evidence: %+v", got)
		}
	}
}

func TestASessionTokenTheCoreWillNotAcceptRecordsNothing(t *testing.T) { // A2305, INV-12, INV-21
	forge := func(tok string) string { // the last character of the signature changed
		c := byte('A')
		if tok[len(tok)-1] == 'A' {
			c = 'B'
		}
		return tok[:len(tok)-1] + string(c)
	}
	for name, c := range map[string]struct {
		mut func(w *cstWorld)
		tok func(s string) string
	}{
		"a forged signature": {nil, forge},
		"another audience":   {func(w *cstWorld) { w.p.MutateSession(func(c map[string]any) { c["aud"] = "noema-elsewhere" }) }, nil},
		"the ops role":       {func(w *cstWorld) { w.p.MutateSession(func(c map[string]any) { c["roles"] = []string{"ops"} }) }, nil},
		"another issuer": {func(w *cstWorld) {
			w.p.MutateSession(func(c map[string]any) { c["iss"] = "https://elsewhere.invalid" })
		}, nil},
		"an expired token": {func(w *cstWorld) {
			w.p.MutateSession(func(c map[string]any) {
				c["iat"] = apiEpoch.Add(-10 * time.Minute).Unix()
				c["exp"] = apiEpoch.Add(-5 * time.Minute).Unix()
			})
		}, nil},
		"a tenant not served":   {func(w *cstWorld) { w.p.MutateSession(func(c map[string]any) { c["tenant_id"] = "ten_nobody" }) }, nil},
		"the other tenant":      {func(w *cstWorld) { w.p.MutateSession(func(c map[string]any) { c["tenant_id"] = cstOtherTenant }) }, nil},
		"the console's own aud": {func(w *cstWorld) { w.p.MutateSession(func(c map[string]any) { c["aud"] = w.p.ClientID }) }, nil},
	} {
		w := newCstWorld(t)
		if c.mut != nil {
			c.mut(w)
		}
		done := w.signIn(t)
		if c.tok != nil {
			done.Session = c.tok(done.Session)
		}
		a, err := w.cc.Answer(t.Context(), done.Session, done.Approval, confRequestID, "ACCEPT")
		if err != nil || a.Recorded || a.Code == "" || w.rc.calls != 0 {
			t.Errorf("%s: %+v %v (store calls %d)", name, a, err, w.rc.calls)
		}
	}
}

func TestAnApprovalTokenWithNoSessionTokenIsNotAnAnswer(t *testing.T) { // A2305, INV-12: the approval token is evidence, never an identity
	w := newCstWorld(t)
	done := w.signIn(t)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.srv.URL+confPath, strings.NewReader(confAnswer(confRequestID, "ACCEPT")))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(ApprovalTokenHeader, done.Approval)
	res, err := w.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || w.rc.calls != 0 {
		t.Fatalf("status %d, store calls %d", res.StatusCode, w.rc.calls)
	}
	if _, err := w.cc.Answer(t.Context(), "", done.Approval, confRequestID, "ACCEPT"); err == nil || w.rc.calls != 0 {
		t.Fatalf("the client sent an answer with no session token: %v", err)
	}
}

func TestASessionTokenWithNoApprovalTokenRecordsADeclineButNeverAnAccept(t *testing.T) { // A1810, TRU-15
	w := newCstWorld(t)
	done := w.signIn(t)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.srv.URL+confPath, strings.NewReader(confAnswer(confRequestID, "ACCEPT")))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+done.Session)
	res, err := w.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden || w.rc.calls != 0 {
		t.Fatalf("status %d, store calls %d", res.StatusCode, w.rc.calls)
	}
}
