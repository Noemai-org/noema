package proposalgateway

// BEN-39 P6 (A1490 D1 to D4, D7, D8, D13 to D15; A1499; A1518; EC-E16; INV-12, INV-21, AGENT-09, AGENT-13; SYNTHETIC data throughout, AGENT-25): the
// proposal path refuses before the Record unless every check holds, appends PROPOSAL_RECEIVED first, deduplicates by the Record, and shows the agent coarse
// classes only. The key list is a real file read by the real Reloader, the signature a real ES256 signature checked by the real Checker on a manual clock.

import (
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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

const (
	tTenant   = "ten_SYNTH01"
	tAudience = "noema-core-synthetic"
	tPath     = "/v1/proposals"
	tToken    = "eyJ.synthetic.token"
	tBody     = `{"request_id":"0b1c2d3e-4f50-4617-8899-aabbccddeeff","capability_id":"work.cap.move_item","target_ref":"work.item:IT-7","params":{"queue":"REVIEW"},"stated_reasoning":"SYNTHETIC reasoning that must never be recorded"}`
)

var (
	t0     = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	window = 60 * time.Second // SYNTHETIC test values, not the Founders' (A1518)
	skew   = 5 * time.Second
	bounds = agentkeys.Bounds{FileSizeCap: 16384, MaxKeys: 4, MaxDelegations: 4}
)

type noChanges struct{}

func (noChanges) RecordKeyListChange(context.Context, agentkeys.Change) error { return nil }

type ids struct{ n int }

func (i *ids) ID(prefix string) (string, error) {
	i.n++
	return fmt.Sprintf("%s_SYNTH%02d", prefix, i.n), nil
}

// otherTenant answers with a list whose tenant is not the one asked for: the gateway must not take it.
type otherTenant struct{ r *agentkeys.Reloader }

func (o otherTenant) Current(ctx context.Context, _ string) (*agentkeys.List, error) {
	return o.r.Current(ctx, "ten_SYNTH02")
}

// journal is the Journal port as the test sees it: what it was given, and what it answers.
type journal struct {
	mu       sync.Mutex
	got      []Received
	err      error
	receipt  *Receipt
	found    map[string]Receipt // proposal id -> receipt, keyed also by principal and agent
	findArgs []string
	// The ports of A1679 (p6_findings_test.go): the security events recorded, a failing Record, the admission progress, the keys held.
	security []SecurityEvent
	secErr   error
	progress *Progress
	held     map[string]bool
	holds    []string
	// audit sees every SECURITY_EVENT the gateway asks the Journal for, and answers first (P7b's tests: security_test.go, security_matrix_test.go).
	audit *audit
	// The agent's signed class of SECURITY_EVENTs as the Record holds it (BO2 merge decision 4, security_limit_test.go): over its limit, the read's failure,
	// and the agents it was read for.
	signedOver bool
	overErr    error
	overAsked  []string
	// The agent's rate check of A1725 (p7_rate_test.go): what it answers (nil: below the limit) and what it was asked.
	rate      func() error
	rateAsked []rateAsk
}

func (j *journal) Receive(_ context.Context, r Received) (Receipt, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.got = append(j.got, r)
	if j.err != nil {
		return Receipt{}, j.err
	}
	if j.receipt != nil {
		return *j.receipt, nil
	}
	for _, o := range j.got[:len(j.got)-1] { // layer 1, as the Record answers it: the first receipt of the same key and body
		if o.Payload.RequestId == r.Payload.RequestId && o.Payload.AgentId == r.Payload.AgentId && o.PrincipalID == r.PrincipalID && o.Payload.BodySha256 == r.Payload.BodySha256 {
			return Receipt{ProposalID: string(o.Payload.ProposalId), CorrelationID: o.CorrelationID, EventID: "evt_SYNTH01", Deduplicated: true, DelegationRef: string(o.Payload.DelegationRef)}, nil
		}
	}
	return Receipt{ProposalID: string(r.Payload.ProposalId), CorrelationID: r.CorrelationID, EventID: "evt_SYNTH01", DelegationRef: string(r.Payload.DelegationRef)}, nil
}

func (j *journal) Find(_ context.Context, tenantID, principalID, agentID, proposalID string) (Receipt, error) {
	j.findArgs = []string{tenantID, principalID, agentID, proposalID}
	r, ok := j.found[tenantID+"|"+principalID+"|"+agentID+"|"+proposalID]
	if !ok {
		return Receipt{}, ErrNotFound
	}
	return r, nil
}

type admitter struct {
	calls   int
	session understanding.AgentSession
	ref     proposal.Ref
	err     error
	rejects [][]understanding.Reason // the gate refusals recorded by Reject, with rejectCorr their correlations
	rejCorr []string
	rejErr  error
}

func (a *admitter) Admit(_ context.Context, _ contracts.ActionProposalV1, s understanding.AgentSession, r proposal.Ref) (string, error) {
	a.calls++
	a.session, a.ref = s, r
	if a.err != nil {
		return "", a.err
	}
	return "int_SYNTH01@1", nil
}

type runner struct {
	runs, states int
	view         View
	last         RunRequest
}

func (r *runner) Run(_ context.Context, _ understanding.AgentSession, q RunRequest) (View, error) {
	r.runs++
	r.last = q
	return r.view, nil
}

func (r *runner) State(context.Context, understanding.AgentSession, string, string) (View, error) {
	r.states++
	return r.view, nil
}

type world struct {
	t      *testing.T
	key    *ecdsa.PrivateKey
	other  *ecdsa.PrivateKey
	dir    string
	tenant string
	token  string
	clk    *clock.Manual
	j      *journal
	a      *admitter
	r      *runner
	g      *Gateway
	audit  *audit
	agent  session.AgentPrincipal
	gen    int
	nonces *nonceDouble // the tenant's nonce memory behind the RFC 9421 check (release 2)
}

func pemOf(t *testing.T, k *ecdsa.PrivateKey) string {
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func (w *world) list(edit func(keys, dlgs []map[string]any)) {
	keys := []map[string]any{
		{"kid": "agk_SYNTH01", "agent_id": "agt_SYNTH01", "alg": "ES256", "public_key_pem": pemOf(w.t, w.key)},
		{"kid": "agk_SYNTH02", "agent_id": "agt_SYNTH02", "alg": "ES256", "public_key_pem": pemOf(w.t, w.other)},
	}
	dlgs := []map[string]any{
		{"delegation_id": "dlg_SYNTH01", "principal_id": "usr_SYNTH01", "kid": "agk_SYNTH01", "capabilities": []any{"work.cap.move_item"}, "expires_at": "2026-12-31T00:00:00Z"},
		{"delegation_id": "dlg_SYNTH02", "principal_id": "usr_SYNTH02", "kid": "agk_SYNTH02", "capabilities": []any{"work.cap.move_item"}, "expires_at": "2026-12-31T00:00:00Z"},
	}
	if edit != nil {
		edit(keys, dlgs)
	}
	w.gen++ // each new list is a new generation, as the operator's update path writes it (OD-P-228): a changed list at the same generation is INVALID
	w.write(map[string]any{"schema_version": "1.0", "tenant_id": w.tenant, "generation": w.gen, "keys": keys, "delegations": dlgs})
}

func (w *world) write(doc any) {
	b, err := json.Marshal(doc)
	if err != nil {
		w.t.Fatal(err)
	}
	tmp := filepath.Join(w.dir, ".next")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(w.dir, w.tenant+".json")); err != nil {
		w.t.Fatal(err)
	}
}

func newWorld(t *testing.T, enabled bool) *world {
	t.Helper()
	k1, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k2, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	w := &world{t: t, tenant: tTenant, token: tToken, key: k1, other: k2, dir: t.TempDir(), clk: clock.NewManual(t0), j: &journal{found: map[string]Receipt{}}, a: &admitter{}, audit: &audit{},
		r: &runner{view: View{Progress: contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED, DecisionID: "dec_SYNTH01", Outcome: contracts.EnumsV4DecisionOutcomeALLOW}}}
	w.list(nil)
	rl, err := agentkeys.NewReloader(w.dir, []string{tTenant}, bounds, noChanges{})
	if err != nil {
		t.Fatal(err)
	}
	ch, err := proposalsig.NewChecker(proposalsig.Config{FreshnessWindow: window, Skew: skew, Clock: w.clk})
	if err != nil {
		t.Fatal(err)
	}
	w.nonces = &nonceDouble{seen: map[string]bool{}}
	w.g, err = New(Config{Enabled: enabled, Audience: tAudience, Keys: rl, Signatures: ch, Requests: tenantVerifiers(t, w.clk, w.nonces), Journal: w.j, Admit: w.a,
		Run: w.r, IDs: &ids{}, Now: w.clk.Now, Reads: roomyReads(t, w.clk.Now)})
	w.j.audit = w.audit // the Journal is the one SECURITY_EVENT writer (BO2 merge of P6 and P7b); P7b's tests read what it was given through audit
	if err != nil {
		t.Fatal(err)
	}
	w.agent = session.AgentPrincipal{ID: "usr_SYNTH01", Tenant: tTenant, AgentID: "agt_SYNTH01", DelegationRef: "dlg_SYNTH01", KeyID: "agk_SYNTH01",
		PrincipalType: "end_user", AssertedBy: "noema-poc-idp", AuthnRef: "ses_dddddddddddddddddddddddddddddddd", IssuedAt: t0, ExpiresAt: t0.Add(time.Minute)}
	return w
}

// signed is a request the agent signed over exactly this method, path, body and token, with key k under kid: a proposal under the RFC 9421 profile
// (release 2), a status read under the legacy header until the follow verb replaces it.
func (w *world) signed(k *ecdsa.PrivateKey, kid, method, path string, body []byte) Inbound {
	if method == http.MethodPost {
		return w.signed9421(k, kid, path, body)
	}
	return w.legacySigned(k, kid, method, path, body)
}

// legacySigned is a request signed under the legacy proposal header: a status read's, and, for a proposal, what release 2 refuses.
func (w *world) legacySigned(k *ecdsa.PrivateKey, kid, method, path string, body []byte) Inbound {
	s := proposalsig.Scope{Audience: tAudience, Tenant: tTenant, Method: method, Path: path, BodySHA256: crypto.Hash(body), TokenSHA256: crypto.Hash([]byte(w.token)),
		Kid: kid, Created: w.clk.Now().Unix(), Expires: w.clk.Now().Add(30 * time.Second).Unix(), Nonce: "bm9uY2Utc3ludGgtMDEyMzQ1Njc"}
	msg, err := proposalsig.Message(s)
	if err != nil {
		w.t.Fatal(err)
	}
	sum := sha256.Sum256(msg)
	r, ss, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		w.t.Fatal(err)
	}
	ss = session.LowS(ss)
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	ss.FillBytes(raw[32:])
	h := http.Header{}
	h.Set("Authorization", "Bearer "+w.token)
	h.Set(proposalsig.Header, fmt.Sprintf("kid=%s, created=%d, expires=%d, nonce=%s, sig=%s", kid, s.Created, s.Expires, s.Nonce, base64.RawURLEncoding.EncodeToString(raw)))
	return Inbound{Agent: w.agent, Method: method, Path: path, Header: h, Body: body}
}

