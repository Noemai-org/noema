package main

// BEN-39 P6, the Architect's ruling A1679 (the proposals row of the public areas, edge.go; A1499: Mode 2 is off until its settings exist; A1685: the body limit
// and the timeout of the existing intake; A1674, A1677: the E8 spend reads the seeded agent key list; INV-12, AGENT-16). SYNTHETIC values throughout (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
)

const mountTenant = "ten_SYNTH01"

// mountNoChanges takes the Reloader's state changes and keeps none: these tests read no Record.
type mountNoChanges struct{}

func (mountNoChanges) RecordKeyListChange(context.Context, agentkeys.Change) error { return nil }

type mountIdP struct {
	key *ecdsa.PrivateKey
	env envMap
}

// newMountIdP is a SYNTHETIC IdP and the session settings that trust it, serving one tenant with an agent-shaped id.
func newMountIdP(t *testing.T) mountIdP {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	key, lim := filepath.Join(dir, "idp.pub"), filepath.Join(dir, "limits.json")
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lim, []byte(`{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","clock_skew_s":60}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return mountIdP{key: k, env: envMap{edge.EnvKeyFile: key, edge.EnvKid: apiKid, edge.EnvAudience: apiAud, edge.EnvTenants: mountTenant, edge.EnvLimitsFile: lim,
		edge.EnvMaxBody: "1024"}}
}

func (i mountIdP) token(t *testing.T, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	body, _ := json.Marshal(claims)
	signing := enc([]byte(`{"alg":"ES256","typ":"JWT","kid":"`+apiKid+`"}`)) + "." + enc(body)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, i.key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	session.LowS(s).FillBytes(sig[32:])
	return "Bearer " + signing + "." + enc(sig)
}

func (i mountIdP) agent(t *testing.T) string {
	return i.token(t, map[string]any{"sub": "usr_SYNTH01", "aud": apiAud, "iss": session.Issuer, "tenant_id": mountTenant, "roles": []string{"agent"},
		"iat": apiEpoch.Unix(), "exp": apiEpoch.Add(3 * time.Minute).Unix(), "actor_kind": "AGENT", "agent_id": "agt_SYNTH01", "delegation_ref": "dlg_SYNTH01",
		"cnf": map[string]any{"kid": "agk_SYNTH01"}})
}

func (i mountIdP) human(t *testing.T, role session.Role) string {
	return i.token(t, map[string]any{"sub": "usr_SYNTH01", "aud": apiAud, "iss": session.Issuer, "tenant_id": mountTenant, "roles": []string{string(role)},
		"iat": apiEpoch.Unix(), "exp": apiEpoch.Add(5 * time.Minute).Unix()})
}

func (i mountIdP) verifier(t *testing.T) *session.AgentVerifier {
	t.Helper()
	v, err := session.NewAgentVerifier(session.AgentConfig{Keys: map[string]*ecdsa.PublicKey{apiKid: &i.key.PublicKey}, Audience: apiAud, Tenants: []string{mountTenant},
		MaxLifetime: 4 * time.Minute, Skew: time.Minute, Clock: clock.NewManual(apiEpoch)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func send(h http.Handler, method, path, authz string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// A1679, A1499: with the session settings and no Mode 2 settings the core starts and the two proposal routes exist, and they refuse every request, signed or
// not, with the agent envelope (errors.v5), never a human code and never the gateway.
func TestTheProposalRoutesRefuseEveryRequestUntilTheSettingsExist(t *testing.T) {
	idp := newMountIdP(t)
	h, err := api(t, idp.env, Components{})
	if err != nil || h == nil {
		t.Fatalf("the core without Mode 2 settings did not start: %v", err)
	}
	for _, tc := range []struct{ method, path, authz string }{
		{http.MethodPost, "/v1/proposals", ""}, {http.MethodPost, "/v1/proposals", idp.agent(t)}, {http.MethodPost, "/v1/proposals", idp.human(t, session.RoleEndUser)},
		{http.MethodGet, "/v1/proposals/prp_SYNTH01", idp.agent(t)}, {http.MethodGet, "/v1/proposals/prp_SYNTH01", ""},
	} {
		rec := send(h, tc.method, tc.path, tc.authz, []byte(`{}`))
		var env contracts.ErrorsV5AgentErrorEnvelope
		dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
		dec.DisallowUnknownFields()
		if rec.Code != http.StatusForbidden || dec.Decode(&env) != nil || env.Error.ReasonClass == "" || rec.Header().Get("Cache-Control") != "no-store" ||
			strings.Contains(rec.Body.String(), "MODE_NOT_ENABLED") {
			t.Errorf("%s %s: %d %s; want 403 and the agent envelope of a disabled mode", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

// A1679, P3: mounted, the proposal routes run only the agent API's own authentication: a human token is refused before the handler, an agent token reaches it,
// and an agent token on a human route is refused there.
func TestTheMountedProposalRoutesTakeAgentsOnlyAndHumanRoutesTakeNoAgent(t *testing.T) {
	idp := newMountIdP(t)
	clk := clock.NewManual(apiEpoch)
	reached := 0
	agentOnly := session.AgentMiddleware(idp.verifier(t), ids.New(clk, nil))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached++
		w.WriteHeader(http.StatusAccepted)
	}))
	h, err := api(t, idp.env, Components{Proposals: agentOnly, Records: &failingDBs{}, AccessLog: discardLog()})
	if err != nil || h == nil {
		t.Fatalf("%v", err)
	}
	if rec := send(h, http.MethodPost, "/v1/proposals", idp.agent(t), []byte(`{}`)); rec.Code != http.StatusAccepted || reached != 1 {
		t.Fatalf("an agent token: %d, reached %d; want the agent handler", rec.Code, reached)
	}
	if rec := send(h, http.MethodGet, "/v1/proposals/prp_SYNTH01", idp.agent(t), nil); rec.Code != http.StatusAccepted || reached != 2 {
		t.Fatalf("a status read: %d, reached %d", rec.Code, reached)
	}
	for _, role := range []session.Role{session.RoleEndUser, session.RoleAudit} {
		if rec := send(h, http.MethodPost, "/v1/proposals", idp.human(t, role), []byte(`{}`)); rec.Code != http.StatusUnauthorized || reached != 2 {
			t.Fatalf("a %s token on the proposal route: %d, reached %d; want 401 before the handler", role, rec.Code, reached)
		}
	}
	if rec := send(h, http.MethodGet, "/v1/reconstructions/corr_SYNTH01", idp.agent(t), nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("an agent token on a human route: %d; want 401", rec.Code)
	}
}

// A1679: the proposals area holds agent routes only, and an agent route is in the proposals area only, with no role: the edge refuses anything else at startup.
func TestTheProposalsAreaHoldsAgentRoutesOnly(t *testing.T) {
	idp := newMountIdP(t)
	clk := clock.NewManual(apiEpoch)
	v, err := session.NewVerifier(session.Config{Keys: map[string]*ecdsa.PublicKey{apiKid: &idp.key.PublicKey}, Audience: apiAud, Tenants: []string{mountTenant},
		MaxLifetime: session.CeilingLifetime, Skew: time.Minute, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	ok := http.NotFoundHandler()
	for name, r := range map[string]edge.Route{
		"a human route in the proposals area": {Pattern: "POST /v1/proposals", Roles: rolesEndUser, Handler: ok},
		"an agent route with a role":          {Pattern: "POST /v1/proposals", Roles: rolesEndUser, Handler: ok, Agent: true},
		"an agent route in a human area":      {Pattern: "POST /v1/conversations/x", Handler: ok, Agent: true},
		"an agent route with no handler":      {Pattern: "POST /v1/proposals", Agent: true},
	} {
		if h, err := edge.Protected(edge.Options{Verifier: v, IDs: ids.New(clk, nil), MaxBody: 1024, Routes: []edge.Route{r}}); err == nil || h != nil {
			t.Errorf("%s: mounted", name)
		}
	}
	if _, err := edge.Protected(edge.Options{Verifier: v, IDs: ids.New(clk, nil), MaxBody: 1024, Routes: []edge.Route{{Pattern: "POST /v1/proposals", Handler: ok, Agent: true}}}); err != nil {
		t.Fatalf("the agent route was refused: %v", err)
	}
}

// A1685: the proposal routes take exactly the existing intake's body limit (NOEMA_MAX_BODY_BYTES) and its timeout (NOEMA_INPUT_RECORD_TIMEOUT); either missing or
// wrong refuses Mode 2 (fail closed), and no number is the code's own.
func TestTheProposalRoutesTakeTheIntakeBodyLimitAndTimeout(t *testing.T) {
	e := envMap{edge.EnvMaxBody: "4096", EnvInputRecordTimeout: "3s"}
	max, timeout, err := proposalLimits(Env{Getenv: e.get})
	if err != nil || max != 4096 || timeout != 3*time.Second {
		t.Fatalf("%d %v %v; want the intake's 4096 bytes and 3s", max, timeout, err)
	}
	for name, bad := range map[string]envMap{
		"no body limit": {EnvInputRecordTimeout: "3s"}, "no timeout": {edge.EnvMaxBody: "4096"}, "a zero limit": {edge.EnvMaxBody: "0", EnvInputRecordTimeout: "3s"},
		"a word": {edge.EnvMaxBody: "many", EnvInputRecordTimeout: "3s"}, "a negative timeout": {edge.EnvMaxBody: "4096", EnvInputRecordTimeout: "-1s"},
	} {
		if _, _, err := proposalLimits(Env{Getenv: bad.get}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A1674, A1677, the coordinator's addition to A1679: every Controller's spend reads the one seeded agent key list at E8. The field is read by reflection so this
// file names no package outside the core's neutral vocabulary (INV-14 guard).
func TestEverySpendReadsTheSeededAgentKeys(t *testing.T) {
	d, parts := sideParts(t, "ten_aa", "ten_bb")
	s := sideSeams()
	r, err := agentkeys.NewReloader(t.TempDir(), []string{"ten_aa", "ten_bb"}, agentkeys.Bounds{FileSizeCap: 4096, MaxKeys: 2, MaxDelegations: 2}, mountNoChanges{})
	if err != nil {
		t.Fatal(err)
	}
	keys := seedAgentKeys(context.Background(), r, []string{"ten_aa", "ten_bb"}, func(context.Context, string) error { return nil })
	s.AgentKeys = keys
	side, err := buildExecutionSide(sideEnv(d, nil), parts, s)
	if err != nil || len(side.Controllers) != 2 {
		t.Fatalf("side %+v, err %v", side, err)
	}
	for tenant, ctl := range side.Controllers {
		v := reflect.ValueOf(ctl.Grants) // the same value the Controller spends through (execution_side_test)
		if v.Kind() != reflect.Pointer || v.Elem().FieldByName("AgentKeys").Interface() != controller.AgentKeys(keys) {
			t.Errorf("%s: the spend's AgentKeys is not the seeded key list", tenant)
		}
	}
}

// A1674 and the coordinator's addition: a tenant whose seed from the Record failed has Mode 2 refused (no list, and every agent spend refused as INVALID); every
// other tenant is served from the Reloader.
func TestASeedThatFailsRefusesModeTwoForThatTenantOnly(t *testing.T) {
	dir := t.TempDir()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} { // both tenants have a VALID list on disk: only the failed seed may refuse ten_bb
		doc, _ := json.Marshal(map[string]any{"schema_version": "1.0", "tenant_id": tenant, "generation": 1,
			"keys": []map[string]any{{"kid": "agk_SYNTH01", "agent_id": "agt_SYNTH01", "alg": "ES256", "public_key_pem": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}},
			"delegations": []map[string]any{{"delegation_id": "dlg_SYNTH01", "principal_id": "usr_SYNTH01", "kid": "agk_SYNTH01", "capabilities": []any{"work.cap.move_item"},
				"expires_at": "2026-12-31T00:00:00Z"}}})
		if err := os.WriteFile(filepath.Join(dir, tenant+".json"), doc, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := agentkeys.NewReloader(dir, []string{"ten_aa", "ten_bb"}, agentkeys.Bounds{FileSizeCap: 4096, MaxKeys: 2, MaxDelegations: 2}, mountNoChanges{})
	if err != nil {
		t.Fatal(err)
	}
	keys := seedAgentKeys(context.Background(), r, []string{"ten_aa", "ten_bb"}, func(_ context.Context, tenant string) error {
		if tenant == "ten_bb" {
			return errors.New("SYNTHETIC: the Record cannot be read")
		}
		return nil
	})
	if l, err := keys.Current(context.Background(), "ten_bb"); err == nil || l != nil {
		t.Fatalf("the unseeded tenant has a list: %v %v", l, err)
	}
	if _, err := r.Current(context.Background(), "ten_bb"); err != nil { // the Reloader itself now holds ten_bb's VALID list: the refusal must not rest on it
		t.Fatal(err)
	}
	if valid, authorized := keys.DelegationStatus(context.Background(), "ten_bb", "dlg_SYNTH01", "usr_SYNTH01", "work.cap.move_item", apiEpoch); valid || authorized {
		t.Fatal("the unseeded tenant's spend read a VALID list")
	}
	if l, err := keys.Current(context.Background(), "ten_aa"); err != nil || l == nil || l.Tenant() != "ten_aa" {
		t.Fatalf("the seeded tenant read %v %v; want its VALID list", l, err)
	}
	if valid, authorized := keys.DelegationStatus(context.Background(), "ten_aa", "dlg_SYNTH01", "usr_SYNTH01", "work.cap.move_item", apiEpoch); !valid || !authorized {
		t.Fatal("the seeded tenant's spend did not read its VALID list")
	}
}

// A1499, AGENT-16: Mode 2 is on only with both of its settings; neither leaves it off (the routes refuse), one alone refuses to start, as every other setting does.
func TestModeTwoTakesBothItsSettingsOrNone(t *testing.T) {
	clk := clock.NewManual(apiEpoch)
	if in, closer, err := buildAgentIngress(context.Background(), Env{Getenv: envMap{}.get, ReadFile: os.ReadFile}, clk, ids.New(clk, nil), nil); err != nil || in != nil {
		t.Fatalf("no settings: %+v %v; want Mode 2 off", in, err)
	} else {
		closer()
	}
	settings := filepath.Join(t.TempDir(), "settings.json") // a VALID SYNTHETIC settings document (AGENT-25): only the missing key-list directory may refuse
	if err := os.WriteFile(settings, []byte(`{"schema_version":"1.0","label":"SYNTHETIC","agent_token_lifetime_max_s":240,"proposal_signature_freshness_window_s":40,`+
		`"proposal_signature_skew_s":10,"key_file_size_cap_bytes":65536,"max_keys":7,"max_delegations":9,"max_delegation_depth":1,"replay_retention_s":61}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, e := range []envMap{{EnvAgentIngressSettings: "/nonexistent/settings.json"}, {EnvAgentKeyListDir: t.TempDir()},
		{EnvAgentIngressSettings: settings, edge.EnvMaxBody: "4096", EnvInputRecordTimeout: "3s"}} {
		if in, _, err := buildAgentIngress(context.Background(), Env{Getenv: e.get, ReadFile: os.ReadFile}, clk, ids.New(clk, nil), nil); err == nil || in != nil {
			t.Errorf("%v: composed %+v", e, in)
		}
	}
}

// A2101, AGENT-16, REQ-SEC-004: Mode 2 takes the agent-edge limits from the file named by NOEMA_AGENT_EDGE_LIMITS_FILE or the core does not start. A missing file, an unreadable
// one and one with a zero setting each refuse, naming the setting; a complete file passes this step (the build then fails later for the Record logins it does not have
// here). The values in the file are SYNTHETIC test inputs (AGENT-25), not settings.
func TestModeTwoTakesItsAgentEdgeLimitsOrTheCoreDoesNotStart(t *testing.T) {
	clk := clock.NewManual(apiEpoch)
	idp := newMountIdP(t)
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"schema_version":"1.0","label":"SYNTHETIC","agent_token_lifetime_max_s":240,"proposal_signature_freshness_window_s":40,`+
		`"proposal_signature_skew_s":10,"key_file_size_cap_bytes":65536,"max_keys":7,"max_delegations":9,"max_delegation_depth":1,"replay_retention_s":61}`), 0o600); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	complete := write("limits-ok.json", `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`)
	zero := write("limits-zero.json", `{"agent_requests":0,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`)
	build := func(limits string) error {
		e := envMap{EnvAgentIngressSettings: settings, EnvAgentKeyListDir: t.TempDir(), EnvInputRecordTimeout: "3s", EnvPublicAddress: "https://noema.synthetic.example"} // SYNTHETIC (A2214)
		for k, v := range idp.env {
			e[k] = v
		}
		if limits != "" {
			e[EnvAgentEdgeLimits] = limits
		}
		in, closer, err := buildAgentIngress(context.Background(), Env{Getenv: e.get, ReadFile: os.ReadFile}, clk, ids.New(clk, nil), nil)
		if err == nil {
			closer()
			t.Fatalf("the build succeeded with no Record logins: %+v", in)
		}
		return err
	}
	for name, limits := range map[string]string{"no limits file named": "", "a file that is not there": filepath.Join(dir, "absent.json"), "a zero setting": zero} {
		if err := build(limits); !strings.Contains(err.Error(), EnvAgentEdgeLimits) {
			t.Errorf("%s: err %v, want it to name %s", name, err, EnvAgentEdgeLimits)
		}
	}
	if err := build(complete); strings.Contains(err.Error(), EnvAgentEdgeLimits) {
		t.Errorf("a complete limits file was refused at the limits step: %v", err)
	}
}

// A2101: what the mount reads is what the file says, setting by setting (SYNTHETIC test inputs, AGENT-25).
func TestTheMountReadsTheAgentEdgeLimitsFileAsGiven(t *testing.T) {
	p := filepath.Join(t.TempDir(), "limits.json")
	if err := os.WriteFile(p, []byte(`{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := agentEdgeLimitsOf(Env{Getenv: envMap{EnvAgentEdgeLimits: p}.get, ReadFile: os.ReadFile})
	want := proposalgateway.Limits{AgentRequests: 7, AgentWindow: 11 * time.Second, TargetDenials: 5, DenialWindow: 13 * time.Second, SecurityEvents: 3, SecurityWindow: 17 * time.Second}
	if err != nil || l != want {
		t.Fatalf("read %+v, %v; want %+v", l, err, want)
	}
}

// ING-24 (R27; AGENT-16): the status read's limits are the deployment's file; there is no default, and a core without the file does not start Mode 2.
func TestTheMountReadsTheAgentReadLimitsFileAsGivenAndHasNoDefault(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "reads.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// SYNTHETIC test values, not the Founder's.
	ok := write(`{"session_per_minute":6,"session_burst":2,"agent_per_minute":12,"agent_burst":3,"tenant_per_minute":120,"tenant_burst":9}`)
	l, err := agentReadLimitsOf(Env{Getenv: envMap{EnvAgentReadLimits: ok}.get, ReadFile: os.ReadFile})
	want := proposalgateway.ReadLimits{SessionPerMinute: 6, SessionBurst: 2, AgentPerMinute: 12, AgentBurst: 3, TenantPerMinute: 120, TenantBurst: 9}
	if err != nil || l != want {
		t.Fatalf("read %+v, %v; want %+v", l, err, want)
	}
	for name, e := range map[string]envMap{
		"unset":   {},
		"missing": {EnvAgentReadLimits: filepath.Join(dir, "absent.json")},
		"zero":    {EnvAgentReadLimits: write(`{"session_per_minute":0,"session_burst":2,"agent_per_minute":12,"agent_burst":3,"tenant_per_minute":120,"tenant_burst":9}`)},
	} {
		if _, err := agentReadLimitsOf(Env{Getenv: e.get, ReadFile: os.ReadFile}); err == nil || !strings.Contains(err.Error(), EnvAgentReadLimits) {
			t.Errorf("%s: err %v, want an error naming %s", name, err, EnvAgentReadLimits)
		}
	}
}
