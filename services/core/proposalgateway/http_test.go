package proposalgateway

// BEN-39 P6 (A1490 D3, D8; AGENT-13): the agent routes end to end over HTTP, with a real agent token checked by the real AgentVerifier, the real
// signature check and the real key list. SYNTHETIC values throughout.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const idpKid = "idp-agent-synth"

func agentToken(t *testing.T, k *ecdsa.PrivateKey) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	claims, _ := json.Marshal(map[string]any{"sub": "usr_SYNTH01", "aud": tAudience, "iss": session.Issuer, "tenant_id": tTenant, "roles": []string{"agent"},
		"iat": t0.Unix(), "exp": t0.Add(3 * time.Minute).Unix(), "actor_kind": "AGENT", "agent_id": "agt_SYNTH01", "delegation_ref": "dlg_SYNTH01",
		"cnf": map[string]any{"kid": "agk_SYNTH01"}})
	signing := enc([]byte(`{"alg":"ES256","typ":"JWT","kid":"`+idpKid+`"}`)) + "." + enc(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	session.LowS(s).FillBytes(sig[32:])
	return signing + "." + enc(sig)
}

type served struct {
	*world
	srv   *httptest.Server
	token string
}

func serve(t *testing.T, maxBody int64) served {
	t.Helper()
	w := newWorld(t, true)
	idp, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v, err := session.NewAgentVerifier(session.AgentConfig{Keys: map[string]*ecdsa.PublicKey{idpKid: &idp.PublicKey}, Audience: tAudience, Tenants: []string{tTenant},
		MaxLifetime: 4 * time.Minute, Skew: skew, Clock: w.clk})
	if err != nil {
		t.Fatal(err)
	}
	h, err := Routes(w.g, v, &ids{}, maxBody, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	w.token = agentToken(t, idp)
	return served{world: w, srv: srv, token: w.token}
}

// send signs exactly what it sends: the method, the path as written, the body and the token.
func (s served) send(t *testing.T, method, path string, body []byte, signedPath string) (*http.Response, []byte) {
	t.Helper()
	in := s.signed(s.key, "agk_SYNTH01", method, signedPath, body)
	req, err := http.NewRequest(method, s.srv.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, vals := range in.Header { // every header the agent signed: the profile's for a proposal, the legacy header for a status read
		req.Header[name] = vals
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Host = strings.TrimPrefix(tPublicAddress, "https://") // the edge sits behind Noema's public address (A2214)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestTheProposeRouteAnswersTheReplyContract(t *testing.T) {
	s := serve(t, 4096)
	resp, out := s.send(t, http.MethodPost, tPath, []byte(tBody), tPath)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get(session.CorrelationHeader) == "" {
		t.Fatalf("%d %v %s", resp.StatusCode, resp.Header, out)
	}
	var r contracts.ProposalReplyV1
	if err := json.Unmarshal(out, &r); err != nil || r.Decision == nil {
		t.Fatalf("%s: %v", out, err)
	}
	if len(s.j.got) != 1 || s.j.got[0].CorrelationID != resp.Header.Get(session.CorrelationHeader) {
		t.Fatal("the recorded correlation is not the one the edge minted")
	}
}

func TestTheStatusRouteReadsTheProposalItNames(t *testing.T) {
	s := serve(t, 4096)
	s.j.found[tTenant+"|usr_SYNTH01|agt_SYNTH01|prp_MINE01"] = Receipt{ProposalID: "prp_MINE01", CorrelationID: "corr_MINE01", EventID: "recev_MINE01", DelegationRef: "dlg_SYNTH01"}
	resp, out := s.send(t, http.MethodGet, tPath+"/prp_MINE01", nil, tPath+"/prp_MINE01")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(out), `"prp_MINE01"`) {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	resp, out = s.send(t, http.MethodGet, tPath+"/prp_OTHER1", nil, tPath+"/prp_OTHER1")
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(out), `"NOT_AVAILABLE"`) || strings.Contains(string(out), "NOT_FOUND_OR") {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}

// D3 step 1: no agent token, no route; a human route's token is not an agent's (P3), and the edge answers before the gateway is asked.
func TestNoAgentTokenNoRoute(t *testing.T) {
	s := serve(t, 4096)
	resp, err := http.Post(s.srv.URL+tPath, "application/json", strings.NewReader(tBody))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || len(s.j.got) != 0 {
		t.Fatalf("%d, %d recorded", resp.StatusCode, len(s.j.got))
	}
}

// The signed path is the path as sent: a percent-encoded variant of the route is another path, and its signature over the plain path fails.
func TestAnEncodedPathIsAnotherPath(t *testing.T) {
	s := serve(t, 4096)
	s.j.found[tTenant+"|usr_SYNTH01|agt_SYNTH01|prp_MINE01"] = Receipt{ProposalID: "prp_MINE01", CorrelationID: "corr_MINE01", EventID: "recev_MINE01", DelegationRef: "dlg_SYNTH01"}
	resp, out := s.send(t, http.MethodGet, tPath+"/prp_%4DINE01", nil, tPath+"/prp_MINE01")
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(out), `"CREDENTIALS_REFUSED"`) {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}

// A body over the configured limit is refused unread past the limit, before the Record.
func TestABodyOverTheLimitIsRefusedBeforeTheRecord(t *testing.T) {
	s := serve(t, int64(len(tBody)-1))
	resp, out := s.send(t, http.MethodPost, tPath, []byte(tBody), tPath)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(out), `"REQUEST_REFUSED"`) || len(s.j.got) != 0 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	if _, err := Routes(nil, nil, nil, 0, 0); err == nil {
		t.Fatal("unwired routes were built")
	}
}

// D8, errors.v5 (finding (a) of the P10 harness): a refusal the agent middleware makes (no token, two Authorization headers, a bad token) is errors.v5's
// AgentErrorEnvelope with the credentials class, as every refusal of these routes is; never the human routes' errors.v2 envelope or its code.
func TestTheMiddlewaresRefusalsAreTheAgentEnvelope(t *testing.T) {
	s := serve(t, 4096)
	for name, auth := range map[string][]string{"no token": nil, "two headers": {"Bearer a.b.c", "Bearer a.b.c"}, "not a token": {"Bearer not-a-token"}, "not bearer": {"Basic eA=="}} {
		req, err := http.NewRequest(http.MethodPost, s.srv.URL+tPath, strings.NewReader(tBody))
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range auth {
			req.Header.Add("Authorization", a)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var env contracts.ErrorsV5AgentErrorEnvelope
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&env); err != nil || resp.StatusCode != http.StatusUnauthorized || env.Error.ReasonClass != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED ||
			string(env.Error.CorrelationId) == "" || string(env.Error.CorrelationId) != resp.Header.Get(session.CorrelationHeader) || bytes.Contains(raw, []byte("SESSION_INVALID")) ||
			bytes.Contains(raw, []byte("UNAUTHENTICATED")) || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s (%v)", name, resp.StatusCode, raw, err)
		}
	}
	if len(s.j.got) != 0 {
		t.Fatalf("%d recorded", len(s.j.got))
	}
}

// A1490 D4 and amendment (c), SR's finding on noema#1588: every reply passes the core's redactor (platform/redaction, A154) before it is written: a long digit
// run that is not a typed ID is masked to its last four digits, as on every other outward surface.
func TestTheReplyPassesTheRedactor(t *testing.T) {
	s := serve(t, 4096)
	s.r.view.DecisionID = "dec_9876543210" // SYNTHETIC: not a typed ID the redactor exempts
	resp, out := s.send(t, http.MethodPost, tPath, []byte(tBody), tPath)
	if resp.StatusCode != http.StatusOK || bytes.Contains(out, []byte("9876543210")) || !bytes.Contains(out, []byte("******3210")) {
		t.Fatalf("%d %s; want the digit run masked to its last four", resp.StatusCode, out)
	}
}