func (w *world) propose(in Inbound) (contracts.ProposalReplyV1, *Refusal) {
	return w.g.Propose(context.Background(), in, "corr_SYNTH01")
}

func (w *world) good() Inbound {
	return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))
}

// A1499: Mode 2 is off unless the deployment enables it; off refuses every request before anything is read or written.
func TestModeTwoOffRefusesEverything(t *testing.T) {
	w := newWorld(t, false)
	if _, r := w.propose(w.good()); r == nil || r.Code != "MODE_NOT_ENABLED" || r.Class != contracts.ErrorsV5AgentReasonClassNOTPERMITTED {
		t.Fatalf("refusal %+v; want MODE_NOT_ENABLED as NOT_PERMITTED", r)
	}
	if _, r := w.g.Status(context.Background(), w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_SYNTH01", nil), "prp_SYNTH01", "corr_SYNTH01"); r == nil || r.Code != "MODE_NOT_ENABLED" {
		t.Fatalf("status refusal %+v", r)
	}
	if len(w.j.got) != 0 || w.a.calls != 0 {
		t.Fatal("something was recorded or admitted while Mode 2 is off")
	}
}

// D3, D14, EC-E16, AGENT-13: a proposal every check passes is recorded first with ids and hashes only (never the stated reasoning), the verification
// facts and the VALID list that admitted it; only then is it admitted and run, and the reply is the decision with coarse classes.
func TestAVerifiedProposalIsRecordedFirstWithHashesOnly(t *testing.T) {
	w := newWorld(t, true)
	// A1728: an ALLOW carries no reason class, so the coarse class is shown on a decision that names one (a CONFIRM awaiting its answer).
	w.r.view = View{Progress: contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION, DecisionID: "dec_SYNTH01", Outcome: contracts.EnumsV4DecisionOutcomeCONFIRM,
		Codes: []string{"NO_PERMITTING_RULE"}}
	got, r := w.propose(w.good())
	if r != nil {
		t.Fatalf("refused: %+v", r)
	}
	if len(w.j.got) != 1 || w.a.calls != 1 || w.r.runs != 1 {
		t.Fatalf("journal %d admit %d run %d; want one each", len(w.j.got), w.a.calls, w.r.runs)
	}
	rec := w.j.got[0]
	pl := rec.Payload
	if rec.Actor != "end_user:usr_SYNTH01" || rec.PrincipalID != "usr_SYNTH01" || rec.TenantID != tTenant || pl.AgentId != "agt_SYNTH01" || pl.Kid != "agk_SYNTH01" ||
		pl.DelegationRef != "dlg_SYNTH01" || pl.Assurance != string(contracts.EnumsV4AssuranceSESSION) || len(pl.AgentVerification.Facts) != 9 || pl.KeyListGeneration != 1 ||
		!strings.HasPrefix(string(pl.KeyListDigest), "sha256:") || pl.StatedReasoningSha256 == nil {
		t.Fatalf("the received event %+v", rec)
	}
	raw, _ := json.Marshal(rec)
	if strings.Contains(string(raw), "SYNTHETIC reasoning") || strings.Contains(string(raw), tToken) {
		t.Fatal("the Record holds the stated reasoning or the token")
	}
	var p contracts.ActionProposalV1
	if err := json.Unmarshal([]byte(tBody), &p); err != nil {
		t.Fatal(err)
	}
	if want, _ := crypto.HashOf(p); string(pl.BodySha256) != want {
		t.Fatalf("body hash %s; want the RFC 8785 form's %s", pl.BodySha256, want)
	}
	if len(w.a.session.Facts) != 9 || w.a.session.AgentID != "agt_SYNTH01" || w.a.session.PrincipalID != "usr_SYNTH01" || w.a.ref.RawRef != "evt_SYNTH01" {
		t.Fatalf("admitted with %+v %+v", w.a.session, w.a.ref)
	}
	// P6b: the run is started on the Record's PROPOSAL_RECEIVED and the proposal's own request id, which the orchestrator confirms against the Record.
	if q := w.r.last; q.ProposalReceivedRef != "evt_SYNTH01" || q.RequestID != string(p.RequestId) || q.RequestID == "" || q.IntentRef != "int_SYNTH01@1" ||
		q.CorrelationID != rec.CorrelationID || q.ProposalID != string(pl.ProposalId) {
		t.Fatalf("run request %+v", q)
	}
	if got.Progress != contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION || got.Decision == nil || got.Deduplicated || got.RecordRef != "evt_SYNTH01" ||
		len(got.Decision.ReasonClasses) != 1 || got.Decision.ReasonClasses[0] != contracts.ErrorsV5AgentReasonClassNOTPERMITTED {
		t.Fatalf("reply %+v", got)
	}
	out, _ := json.Marshal(got)
	if strings.Contains(string(out), "NO_PERMITTING_RULE") {
		t.Fatal("the reply shows an internal code")
	}
}

