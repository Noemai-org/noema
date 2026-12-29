package main

// The world of the composed tripwire tests (EXE-13). Real: a migrated PostgreSQL with each tenant's own logins, the Execution side as buildExecutionSide composes it (Controller, grant store, binder,
// tripwire), core-execution's Record writer, and the pack loader over a pack's pinned limits files. Stand-ins: Trust (it signs and stores each grant as trust_rw would), the plan and the target, which
// refuses a write whose version is old when the test tells it to. All data and every rule are SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

const (
	twA, twB  = "ten_twa", "ten_twb"
	twPolicy  = "pol_tw"
	twKey     = "trust.ed25519.1"
	twDocPath = "synthetic/limits/tripwires.json"
	twPoll    = 20 * time.Millisecond
)

// twCap and twOther are two capabilities the tests' pack registers and may call, whichever pack it is.
var twCap, twOther = twTwoCapabilities()

func twTwoCapabilities() (string, string) {
	p, err := trustpack.LoadPack(os.DirFS(tiRoot()), "fintech_v1.json")
	if err != nil {
		return "", ""
	}
	reg, err := p.Registry()
	if err != nil {
		return "", ""
	}
	var ids []string
	for _, id := range reg.IDs() {
		if _, err := reg.Callable(id); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) < 2 {
		return "", ""
	}
	return ids[0], ids[1]
}

// twClock is real time; a retry wait is short.
type twClock struct{ clock.System }

func (twClock) After(time.Duration) <-chan time.Time { return time.After(twPoll) }

// twDoc is a SYNTHETIC tripwire document of the pack with one rule on twCap: threshold two, from two different principals.
func twDoc(packID, rule string) string {
	return `{"schema_version":"1.0","pack_id":"` + packID + `","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic test values, not Founder values","rules":[` +
		`{"id":"` + rule + `","signal":"STALE_VERSION_REJECTIONS","threshold":2,"window_ms":3600000,"scope":{"kind":"CAPABILITY","key":"` + twCap + `"},"distinct_principals":2}]}`
}

// twPack is the synthetic pack of the tests with the documents pinned among its limits files, and its id.
func twPack(t *testing.T, limits func(packID string) map[string]string) *trustpack.Pack {
	t.Helper()
	v := tiVerified(t)
	id, _, _ := strings.Cut(wpRef(t), "@")
	raw := map[string][]byte{}
	for name, doc := range limits(id) {
		raw[name] = []byte(doc)
	}
	p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func wpRef(t *testing.T) string {
	t.Helper()
	p, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	return p.Ref()
}

// twRules are the rules of a tenant served by the pack with this one document.
func twRules(t *testing.T, doc func(packID string) string) tripwireRules {
	t.Helper()
	p := twPack(t, func(id string) map[string]string { return map[string]string{twDocPath: doc(id)} })
	return tripwireRulesOf(twCtx(t), []*trustpack.Pack{p})
}

func twRule(name string) func(string) string {
	return func(id string) string { return twDoc(id, name) }
}

// twLog is the core's log, safe to read while a goroutine writes.
type twLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *twLog) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *twLog) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

type twWorld struct {
	admin *pgxpool.Pool
	pools map[string]*pgxpool.Pool // role|tenant
	keys  *sigtest.Ring
	side  *executionSide
	log   *twLog
	// verifier is the Record verifier's own login.
	verifier *pgxpool.Pool
	parts    *executionParts
	seams    executionSeams

	mu         sync.Mutex
	plans      map[string]controller.PlanStep
	dispatched []string
	stale      map[string]bool // the tenants whose target refuses the version
	n          int
}

func twCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return c
}

func (w *twWorld) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}

func (w *twWorld) Plan(_ context.Context, g controller.Grant) (controller.PlanStep, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.plans[g.GrantID], nil
}

func (w *twWorld) Bound(string) (map[string]controller.ParamHandling, error) { return nil, nil }

func (w *twWorld) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	return controller.Revalidation{Passed: true}, nil
}

// Dispatch is the target: it refuses an old version, or acknowledges.
func (w *twWorld) Dispatch(_ context.Context, r controller.DispatchRequest) controller.TransportResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dispatched = append(w.dispatched, r.GrantID)
	if w.stale[r.TenantID] {
		return controller.TransportResult{Class: controller.TransportVersionConflict, RawCode: "409"}
	}
	return controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "ack_" + r.GrantID, RawCode: "200"}
}

