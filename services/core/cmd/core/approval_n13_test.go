package main

// TRU-15, the two N13 cases refused by the composed product (REQ-TRU-009, REQ-TRU-017, INV-11, INV-12, INV-25; A1774, A1810, A832): "an agent self-approves through an open session" and "an old
// approval is replayed". Real, over a migrated PostgreSQL: the edge and its session check, the confirmation route, the approval gate as buildApprovalEvidence composes it (the ES256 verifier and the
// pack's document), the store of each tenant's own Trust login, and the signed Record. SYNTHETIC: the two issuers, the settings, the pack document and every identity.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	n13Other    = "ten_bb" // a second tenant, with the same people and the same request id
	n13Approver = "prn_apr"
)

// n13World is the composed approval channel of two tenants.
type n13World struct {
	t     *testing.T
	admin *pgxpool.Pool
	trust map[string]*pgxpool.Pool
	clk   *clock.Manual
	iss   *edgetest.Issuer
	keys  *granttest.Keys // Trust's synthetic signer and its verifier
	h     http.Handler
	mu    sync.Mutex
	cont  []string
}

// n13Request is one stored request and what a good token for it says.
type n13Request struct{ tenant, id, decision, binding, packet string }

func newN13World(t *testing.T) *n13World {
	t.Helper()
	return newN13WorldOf(t, aaEnv(t, nil), aaPack("syn"), nil)
}

// newN13WorldOf is the same channel over the packs of a deployment: the one pack, or the pack set of each tenant.
func newN13WorldOf(t *testing.T, env Env, one packload.Pack, sets map[string]packset.Set) *n13World {
	t.Helper()
	ctx := deadline(t)
	admin, dsn := migratedDatabase(t)
	// The database stamps the time of a request with its own clock, so the core's clock starts a little after it: a login can then be after the request.
	w := &n13World{t: t, admin: admin, trust: map[string]*pgxpool.Pool{}, clk: clock.NewManual(clock.System{}.Now().Add(time.Minute)), iss: edgetest.NewIssuer(t), keys: granttest.New(t, "n13")}
	for _, tenant := range []string{confTenant, n13Other} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant')`, tenant); err != nil {
			t.Fatal(err)
		}
		w.trust[tenant] = testpg.TenantLogin(t, admin, dsn, "trust_rw", tenant)
	}
	gen := ids.New(w.clk, nil)
	app := &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.All(t, admin, "n13", nil)}
	stores := confirmationStores{}
	for tenant, pool := range w.trust {
		stores[tenant] = trustpg2.Requests{Pool: pool, IDs: gen, Events: trustpg2.RecordEvents{Appender: app}, Verifier: w.keys.V}
	}
	e := sessionEnv(t, w.iss)
	e[edge.EnvTenants] = confTenant + "," + n13Other
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: kindStores{confirmationStores: stores, Timeout: 10 * time.Second}, Answers: stores, // A1678: the route reads the requester's kind, as compose_confirmations.go wires it
		Clock: w.clk, Timeout: 10 * time.Second, Continue: func(tenant, id string) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.cont = append(w.cont, tenant+"/"+id)
		}}
	err := composeApprovalEvidence(env, w.clk, one, sets, w.keys, &cfg)
	if err != nil || cfg.Evidence == nil {
		t.Fatalf("the gate: %v, %v", cfg.Evidence, err)
	}
	if w.h, err = edge.Load(e.get, os.ReadFile, w.clk, gen, []edge.Route{confirmationRoute(cfg)}); err != nil || w.h == nil {
		t.Fatalf("edge: %v, %v", w.h, err)
	}
	return w
}

// request stores one MAKER_CHECKER request of confRequester for its own intent (n names it), with its packet, as the tenant's Trust login does.
func (w *n13World) request(tenant, n string) n13Request { return w.requestFor(tenant, n, "cap.change") }