// D3 steps 3 to 8, D13 point 5, D15: every credential fault is refused before the Record with one class, the same for a revoked key, a revoked delegation
// and an INVALID list; nothing is recorded, admitted or run.
func TestEveryCredentialFaultIsOneClassAndNothingIsRecorded(t *testing.T) {
	cases := map[string]func(w *world) Inbound{
		"two Authorization headers": func(w *world) Inbound { in := w.good(); in.Header.Add("Authorization", "Bearer x"); return in },
		"no signature header":       func(w *world) Inbound { in := w.good(); in.Header.Del(proposalsig.SignatureHeader); return in },
		"two signature headers": func(w *world) Inbound {
			in := w.good()
			in.Header.Add(proposalsig.SignatureHeader, in.Header.Get(proposalsig.SignatureHeader))
			return in
		},
		"a signature over another body": func(w *world) Inbound {
			in := w.good()
			in.Body = []byte(strings.Replace(tBody, "IT-7", "IT-8", 1))
			return in
		},
		"a signature for another route": func(w *world) Inbound {
			in := w.signed(w.key, "agk_SYNTH01", http.MethodPost, "/v1/other", []byte(tBody))
			in.Path, in.Request.URL.Path = tPath, tPath
			return in
		},
		"another token": func(w *world) Inbound { in := w.good(); in.Header.Set("Authorization", "Bearer other"); return in },
		"a key the list does not hold": func(w *world) Inbound {
			w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
			return w.good()
		},
		"the key of another agent": func(w *world) Inbound { return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)) },
		"a key listed for another agent": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["kid"] = "agk_SYNTH02" })
			w.agent.KeyID = "agk_SYNTH02"
			return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody))
		},
		"another tenant's list": func(w *world) Inbound {
			w.tenant, w.dir = "ten_SYNTH02", w.t.TempDir()
			w.list(nil) // the same keys and delegations, listed for another tenant
			rl, err := agentkeys.NewReloader(w.dir, []string{"ten_SYNTH02"}, bounds, noChanges{})
			if err != nil {
				w.t.Fatal(err)
			}
			w.g.v.keys = otherTenant{rl}
			return w.good()
		},
		"a token bound to another key": func(w *world) Inbound {
			w.agent.KeyID = "agk_SYNTH02"
			return w.good()
		},
		"a revoked delegation": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return w.good()
		},
		"a delegation bound to another key": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["kid"] = "agk_SYNTH02" })
			return w.good()
		},
		"a delegation of another principal": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["principal_id"] = "usr_SYNTH09" })
			return w.good()
		},
		"an expired delegation": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["expires_at"] = "2026-06-01T12:00:00Z" })
			return w.good()
		},
		"an INVALID list": func(w *world) Inbound { w.write("not a list"); return w.good() },
		"a stale signature": func(w *world) Inbound {
			in := w.good()
			w.clk.Advance(window + 2*skew)
			return in
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			_, r := w.propose(mk(w))
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || r.Status != http.StatusUnauthorized {
				t.Fatalf("refusal %+v; want CREDENTIALS_REFUSED 401", r)
			}
			if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a refused request reached the Record, the gate or Trust")
			}
		})
	}
}

