package main

// mem01_world_test.go is the world of the EC-X15 test (mem01_ecx15_test.go says which parts are real and which are doubles). All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const (
	memTenant    = "ten_aa"
	memPrincipal = "usr_8821"
	memIntent    = "int_mem01x15"
	memCorr      = "corr_mem01x15"
	memSubject   = "TX8821"
	memSnapshot  = "evs_mem01x15"
	memSession   = "ses_7a1b"
)

// memStart is where the SYNTHETIC clock of every world of a run starts: one hour after the process began, because the database stamps the admitted intent with its own now() and Trust
// refuses evidence read before the intent was admitted. The lead must outlast the whole package's run, not this test's: at one minute it failed in CI, where the package takes over six. Both worlds share it, so the two runs differ in no input but the observation.
var memStart = clock.System{}.Now().UTC().Truncate(time.Second).Add(time.Hour)

func memTime(d time.Duration) string { return memStart.Add(d).Format(time.RFC3339) }

// memWorld is one migrated database, the Trust and Execution sides composed over it as the process composes them, and one running case target.
type memWorld struct {
	admin   *pgxpool.Pool
	pools   map[string]*pgxpool.Pool // by role, each the tenant's own login
	trust   TrustParts
	steps   stepDecider
	acts    *workflows.EscalateActivities
	target  g2pTarget
	session orchestrator.Session
}

// memRecordReads is the Record's read login of the one tenant.
type memRecordReads struct{ pool *pgxpool.Pool }

func (r memRecordReads) For(tenantID string) (reconstruct.TxBeginner, error) {
	if tenantID != memTenant {
		return nil, errors.New("no record login")
	}
	return r.pool, nil
}

// memSealedEvidence is the double of the Evidence port: it reads no source. Trust takes the newest snapshot the world sealed for the correlation.
type memSealedEvidence struct{ orchestrator.Evidence }

func (memSealedEvidence) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	return orchestrator.EvidenceRef{SnapshotID: memSnapshot}, nil
}

// memDoubtfulReader reads the target of a write for the check before it (RES-04) and never settles its state: its source answers with an error. The case step goes out in that doubt (A2048).
// With no reader at all nothing goes out (EL on noema#1665).
func memDoubtfulReader() *readseal.Adapter {
	return &readseal.Adapter{TenantID: memTenant, TransactionSlot: "subject_resource", ResourceKind: packResourceKind, Intents: struct{ readseal.Intents }{}, Transactions: &portread.TransactionReader{},
		Reconciler: struct{ readseal.Reconciler }{}, Sealer: struct{ readseal.Sealer }{}, Tx: struct{ readseal.TxSource }{}, Timeout: time.Second}
}