func (w *twWorld) reached(grant string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, g := range w.dispatched {
		if g == grant {
			return true
		}
	}
	return false
}

// newTwWorld builds and starts the Execution side with each tenant's rules.
func newTwWorld(t *testing.T, rules map[string]tripwireRules) *twWorld {
	t.Helper()
	ctx := twCtx(t)
	admin, dsn := migratedDatabase(t)
	w := &twWorld{admin: admin, pools: map[string]*pgxpool.Pool{}, plans: map[string]controller.PlanStep{}, stale: map[string]bool{}, log: &twLog{},
		keys: sigtest.Synthetic("tripwire", twKey)}
	ring := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, ring)
	w.parts = &executionParts{Receipts: ring, ExecutionPools: map[string]*pgxpool.Pool{}, OutcomePools: map[string]*pgxpool.Pool{}}
	for _, tenant := range []string{twA, twB} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant')`, tenant); err != nil {
			t.Fatal(err)
		}
		for _, role := range []string{"execution_rw", "trust_rw"} {
			w.pools[role+"|"+tenant] = testpg.TenantLogin(t, admin, dsn, role, tenant)
		}
		w.pools["admin|"+tenant] = testpg.EmitterLogin(t, admin, dsn, tenant, "admin")
		governedModes(t, w.pools["admin|"+tenant], twCap, twOther)
		provisionTier(t, w.pools["admin|"+tenant], tenant, twConnector, twCommand) // every write goes through the tier gate (EXE-16, A2312)
		w.parts.ExecutionPools[tenant] = w.pools["execution_rw|"+tenant]
		polHash := "sha256:" + strings.Repeat("4", 64)
		if err := testpg.PublishPolicyAt(t, admin, tenant, twPolicy, "1.0", &polHash, clock.System{}.Now().Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	w.verifier = testpg.VerifierLogin(t, admin, dsn)
	_, qv := rcvQualKeys(t)
	w.seams = executionSeams{Clock: twClock{}, IDs: ids.New(twClock{}, nil), Keys: w.keys.Authoriser(), QualKeys: qv, Dispatcher: w, Revalidator: w, Intents: w, Plans: w, StepParams: w,
		Tripwires: rules, Log: slog.New(slog.NewJSONHandler(w.log, nil))}
	w.build(t)
	stop := w.side.startTripwires(context.Background())
	t.Cleanup(stop)
	return w
}