// A1490 D2: a delegation only narrows; a capability outside its ceiling is refused before PROPOSAL_RECEIVED. A1679 (SR's oracle finding on noema#1588, D15):
// the agent reads it as a body refusal (REQUEST_REFUSED), not NOT_PERMITTED, and OUT_OF_SCOPE is the code the Record keeps.
func TestACapabilityOutsideTheDelegationIsRefusedBeforeTheReceipt(t *testing.T) {
	w := newWorld(t, true)
	body := []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1))
	_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, body))
	if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || len(w.j.got) != 0 || len(w.j.security) != 1 || w.j.security[0].Code != "OUT_OF_SCOPE" {
		t.Fatalf("refusal %+v, %d received, recorded %+v", r, len(w.j.got), w.j.security)
	}
}

// D3 step 4: the body is a closed action-proposal.v1 with the contract's patterns and bounds, no member repeated at any depth, nothing after it.
func TestABodyOutsideTheContractIsRefusedBeforeTheRecord(t *testing.T) {
	for name, body := range map[string]string{
		"a repeated nested member": strings.Replace(tBody, `{"queue":"REVIEW"}`, `{"queue":"REVIEW","queue":"OTHER"}`, 1),
		"a repeated top member":    strings.Replace(tBody, `"params"`, `"target_ref":"work.item:IT-8","params"`, 1),
		"an unknown member":        strings.Replace(tBody, `"params"`, `"principal_id":"usr_SYNTH09","params"`, 1),
		"a request id off pattern": strings.Replace(tBody, "0b1c2d3e", "0B1C2D3E", 1),
		"a capability off pattern": strings.Replace(tBody, "work.cap.move_item", "Work", 1),
		"a target off pattern":     strings.Replace(tBody, "work.item:IT-7", "IT-7", 1),
		"a param name off pattern": strings.Replace(tBody, `"queue"`, `"Queue"`, 1),
		"a param text too long":    strings.Replace(tBody, `"REVIEW"`, `"`+strings.Repeat("x", 201)+`"`, 1),
		"an empty param text":      strings.Replace(tBody, `"REVIEW"`, `""`, 1),
		"a fractional param":       strings.Replace(tBody, `"REVIEW"`, `1.5`, 1),
		"an object param":          strings.Replace(tBody, `"REVIEW"`, `{"a":1}`, 1),
		"reasoning too long":       strings.Replace(tBody, "SYNTHETIC reasoning that must never be recorded", strings.Repeat("r", 2001), 1),
		"data after the object":    tBody + `{}`,
		"no params":                strings.Replace(tBody, `"params":{"queue":"REVIEW"},`, ``, 1),
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(body)))
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || len(w.j.got) != 0 {
				t.Fatalf("refusal %+v, %d recorded", r, len(w.j.got))
			}
		})
	}
	w := newWorld(t, true)
	in := w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))
	in.Body = []byte(tBody + `{}`) // a bad body under a signature over other bytes: the credentials are refused first, and the contract is not shown
	if _, r := w.propose(in); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED {
		t.Fatalf("a mis-signed bad body read %+v; want CREDENTIALS_REFUSED", r)
	}
	edge := strings.Replace(tBody, `"REVIEW"`, `"`+strings.Repeat("é", 200)+`"`, 1) // 200 characters, more bytes: inside the bound
	if _, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(edge))); r != nil {
		t.Fatalf("a param of exactly 200 characters was refused: %+v", r)
	}
}

