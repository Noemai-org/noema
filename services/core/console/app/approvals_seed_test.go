package app

// UI-08 slice 4 (REQ-UI-003, REQ-TRU-017; INV-04, INV-12, AGENT-21): the stored state the approvals and actions screens read, put where the real tables hold it, and a stand-in for the core's confirmation route. The
// harness holds only _test.go files. Everything it makes is SYNTHETIC. The stand-in core is NOT the core: it checks the credential is present, records what it was sent, answers as the browser specs tell it
// to and, when it accepts, writes the answer row the real core's store would write, so that the page can show the state that follows. It never sees a token the page could.

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/settings"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The pack's labels for the packet of the contract's fixture, and one capability for the actions.
const packetLabels = `{"schema_version":"1.0","pack_id":"demo","label":"SYNTHETIC","capability":{"syn.cap.correction":"Correct an item"},"reason":{"syn.reason.differs":"The amounts differ"},` +
	`"slot_status":{"RESERVED":"Reserved"},"connector_tier":{"A":"Verified connector"},"risk_signal":{"new_payee":"New payee","high_amount":"High amount"},"actor_kind":{"AGENT":"An automated agent asked for this"}}`

func bindingOf(capability, target, intent, params, evidence, plan, policy string) string {
	s := `{"capability_id":"` + capability + `","evidence_set_hash":"` + evidence + `","intent_hash":"` + intent + `","params_hash":"` + params + `","plan_hash":"` + plan + `","policy_version":"` + policy + `","principal_id":"prn_1","target_ref":"` + target + `"}`
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// approval puts a confirmation request with its stored packet and its action (an investigation waiting for the answer) in the tenant: the contract's own fixture packet, made the tenant's. ttl is how long the
// request lives; mask is the last four of the target, one of its own, so a spec can tell its request from every other on the page. It returns the request and the action.
func (s *seeds) approval(tenant, suffix string, ttl time.Duration, mask string) (request, actionRef string) {
	s.t.Helper()
	_, here, _, _ := runtime.Caller(0) // the harness runs from another directory than the package's
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(here), "../../../../contracts/fixtures/valid/approval-packet/correction_over_threshold.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		s.t.Fatal(err)
	}
	request, actionRef = "cfr_"+suffix, "inv_"+suffix
	corr := "corr_" + suffix
	hashes := doc["hashes"].(map[string]any)
	capability := doc["action"].(map[string]any)["capability_id"].(string)
	policy := doc["policy"].(map[string]any)["policy_version"].(string)
	target := "tgt_" + suffix
	doc["tenant_id"], doc["confirmation_request_id"], doc["correlation_id"] = tenant, request, corr
	a := doc["action"].(map[string]any)
	a["capability_id"], a["summary"], a["target"] = "syn.cap.correction", "Correct the amount of an item the enterprise already handled", "item ending "+mask
	capability = "syn.cap.correction" // the request is bound to the packet's own capability
	doc["eligibility"].(map[string]any)["reason_code"] = "syn.reason.differs"
	dv := doc["value"].(map[string]any)["derivation"].([]any)
	dv[0].(map[string]any)["label"], dv[1].(map[string]any)["label"] = "Amount recorded by the enterprise", "Amount the person was charged"
	ctx := context.Background()
	c := s.w.admin
	for i, st := range []string{"", "EVALUATING", "AWAITING_CONFIRMATION"} {
		if i == 0 {
			if _, err := c.Exec(ctx, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref) VALUES ($1, $2, $3, $4, 'RECEIVED', 0, 'prn_1', 'ops', 'ses_synth01')`,
				tenant, actionRef, "recev_"+suffix, corr); err != nil {
				s.t.Fatal(err)
			}
			continue
		}
		if _, err := c.Exec(ctx, `UPDATE investigation SET state = $3, state_version = $4, updated_at = now() WHERE tenant_id = $1 AND investigation_id = $2`, tenant, actionRef, st, i); err != nil {
			s.t.Fatal(err)
		}
	}
	intent, params, plan, evidence := hashes["intent_hash"].(string), hashes["params_hash"].(string), hashes["plan_hash"].(string), hashes["evidence_set_hash"].(string)
	if _, err := c.Exec(ctx, `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref,
		params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at) VALUES ($1, $2, $3, $4, 1, 'prn_1', $5, $6, $7, $8, $9, $10, $11, $12, 'SELF', 'prn_1', now() + make_interval(secs => $13::float8))`,
		tenant, request, corr, "int_"+suffix, intent, capability, target, params, evidence, plan, policy, bindingOf(capability, target, intent, params, evidence, plan, policy), ttl.Seconds()); err != nil {
		s.t.Fatal(err)
	}
	var exp time.Time
	if err := c.QueryRow(ctx, `SELECT date_trunc('second', expires_at) FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenant, request).Scan(&exp); err != nil {
		s.t.Fatal(err)
	}
	doc["expires_at"] = exp.UTC().Format("2006-01-02T15:04:05Z")
	text, err := json.Marshal(doc)
	if err != nil {
		s.t.Fatal(err)
	}
	var pkt contracts.ApprovalPacketV2
	if err := json.Unmarshal(text, &pkt); err != nil {
		s.t.Fatalf("the packet is not the contract's: %v", err)
	}
	sum := sha256.Sum256(text)
	trust := s.packets(tenant)
	if _, err := trust.Exec(ctx, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`, tenant, request, "sha256:"+hex.EncodeToString(sum[:]), string(text)); err != nil {
		s.t.Fatal(err)
	}
	s.event(tenant, corr, "INPUT_RECEIVED", map[string]any{"channel": "text"})
	s.event(tenant, corr, "DECISION_MADE", map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "CONFIRM", "mode": "GOVERNED", "reason_codes": []string{"demo.reason.stale"}})
	s.event(tenant, corr, "CONFIRMATION_REQUESTED", map[string]any{"confirmation_request_id": request})
	return request, actionRef
}

func (s *seeds) event(tenant, corr, typ string, payload map[string]any) {
	s.t.Helper()
	version, _ := contracts.EventMinor(typ)
	s.tx(s.trust[tenant], func(ctx context.Context, tx pgx.Tx) error {
		_, err := s.rec.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-trust", Actor: "core-trust", EventType: typ, ObjectRef: "obj_" + corr + "_" + typ, SchemaVersion: version, Payload: payload})
		return err
	})
}

// verified makes the action of an approval end verified: a dispatch and an ACHIEVED verdict on the Record, as Execution and Outcome would write them.
func (s *seeds) verified(tenant, suffix string) {
	s.t.Helper()
	corr := "corr_" + suffix
	s.event(tenant, corr, "DISPATCH_ATTEMPTED", map[string]any{"attempt": 1, "capability_id": "syn.cap.correction"})
	s.event(tenant, corr, "VERDICT", map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_" + suffix, "verdict": map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_" + suffix, "receipt_id": "rcp_" + suffix,
		"predicate_result": true, "evidence_reads": []string{"evr_1"}, "verified_at": "2026-12-25T09:00:00Z"}})
	if _, err := s.w.admin.Exec(context.Background(), `UPDATE investigation SET state = 'COMPLETED', state_version = 3, updated_at = now() WHERE tenant_id = $1 AND investigation_id = $2`, tenant, "inv_"+suffix); err != nil {
		s.t.Fatal(err)
	}
}

// unknown makes the action end with an unknown outcome: a dispatch, an UNKNOWN verdict and the state that says so.
func (s *seeds) unknown(tenant, suffix string) {
	s.t.Helper()
	corr := "corr_" + suffix
	s.event(tenant, corr, "DISPATCH_ATTEMPTED", map[string]any{"attempt": 1, "capability_id": "syn.cap.correction"})
	s.event(tenant, corr, "VERDICT", map[string]any{"reason": "PREDICATE_UNKNOWN", "verification_id": "vrf_" + suffix, "verdict": map[string]any{"verdict": "UNKNOWN", "verdict_id": "ver_" + suffix, "receipt_id": "rcp_" + suffix,
		"predicate_result": nil, "evidence_reads": []string{}, "verified_at": "2026-12-25T09:00:00Z"}})
	if _, err := s.w.admin.Exec(context.Background(), `UPDATE investigation SET state = 'BLOCKED_UNKNOWN', state_version = 3, updated_at = now() WHERE tenant_id = $1 AND investigation_id = $2`, tenant, "inv_"+suffix); err != nil {
		s.t.Fatal(err)
	}
}

// stubCore is the core's confirmation route as the browser specs see it. mode: "accept" (202 and the answer row), "expired" (409 CONFIRMATION_EXPIRED), "ineligible" (403), "down" (503).
type stubCore struct {
	mu    sync.Mutex
	mode  string
	calls []stubCall
}

type stubCall struct {
	Request, Response string
	Bearer, Evidence  bool
	Audience          string // the `aud` the approval token names (read, not verified: the core's own verifier is covered by console/actions)
}

func (w *world) startCore(t *testing.T, s *seeds) *stubCore {
	t.Helper()
	sc := &stubCore{mode: "accept"}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/confirmations/{id}", func(rw http.ResponseWriter, r *http.Request) {
		var body struct {
			RequestID string `json:"request_id"`
			Response  string `json:"response"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(rw, r.Body, 4096)).Decode(&body)
		sc.mu.Lock()
		mode := sc.mode
		sc.calls = append(sc.calls, stubCall{Request: r.PathValue("id"), Response: body.Response, Bearer: strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ey"), Evidence: r.Header.Get("X-Noema-Approval-Token") != "", Audience: audienceOf(r.Header.Get("X-Noema-Approval-Token"))})
		sc.mu.Unlock()
		rw.Header().Set("Content-Type", "application/json")
		switch mode {
		case "expired":
			rw.WriteHeader(http.StatusConflict)
			_, _ = rw.Write([]byte(`{"error":{"code":"CONFIRMATION_EXPIRED","message":"This confirmation has expired.","retryable":false,"correlation_id":"corr_stub"}}`))
		case "ineligible":
			rw.WriteHeader(http.StatusForbidden)
			_, _ = rw.Write([]byte(`{"error":{"code":"APPROVER_NOT_ELIGIBLE","message":"This reply cannot be accepted.","retryable":false,"correlation_id":"corr_stub"}}`))
		case "down":
			rw.WriteHeader(http.StatusServiceUnavailable)
		default: // the answer row the real core's store writes in the same step; the stand-in writes it so the page can show what follows
			tenant := "ten_aa"
			if err := answerRow(r.Context(), w.admin, tenant, "cfe_"+strings.TrimPrefix(r.PathValue("id"), "cfr_"), r.PathValue("id"), body.Response); err != nil {
				rw.WriteHeader(http.StatusConflict)
				_, _ = rw.Write([]byte(`{"error":{"code":"IDEMPOTENCY_CONFLICT","message":"This request has already been answered.","retryable":false,"correlation_id":"corr_stub"}}`))
				return
			}
			rw.WriteHeader(http.StatusAccepted)
			_, _ = rw.Write([]byte(`{"state":"RECORDED"}`))
		}
	})
	seedPort := freePort(t)
	releasePort(seedPort)
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(seedPort))
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(w.pki.serverCrt, w.pki.serverKey)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, TLSConfig: &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })
	w.env[settings.EnvCoreURL], w.env[settings.EnvCoreCAFile], w.env[settings.EnvCoreTimeoutMS] = "https://"+ln.Addr().String(), w.pki.serverCA, "5000"
	return sc
}

