package oidc_test

// UI-08 approvals (REQ-TRU-009, REQ-SEC-001, INV-12, INV-25; A2305, A2021): the approval token comes from the enterprise's identity provider, not from Trust. The console sends the approver to a FRESH
// step-up sign-in at the provider; the provider is told the packet the approver saw (its hash), the binding hash of the request and the decision, and signs a separate `approver` token that carries
// them; the console takes that token as an opaque string and Trust alone verifies it. The console's own ID token is checked as before (the nonce is the action's hash, the signed login time is
// the only freshness) and is never the credential that is sent on. SYNTHETIC provider.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/oidc"
)

var bound = oidc.ApprovalBinding{
	PacketHash:  "sha256:" + strings.Repeat("a1", 32),
	BindingHash: "sha256:" + strings.Repeat("b2", 32),
	DecisionID:  "dec_01ABC",
}

func (r *rig) beginApproval(t *testing.T, nonce string, b oidc.ApprovalBinding) (string, *url.URL) {
	t.Helper()
	id, raw, err := r.cl.BeginApproval(nonce, b)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id, u
}

func claimsOf(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("not a compact token: %q", token)
	}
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

func TestAnApprovalSignInIsAlwaysFreshAndNamesWhatTheApproverSawToTheProvider(t *testing.T) { // A2305, A1905
	r := newRig(t, "ES256", nil)
	_, u := r.beginApproval(t, actionNonce, bound)
	q := u.Query()
	if q.Get("nonce") != actionNonce || q.Get("prompt") != "login" || q.Get("max_age") != "0" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("the request: %v", q)
	}
	if q.Get("packet_hash") != bound.PacketHash || q.Get("binding_hash") != bound.BindingHash || q.Get("decision_id") != bound.DecisionID {
		t.Fatalf("what the approver saw is not told to the provider: %v", q)
	}
	for name, bad := range map[string]oidc.ApprovalBinding{
		"no packet":                  {BindingHash: bound.BindingHash, DecisionID: bound.DecisionID},
		"no binding":                 {PacketHash: bound.PacketHash, DecisionID: bound.DecisionID},
		"no decision":                {PacketHash: bound.PacketHash, BindingHash: bound.BindingHash},
		"a hash not a one":           {PacketHash: "sha256:xyz", BindingHash: bound.BindingHash, DecisionID: bound.DecisionID},
		"a decision that is not one": {PacketHash: bound.PacketHash, BindingHash: bound.BindingHash, DecisionID: "dec_ \n"},
	} {
		if _, _, err := r.cl.BeginApproval(actionNonce, bad); err == nil {
			t.Errorf("%s: begun", name)
		}
	}
	if _, _, err := r.cl.BeginApproval("n", bound); err == nil {
		t.Error("a nonce that is not an action's hash was accepted")
	}
}

func TestACompletedApprovalSignInGivesTheProvidersApproverTokenBoundToThePacketAndNeverTheIDTokenAsIt(t *testing.T) { // A2305
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.beginApproval(t, actionNonce, bound)
	code, state := r.browse(t, u.String(), "alice")
	got, err := r.cl.CompleteAction(context.Background(), id, state, code)
	if err != nil {
		t.Fatal(err)
	}
	if got.Approval == "" || got.Approval == got.Token || got.Identity.Subject != "usr_alice1" || !got.Identity.AuthTime.Equal(r.clk.Now()) {
		t.Fatalf("%+v", got)
	}
	c := claimsOf(t, got.Approval)
	if c["aud"] != "approver" || c["sub"] != "usr_alice1" || c["tenant_id"] != tenant || c["packet_hash"] != bound.PacketHash || c["binding_hash"] != bound.BindingHash || c["decision_id"] != bound.DecisionID || c["jti"] == "" {
		t.Fatalf("the approver token's claims: %v", c)
	}
	if claimsOf(t, got.Token)["aud"] == "approver" {
		t.Fatal("the console's own ID token was minted for the approver audience")
	}
}

func TestAnApprovalSignInThatGivesNoApproverTokenIsRefusedAndAnOrdinaryActionKeepsNone(t *testing.T) { // A2305
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	r.p.WithholdApprovalToken(true)
	id, u := r.beginApproval(t, actionNonce, bound)
	code, state := r.browse(t, u.String(), "alice")
	if _, err := r.cl.CompleteAction(context.Background(), id, state, code); err == nil {
		t.Fatal("an approval sign-in with no approver token completed")
	}
	r.p.WithholdApprovalToken(false)
	r.p.AlwaysMintApprovalToken(true)
	// an ordinary action carries no binding, so the provider mints no approver token and the console keeps none even if one were sent
	id, u = r.beginAction(t, actionNonce, true)
	code, state = r.browse(t, u.String(), "alice")
	got, err := r.cl.CompleteAction(context.Background(), id, state, code)
	if err != nil || got.Approval != "" {
		t.Fatalf("%+v %v", got, err)
	}
}