// EC-E16: if the Record cannot take PROPOSAL_RECEIVED nothing proceeds; the Journal's refusals keep their classes (D7, case 11).
func TestTheRecordComesFirstAndTheJournalsAnswersKeepTheirClasses(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		class  contracts.ErrorsV5AgentReasonClass
		status int
	}{
		"the Record fails":     {errors.New("SYNTHETIC: the Record is unavailable"), contracts.ErrorsV5AgentReasonClassUNDETERMINED, http.StatusServiceUnavailable},
		"another body":         {ErrConflict, contracts.ErrorsV5AgentReasonClassREQUESTREFUSED, http.StatusBadRequest},
		"in flight":            {ErrInFlight, contracts.ErrorsV5AgentReasonClassTRYLATER, http.StatusConflict},
		"a replayed signature": {ErrReplayed, contracts.ErrorsV5AgentReasonClassREQUESTREFUSED, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			w.j.err = tc.err
			_, r := w.propose(w.good())
			if r == nil || r.Class != tc.class || r.Status != tc.status {
				t.Fatalf("refusal %+v; want %s %d", r, tc.class, tc.status)
			}
			if w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a proposal the Record did not take was admitted or run")
			}
		})
	}
}

// D7 layer 1: a repeat names the original proposal and its current state; nothing is admitted or evaluated again, so no second grant can exist.
func TestARepeatReturnsTheOriginalAndIsNotEvaluatedAgain(t *testing.T) {
	w := newWorld(t, true)
	w.j.receipt = &Receipt{ProposalID: "prp_ORIG01", CorrelationID: "corr_ORIG01", EventID: "evt_ORIG01", Deduplicated: true, DelegationRef: "dlg_SYNTH01"}
	got, r := w.propose(w.good())
	if r != nil || !got.Deduplicated || got.ProposalId != "prp_ORIG01" || got.CorrelationId != "corr_ORIG01" || got.RecordRef != "evt_ORIG01" {
		t.Fatalf("reply %+v %+v", got, r)
	}
	if w.a.calls != 0 || w.r.runs != 0 || w.r.states != 1 {
		t.Fatalf("admit %d run %d state %d; want 0 0 1", w.a.calls, w.r.runs, w.r.states)
	}
}