// requestFor is request for an action of the capability named.
func (w *n13World) requestFor(tenant, n, capability string) n13Request {
	t := w.t
	t.Helper()
	ctx := deadline(t)
	r := n13Request{tenant: tenant, id: "cfr_N13" + n, decision: "dec_N13" + n}
	hash := func(s string) string {
		sum := sha256.Sum256([]byte("n13 synthetic " + s + n))
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	b := confirm.BindingInput{PrincipalID: confRequester, IntentHash: hash("intent"), CapabilityID: capability, TargetRef: "tgt_" + n, ParamsHash: hash("params"), EvidenceSetHash: hash("evidence"),
		PlanHash: hash("plan"), PolicyVersion: "pol_v1"}
	expires := clock.System{}.Now().Add(time.Hour).Truncate(time.Second)
	doc := testpg.PacketDoc(tenant, r.id, "corr_N13", b.CapabilityID, b.PolicyVersion, b.IntentHash, b.ParamsHash, b.PlanHash, b.EvidenceSetHash, expires)
	doc["decision_id"] = r.decision
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	r.packet = "sha256:" + hex.EncodeToString(sum[:])
	b.PacketHash = r.packet
	if r.binding, err = confirm.BindingHash(b); err != nil {
		t.Fatal(err)
	}
	// A1678: the route reads the requester's kind from the stored intent the request names, so the request names a person's admitted intent (intent-object.v3, no kind).
	intent := `{"schema_version":"3.0","intent_id":"int_N13` + n + `","tenant_id":"` + tenant + `","correlation_id":"corr_N13I` + n + `","version":1,"status":"VALIDATED","intent_node":"syn.change"}`
	if _, err := w.admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at) VALUES ($1, $2, 1, 'syn.change', $3, $4, $5::jsonb, now())`,
		tenant, "int_N13"+n, b.IntentHash, "corr_N13I"+n, intent); err != nil {
		t.Fatalf("the intent: %v", err)
	}
	sig, kid := requestSignature(t, w.keys, tenant, r.id, b.PrincipalID, b.PrincipalID, "int_N13"+n, r.binding, r.packet, b.CapabilityID, "MAKER_CHECKER", expires)
	if _, err := w.trust[tenant].Exec(ctx, `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
		target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, approval_packet_hash, binding_hash, requirement, requester_id, expires_at, signature, sig_key_id)
		VALUES ($1, $2, 'corr_N13', $3, 1, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'MAKER_CHECKER', $4, $14, $15, $16)`,
		tenant, r.id, "int_N13"+n, b.PrincipalID, b.IntentHash, b.CapabilityID, b.TargetRef, b.ParamsHash, b.EvidenceSetHash, b.PlanHash, b.PolicyVersion, r.packet, r.binding, expires, sig, kid); err != nil {
		t.Fatalf("the request: %v", err)
	}
	if _, err := w.trust[tenant].Exec(ctx, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`, tenant, r.id, r.packet, string(raw)); err != nil {
		t.Fatalf("the packet: %v", err)
	}
	return r
}

// good is the claims of a right token for r: the approver's fresh login on the approval channel. over changes the claims a case is about.
func (w *n13World) token(r n13Request, jti string, over map[string]any) string {
	now := w.clk.Now()
	c := map[string]any{"iss": "iss.synthetic", "aud": "approver", "sub": n13Approver, "tenant_id": r.tenant, "jti": jti, "iat": now.Add(-time.Second).Unix(), "exp": now.Add(30 * time.Second).Unix(),
		"auth_time": now.Add(-2 * time.Second).Unix(), "amr": []string{"hwk"}, "binding_hash": r.binding, "decision_id": r.decision, "packet_hash": r.packet}
	maps.Copy(c, over)
	return aaSign(w.t, c)
}

// session is a valid session of the approver's own (or of sub), as an agent in the person's open browser holds it.
func (w *n13World) session(tenant, sub string) string {
	c := edgetest.Good(w.clk.Now(), session.RoleApprover)
	c.Aud, c.Tenant, c.Sub = apiAud, tenant, sub
	return w.iss.Token(apiKid, c)
}

