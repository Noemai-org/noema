package main

// TRU-RELEASE-2b (A2029, A2022, A1787; REQ-SEC-001, REQ-TRU-017 (b) and (d); INV-12, INV-16, INV-17): the enterprise identity provider's adapter is composed from NOEMA_IDP_* (all given or none, no default), is the
// session Authenticator of the edge, and is the real standing source of the approval route. With none of it a real tenant has no real source (as before); some of it stops the core. The provider is the bench
// provider, a real HTTP server on a loopback port. All keys and tokens are SYNTHETIC.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

type idpSusp map[string]bool

func (s idpSusp) Suspended(_ context.Context, tenantID, principalID string) (bool, error) {
	return s[tenantID+"/"+principalID], nil
}

// idpEnvOf writes the files and returns the environment of a provider p for the tenant confTenant. maxAge is the bound on reusing an answer.
func idpEnvOf(t *testing.T, p *idptest.Provider, maxAge string) envMap {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return envMap{
		EnvIdpIssuer: p.Issuer, EnvIdpAudience: p.Audience, EnvIdpAlg: p.Alg, EnvIdpTenants: confTenant, EnvIdpKeysFile: write("keys.json", string(p.Keys())), EnvIdpDirectoryURL: p.DirectoryURL(),
		EnvIdpCredentialFile: write("cred", "synthetic-service-credential-not-a-secret\n"), EnvIdpTenantClaim: "tenant_id", EnvIdpGroupsClaim: "groups",
		EnvIdpGroupRolesFile: write("roles.json", `{"grp-approvers":"approver"}`), EnvIdpAnswerTimeout: "2s", EnvIdpMaxAnswerAge: maxAge,
		edge.EnvLimitsFile: write("limits.json", `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","clock_skew_s":60}`), edge.EnvMaxBody: "1024",
		EnvProfile: "test", // A2239: the test provider's identity is SYNTHETIC and stands only in the test and bench profiles
	}
}

func TestNoIdentityProviderSettingsComposeNothingAndSomeStopTheCore(t *testing.T) {
	if a, err := buildIDP(osEnv(envMap{}), nil); a != nil || err != nil {
		t.Fatalf("none: %v %v", a, err)
	}
	p := idptest.New(t, "ES256")
	full := idpEnvOf(t, p, "0s")
	if a, err := buildIDP(osEnv(full), clock.NewManual(epochIDP)); a == nil || err != nil { // the complete configuration builds, so every refusal below is the one it names
		t.Fatalf("the complete configuration: %v %v", a, err)
	}
	for _, name := range idpEnv { // each one missing: the core does not start
		part := envMap{}
		for k, v := range full {
			if k != name {
				part[k] = v
			}
		}
		if a, err := buildIDP(osEnv(part), clock.NewManual(epochIDP)); a != nil || err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v %v", name, a, err)
		}
	}
	for _, name := range []string{EnvIdpMaxAnswerAge, EnvIdpAnswerTimeout} { // the bound on reusing an answer has no default: not a duration is not zero
		bad := envMap{}
		for k, v := range full {
			bad[k] = v
		}
		bad[name] = "soon"
		if a, err := buildIDP(osEnv(bad), clock.NewManual(epochIDP)); a != nil || err == nil {
			t.Errorf("%s=soon: %v %v", name, a, err)
		}
	}
	both := envMap{edge.EnvKid: "k"}
	for k, v := range full {
		both[k] = v
	}
	if a, err := buildIDP(osEnv(both), clock.NewManual(epochIDP)); a != nil || err == nil {
		t.Errorf("beside the synthetic verifier's settings: %v %v", a, err)
	}
	for name, edit := range map[string]func(envMap){
		"a credential file that is empty": func(e envMap) { _ = os.WriteFile(e[EnvIdpCredentialFile], nil, 0o600) },
		"keys that are not a key set":     func(e envMap) { _ = os.WriteFile(e[EnvIdpKeysFile], []byte(`{}`), 0o600) },
		"roles that are not a map":        func(e envMap) { _ = os.WriteFile(e[EnvIdpGroupRolesFile], []byte(`[1]`), 0o600) },
		"a role that is not one":          func(e envMap) { _ = os.WriteFile(e[EnvIdpGroupRolesFile], []byte(`{"g":"root"}`), 0o600) },
		"a directory in the clear":        func(e envMap) { e[EnvIdpDirectoryURL] = "http://idp.synthetic.invalid/dir" },
		"an algorithm that is not one":    func(e envMap) { e[EnvIdpAlg] = "HS256" },
	} {
		e := idpEnvOf(t, p, "0s")
		edit(e)
		if a, err := buildIDP(osEnv(e), clock.NewManual(epochIDP)); a != nil || err == nil {
			t.Errorf("%s: %v %v", name, a, err)
		}
	}
}