func memNoErr(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func memEnv(t *testing.T, trustKeys string, tg g2pTarget) Env {
	t.Helper()
	e := envMap{
		EnvReadTimeoutMS: "10000", EnvCurrenciesFile: ccCurrencies(),
		EnvTrustDBTimeout: "10000", EnvTrustReconcileTimeout: "10000", EnvPayloadMaxBytes: "1048576", EnvPlanTextMaxBytes: "256", EnvTrustEscalationGraph: firstPackID("graph.escalate"),
		"NOEMA_TRUST_GRANT_LIFETIME_MS": "600000", "NOEMA_TRUST_RECORD_LIFETIME_MS": "600000", "NOEMA_TRUST_TX_TIMEOUT_MS": "10000", EnvTrustKeyDir: trustKeys, EnvTrustKeyMaxActive: "1",
		EnvGrantSigningKeyDir: "/synthetic/grant-signing-keys", EnvGrantPublicKeyDir: "/synthetic/grant-public-keys", EnvGrantKeyMaxActive: "1", qualsig.EnvKeyDir: "/synthetic/qualification-keys", qualsig.EnvKeyMaxActive: "1",
		casesource.EnvURL: tg.URL, EnvEvidenceSourceCase: packCaseSource(t), casesource.EnvExecutionTokenFile: tg.TokenFile, "NOEMA_CASE_READ_TOKEN_FILE": tg.TokenFile,
		EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3",
	}
	return Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

func newMemWorld(t *testing.T) *memWorld {
	t.Helper()
	return newMemWorldOver(t, func(*packload.Pack) {})
}

// newMemWorldOver is newMemWorld over the shipped pack as change leaves it. The slots given are added to the admitted intent, each as the JSON member it is.
func newMemWorldOver(t *testing.T, change func(*packload.Pack), slots ...string) *memWorld {
	t.Helper()
	ctx := g2pCtx(t)
	w := &memWorld{target: g2pStartTarget(t), pools: map[string]*pgxpool.Pool{},
		session: orchestrator.Session{TenantID: memTenant, PrincipalID: memPrincipal, Role: string(session.RoleEndUser), AuthnRef: memSession, PrincipalType: "end_user", AssertedBy: "enterprise_idp"}}
	admin, dsn := migratedDatabase(t)
	w.admin = admin
	_, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant MEM-01')`, memTenant)
	memNoErr(t, "tenant", err)
	for _, role := range []string{"execution_rw", "trust_rw", "outcome_rw", "orchestrator_rw", "evidence_rw", "record_read"} {
		w.pools[role] = testpg.TenantLogin(t, admin, dsn, role, memTenant)
	}
	clk := &g2pClock{now: memStart}

	adminLogin := testpg.EmitterLogin(t, admin, dsn, memTenant, "admin")
	governedModes(t, adminLogin, packCapabilities(t)...)
	trustKeys, trustRing := memTrustRing(t, admin)
	execRing := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, execRing)
	signers := recordsig.All(t, admin, "mem01", map[string]chain.Signer{executionWriter: execRing, trustRecordIdentity: trustRing})
	consoleHandoffs(t, adminLogin, &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: signers}, memTenant, memCorr)
	in := twIn(t)
	change(&in.Verified)
	in.Unopenable = &unopenableHandoffs{log: redactedLog(nil)}                              // EXE-18: the Recorder counts the handoffs nobody can open
	packs := packFromVerified(func(Env) (packload.Pack, error) { return in.Verified, nil }) // the production pack source over the one verified load, with its limits files
	in.Pack, err = packs(Env{})
	memNoErr(t, "pack", err)
	w.seed(t, in.Pack.PackBytes(), signers, clk, slots...)
	// TRU-21 (A2285): a capability with no mode setting is inactive, and Trust grants no step of it (NO_CONFIG). The tenant's own setting makes the write the scenario asks for a governed one.
	tenantAdmin := testpg.EmitterLogin(t, admin, dsn, memTenant, "admin")
	setHandoff(t, tenantAdmin, &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: signers}, memTenant, memCorr, 0, toConsole) // GOVERNED needs the tenant's own setting of where its handoffs go (A2043)
	_, err = tenantAdmin.Exec(ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_mem01', now())`, memCapability())
	memNoErr(t, "the capability's mode setting", err)

	env := memEnv(t, trustKeys, w.target)
	records := memRecordReads{w.pools["record_read"]}
	logins := map[string]*pgxpool.Pool{memTenant: w.pools["trust_rw"]}
	in.Env, in.Clock, in.Tenants, in.Pools, in.RecordReads, in.ListEntities = env, clk, []string{memTenant}, logins, records, nil
	in.OwnershipReader = nil // the real adapters, over one HTTP stand-in that serves the principal's one transaction
	in.Read = ccSource(t, memTenant, &ccStandIn{rows: map[string][]map[string]any{memPrincipal: {ccRow(memSubject, memTime(-24*time.Hour))}}})
	wired, err := wireTrustInputs(in)
	memNoErr(t, "wire Trust", err)
	base, err := trustAdaptersSource(packs)(env, records, clk)
	var unbuilt *UnbuiltAdaptersError
	if err != nil && !errors.As(err, &unbuilt) {
		t.Fatalf("the pack's Trust adapters: %v", err)
	}
	adapters := wired.fill(base)
	if err := checkTrustAdapters(adapters); err != nil {
		t.Fatalf("%v; reasons %v", err, wired.Reasons)
	}
	w.trust, err = buildTrustOver(records, adapters, 10*time.Second, in.Signer, logins)
	memNoErr(t, "build Trust", err)
	w.trust.Service.MatterReasons = wired.MatterReasons
	memNoErr(t, "governed gate", composeGovernedGate(in.Pack, logins, 10*time.Second, w.trust.Service, nil))

	deps := composeDeps{Pack: packs, LoadKeys: (&loaded{}).load}
	gen := ids.New(clk, nil)
	rec := &orchestratorRecorder{stores: map[string]*investigations.Store{memTenant: {Pool: w.pools["orchestrator_rw"], Appender: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, Inputs: noInputs{}}},
		pools: map[string]*pgxpool.Pool{memTenant: w.pools["orchestrator_rw"]}}
	comps := Components{TrustLogins: logins, PolicyFacts: wired.Inputs.PolicyFacts}
	comps.Ports.Recorder, comps.Ports.Evidence, comps.Ports.Trust = rec, memSealedEvidence{}, w.trust.Trust
	memNoErr(t, "escalation plan", plugEscalationPlan(deps, env, comps, w.trust))

	seams, gaps, err := completeCaseSeams(env, packs, nil, clk, writePathSeams{})
	if err != nil || len(gaps) > 0 {
		t.Fatalf("case seams: %v %v", gaps, err)
	}
	_, qv := rcvQualKeys(t)
	parts := &executionParts{Receipts: execRing, ExecutionPools: map[string]*pgxpool.Pool{memTenant: w.pools["execution_rw"]}, OutcomePools: map[string]*pgxpool.Pool{memTenant: w.pools["outcome_rw"]}}
	doubt := comps
	doubt.Ports.Evidence = tenantEvidence{memTenant: memDoubtfulReader()}
	wp, err := buildWritePath(ctx, writePathIn{Env: env, Clock: clk, IDs: gen, Parts: parts, Components: doubt, Verifier: (&verifierLoaded{}).load,
		QualKeys: func(string, int) (connector.SignatureVerifier, error) { return qv, nil }, Pack: packs, Seams: completeWriteSeams(seams, parts)})
	memNoErr(t, "write path", err)
	if wp.side == nil || len(wp.side.Controllers) != 1 {
		t.Fatalf("the Execution side is not complete: %v", wp.gaps)
	}
	var planned plannedSteps
	w.acts, planned, err = composeWorkerActivities(env, deps, comps, w.trust, wp.side)
	w.steps = planned.trust
	if err != nil || w.acts == nil || w.steps == nil || planned.create == "" {
		t.Fatalf("worker activities %v, steps %v: %v", w.acts, w.steps, err)
	}
	return w
}