// The builder's or the gate's refusal is the agent's refusal; Trust is not asked.
func TestAnAdmissionRefusalStopsBeforeTrust(t *testing.T) {
	w := newWorld(t, true)
	w.a.err = refusedRequest("INTENT_INVALID")
	_, r := w.propose(w.good())
	if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || w.r.runs != 0 {
		t.Fatalf("refusal %+v, runs %d", r, w.r.runs)
	}
	w = newWorld(t, true)
	w.a.err = errors.New("SYNTHETIC: the store is unavailable")
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED || w.r.runs != 0 {
		t.Fatalf("refusal %+v, runs %d", r, w.r.runs)
	}
}

// D8, D15, cases 9 and 31: a status read is signed like a proposal, has no body, and is answered only for the same tenant, principal and agent; any other
// proposal, a malformed id and an unknown one read the same NOT_AVAILABLE.
func TestAStatusIsTheSameAgentsOnlyAndNotFoundReadsTheSame(t *testing.T) {
	w := newWorld(t, true)
	w.j.found[tTenant+"|usr_SYNTH01|agt_SYNTH01|prp_MINE01"] = Receipt{ProposalID: "prp_MINE01", CorrelationID: "corr_MINE01", EventID: "evt_MINE01", DelegationRef: "dlg_SYNTH01"}
	read := func(id string) (contracts.ProposalReplyV1, *Refusal) {
		return w.g.Status(context.Background(), w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/"+id, nil), id, "corr_SYNTH01")
	}
	got, r := read("prp_MINE01")
	if r != nil || got.ProposalId != "prp_MINE01" || got.Deduplicated || w.r.states != 1 {
		t.Fatalf("own status %+v %+v", got, r)
	}
	if a := w.j.findArgs; a[0] != tTenant || a[1] != "usr_SYNTH01" || a[2] != "agt_SYNTH01" {
		t.Fatalf("the read was scoped by %v; want the session's tenant, principal and agent", a)
	}
	w.j.findArgs = nil
	if _, r := read("not-an-id"); r == nil || w.j.findArgs != nil {
		t.Fatal("a malformed id reached the Record's read")
	}
	var first *Refusal
	for _, id := range []string{"prp_OTHER01", "prp_UNKNOWN", "not-an-id"} {
		_, r := read(id)
		if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassNOTAVAILABLE || r.Status != http.StatusNotFound {
			t.Fatalf("%s: %+v", id, r)
		}
		if first != nil && *first != *r {
			t.Fatalf("%s reads %+v, another %+v", id, r, first)
		}
		first = r
	}
	in := w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_MINE01", []byte(`{}`))
	if _, r := w.g.Status(context.Background(), in, "prp_MINE01", "corr_SYNTH01"); r == nil {
		t.Fatal("a status read with a body was answered")
	}
	in = w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_MINE01", nil)
	in.Header.Del(proposalsig.Header)
	if _, r := w.g.Status(context.Background(), in, "prp_MINE01", "corr_SYNTH01"); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED {
		t.Fatalf("an unsigned status read: %+v; a token alone reads nothing", r)
	}
}

// A1490 D4, INV-07: the reply never shows more than the Record holds; ALLOW is never completion, and a view that breaks the rules is UNDETERMINED.
func TestTheReplyHoldsProgressToTheOutcome(t *testing.T) {
	rc := Receipt{ProposalID: "prp_SYNTH01", CorrelationID: "corr_SYNTH01", EventID: "evt_SYNTH01"}
	allow, confirm, reject := contracts.EnumsV4DecisionOutcomeALLOW, contracts.EnumsV4DecisionOutcomeCONFIRM, contracts.EnumsV4DecisionOutcomeREJECT
	for name, tc := range map[string]struct {
		v  View
		ok bool
	}{
		"received":                      {View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED}, true},
		"received with a decision":      {View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED, DecisionID: "dec_X1", Outcome: allow}, false},
		"allow started":                 {View{Progress: contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED, DecisionID: "dec_X1", Outcome: allow}, true},
		"allow not established":         {View{Progress: contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED, DecisionID: "dec_X1", Outcome: allow}, true},
		"reject started":                {View{Progress: contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED, DecisionID: "dec_X1", Outcome: reject}, false},
		"reject confirmed":              {View{Progress: contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED, DecisionID: "dec_X1", Outcome: reject}, false},
		"confirm awaiting":              {View{Progress: contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION, DecisionID: "dec_X1", Outcome: confirm, Codes: []string{"NO_PERMITTING_RULE"}}, true},
		"allow awaiting":                {View{Progress: contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION, DecisionID: "dec_X1", Outcome: allow}, false},
		"confirm with no action":        {View{Progress: contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION, DecisionID: "dec_X1", Outcome: confirm}, false},
		"reject with no action":         {View{Progress: contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION, DecisionID: "dec_X1", Outcome: reject, Codes: []string{"NO_PERMITTING_RULE"}}, true},
		"a decision with no id":         {View{Progress: contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION, Outcome: reject}, false},
		"a progress the contract lacks": {View{Progress: "DONE", DecisionID: "dec_X1", Outcome: allow}, false},
		"a decision with no outcome":    {View{Progress: contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION, DecisionID: "dec_X1"}, false},
	} {
		_, r := reply(rc, tc.v)
		if (r == nil) != tc.ok {
			t.Errorf("%s: refusal %+v; want ok %v", name, r, tc.ok)
		}
	}
	got := classes([]string{"OUTCOME_UNKNOWN", "SOMETHING_NEW", "NO_PERMITTING_RULE", "RATE_LIMITED"}, false)
	want := []contracts.ErrorsV5AgentReasonClass{contracts.ErrorsV5AgentReasonClassNOTPERMITTED, contracts.ErrorsV5AgentReasonClassOUTCOMEUNCONFIRMED, contracts.ErrorsV5AgentReasonClassUNDETERMINED}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("classes %v; want %v (once each, an unknown code UNDETERMINED)", got, want)
	}
}