// The standing source exists only when the provider is configured: with none a real tenant has no real source (the start check refuses ASSISTED and GOVERNED for it).
func TestTheRealStandingSourceExistsOnlyWithAProvider(t *testing.T) {
	if src, err := realStandingSource(osEnv(envMap{}), nil); src != nil || err != nil {
		t.Fatalf("no provider: %v %v", src, err)
	}
	p := idptest.New(t, "ES256")
	if src, err := realStandingSource(osEnv(idpEnvOf(t, p, "0s")), idpSusp{}); src == nil || err != nil {
		t.Fatalf("a provider: %v %v", src, err)
	}
}

// The adapter is the edge's Authenticator: a token of the provider is judged by it (a forged one is 401), the synthetic IdP's verifier is not consulted, and a synthetic token is refused.
func TestTheProviderIsTheSessionAuthenticatorOfTheEdge(t *testing.T) {
	p := idptest.New(t, "ES256")
	clk := clock.NewManual(epochIDP)
	h, err := buildAPI(Components{}, osEnv(idpEnvOf(t, p, "0s")), clk, ids.New(clk, nil))
	if err != nil || h == nil {
		t.Fatal(h, err)
	}
	tok := func(s string) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/nothing", nil)
		req.Header.Set("Authorization", "Bearer "+s)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	good := p.Mint(idptest.Token{Subject: "prn_apr", Tenant: confTenant, Groups: []string{"grp-approvers"}, IssuedAt: epochIDP, ExpiresAt: epochIDP.Add(5 * time.Minute)})
	forged := p.Forge(idptest.Token{Subject: "prn_apr", Tenant: confTenant, Groups: []string{"grp-approvers"}, IssuedAt: epochIDP, ExpiresAt: epochIDP.Add(5 * time.Minute)})
	if g, f := tok(good), tok(forged); g == http.StatusUnauthorized || f != http.StatusUnauthorized {
		t.Errorf("a token of the provider %d, a forged one %d: want the first past authentication and the second 401", g, f)
	}
}

var epochIDP = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

func idpRig(t *testing.T, p *idptest.Provider, maxAge string) *stRig {
	t.Helper()
	src, err := realStandingSource(osEnv(idpEnvOf(t, p, maxAge)), idpSusp{})
	if err != nil || src == nil {
		t.Fatal(src, err)
	}
	return newStRigSource(t, "MAKER_CHECKER", src)
}

// The approval route with the adapter-backed source: an approver active at the provider is accepted; one that is inactive or unknown is refused; a provider that cannot answer is 503 and records nothing.
func TestTheApprovalRouteAsksTheProviderAndFailsClosed(t *testing.T) {
	p := idptest.New(t, "ES256")
	p.SetActive(confTenant, "prn_apr", true)
	r := idpRig(t, p, "0s")
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("an active approver: %d %s", code, body)
	}
	for name, setup := range map[string]func(*idptest.Provider){
		"inactive at the provider": func(p *idptest.Provider) { p.SetActive(confTenant, "prn_apr", false) },
		"unknown to the provider":  func(p *idptest.Provider) {},
		"active in another tenant": func(p *idptest.Provider) { p.SetActive("ten_other", "prn_apr", true) },
	} {
		p := idptest.New(t, "ES256")
		setup(p)
		r := idpRig(t, p, "0s")
		code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT")
		if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" || r.rc.calls != 0 || len(r.continued) != 0 {
			t.Errorf("%s: %d %s (store calls %d, continued %d)", name, code, body, r.rc.calls, len(r.continued))
		}
	}
	for name, f := range map[string]idptest.Fault{"a server fault": idptest.FaultStatus500, "junk": idptest.FaultJunk, "a lie about who": idptest.FaultWrongSubject} {
		p := idptest.New(t, "ES256")
		p.SetActive(confTenant, "prn_apr", true)
		p.SetFault(f)
		r := idpRig(t, p, "0s")
		code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT")
		if e, _ := errBodyOf(t, body); code != http.StatusServiceUnavailable || e != "DEPENDENCY_UNAVAILABLE" || r.rc.calls != 0 || len(r.continued) != 0 {
			t.Errorf("%s: %d %s (store calls %d, continued %d)", name, code, body, r.rc.calls, len(r.continued))
		}
	}
}

// Replay: an approver who left the enterprise after the first ACCEPT cannot replay it into a new continuation.
func TestAnApproverWhoLeftCannotReplayAnEarlierAccept(t *testing.T) {
	p := idptest.New(t, "ES256")
	p.SetActive(confTenant, "prn_apr", true)
	r := idpRig(t, p, "0s")
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	n := len(r.continued)
	p.SetActive(confTenant, "prn_apr", false)
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code == http.StatusAccepted || len(r.continued) != n {
		t.Errorf("a replay by an approver who left: %d %s, continuations %d to %d", code, body, n, len(r.continued))
	}
}

var _ confirm.StandingSource = (*stFake)(nil)
