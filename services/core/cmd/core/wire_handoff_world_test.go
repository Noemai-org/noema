package main

// EXE-18: the real-stack rig of a handoff's delivery (REQ-TRU-010, REQ-EXE-001, REQ-EXE-006, REQ-EXE-010, REQ-VER-001; INV-03, INV-04, INV-12, INV-17; A1853, A1869, A1900). Real: a migrated PostgreSQL
// and every tenant login; the plan source, the pins, the tier gate over a signed qualification record, the Controller, the handoff's route and read-back, the Outcome verifier, the couriers and the sweep,
// each as the composition builds it; the destination, a simulator with its own faults. A stand-in plays Trust's evaluation: it forms the plan with the composition's own Planner, signs a real grant and
// records it with its ALLOW as trust_rw does. It decides nothing. All data is SYNTHETIC (AGENT-25): everything here is "tested against a simulator".

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	whdConnector = "synthetic_channel" // the connector toChannel names
	whdPolicy    = "pol_synthetic"
	whdKey       = "k_whd"
)

// whdTarget is what the matter is about: a resource of the pack's own kind.
var whdTarget = packResourceKind + ":txnsynth1"

// whdPack is chsPack with what a pack needs for its delivery to be proven: the evidence entity, the outcome that reads it by the handoff's reference, and the binding. The pack file is not touched.
func whdPack(t *testing.T) *trustpack.Pack {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(chsPack(t).PackBytes(), &m); err != nil {
		t.Fatal(err)
	}
	add := func(member string, v any) { m[member] = append(m[member].([]any), v) }
	template := func(member string) map[string]any {
		raw, _ := json.Marshal(m[member].([]any)[0])
		var c map[string]any
		_ = json.Unmarshal(raw, &c)
		return c
	}
	outcome, source := firstPackID("outcome.handoff_arrived_synthetic"), firstPackID("src.handoff_synthetic")
	src := template("evidence_sources")
	src["source_id"], src["display_name"], src["authoritative_for"], src["corroborating_for"], src["never_authoritative_for"] = source, "SYNTHETIC desk", []any{"handoff_arrival"}, []any{}, []any{}
	add("evidence_sources", src)
	add("evidence_descriptors", map[string]any{"entity": "handoff", "source": source, "fields": map[string]any{"handoff_ref": map[string]any{"type": "Reference"}}})
	m["predicate_variables"].(map[string]any)["handoff_ref"] = map[string]any{"type": "Reference"}
	def := template("outcome_definitions")
	def["outcome_id"], def["success_predicate"], def["intermediate_states"], def["settle_window_seconds"] = outcome, "exists(handoff where handoff.handoff_ref == handoff_ref)", []any{}, 0
	def["verification_sources"] = []any{map[string]any{"source": source, "priority": 1}}
	delete(def, "sla")
	add("outcome_definitions", def)
	add("outcome_bindings", map[string]any{"capability_id": chsDelivery(), "outcome_id": outcome, "subject_variable": "handoff_ref", "variables": map[string]any{"handoff_ref": "PLAN_PARAM:handoff_ref"},
		"disclosure": map[string]any{"handoff_ref": "VERBATIM"}, "retry_safety": "QUERYABLE_BY_KEY"})
	policy := m["policy"].(map[string]any) // the tenant's policy permits the delivery: without a rule Trust refuses it as it refuses any write
	policy["rules"] = append(policy["rules"].([]any), map[string]any{"rule_id": policy["policy_id"].(string) + ".default.permit_handoff", "class": "DEFAULT", "evaluation_time": "AT_DECISION",
		"applies_to": []any{chsDelivery()}, "condition": "true", "effect": "PERMIT", "reason_code": firstPackID("reason.permitted")})
	for _, c := range m["capabilities"].([]any) {
		if c := c.(map[string]any); c["capability_id"] == chsDelivery() {
			c["expected_outcome"], c["verification"] = outcome, map[string]any{"method": "independent_read", "source": source}
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	v := tiVerified(t)
	p, err := trustpack.LoadVerifiedWithLimits(raw, v.ActionGraphs, v.Limits)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// whdWorld is the stack of one tenant.
type whdWorld struct {
	*endWorld
	trust *whdTrust
	parts *executionParts
	pack  *trustpack.Pack
	env   Env
	keys  *crypto.KeyRing
	deps  composeDeps
	log   *memoLog
	// service is Trust's own service (wire_handoff_trust_test.go). Nil: the stand-in answers.
	service *intake.Service
	asked   handoffTrust // the composed courier's Trust over it
}

type memoLog struct{ lines []string }

func (l *memoLog) Write(p []byte) (int, error) {
	l.lines = append(l.lines, string(p))
	return len(p), nil
}

// newWhdWorld builds the stack over the connectors the loader gives, for a tenant whose setting names whdConnector.
func newWhdWorld(t *testing.T, connectors HandoffConnectors) *whdWorld {
	t.Helper()
	outDir := outcomeKeyDir(t)
	outRing, err := signing.LoadRing(outcomeIdentity, outDir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := &whdWorld{endWorld: newEndWorldWith(t, outRing), pack: whdPack(t), log: &memoLog{}}
	execRing := signingtest.Ring(t, 1)
	signingtest.Register(t, w.admin, execRing)
	pool := func(role string) map[string]*pgxpool.Pool {
		return map[string]*pgxpool.Pool{endTenant: testpg.TenantLogin(t, w.admin, w.dsn, role, endTenant)}
	}
	w.parts = &executionParts{Receipts: execRing, ExecutionPools: pool("execution_rw"), OutcomePools: map[string]*pgxpool.Pool{endTenant: w.out}}
	w.keys = crypto.NewKeyRing(map[string][]byte{whdKey: []byte("synthetic-exe18-grant-key-not-a-secret")})
	unused := filepath.Join(t.TempDir(), "unused") // the case system is configured, for the pack binds it, and never reached here
	if err := os.WriteFile(unused, []byte("SYNTHETIC-unused\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := envMap{caseread.EnvURL: "http://127.0.0.1:9", caseread.EnvReadTokenFile: unused, EnvExplainerCaseCapability: firstPackID("cap.create_escalation_case"),
		EnvVerifierRecordCapability: firstPackID("cap.record_investigation_evidence"), EnvOutcomeKeyDir: outDir, EnvOutcomeKeyMaxActive: "1", EnvOutcomeReadBackoffs: "10,20", EnvOutcomeReadMaxPages: "5",
		EnvOutcomeRollbackTimeout: "5000", EnvOutcomeVerifyTimeout: "30000", EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3",
		EnvTrustDBTimeout: "5000", EnvOutcomeWatchRollbackTimeoutMS: "5000"}
	w.env = Env{Getenv: env.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	w.deps = composeDeps{Pack: func(Env) (*trustpack.Pack, error) { return w.pack, nil }, HandoffConnectors: connectors}
	t.Cleanup(func() { w.tell(t) })
	w.trust = newWhdTrust(t, w, pool("trust_rw")[endTenant])
	w.admit(t, endCorrelation, "int_synth01")
	w.mode(t, 0, "GOVERNED")
	w.boot(t)
	return w
}

// boot builds the process anew from the settings, as a second start of the core does: only the database and the destination keep anything.
func (w *whdWorld) boot(t *testing.T) {
	t.Helper()
	clk := clock.System{}
	gen := ids.New(clk, nil)
	delivers, err := servedDeliveries(w.env, w.deps.Pack, nil)
	if err != nil {
		t.Fatal(err)
	}
	seams, effects, gaps, err := completeHandoffSeams(handoffSeamsIn{Env: w.env, Clock: clk, Parts: w.parts, Deliveries: delivers, Connectors: w.deps.HandoffConnectors}, writePathSeams{})
	if err != nil || len(gaps) > 0 {
		t.Fatalf("handoff seams: %v %v", gaps, err)
	}
	seams, gaps, err = completeVerifierSeam(w.env, verifierIn{Parts: w.parts, Clock: clk, IDs: gen, Pack: w.deps.Pack, Effects: effects}, seams)
	if err != nil || len(gaps) > 0 || seams.Verifier == nil {
		t.Fatalf("verifier: %v %v", gaps, err)
	}
	plans, err := planSourceOfPack(writePathIn{Parts: w.parts}, w.pack, 256, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := stepParamPolicyFromPack(w.pack.PackBytes())
	if err != nil {
		t.Fatal(err)
	}
	side, err := buildExecutionSide(w.env, w.parts, executionSeams{Clock: clk, IDs: gen, Keys: w.keys, QualKeys: w.trust.qual, Dispatcher: seams.Dispatcher, Revalidator: seams.Revalidator, Intents: rcvIntents{},
		Plans: plans, StepParams: policy, Verifier: seams.Verifier})
	if err != nil || len(side.Gaps) > 0 {
		t.Fatalf("execution side: %v %v", err, side)
	}
	service := w.service
	if service == nil {
		service = &intake.Service{}
	}
	couriers, gaps, err := composeCouriers(couriersIn{Env: w.env, Clock: clk, Deps: w.deps, Side: side, Parts: TrustParts{Service: service},
		C: Components{AccessLog: slog.New(slog.NewTextHandler(w.log, nil)), TrustLogins: map[string]*pgxpool.Pool{endTenant: w.trust.pool}, Ports: orchestrator.Ports{Recorder: w.ends.rec}}})
	if err != nil || len(gaps) > 0 || couriers[endTenant] == nil {
		t.Fatalf("couriers: %v %v %v", couriers, gaps, err)
	}
	if w.service == nil {
		couriers[endTenant].Trust = w.trust
	} else {
		w.asked = couriers[endTenant].Trust.(handoffTrust)
	}
	late := &lateCouriers{}
	late.set(couriers)
	w.arrivals = handoffArrivals{Couriers: late, Ends: w.ends,
		Verifiers: map[string]*handoff.Verifier{endTenant: {Pool: w.out, Rec: w.rec, Delivers: handoffDeliverers(deliveryIDs(delivers)), RollbackTimeout: 5 * time.Second}}}
}

// admit stores an admitted intent for the correlation, whose one resource is resolved, as the Interpreter stores it: the contract's own fixture with this world's identifiers.
func (w *whdWorld) admit(t *testing.T, corr, intent string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(rcvRepoRoot(), "contracts", "fixtures", "valid", "intent-object.v3", "sot_example.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc, head map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // a canonical document holds no float
	if dec.Decode(&doc) != nil || json.Unmarshal(w.pack.PackBytes(), &head) != nil {
		t.Fatal("the fixture or the pack does not decode")
	}
	doc["tenant_id"], doc["intent_id"], doc["correlation_id"], doc["ambiguity_flags"] = endTenant, intent, corr, []any{}
	doc["pack"] = map[string]any{"pack_id": head["pack_id"], "pack_version": head["pack_version"]}
	doc["principal"].(map[string]any)["principal_id"] = "usr_01"
	doc["slots"] = map[string]any{"subject_resource": map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": whdTarget},
		"question_type": map[string]any{"type": "Reference", "value": "STATUS"}} // a question that asks for no write; the handoff is the only one
	whdNode := doc["intent_node"].(string)
	canon, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := crypto.HashOf(json.RawMessage(canon))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(endCtx(t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, 1, $7)`, endTenant, intent, whdNode, hash, corr, string(canon), whdTarget); err != nil {
		t.Fatalf("admit: %v", err)
	}
	w.trust.intents[corr] = whdIntent{id: intent, hash: hash, node: whdNode}
}

// mode makes the next version of the delivery's own mode setting through the control plane's one function.
func (w *whdWorld) mode(t *testing.T, current int, mode string) {
	t.Helper()
	if _, err := w.adm.Exec(endCtx(t), `SELECT capability_mode_apply_t($1, '', $2, true, $3, NULL, NULL, $4, now())`, chsDelivery(), current, mode, endOperator); err != nil {
		t.Fatalf("mode: %v", err)
	}
}

// qualify provisions a signed record of whdConnector's handoff command, as the operator would.
func (w *whdWorld) qualify(t *testing.T, connectorID string, passed bool, valid time.Duration, missing ...contracts.ConnectorQualificationRecordV1MissingGuaranteesItem) {
	t.Helper()
	now := clock.System{}.Now().UTC()
	lag := int64(1)
	rec := contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.2", ConnectorId: connectorID, Command: connector.HandoffCommand, Tier: "C", SafetyChecksPassed: &passed,
		QualifiedAt: contracts.CommonV1Timestamp(now.Add(-time.Hour).Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(now.Add(valid).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 1, RetryHorizonSeconds: 1, DedupWindowSeconds: 1, LagBoundSeconds: &lag},
		MissingGuarantees: append([]contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, missing...), KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))}
	raw, err := w.trust.seal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.adm.Exec(endCtx(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
		t.Fatalf("provision: %v", err)
	}
}

// handOff plants an investigation that is ESCALATING and Trust's ESCALATE for it, and returns the handoff's reference.
func (w *whdWorld) handOff(t *testing.T, inv, suffix string) string {
	t.Helper()
	w.seed(t, inv, endCorrelation, "ESCALATING")
	in := w.trust.intents[endCorrelation]
	if _, err := w.trust.pool.Exec(endCtx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, $3::jsonb || '{"outcome":"ESCALATE","reason_codes":["INSUFFICIENT_EVIDENCE"]}', 'ESCALATE', $4, '[]', 'k1', 'aa')`, "dec_"+suffix, endTenant,
		testpg.DecisionDocJSON("dec_"+suffix, endTenant, in.hash, whdPolicy+"@1.0", endCorrelation), in.hash); err != nil {
		t.Fatalf("store the disposition: %v", err)
	}
	return w.decide(t, endCorrelation, suffix, toChannel, map[string]any{"mode": "GOVERNED"})
}

// rounds runs the sweep the given number of times. A round of a delivery that ends without proof is no error.
func (w *whdWorld) rounds(t *testing.T, n int) {
	t.Helper()
	for range n {
		w.sweep(t, 10)
	}
}

func (w *whdWorld) alert(t *testing.T, ref string) string {
	t.Helper()
	var s string
	if err := w.admin.QueryRow(endCtx(t), `SELECT coalesce((SELECT status FROM handoff_alert WHERE tenant_id = $1 AND handoff_ref = $2), '')`, endTenant, ref).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// tell logs, for a failed test, what the Record says of the run.
func (w *whdWorld) tell(t *testing.T) {
	if !t.Failed() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := w.admin.Query(ctx, `SELECT event_type || ' ' || object_ref || ' ' || payload::text FROM record_event WHERE tenant_id = $1 ORDER BY seq`, endTenant)
	if err != nil {
		t.Log(err)
		return
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	t.Log(strings.Join(lines, "\n"), err)
	t.Log(strings.Join(w.log.lines, ""))
}

func (w *whdWorld) events(t *testing.T, kind string) (n int) {
	t.Helper()
	if err := w.admin.QueryRow(endCtx(t), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2`, endTenant, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type whdIntent struct{ id, hash, node string }

// whdTrust is the stand-in for Trust's evaluation. It implements delivery.Trust.
type whdTrust struct {
	t       *testing.T
	pool    *pgxpool.Pool
	rec     *chain.Appender
	keys    *crypto.KeyRing
	qual    connector.SignatureVerifier
	seal    func(contracts.ConnectorQualificationRecordV1) ([]byte, error)
	planner intake.Planner
	intents map[string]whdIntent
	n       int
	stopped bool // the tenant's kill switch: Trust issues nothing
	life    time.Duration
}

var _ delivery.Trust = (*whdTrust)(nil)

func newWhdTrust(t *testing.T, w *whdWorld, pool *pgxpool.Pool) *whdTrust {
	t.Helper()
	s, v := rcvQualKeys(t)
	if _, err := pool.Exec(endCtx(t), `INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, published_at, document_hash)
		VALUES ($1, $2, '1.0', policy_version_key('1.0'), 'adm_synthetic', now() - interval '1 hour', 'sha256:' || repeat('4', 64))`, endTenant, whdPolicy); err != nil {
		t.Fatal(err)
	}
	pools := trustport.PoolsOf(map[string]*pgxpool.Pool{endTenant: pool})
	stored, err := trustport.NewStoredIntents(pools, w.pack.PackBytes(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := newPoolDocuments(pools, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	planner, missing, err := buildPlanner(plannerInputs{Pack: w.pack, Intents: stored, Docs: docs, MaxTextBytes: 256})
	if err != nil || len(missing) > 0 {
		t.Fatalf("planner: %v %v", missing, err)
	}
	return &whdTrust{planner: planner, t: t, pool: pool, keys: w.keys, qual: v, seal: s.Seal, intents: map[string]whdIntent{}, life: time.Hour,
		rec: w.rec}
}

// Ask issues one ALLOW and its one grant for the delivery, exactly as trust_rw stores them.
func (s *whdTrust) Ask(ctx context.Context, h delivery.Handoff) (delivery.Answer, error) {
	if s.stopped {
		return delivery.Answer{Ended: delivery.Held}, nil
	}
	in, ok := s.intents[h.CorrelationID]
	if !ok {
		return delivery.Answer{}, fmt.Errorf("no synthetic intent for %s", h.CorrelationID)
	}
	facts := chgFacts()
	facts[intake.HandoffRefFact], facts[intake.HandoffDecisionFact] = h.Ref, h.DecisionID()
	plan, err := s.plan(in, facts)
	if err != nil {
		return delivery.Answer{}, err
	}
	s.n++
	decision, grant := fmt.Sprintf("dec_whdallow%04d", s.n), fmt.Sprintf("grt_whd%04d", s.n)
	now := clock.System{}.Now().UTC()
	policy := whdPolicy + "@1.0"
	g := controller.Grant{SchemaVersion: "1.0", GrantID: grant, DecisionID: decision, PrincipalID: "usr_01", IntentHash: in.hash, CapabilityID: chsDelivery(), TargetRef: whdTarget,
		ParamsHash: plan.Steps[0].ParamsHash, EvidenceSetHash: g2pHash(2), PlanHash: plan.Hash, PlanStep: 0, PolicyVersion: policy, PackVersion: "synthetic@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339),
		ExpiresAt: now.Add(s.life).Format(time.RFC3339), Nonce: fmt.Sprintf("n_whd%04d", s.n), SingleUse: true, TenantID: h.TenantID, CorrelationID: h.CorrelationID}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return delivery.Answer{}, err
	}
	sig, err := s.keys.SignWith(whdKey, crypto.GrantSigningMessage(canon))
	if err != nil {
		return delivery.Answer{}, err
	}
	factsJSON, err := json.Marshal(facts)
	if err != nil {
		return delivery.Answer{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return delivery.Answer{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, disposition_decision_id, intent_hash, policy_versions_json, sig_key_id, sig_value)
			VALUES ($1, $2, $3::jsonb || jsonb_build_object('disposition_decision_id', $5::text, 'intent_id', $6::text, 'pack_version', 'synthetic@1'), 'ALLOW', $5, $4, '[]', 'k1', 'aa')`,
			[]any{decision, h.TenantID, testpg.DecisionDocJSON(decision, h.TenantID, in.hash, policy, h.CorrelationID), in.hash, h.DecisionID(), in.id}},
		{`INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts, sla_phase) VALUES ($1, $2, jsonb_build_array($3::text), '{}', $4::jsonb, 'NOT_STARTED')`,
			[]any{h.TenantID, decision, chsDelivery(), string(factsJSON)}},
		{`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value) VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1.0', $7, $8, $9)`,
			[]any{grant, h.TenantID, decision, g.Nonce, string(canon), whdPolicy, g.ExpiresAt, whdKey, sig}},
		{`INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1, $2, $3, '', 1, 'GOVERNED')`, []any{h.TenantID, grant, chsDelivery()}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			return delivery.Answer{}, err
		}
	}
	if err := s.say(ctx, tx, h, "DECISION_MADE", decision, map[string]any{"decision_id": decision, "decision_outcome": "ALLOW", "disposition_decision_id": h.DecisionID()}); err != nil {
		return delivery.Answer{}, err
	}
	if err := s.say(ctx, tx, h, "GRANT_ISSUED", grant, map[string]any{"grant_id": grant, "decision_id": decision, "capability_id": chsDelivery(), "plan_step": 0, "expires_at": g.ExpiresAt}); err != nil {
		return delivery.Answer{}, err
	}
	return delivery.Answer{DecisionID: decision, GrantID: grant}, tx.Commit(ctx)
}

func (s *whdTrust) say(ctx context.Context, tx pgx.Tx, h delivery.Handoff, kind, object string, payload map[string]any) error {
	minor, _ := contracts.EventMinor(kind)
	_, err := s.rec.Append(ctx, tx, chain.Event{TenantID: h.TenantID, CorrelationID: h.CorrelationID, WrittenBy: "core-trust", Actor: "core-trust", EventType: kind, ObjectRef: object, SchemaVersion: minor, Payload: payload})
	return err
}

// plan forms the delivery's plan with the composition's own Planner over the stored intent.
func (s *whdTrust) plan(in whdIntent, facts map[string]string) (intake.Plan, error) {
	return s.planner.Plan(s.t.Context(), intake.PlanRequest{TenantID: endTenant, IntentID: in.id, IntentVersion: 1, IntentHash: in.hash, IntentNode: in.node, WriteRequired: true, Capabilities: []string{chsDelivery()}, Facts: facts})
}