// errors.v5: the envelope carries the class and a fixed message, never the internal code; every class has a message.
func TestTheEnvelopeNeverCarriesTheCode(t *testing.T) {
	for _, r := range []*Refusal{refusedModeOff, refusedScope, refusedCredentials, refusedRequest("IDEMPOTENCY_CONFLICT"), notAvailable, undetermined("RECORD_INTEGRITY_FAILURE")} {
		b, _ := json.Marshal(Envelope(r, "corr_SYNTH01"))
		if strings.Contains(string(b), r.Code) || !strings.Contains(string(b), string(r.Class)) {
			t.Fatalf("%s", b)
		}
	}
	for _, r := range []*Refusal{refusedModeOff, refusedScope, refusedCredentials, notAvailable, refusedRequest("SCHEMA_INVALID"), refusedRequest("INPUT_INVALID"),
		refusedRequest("IDEMPOTENCY_CONFLICT"), refusedRequest("REQUEST_ID_REUSED"), refuse(http.StatusConflict, "PROPOSAL_IN_FLIGHT"), undetermined("INTERNAL_ERROR"),
		undetermined("RECORD_INTEGRITY_FAILURE")} {
		if class, ok := classOf[r.Code]; !ok || class != r.Class {
			t.Fatalf("%s is not a code of the contract's partition, or not in its class", r.Code)
		}
	}
	if r := refuse(http.StatusBadRequest, "A_CODE_THE_CONTRACT_LACKS"); r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED {
		t.Fatalf("an unknown code reads %s; want UNDETERMINED", r.Class)
	}
	if len(messages) != 9 {
		t.Fatalf("%d messages; one per class", len(messages))
	}
}

// errors.v5 AgentReasonClassCodes*: the table is the contract's partition, exactly.
func TestTheClassTableIsTheContractsPartition(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/schemas/errors.v5.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for name, def := range doc.Defs {
		class, ok := strings.CutPrefix(name, "AgentReasonClassCodes")
		if !ok {
			continue
		}
		for _, code := range def.Enum {
			want[code] = strings.ToUpper(class)
		}
	}
	if len(want) != len(classOf) {
		t.Fatalf("%d codes in the contract, %d in the table", len(want), len(classOf))
	}
	for code, class := range classOf {
		if strings.ReplaceAll(string(class), "_", "") != want[code] {
			t.Errorf("%s is %s here and %s in the contract", code, class, want[code])
		}
	}
}

// New refuses a composition with a member missing.
func TestNewRefusesAnIncompleteComposition(t *testing.T) {
	if _, err := New(Config{Enabled: true}); err == nil {
		t.Fatal("an empty composition was accepted")
	}
}