// memTrustRing writes a SYNTHETIC core-trust key as the deploy step does, registers its public half and loads the ring.
func memTrustRing(t *testing.T, admin *pgxpool.Pool) (string, *signing.Ring) {
	t.Helper()
	dir := t.TempDir()
	sum := sha256.Sum256([]byte("SYNTHETIC core-trust mem01"))
	memNoErr(t, "trust key", os.WriteFile(filepath.Join(dir, trustRecordIdentity+".ed25519.1.key"), []byte(hex.EncodeToString(sum[:])+"\n"), 0o400))
	ring, err := signing.LoadRing(trustRecordIdentity, dir, signing.Options{MaxActive: 1})
	memNoErr(t, "trust ring", err)
	for _, pub := range ring.PublicKeys() {
		_, err := admin.Exec(g2pCtx(t), `SELECT key_register($1, 1, $2)`, trustRecordIdentity, []byte(pub))
		memNoErr(t, "register the trust key", err)
	}
	return dir, ring
}

// seed writes what the parts before Trust would have left: the published policy, the admitted intent (through the real gate and the real store), the investigation and the sealed evidence.
func (w *memWorld) seed(t *testing.T, pack []byte, signers map[string]chain.Signer, clk *g2pClock, slots ...string) {
	t.Helper()
	ctx := g2pCtx(t)
	var doc struct {
		Policy json.RawMessage `json:"policy"`
		Nodes  []struct {
			ID string `json:"node_id"`
		} `json:"intent_nodes"`
	}
	memNoErr(t, "pack", json.Unmarshal(pack, &doc))
	var pol struct {
		ID      string `json:"policy_id"`
		Version string `json:"version"`
	}
	memNoErr(t, "policy", json.Unmarshal(doc.Policy, &pol))
	hash, err := policy.DocumentHash(doc.Policy)
	memNoErr(t, "policy hash", err)
	err = testpg.PublishPolicyAt(t, w.admin, memTenant, pol.ID, pol.Version, &hash, clk.Now().Add(-time.Hour))
	memNoErr(t, "publish the policy", err)

	view, err := understanding.NewPackView(pack)
	memNoErr(t, "pack view", err)
	gate, err := understanding.NewGate(64<<10, view)
	memNoErr(t, "gate", err)
	raw := `{"schema_version":"3.0","intent_id":"` + memIntent + `","version":1,"supersedes":null,"tenant_id":"` + memTenant + `","correlation_id":"` + memCorr + `","created_at":"` + memTime(-time.Minute) + `",
		"principal":{"principal_id":"` + memPrincipal + `","principal_type":"unset","authn_ref":"` + memSession + `","asserted_by":"unset"},
		"source":{"mode":"MODE_1","channel":"text","locale_detected":["en-NG"],"asr_confidence":null,"raw_ref":"raw_01J9X3"},"pack":{"pack_id":"fin","pack_version":"1.0.0"},"intent_node":"` + doc.Nodes[0].ID + `",
		"slots":{"subject_resource":{"type":"Resource","status":"RESOLVED","resolved_ref":"` + packResourceKind + ":" + memSubject + `"},"question_type":{"type":"Reference","value":"STATUS"},
			"when":{"type":"TimeRef","surface_form":"yesterday morning","window":["` + memTime(-26*time.Hour) + `","` + memTime(-22*time.Hour) + `"]},"amount":{"type":"Quantity","value":2000000,"unit":"` + packUnit + `","surface_form":"20k"},
			"counterparty":{"type":"Party","surface_form":"Synthetic Person"}` + strings.Join(append([]string{""}, slots...), ",") + `},
		"ambiguity_flags":[],"desired_outcome_refs":["` + firstPackID("outcome.exception.status_explained") + `"],"status":"VALIDATED","sig":{"key_id":"unsigned","value":"unsigned"}}`
	adm, err := gate.Admit([]byte(raw), understanding.Session{PrincipalID: memPrincipal, TenantID: memTenant, AuthnRef: memSession, PrincipalType: "end_user", AssertedBy: "enterprise_idp"}, memCorr)
	memNoErr(t, "the gate", err)
	st := &intentstore.Store{Pool: w.pools["orchestrator_rw"], Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: signers}, Timeout: 10 * time.Second}
	_, err = st.Save(ctx, chain.StoredKind(chain.KindEndUser)+":"+memPrincipal, intentstore.Admitted{TenantID: memTenant, IntentID: memIntent, Version: 1, IntentNode: doc.Nodes[0].ID, IntentHash: adm.Intent.Hash(), CorrelationID: memCorr, JSON: adm.Intent.JSON(), SubjectRef: packResourceKind + ":" + memSubject})
	memNoErr(t, "save the intent", err)
	_, err = w.admin.Exec(ctx, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, 'inv_mem01x15', 'recev_MEM0001', $2, 'RECEIVED', 0, $3, $4, $5)`, memTenant, memCorr, memPrincipal, w.session.Role, memSession)
	memNoErr(t, "investigation", err)
	w.seal(t, memSnapshot, memStart.Add(-time.Second))
}

// memSource is one source's SYNTHETIC answer in testdata/mem01_evidence.json. A scope without a prefix is the principal's own resource; `cases` marks the source that answers with the cases given.
type memSource struct {
	Source  string         `json:"source"`
	Scope   string         `json:"scope"`
	Cases   bool           `json:"cases"`
	Payload map[string]any `json:"payload"`
}

// memSources reads the answers from testdata, which holds the words of the pack's own domain so that no Go file does (INV-14).
func memSources(t *testing.T) []memSource {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "mem01_evidence.json"))
	memNoErr(t, "the evidence fixture", err)
	var doc struct {
		Items []memSource `json:"items"`
	}
	memNoErr(t, "the evidence fixture", json.Unmarshal(raw, &doc))
	if len(doc.Items) != 5 {
		t.Fatalf("the evidence fixture holds %d items, want 5", len(doc.Items))
	}
	return doc.Items
}

// seal stores the sources' SYNTHETIC answers (memSources, with the cases given) and the snapshot over them, each by the login that owns it.
func (w *memWorld) seal(t *testing.T, snapshotID string, at time.Time, cases ...any) {
	t.Helper()
	w.sealAs(t, snapshotID, "KNOWN", at, cases...)
}

// sealAs is seal with the fact status of the case list; every other item is KNOWN.
func (w *memWorld) sealAs(t *testing.T, snapshotID, caseStatus string, at time.Time, cases ...any) {
	t.Helper()
	ctx := g2pCtx(t)
	var pairs []snapshot.Pair
	for i, src := range memSources(t) {
		it := struct {
			id, source, scope string
			payload           map[string]any
		}{"ev_" + snapshotID + strconv.Itoa(i+1), firstPackID("src." + src.Source), packResourceKind + ":" + memSubject, src.Payload}
		if src.Scope != "" {
			it.scope = firstPackID(src.Scope) + memSubject
		}
		status := "KNOWN"
		if src.Cases {
			status = caseStatus
			it.payload["items"] = append([]any{}, cases...)
		}
		canon, err := crypto.CanonicalJSON(it.payload)
		memNoErr(t, "payload", err)
		sum := sha256.Sum256(canon)
		hash, ref := "sha256:"+hex.EncodeToString(sum[:]), "pay_"+it.id
		_, err = w.pools["evidence_rw"].Exec(ctx, `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ($1, $2, $3::jsonb, $4, 'S2_internal', $5)`,
			ref, memTenant, string(canon), hash, at)
		memNoErr(t, "store the payload", err)
		_, err = w.pools["evidence_rw"].Exec(ctx, `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds,
			authority_class, resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
			VALUES ($1, $2, $3, $4, $9, 'TRUST', $5, $5, 300, 'AUTHORITATIVE_FOR:synthetic_fixture', $6, 'prn_synthetic', 'S2_internal', $10, $7, $8, $5)`,
			it.id, memTenant, memCorr, it.source, at, it.scope, hash, ref, memSubject, status)
		memNoErr(t, "store the item", err)
		pairs = append(pairs, snapshot.Pair{EvidenceID: it.id, PayloadHash: hash})
	}
	names := make([]string, 0, len(pairs))
	for _, p := range pairs {
		names = append(names, p.EvidenceID)
	}
	sort.Strings(names)
	set, err := snapshot.SetHash(pairs)
	memNoErr(t, "set hash", err)
	_, err = w.pools["trust_rw"].Exec(ctx, `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		VALUES ($1, $2, $3, $4, 'rec_synthetic', 'EXECUTION_OUTCOME_UNKNOWN', $5, $6)`, snapshotID, memTenant, memCorr, names, set, at)
	memNoErr(t, "seal the snapshot", err)
}
