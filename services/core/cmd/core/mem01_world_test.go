package main

// mem01_world_test.go is the world of the EC-X15 test (mem01_ecx15_test.go says which parts are real and which are doubles). All data is SYNTHETIC (AGENT-25).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

const (
	memTenant    = rcvTenant // the synthetic target and the stand-in serve this tenant and principal
	memPrincipal = rcvUser
	memIntent    = "int_mem01x15"
	memCorr      = "corr_mem01x15"
	memSubject   = rcvRecordID
	memSnapshot  = "evs_mem01x15"
	memSession   = "ses_7a1b"
)

// memStart is where the SYNTHETIC clock of every world of a run starts: one hour after the process began, because the database stamps the admitted intent with its own now() and Trust
// refuses evidence read before the intent was admitted. The lead must outlast the whole package's run, not this test's: at one minute it failed in CI, where the package takes over six. Both worlds share it, so the two runs differ in no input but the observation.
var memStart = clock.System{}.Now().UTC().Truncate(time.Second).Add(time.Hour)

func memTime(d time.Duration) string { return memStart.Add(d).Format(time.RFC3339) }

// memWorld is one migrated database, the Trust and Execution sides composed over it as the process composes them, and one running synthetic target.
type memWorld struct {
	admin   *pgxpool.Pool
	pools   map[string]*pgxpool.Pool // by role, each the tenant's own login
	trust   TrustParts
	ctl     *controller.Controller
	conn    *effectsource.Connector
	target  *rcvTarget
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

// memClock is the SYNTHETIC clock of one world: each reading is a millisecond later than the one before it.
type memClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *memClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

func (c *memClock) After(time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- c.Now()
	return ch
}

func memNoErr(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

// memEnv is the settings of the one process, with the three of the governed connector over the running synthetic target.
func memEnv(t *testing.T, trustKeys string, tg *rcvTarget) Env {
	t.Helper()
	e := envMap{
		EnvReadTimeoutMS: "10000", EnvCurrenciesFile: ccCurrencies(),
		EnvTrustDBTimeout: "10000", EnvTrustReconcileTimeout: "10000", EnvPayloadMaxBytes: "1048576", EnvPlanTextMaxBytes: "256",
		"NOEMA_TRUST_GRANT_LIFETIME_MS": "600000", "NOEMA_TRUST_RECORD_LIFETIME_MS": "600000", "NOEMA_TRUST_TX_TIMEOUT_MS": "10000", EnvTrustKeyDir: trustKeys, EnvTrustKeyMaxActive: "1",
		EnvGrantSigningKeyDir: "/synthetic/grant-signing-keys", EnvGrantPublicKeyDir: "/synthetic/grant-public-keys", EnvGrantKeyMaxActive: "1", qualsig.EnvKeyDir: "/synthetic/qualification-keys", qualsig.EnvKeyMaxActive: "1",
		EnvExecutionRollbackTimeout: "5000", EnvExecutionExecuteTimeout: "30000", "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3",
		// A2017: a real tenant's GOVERNED stands only on a held key custody; the settings are the test's, SYNTHETIC, and none is the Founder's value
		EnvCustodyIdentities: "core-trust", EnvCustodyRotationDays: "60", EnvCustodyKeyCeilingDays: "90", EnvCustodyAnchorIntervalS: "3600", EnvCustodyAnchorToleranceS: "7200", EnvCustodyStatusTimeoutMS: "5000",
	}
	governedTargetsOf(t, e)
	raw, err := os.ReadFile(e[effectsource.EnvTargetsFile])
	memNoErr(t, "the targets", err)
	var targets map[string]map[string]string
	memNoErr(t, "the targets", json.Unmarshal(raw, &targets))
	_, _, name := rcvBindingFile(t, memCommand(t))
	targets[name] = map[string]string{"base_url": tg.URL, "read_token_file": tg.ReadFile, "write_token_file": tg.WriteFile}
	doc, err := json.Marshal(targets)
	memNoErr(t, "the targets", err)
	e[effectsource.EnvTargetsFile], e[effectsource.EnvTenant] = filepath.Join(t.TempDir(), "targets.json"), memTenant
	memNoErr(t, "the targets", os.WriteFile(e[effectsource.EnvTargetsFile], doc, 0o400))
	return Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

// memCommand is the connector command behind the write of the scenario.
func memCommand(t *testing.T) string {
	t.Helper()
	for _, d := range packDescriptors(t) {
		if string(d.CapabilityId) == memCapability() && d.AdapterBinding != nil {
			return d.AdapterBinding.Command
		}
	}
	t.Fatalf("the shipped pack binds no command to %s", memCapability())
	return ""
}

func newMemWorld(t *testing.T) *memWorld {
	t.Helper()
	ctx := rcvCtx(t)
	_, _, targetName := rcvBindingFile(t, memCommand(t))
	w := &memWorld{target: rcvStartTarget(t, rcvTargetModule(t, targetName), memTenant), pools: map[string]*pgxpool.Pool{},
		session: orchestrator.Session{TenantID: memTenant, PrincipalID: memPrincipal, Role: string(session.RoleEndUser), AuthnRef: memSession, PrincipalType: "end_user", AssertedBy: "enterprise_idp"}}
	admin, dsn := migratedDatabase(t)
	w.admin = admin
	_, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant MEM-01')`, memTenant)
	memNoErr(t, "tenant", err)
	// SYNTHETIC in class as in name: the key custody is asked at grant issuance of a real tenant only (A2017, A1894); this world proves the memory boundary, not the custody.
	_, err = admin.Exec(ctx, `SELECT tenant_class_set($1, 'SYNTHETIC')`, memTenant)
	memNoErr(t, "tenant class", err)
	for _, role := range []string{"execution_rw", "trust_rw", "outcome_rw", "orchestrator_rw", "evidence_rw", "record_read"} {
		w.pools[role] = testpg.TenantLogin(t, admin, dsn, role, memTenant)
	}
	clk := &memClock{now: memStart}

	adminLogin := testpg.EmitterLogin(t, admin, dsn, memTenant, "admin")
	governedModes(t, adminLogin, packCapabilities(t)...)
	tierA(t, adminLogin, memCapability())
	trustKeys, trustRing := memTrustRing(t, admin)
	execRing := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, execRing)
	signers := recordsig.All(t, admin, "mem01", map[string]chain.Signer{executionWriter: execRing, trustRecordIdentity: trustRing})
	consoleHandoffs(t, adminLogin, &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: signers}, memTenant, memCorr)
	in := twIn(t)
	in.Unopenable = &unopenableHandoffs{log: redactedLog(nil)}                              // EXE-18: the Recorder counts the handoffs nobody can open
	packs := packFromVerified(func(Env) (packload.Pack, error) { return in.Verified, nil }) // the production pack source over the one verified load, with its limits files
	in.Pack, err = packs(Env{})
	memNoErr(t, "pack", err)

	env := memEnv(t, trustKeys, w.target)
	conn, missing, err := effectsource.FromEnv(env.Getenv)
	if err != nil || len(missing) > 0 {
		t.Fatalf("the connector: %v %v", missing, err)
	}
	w.conn = conn
	w.seed(t, in.Pack.PackBytes(), signers, clk)

	records := memRecordReads{w.pools["record_read"]}
	logins := map[string]*pgxpool.Pool{memTenant: w.pools["trust_rw"]}
	in.Env, in.Clock, in.Tenants, in.Pools, in.RecordReads = env, clk, []string{memTenant}, logins, records
	in.CustodySigners = map[string]signer.Signer{"core-trust": managedDouble{"core-trust.ed25519.1"}} // the one stand-in: no managed key service is in this world
	plantAnchors(t, admin, memStart, memTenant)
	in.ListEntities = nil    // the shipped pack reads no list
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
	// Policies and Clocks of a pack that reads no list are built as a tenant's set of packs builds them (packInputsIn, NoLists). The wiring of the one served pack does not say NoLists yet
	// (TestAPackThatListsNoEntityLeavesPoliciesAndClocksNoGap states that defect); this test is about memory, not about it.
	noLists, err := buildTrustInputs(trustInputsIn{Pack: in.Pack, Verified: in.Verified, Tenants: in.Tenants, Pools: logins, Timeout: 10 * time.Second, Clock: clk, RuleSet: in.Understanding.RuleSet, Mapping: in.Understanding.Mapping,
		Screen: in.Screen, Payloads: &trustPayloads{pools: logins, maxBytes: 1 << 20}, ReconcileTimeout: 10 * time.Second, NoLists: true})
	memNoErr(t, "the inputs of a pack with no list", err)
	adapters.Policies, adapters.Clocks = noLists.Policies, noLists.Clocks
	if err := checkTrustAdapters(adapters); err != nil {
		t.Fatalf("%v; reasons %v", err, wired.Reasons)
	}
	w.trust, err = buildTrustOver(records, adapters, 10*time.Second, in.Signer, logins)
	memNoErr(t, "build Trust", err)
	memNoErr(t, "governed gate", composeGovernedGate(in.Pack, logins, 10*time.Second, w.trust.Service, nil))
	comps := Components{TrustLogins: logins, PolicyFacts: noLists.PolicyFacts}
	comps.Ports.Trust = w.trust.Trust
	memNoErr(t, "the runnable steps", plugRunnable(composeDeps{Pack: packs, LoadKeys: (&loaded{}).load}, env, comps, w.trust))

	// The check before the write reads the target again, through the real Evidence adapter over the stand-in: a transaction that failed and that nobody put right.
	gen := ids.New(clk, nil)
	comps.Ports.Evidence = r4Evidence(t, r4EvidenceIn{src: memSourceOf(t), clk: clk, gen: gen, signers: signers, trust: w.pools["trust_rw"], evidence: w.pools["evidence_rw"], pack: in.Verified.Pack, versions: portread.ScopedVersions{Connector: conn}},
		func() (*reconcile.RuleSet, *mapping.Mapping) { return tiParts(t, in.Verified) })
	_, qv := rcvQualKeys(t)
	parts := &executionParts{Receipts: execRing, ExecutionPools: map[string]*pgxpool.Pool{memTenant: w.pools["execution_rw"]}, OutcomePools: map[string]*pgxpool.Pool{memTenant: w.pools["outcome_rw"]}}
	seams, _, gaps, err := completeGovernedSeamsFor(env, packs, nil, completeWriteSeams(writePathSeams{Verifier: rcvNoVerifier{}}, parts))
	if err != nil || len(gaps) > 0 {
		t.Fatalf("the governed seams: %v %v", gaps, err)
	}
	wp, err := buildWritePath(ctx, writePathIn{Env: env, Clock: clk, IDs: gen, Parts: parts, Components: comps, Verifier: (&verifierLoaded{}).load,
		QualKeys: func(string, int) (connector.SignatureVerifier, error) { return qv, nil }, Pack: packs, Seams: seams})
	memNoErr(t, "write path", err)
	if wp.side == nil || len(wp.side.Controllers) != 1 {
		t.Fatalf("the Execution side is not complete: %v", wp.gaps)
	}
	plugGovernedSlots(w.trust.Service, wp.side.Slots)
	w.ctl = wp.side.Controllers[memTenant]
	return w
}

// memSourceOf is the stand-in with the subject's original write refused everywhere: the state a remedy is for.
func memSourceOf(t *testing.T) *r4Source {
	t.Helper()
	src := r4StartSource(t, memStart)
	src.entries(t)["entries"].([]any)[0].(map[string]any)["posting_status"] = "NOT_POSTED"
	src.disagree(t, r4Doubt{Route: "REJECTED", Arrival: "NOT_CREDITED"})
	return src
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
		_, err := admin.Exec(rcvCtx(t), `SELECT key_register($1, 1, $2)`, trustRecordIdentity, []byte(pub))
		memNoErr(t, "register the trust key", err)
	}
	return dir, ring
}