// build makes the side and does not start it.
func (w *twWorld) build(t *testing.T) {
	t.Helper()
	env := envMap{EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3"}
	side, err := buildExecutionSide(Env{Getenv: env.get}, w.parts, w.seams)
	if err != nil || len(side.Gaps) > 0 {
		t.Fatalf("execution side: %v %+v", err, side)
	}
	w.side = side
}

// issue stores a signed grant of the tenant, as trust_rw would.
func (w *twWorld) issue(t *testing.T, tenant, principal, capability string) string {
	t.Helper()
	w.mu.Lock()
	w.n++
	n := w.n
	w.mu.Unlock()
	params := map[string]any{"synthetic": "value"}
	ph, err := crypto.HashOf(params)
	if err != nil {
		t.Fatal(err)
	}
	now := twClock{}.Now().UTC()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_tw%04d", n), DecisionID: fmt.Sprintf("dec_tw%04d", n), PrincipalID: principal, IntentHash: rcvHash(1), CapabilityID: capability,
		TargetRef: "syn.record:R" + fmt.Sprint(n), ParamsHash: ph, EvidenceSetHash: rcvHash(2), PlanHash: rcvHash(3), PlanStep: 1, PolicyVersion: twPolicy + "@1.0", PackVersion: "syn@1",
		NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339), Nonce: fmt.Sprintf("n_tw%04d", n), SingleUse: true, TenantID: tenant, CorrelationID: fmt.Sprintf("corr_tw%04d", n)}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := w.keys.SignWith(twKey, crypto.GrantSigningMessage(canon))
	if err != nil {
		t.Fatal(err)
	}
	pool := w.pools["trust_rw|"+tenant]
	if err := testpg.AdmitIntent(twCtx(t), w.admin, tenant, g.CorrelationID, g.IntentHash); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(twCtx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', $4, '[]', 'k1', 'aa')`,
		g.DecisionID, tenant, testpg.DecisionDocJSON(g.DecisionID, tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID), g.IntentHash); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(twCtx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value) VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`,
		g.GrantID, tenant, g.DecisionID, g.Nonce, string(canon), twPolicy, g.ExpiresAt, twKey, sig); err != nil {
		t.Fatal(err)
	}
	if err := bindGrantToMode(twCtx(t), pool, tenant, g.GrantID, capability); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	w.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: 1, CapabilityID: capability, Registered: true, AdapterExists: true, Params: params, TimeoutMS: 5000, ConnectorRef: twConnector, ConnectorCommand: twCommand, MinConnectorTier: "A",
		KeyFields: controller.KeyFields{SubjectRef: g.TargetRef, LogicalAction: "SYNTHETIC_ACT", ReasonCode: "SYNTHETIC", PolicyScope: twPolicy, LogicalResolutionEpoch: "1"}}
	w.mu.Unlock()
	return g.GrantID
}

func (w *twWorld) execute(t *testing.T, tenant, grant string) controller.Outcome {
	t.Helper()
	out, err := w.side.Controllers[tenant].Execute(twCtx(t), tenant, grant)
	if err != nil {
		t.Fatalf("execute %s: %v", grant, err)
	}
	return out
}

// staleVoid is a write of the principal that the target refuses because its version is old.
func (w *twWorld) staleVoid(t *testing.T, tenant, principal, capability string) {
	t.Helper()
	g := w.issue(t, tenant, principal, capability)
	w.setStale(tenant, true)
	defer w.setStale(tenant, false)
	if out := w.execute(t, tenant, g); out.Receipt == nil || out.Receipt.State != controller.StateRejectedStaleVersion {
		t.Fatalf("the write of %s: %+v; want REJECTED_STALE_VERSION", principal, out)
	}
}

func (w *twWorld) setStale(tenant string, on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stale[tenant] = on
}

type twEvent struct {
	Type    string         `json:"event_type"`
	Kind    string         `json:"kind"`
	Writer  string         `json:"written_by"`
	Version string         `json:"schema_version"`
	Payload map[string]any `json:"-"`
}

// events are the tenant's Record events of the type, in order, with their payloads.
func (w *twWorld) events(t *testing.T, tenant, eventType string) []twEvent {
	t.Helper()
	rows, err := w.admin.Query(twCtx(t), `SELECT body::text, payload::text FROM record_event WHERE tenant_id = $1 AND event_type = $2 ORDER BY seq`, tenant, eventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []twEvent
	for rows.Next() {
		var body string
		var payload *string
		if err := rows.Scan(&body, &payload); err != nil {
			t.Fatal(err)
		}
		var e twEvent
		if err := json.Unmarshal([]byte(body), &e); err != nil {
			t.Fatal(err)
		}
		if payload != nil {
			if err := json.Unmarshal([]byte(*payload), &e.Payload); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, e)
	}
	return out
}

func (w *twWorld) engaged(t *testing.T, tenant string) string {
	t.Helper()
	var s string
	if err := w.admin.QueryRow(twCtx(t), `SELECT coalesce(string_agg(scope_kind || ':' || scope_key, ',' ORDER BY scope_kind, scope_key), '') FROM kill_switch_scope WHERE tenant_id = $1 AND engaged`, tenant).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// eventually waits for what a tenant's own goroutine does.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	clk := twClock{}
	for deadline := clk.Now().Add(time.Minute); clk.Now().Before(deadline); time.Sleep(twPoll) {
		if ok() {
			return
		}
	}
	t.Fatalf("not reached: %s", what)
}

// The SYNTHETIC connector and command the tripwire world's writes go through; each tenant holds a tier A qualification of them.
const (
	twConnector = "syn-tripwire"
	twCommand   = "apply"
)

// provisionTier provisions a signed tier A qualification of the command for the tenant of the login, as the operator would (REQ-EXE-010). It is signed with the key the world's seams verify with (rcvQualKeys).
func provisionTier(t *testing.T, admin *pgxpool.Pool, tenant, connectorRef, command string) {
	t.Helper()
	s, _ := rcvQualKeys(t)
	lag := int64(120)
	now := clock.System{}.Now().UTC()
	rec := contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: connectorRef, Command: command, Tier: contracts.ConnectorQualificationRecordV1TierA,
		QualifiedAt: contracts.CommonV1Timestamp(now.Add(-time.Hour).Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(now.Add(48 * time.Hour).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))}
	raw, err := s.Seal(twCtx(t), tenant, rec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(twCtx(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
		t.Fatalf("provision: %v", err)
	}
}