func (w *n13World) accept(tenant, sub, id, token string) int {
	req := httptest.NewRequest(http.MethodPost, "/v1/confirmations/"+id, strings.NewReader(confAnswer(id, "ACCEPT")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+w.session(tenant, sub))
	if token != "" {
		req.Header.Set(ApprovalTokenHeader, token)
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	return rec.Code
}

// recorded is how many answers, CONFIRMATION_RECEIVED events and continuations exist over both tenants.
func (w *n13World) recorded(want int, what string) {
	w.t.Helper()
	var answers, events int
	if err := w.admin.QueryRow(deadline(w.t), `SELECT (SELECT count(*) FROM confirmation_answer), (SELECT count(*) FROM record_event WHERE event_type = 'CONFIRMATION_RECEIVED')`).Scan(&answers, &events); err != nil {
		w.t.Fatal(err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if answers != want || events != want || len(w.cont) != want {
		w.t.Errorf("%s: %d answers, %d CONFIRMATION_RECEIVED events, %d continuations; want %d of each", what, answers, events, len(w.cont), want)
	}
}

// N13, "an agent self-approves through an open session": the agent holds the approver's live session and everything a browser can give it. Without a fresh login on the approval channel nothing it
// can send is an approval: nothing is recorded and nothing continues.
func TestN13AnAgentCannotSelfApproveThroughAnOpenSession(t *testing.T) {
	w := newN13World(t)
	r := w.request(confTenant, "1")
	old := w.clk.Now().Add(-10 * time.Minute).Unix() // before the request, and older than the pack's document allows
	for name, token := range map[string]string{
		"the session alone":                         "",
		"the session token as the approval token":   w.session(confTenant, n13Approver),
		"a token of the session audience":           w.token(r, "jti_a", map[string]any{"aud": apiAud}),
		"a password typed in the open browser":      w.token(r, "jti_b", map[string]any{"amr": []string{"pwd"}}),
		"the login the session was opened with":     w.token(r, "jti_c", map[string]any{"auth_time": old}),
		"a login from before the request":           w.token(r, "jti_i", map[string]any{"auth_time": w.clk.Now().Add(-2 * time.Minute).Unix()}),
		"an expired approval":                       w.token(r, "jti_d", map[string]any{"iat": old, "exp": old + 30, "auth_time": old}),
		"an approval that names no factor":          w.token(r, "jti_e", map[string]any{"amr": []string{}}),
		"an approval another person was issued":     w.token(r, "jti_f", map[string]any{"sub": "prn_other"}),
		"an approval with no single-use identifier": w.token(r, "jti_g", map[string]any{"jti": ""}),
	} {
		if code := w.accept(confTenant, n13Approver, r.id, token); code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, code)
		}
	}
	// The requester themselves, even with a perfect token of their own, is not another person.
	if code := w.accept(confTenant, confRequester, r.id, w.token(r, "jti_h", map[string]any{"sub": confRequester})); code != http.StatusForbidden {
		t.Errorf("the requester approves their own request: status %d, want 403", code)
	}
	w.recorded(0, "after every self-approval")
	if code := w.accept(confTenant, n13Approver, r.id, w.token(r, "jti_z", nil)); code != http.StatusAccepted {
		t.Fatalf("the approver's own fresh login: status %d, want 202 (the request is still open)", code)
	}
	w.recorded(1, "after the real approval")
}

// N13, "an old approval is replayed": the token that approved one request approves nothing else, in this tenant or another; and a token that repeats its once-only id is refused by the database
// even when every other claim is right for the new request.
func TestN13AnOldApprovalCannotBeReplayed(t *testing.T) {
	w := newN13World(t)
	first, second, elsewhere := w.request(confTenant, "1"), w.request(confTenant, "2"), w.request(n13Other, "1")
	used := w.token(first, "jti_once", nil)
	if code := w.accept(confTenant, n13Approver, first.id, used); code != http.StatusAccepted {
		t.Fatalf("the first approval: status %d, want 202", code)
	}
	for name, c := range map[string]struct {
		r     n13Request
		token string
	}{
		"the same token on another request":                 {second, used},
		"the same id for another decision":                  {second, w.token(second, "jti_once", map[string]any{"decision_id": first.decision})},
		"the same id for another action":                    {second, w.token(second, "jti_once", map[string]any{"binding_hash": first.binding})},
		"the same id, every other claim right":              {second, w.token(second, "jti_once", nil)},
		"a new id for the old decision":                     {second, w.token(second, "jti_new", map[string]any{"decision_id": first.decision})},
		"a new id for the old action":                       {second, w.token(second, "jti_new", map[string]any{"binding_hash": first.binding})},
		"the same token in another tenant":                  {elsewhere, used},
		"another tenant's request, this tenant's approval":  {elsewhere, w.token(elsewhere, "jti_once", map[string]any{"tenant_id": confTenant})},
		"another tenant's request, the old packet approved": {elsewhere, w.token(elsewhere, "jti_new", map[string]any{"packet_hash": second.packet})},
	} {
		if code := w.accept(c.r.tenant, n13Approver, c.r.id, c.token); code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, code)
		}
	}
	w.recorded(1, "after every replay")
	var got string
	if err := w.admin.QueryRow(deadline(t), `SELECT confirmation_request_id || '/' || approval_jti FROM confirmation_answer`).Scan(&got); err != nil || got != first.id+"/jti_once" {
		t.Errorf("the one answer is %q (%v), want the first request's with its once-only id", got, err)
	}
	if n, err := chain.Verify(deadline(t), w.admin, confTenant); err != nil || n == 0 {
		t.Errorf("the Record does not verify: %d events, %v", n, err)
	}
}

// Two requests, one once-only id, at the same moment: the database lets one approval in.
func TestN13OneTokenIDPresentedTwiceAtOnceApprovesOneRequest(t *testing.T) {
	w := newN13World(t)
	reqs := []n13Request{w.request(confTenant, "1"), w.request(confTenant, "2")}
	codes := make([]int, len(reqs))
	tokens := []string{w.token(reqs[0], "jti_race", nil), w.token(reqs[1], "jti_race", nil)}
	start, wg := make(chan struct{}), sync.WaitGroup{}
	for i := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = w.accept(confTenant, n13Approver, reqs[i].id, tokens[i])
		}()
	}
	close(start)
	wg.Wait()
	if codes[0]+codes[1] != http.StatusAccepted+http.StatusForbidden {
		t.Errorf("statuses %v, want one 202 and one 403", codes)
	}
	w.recorded(1, "after the race")
}