// seed writes what the parts before Trust would have left: the published policy, the admitted intent (through the real gate and the real store), the investigation and the sealed evidence.
func (w *memWorld) seed(t *testing.T, pack []byte, signers map[string]chain.Signer, clk *memClock) {
	t.Helper()
	ctx := rcvCtx(t)
	var doc struct {
		Policy json.RawMessage `json:"policy"`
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
		"source":{"mode":"MODE_1","channel":"text","locale_detected":["en-NG"],"asr_confidence":null,"raw_ref":"raw_01J9X3"},"pack":{"pack_id":"fin","pack_version":"1.0.0"},"intent_node":"` + firstPackID("id_node_a") + `",
		"slots":{"subject_resource":{"type":"Resource","status":"RESOLVED","resolved_ref":"` + packResourceKind + ":" + memSubject + `"},
			"when":{"type":"TimeRef","surface_form":"yesterday morning","window":["` + memTime(-26*time.Hour) + `","` + memTime(-22*time.Hour) + `"]},"amount":{"type":"Quantity","value":2000000,"unit":"` + packUnit + `","surface_form":"20k"},
			"counterparty":{"type":"Party","surface_form":"Synthetic Person"}},
		"ambiguity_flags":[],"desired_outcome_refs":["` + firstPackID("id_outcome_a") + `"],"status":"VALIDATED","sig":{"key_id":"unsigned","value":"unsigned"}}`
	adm, err := gate.Admit([]byte(raw), understanding.Session{PrincipalID: memPrincipal, TenantID: memTenant, AuthnRef: memSession, PrincipalType: "end_user", AssertedBy: "enterprise_idp"}, memCorr)
	memNoErr(t, "the gate", err)
	st := &intentstore.Store{Pool: w.pools["orchestrator_rw"], Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: signers}, Timeout: 10 * time.Second}
	_, err = st.Save(ctx, chain.StoredKind(chain.KindEndUser)+":"+memPrincipal, intentstore.Admitted{TenantID: memTenant, IntentID: memIntent, Version: 1, IntentNode: firstPackID("id_node_a"), IntentHash: adm.Intent.Hash(), CorrelationID: memCorr, JSON: adm.Intent.JSON(), SubjectRef: packResourceKind + ":" + memSubject})
	memNoErr(t, "save the intent", err)
	_, err = w.admin.Exec(ctx, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		VALUES ($1, 'inv_mem01x15', 'recev_MEM0001', $2, 'RECEIVED', 0, $3, $4, $5)`, memTenant, memCorr, memPrincipal, w.session.Role, memSession)
	memNoErr(t, "investigation", err)
	_, err = w.admin.Exec(ctx, `SELECT provision_exposure_envelope($1, $2, $3)`, memTenant, packUnit, int64(500000000))
	memNoErr(t, "the exposure envelope", err)
}