// packetsForPlanted gives every request of the tenant that has no stored packet one, as Trust stores it with a request: the dashboard's set (internal/testpg/consoleseed) plants requests, answers and expiries
// for its counts and plants no packet, and the approvals screen never drops a request it cannot verify, so a list that holds one is unavailable as a whole. The packet is the contract's fixture, made the
// request's own: its tenant, request, correlation, capability, hashes, policy and deadline are the stored request's, which is what the database's agreement check demands. It returns how many it stored.
func (s *seeds) packetsForPlanted(tenant string) int {
	s.t.Helper()
	ctx := context.Background()
	type planted struct {
		id, corr, capability, intent, params, plan, evidence, policy, target string
		expires                                                              time.Time
	}
	rows, err := s.w.admin.Query(ctx, `SELECT r.confirmation_request_id, r.correlation_id, r.capability_id, r.intent_hash, r.params_hash, r.plan_hash, r.evidence_set_hash, r.policy_version, r.target_ref, date_trunc('second', r.expires_at)
		FROM confirmation_request r WHERE r.tenant_id = $1 AND NOT EXISTS (SELECT 1 FROM approval_packet p WHERE p.tenant_id = r.tenant_id AND p.confirmation_request_id = r.confirmation_request_id) ORDER BY 1`, tenant)
	if err != nil {
		s.t.Fatal(err)
	}
	var all []planted
	for rows.Next() {
		var p planted
		if err := rows.Scan(&p.id, &p.corr, &p.capability, &p.intent, &p.params, &p.plan, &p.evidence, &p.policy, &p.target, &p.expires); err != nil {
			s.t.Fatal(err)
		}
		all = append(all, p)
	}
	rows.Close()
	if rows.Err() != nil {
		s.t.Fatal(rows.Err())
	}
	_, here, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(here), "../../../../contracts/fixtures/valid/approval-packet/correction_over_threshold.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	for _, p := range all {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			s.t.Fatal(err)
		}
		doc["tenant_id"], doc["confirmation_request_id"], doc["correlation_id"] = tenant, p.id, p.corr
		doc["expires_at"] = p.expires.UTC().Format("2006-01-02T15:04:05Z")
		doc["action"].(map[string]any)["capability_id"] = p.capability
		doc["policy"].(map[string]any)["policy_version"] = p.policy
		h := doc["hashes"].(map[string]any)
		h["intent_hash"], h["params_hash"], h["plan_hash"], h["evidence_set_hash"] = p.intent, p.params, p.plan, p.evidence
		doc["eligibility"].(map[string]any)["evidence_set_hash"] = p.evidence
		a := doc["action"].(map[string]any)
		a["summary"], a["target"] = "Correct the amount of an item the enterprise already handled", "item ending "+p.target[len(p.target)-4:]
		text, err := json.Marshal(doc)
		if err != nil {
			s.t.Fatal(err)
		}
		sum := sha256.Sum256(text)
		if _, err := s.packets(tenant).Exec(ctx, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`, tenant, p.id, "sha256:"+hex.EncodeToString(sum[:]), string(text)); err != nil {
			s.t.Fatalf("the packet of %s: %v", p.id, err)
		}
	}
	return len(all)
}

// answerRow writes the answer row the real core's store writes: an ACCEPT names the stored packet's hash (the database's own check, `confirmation_answer_accept_names_packet`, refuses one that does not),
// a DECLINE names none.
func answerRow(ctx context.Context, pool *pgxpool.Pool, tenant, event, request, response string) error {
	_, err := pool.Exec(ctx, `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles, packet_hash)
		SELECT $1::text, $2::text, $3::text, $4::text, 'prn_synth_approver', ARRAY['approver'], CASE WHEN $4::text = 'ACCEPT' THEN (SELECT p.packet_hash FROM approval_packet p WHERE p.tenant_id = $1::text AND p.confirmation_request_id = $3::text) END`,
		tenant, event, request, response)
	return err
}

// packets is the tenant's own Trust login, made once for each database: the stored packet is Trust's to write (migration 0053). A test's database and its pools end with the test, so the cache is of the
// world and never of the package.
func (s *seeds) packets(tenant string) *pgxpool.Pool {
	s.t.Helper()
	packetLogins.Lock()
	defer packetLogins.Unlock()
	key := s.w.baseDSN + "|" + tenant
	if p, ok := packetLogins.m[key]; ok {
		return p
	}
	p := testpg.TenantLogin(s.t, s.w.admin, s.w.baseDSN, "trust_rw", tenant)
	if packetLogins.m == nil {
		packetLogins.m = map[string]*pgxpool.Pool{}
	}
	packetLogins.m[key] = p
	return p
}

var packetLogins struct {
	sync.Mutex
	m map[string]*pgxpool.Pool
}

// audienceOf reads the audience of a compact token without verifying it: the stand-in only reports what it was sent.
func audienceOf(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c struct {
		Aud string `json:"aud"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return ""
	}
	return c.Aud
}