// memSource is one source's SYNTHETIC answer in testdata/mem01_evidence.json.
type memSource struct {
	Source  string         `json:"source"`
	Payload map[string]any `json:"payload"`
}

// memAnswers reads one named list of the SYNTHETIC answers of testdata/mem01_evidence.json, with the placeholders of the list filled.
func memAnswers(t *testing.T, name string, fill *strings.Replacer) []memSource {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "mem01_evidence.json"))
	memNoErr(t, "the evidence fixture", err)
	var doc map[string]json.RawMessage
	memNoErr(t, "the evidence fixture", json.Unmarshal(raw, &doc))
	list := string(doc[name])
	if fill != nil {
		list = fill.Replace(list)
	}
	var out []memSource
	dec := json.NewDecoder(strings.NewReader(list))
	dec.UseNumber() // a canonical document has whole numbers only
	memNoErr(t, "the evidence fixture", dec.Decode(&out))
	for i := range out {
		out[i].Payload = memWhole(out[i].Payload).(map[string]any)
	}
	if len(out) == 0 {
		t.Fatalf("the evidence fixture has no list %q", name)
	}
	return out
}

// memWhole turns every json.Number of a decoded document into an int64, which the canonical form takes.
func memWhole(v any) any {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			panic(err)
		}
		return n
	case map[string]any:
		for k, e := range x {
			x[k] = memWhole(e)
		}
	case []any:
		for i, e := range x {
			x[i] = memWhole(e)
		}
	}
	return v
}

// memUnsettled is the answers of the world in which nothing is settled (A2309: the shipped pack reads no case system).
func memUnsettled(t *testing.T) []memSource { return memAnswers(t, "unsettled", nil) }

// failed is the answers for an entry that failed everywhere and that nobody put right: the state the remedy is for. It names the original write, as the pack's lattice declares it.
func (w *memWorld) failed(t *testing.T) []memSource {
	t.Helper()
	version, err := w.conn.VersionToken(rcvCtx(t), memTenant, packResourceKind+":"+memSubject) // the target's own token, as a read of it seals
	memNoErr(t, "the target's version", err)
	return memAnswers(t, "failed", strings.NewReplacer(`"{{amount}}"`, strconv.FormatInt(rcvAmount, 10), "{{unit}}", packUnit, "{{capability}}", memCapability(), "{{target}}", packResourceKind+":"+memSubject, "{{version}}", fmt.Sprint(version)))
}

// seal stores the sources' SYNTHETIC answers and the snapshot over them with its classification, each by the login that owns it.
func (w *memWorld) seal(t *testing.T, snapshotID, classification string, at time.Time, sources []memSource) {
	t.Helper()
	ctx := rcvCtx(t)
	var pairs []snapshot.Pair
	for i, src := range sources {
		it := struct {
			id, source, scope string
			payload           map[string]any
		}{"ev_" + snapshotID + strconv.Itoa(i+1), firstPackID("src." + src.Source), packResourceKind + ":" + memSubject, src.Payload}
		canon, err := crypto.CanonicalJSON(it.payload)
		memNoErr(t, "payload", err)
		sum := sha256.Sum256(canon)
		hash, ref := "sha256:"+hex.EncodeToString(sum[:]), "pay_"+it.id
		_, err = w.pools["evidence_rw"].Exec(ctx, `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ($1, $2, $3::jsonb, $4, 'S2_internal', $5)`,
			ref, memTenant, string(canon), hash, at)
		memNoErr(t, "store the payload", err)
		_, err = w.pools["evidence_rw"].Exec(ctx, `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds,
			authority_class, resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
			VALUES ($1, $2, $3, $4, $9, 'TRUST', $5, $5, 300, 'AUTHORITATIVE_FOR:synthetic_fixture', $6, 'prn_synthetic', 'S2_internal', 'KNOWN', $7, $8, $5)`,
			it.id, memTenant, memCorr, it.source, at, it.scope, hash, ref, memSubject)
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
		VALUES ($1, $2, $3, $4, 'rec_synthetic', $7, $5, $6)`, snapshotID, memTenant, memCorr, names, set, at, classification)
	memNoErr(t, "seal the snapshot", err)
}
