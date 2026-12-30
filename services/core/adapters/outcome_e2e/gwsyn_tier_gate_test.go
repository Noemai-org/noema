package outcomee2e_test

// BEN-36, EXE-15 (REQ-CAP-002, REQ-EXE-010; INV-05, INV-17, INV-34; AGENT-08, AGENT-21; SYNTHETIC): the Go tier gate against the shipped `gwsyn` pack. The pack is loaded with the core's own
// loader (packload.Load over its manifest) and read as capability-descriptor.v3. The Controller is the real one and its Qualifier is the real qualstore.Reader over a migrated PostgreSQL, behind
// the tenant's own execution login. A qualification record is put in the database only through connector_qualification_provision, sealed by the qualification signer, as an operator does.
// Trust is the same kind of stand-in as the stack's: it signs real grants and answers the Binder's reads; it decides nothing. The kill switch reads "off", so a write that the gate lets through
// stops at E6 (WRITES_DISABLED) and nothing is dispatched, spent or written to a target: a write the gate lets through is shown by that void, a write it refuses by the gate's own.
// No decision of the gate is faked, and no target is reached.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	qconn "github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	gwTenant      = "ten_gwsynbench"
	gwOtherTenant = "ten_gwsynother"
	gwConnector   = "gwsyn"
	gwReverse     = "gwsyn.cap.reverse_failed_entry"
	gwHold        = "gwsyn.cap.place_hold"
	gwChannel     = "gwsyn.cap.update_channel"
	gwOriginate   = "gwsyn.cap.originate_entry"
	gwRelease     = "gwsyn.cap.release_hold"
	gwMaxPack     = 1 << 20
	gwCorr        = "corr_gwsyntier"
	gwPolicy      = "pol_gwsyntier@1.0"
)

// tierCode is the typed code of errors.v4 the gate's refusal carries; the Record names it, never prose (INV-05).
var tierCode = string(contracts.ErrorsV4ErrorCodeCONNECTORTIERINSUFFICIENT)

// gwDescriptors loads a shipped pack through the core's loader and decodes its capability descriptors.
func gwDescriptors(t *testing.T, dir, manifest string) map[string]contracts.CapabilityDescriptorV3 {
	t.Helper()
	p, err := packload.Load(filepath.Join(repoRoot(t), "packs", dir), manifest, gwMaxPack)
	if err != nil {
		t.Fatalf("load %s: %v", manifest, err)
	}
	var doc struct {
		Capabilities []contracts.CapabilityDescriptorV3 `json:"capabilities"`
	}
	if err := json.Unmarshal(p.Pack, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]contracts.CapabilityDescriptorV3{}
	for _, d := range doc.Capabilities {
		out[string(d.CapabilityId)] = d
	}
	return out
}

// gwsynPack loads the shipped pack of the soak's native connector. It is found by the one manifest of that name under packs, and the test fails if there are none or two, so a stray copy can never stand in for it.
func gwsynPack(t *testing.T) map[string]contracts.CapabilityDescriptorV3 {
	t.Helper()
	root := filepath.Join(repoRoot(t), "packs")
	found, err := filepath.Glob(filepath.Join(root, "*", "gwsyn", "manifest.v1.json"))
	if err != nil || len(found) != 1 {
		t.Fatalf("want exactly one gwsyn manifest under packs, got %d (%v)", len(found), err)
	}
	dir, err := filepath.Rel(root, filepath.Dir(filepath.Dir(found[0])))
	if err != nil {
		t.Fatal(err)
	}
	return gwDescriptors(t, dir, "gwsyn/manifest.v1.json")
}

func finPack(t *testing.T) map[string]contracts.CapabilityDescriptorV3 {
	return gwDescriptors(t, "", "fintech/manifest.v3.json")
}

// gwRead is one question the gate put to the real reader, and what the reader answered.
type gwRead struct {
	Tenant, Connector, Command string
	Tier                       qconn.Tier // empty: no qualification
}

// readLog wraps the real reader and notes each read; it answers nothing itself.
type readLog struct {
	real *qualstore.Reader
	mu   sync.Mutex
	got  []gwRead
}

func (r *readLog) Qualification(ctx context.Context, tenantID, connectorRef, command string) (*qconn.Qualification, error) {
	q, err := r.real.Qualification(ctx, tenantID, connectorRef, command)
	rd := gwRead{Tenant: tenantID, Connector: connectorRef, Command: command}
	if q != nil {
		rd.Tier = q.Tier
	}
	r.mu.Lock()
	r.got = append(r.got, rd)
	r.mu.Unlock()
	return q, err
}

func (r *readLog) reads() []gwRead {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]gwRead(nil), r.got...)
}

// gwBinder is the stack's Trust stand-in for the Binder's reads, with the kill switch off.
type gwBinder struct {
	mu    sync.Mutex
	plans map[string]controller.PlanStep
}

var _ controller.Binder = (*gwBinder)(nil)

func (b *gwBinder) LatestIntentHash(_ context.Context, g controller.Grant) (string, error) {
	return g.IntentHash, nil
}
func (b *gwBinder) ActivePolicyVersion(_ context.Context, g controller.Grant) (string, error) {
	return g.PolicyVersion, nil
}
func (b *gwBinder) DecisionStillAllowed(context.Context, controller.Grant) (bool, error) {
	return true, nil
}
func (b *gwBinder) WritesEnabled(context.Context, string) (bool, error) { return false, nil }
func (b *gwBinder) Plan(_ context.Context, g controller.Grant) (controller.PlanStep, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p, ok := b.plans[g.GrantID]
	if !ok {
		return controller.PlanStep{}, fmt.Errorf("no plan recorded for %s", g.GrantID)
	}
	return p, nil
}

// gwRig is a migrated database, the real reader and a real Controller, for one test.
type gwRig struct {
	t      *testing.T
	admin  *pgxpool.Pool
	trust  *pgxpool.Pool
	ops    map[string]*pgxpool.Pool // the operator's emitter login of each tenant
	clk    *tickClock
	keys   *sigtest.Ring
	signer *sign.Signer
	reads  *readLog
	binder *gwBinder
	ctl    *controller.Controller
	desc   map[string]contracts.CapabilityDescriptorV3
	n      int
}

func newGwRig(t *testing.T) *gwRig {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	bg, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := db.Migrate(bg, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{gwTenant, gwOtherTenant} {
		if _, err := admin.Exec(bg, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic gwsyn tenant')`, id); err != nil {
			t.Fatal(err)
		}
	}
	execPool := testpg.TenantLogin(t, admin, dsn, "execution_rw", gwTenant)
	trustPool := testpg.TenantLogin(t, admin, dsn, "trust_rw", gwTenant)
	ops := map[string]*pgxpool.Pool{gwTenant: testpg.EmitterLogin(t, admin, dsn, gwTenant, "admin"), gwOtherTenant: testpg.EmitterLogin(t, admin, dsn, gwOtherTenant, "admin")}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "qualification.hmac.1.key"), []byte(strings.Repeat("b2", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	signer, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	verify, err := qualsig.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	clk := &tickClock{now: wallNow().UTC().Truncate(time.Second).Add(-clockLag)} // SYNTHETIC
	gen := ids.New(clk, nil)
	keys := sigtest.Synthetic("gwsyn-tier", execKeyID)
	ring := signingtest.Ring(t, 1)
	signingtest.Register(t, admin, ring)
	signers := recordsig.All(t, admin, "gwsyn-tier", map[string]chain.Signer{"core-execution": ring})
	led := &ledger.Ledger{Pool: execPool, Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: time.Minute, SerializationAttempts: 3}
	reads := &readLog{real: &qualstore.Reader{Pool: execPool, Verifier: verify}}
	led.Quals = reads.real
	binder := &gwBinder{plans: map[string]controller.PlanStep{}}
	ctl := &controller.Controller{Clock: clk, Keys: keys.Authoriser(), Receipts: ring, Grants: led, Bind: binder, Ledger: led, IDs: gen, Quals: reads}
	return &gwRig{t: t, admin: admin, trust: trustPool, ops: ops, clk: clk, keys: keys, signer: signer, reads: reads, binder: binder, ctl: ctl, desc: gwsynPack(t)}
}

// record is a signed, valid-for-a-day-either-side qualification record of one connector command, as an operator provisions it.
func (r *gwRig) record(tenant, connectorID, command string, tier contracts.ConnectorQualificationRecordV1Tier) {
	r.t.Helper()
	lag, now := int64(120), wallNow().UTC()
	sealed, err := r.signer.Seal(contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: connectorID, Command: command, Tier: tier,
		QualifiedAt: contracts.CommonV1Timestamp(now.Add(-2 * clockLag).Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(now.Add(2 * clockLag).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))})
	if err != nil {
		r.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := r.ops[tenant].Exec(ctx, `SELECT connector_qualification_provision($1)`, sealed); err != nil {
		r.t.Fatalf("provision %s/%s for %s: %v", connectorID, command, tenant, err)
	}
}

// step is the plan step of one capability of a pack as the core derives it: the connector and the command from the descriptor's adapter binding, the floor from its governed_write.
func (r *gwRig) step(capability string, desc map[string]contracts.CapabilityDescriptorV3) (controller.PlanStep, contracts.CapabilityDescriptorV3) {
	r.t.Helper()
	d, ok := desc[capability]
	if !ok || d.GovernedWrite == nil {
		r.t.Fatalf("%s is not a governed write of the pack", capability)
	}
	b, err := binding.FromDescriptor(&d)
	if err != nil {
		r.t.Fatalf("%s: %v", capability, err)
	}
	return controller.PlanStep{CapabilityID: capability, Registered: true, AdapterExists: true, TimeoutMS: d.Limits.TimeoutMs, Conditional: true, GovernedWrite: true,
		ConnectorRef: b.ConnectorRef, ConnectorCommand: b.Operation, MinConnectorTier: string(d.GovernedWrite.MinConnectorTier),
		Correction: d.GovernedWrite.Archetype == contracts.CapabilityDescriptorV3GovernedWriteArchetypeCOMPENSATING}, d
}

// grant issues a signed grant for the capability, stores it as Trust's login would, and records the plan step it binds to. approved makes it a grant that follows a recorded approval.
func (r *gwRig) grant(step controller.PlanStep, d contracts.CapabilityDescriptorV3, approved bool) string {
	r.t.Helper()
	r.n++
	n := r.n
	params := map[string]any{}
	for name := range d.AdapterBinding.ParamMap {
		params[name] = fmt.Sprintf("SYN-%s-%d", name, n)
	}
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		r.t.Fatal(err)
	}
	subject := fmt.Sprintf("gwsyn.entry:ENT-%d", n)
	slot, err := slotkey.Derive(string(d.GovernedWrite.SlotKey.Family), subject)
	if err != nil {
		r.t.Fatal(err)
	}
	now := r.clk.Now()
	g := controller.Grant{SchemaVersion: "2.0", GrantID: fmt.Sprintf("grt_gwt%04d", n), DecisionID: "dec_gwtier", PrincipalID: principal, IntentHash: hash(1), CapabilityID: step.CapabilityID, TargetRef: subject,
		ParamsHash: paramsHash, EvidenceSetHash: hash(2), TargetVersions: []controller.TargetVersion{{ResourceRef: subject, Source: "gwsyn.src.synthetic", VersionToken: "v-synthetic-1"}}, PlanHash: hash(3), PlanStep: int64(n), PolicyVersion: gwPolicy, PackVersion: "gwsyn@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339),
		ExpiresAt: now.Add(time.Hour).Format(time.RFC3339), Nonce: fmt.Sprintf("n_gwt%04d", n), SingleUse: true, TenantID: gwTenant, CorrelationID: gwCorr, SlotKey: slot, SlotEpoch: 1}
	if approved {
		cfe := contracts.CommonV1ConfirmationEventId("cfe_01SYNTHGW")
		g.ConfirmationEventID = &cfe
	}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		r.t.Fatal(err)
	}
	sig, err := r.keys.SignWith(execKeyID, crypto.GrantV2SigningMessage(canon))
	if err != nil {
		r.t.Fatal(err)
	}
	ctx := bg(r.t)
	if err := testpg.AdmitIntent(ctx, r.admin, gwTenant, gwCorr, g.IntentHash); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.trust.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`,
		g.DecisionID, gwTenant, testpg.DecisionDocJSON(g.DecisionID, gwTenant, g.IntentHash, g.PolicyVersion, g.CorrelationID)); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.trust.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value) VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`,
		g.GrantID, gwTenant, g.DecisionID, g.Nonce, string(canon), "pol_gwsyntier", g.ExpiresAt, execKeyID, sig); err != nil {
		r.t.Fatal(err)
	}
	step.PlanHash, step.Step, step.Params = g.PlanHash, g.PlanStep, params
	step.KeyFields = controller.KeyFields{SubjectRef: subject, LogicalAction: "SYNTHETIC_GWSYN", ReasonCode: "SYNTHETIC_GWSYN", PolicyScope: "pol_gwsyntier", LogicalResolutionEpoch: "1"}
	r.binder.mu.Lock()
	r.binder.plans[g.GrantID] = step
	r.binder.mu.Unlock()
	return g.GrantID
}

func (r *gwRig) run(grant string) controller.Outcome {
	r.t.Helper()
	out, err := r.ctl.Execute(bg(r.t), gwTenant, grant)
	if err != nil {
		r.t.Fatalf("Execute: %v", err)
	}
	return out
}

func (r *gwRig) count(q string, args ...any) int {
	r.t.Helper()
	var n int
	if err := r.admin.QueryRow(bg(r.t), q, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// refused states what a tier refusal is: the grant is voided as a binding mismatch, the Record names the typed code once, the hand-off or CONFIRM is the gate's verdict, and nothing was spent
// or dispatched (INV-03, INV-05, AGENT-08).
func (r *gwRig) refused(grant string, out controller.Outcome, wantAction qconn.Action, wantReason qconn.Reason) {
	r.t.Helper()
	if out.Void != controller.VoidBindingMismatch || out.Receipt != nil || out.Connector.Action != wantAction || out.Connector.Reason != wantReason {
		r.t.Fatalf("outcome %+v; want a BINDING_MISMATCH void with the verdict %s/%s and no receipt", out, wantAction, wantReason)
	}
	if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND event_type = 'GRANT_VOIDED' AND payload->>'refusal_reason' = $3 AND payload->>'reason' = 'BINDING_MISMATCH'`, gwTenant, grant, tierCode); n != 1 {
		r.t.Errorf("%d GRANT_VOIDED events of %s carry the refusal %s; want 1", n, grant, tierCode)
	}
	for _, ev := range []string{"GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND event_type = $3`, gwTenant, grant, ev); n != 0 {
			r.t.Errorf("%d %s events of a refused grant; want 0", n, ev)
		}
	}
}

// passed states what a write the gate lets through looks like here: it went past E5 and stopped at the kill switch, with the gate's verdict untouched and nothing written.
func (r *gwRig) passed(grant string, out controller.Outcome) {
	r.t.Helper()
	if out.Void != controller.VoidWritesDisabled || out.Connector != (qconn.Verdict{}) || out.Receipt != nil {
		r.t.Fatalf("outcome %+v; want the gate passed and the run stopped at E6 (WRITES_DISABLED)", out)
	}
	if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND payload->>'refusal_reason' = $3`, gwTenant, grant, tierCode); n != 0 {
		r.t.Errorf("a passed write names %s on the Record %d times", tierCode, n)
	}
}

func (r *gwRig) lastRead() gwRead {
	r.t.Helper()
	all := r.reads.reads()
	if len(all) == 0 {
		r.t.Fatal("the gate read no qualification")
	}
	return all[len(all)-1]
}

// REQ-CAP-002, REQ-EXE-010, INV-05, AGENT-16: the shipped pack's three writes are bound to the one connector `gwsyn` and each declares the floor the later tests read; the two writes with no binding
// have no connector the gate could name.
func TestTheGwsynPackBindsItsThreeWritesToOneConnectorAndLeavesTheOthersWithNone(t *testing.T) {
	r := newGwRig(t)
	want := map[string]contracts.CapabilityDescriptorV3GovernedWriteMinConnectorTier{gwReverse: "A", gwHold: "B", gwChannel: "B"}
	for c, tier := range want {
		step, _ := r.step(c, r.desc)
		if step.ConnectorRef != gwConnector || step.ConnectorCommand != c || step.MinConnectorTier != string(tier) {
			t.Errorf("%s: connector %q command %q floor %q; want gwsyn, the capability's own name and floor %s", c, step.ConnectorRef, step.ConnectorCommand, step.MinConnectorTier, tier)
		}
	}
	for _, c := range []string{gwOriginate, gwRelease} {
		d, ok := r.desc[c]
		if !ok {
			t.Fatalf("the pack declares no %s", c)
		}
		if _, err := binding.FromDescriptor(&d); err == nil {
			t.Errorf("%s has an adapter binding; it must have none (BD-08: no adapter, no callable path)", c)
		}
	}
}

// REQ-CAP-002, INV-05, AGENT-08: a write of the pack with no qualification record at all is refused by the gate, for each of the three, and the gate asked the reader for the connector `gwsyn` and the
// capability's own command, in the grant's tenant.
func TestAGwsynWriteWithNoQualificationRecordIsRefusedAndNamesTheTypedCode(t *testing.T) {
	r := newGwRig(t)
	for _, c := range []string{gwReverse, gwHold, gwChannel} {
		step, d := r.step(c, r.desc)
		g := r.grant(step, d, false)
		r.refused(g, r.run(g), qconn.ActionWorkOrder, qconn.ReasonMissing)
		if got, want := r.lastRead(), (gwRead{Tenant: gwTenant, Connector: gwConnector, Command: c}); got != want {
			t.Errorf("%s: the gate read %+v; want %+v", c, got, want)
		}
	}
}

// REQ-CAP-002, REQ-EXE-010, INV-05: a write whose plan step names no connector or command, or whose floor is not A, B or C, is refused at bind with no read of any qualification (an unbound write).
func TestAnUnboundGwsynWriteIsRefusedAtBindBeforeAnyRead(t *testing.T) {
	r := newGwRig(t)
	r.record(gwTenant, gwConnector, gwHold, contracts.ConnectorQualificationRecordV1TierA)
	for name, edit := range map[string]func(*controller.PlanStep){
		"no connector":  func(s *controller.PlanStep) { s.ConnectorRef = "" },
		"no command":    func(s *controller.PlanStep) { s.ConnectorCommand = "" },
		"no floor":      func(s *controller.PlanStep) { s.MinConnectorTier = "" },
		"unknown floor": func(s *controller.PlanStep) { s.MinConnectorTier = "D" },
	} {
		step, d := r.step(gwHold, r.desc)
		edit(&step)
		before := len(r.reads.reads())
		g := r.grant(step, d, false)
		out := r.run(g)
		if out.Void != controller.VoidBindingMismatch || out.Receipt != nil || out.Connector != (qconn.Verdict{}) {
			t.Errorf("%s: outcome %+v; want a BINDING_MISMATCH void with no verdict and no receipt", name, out)
		}
		if got := len(r.reads.reads()); got != before {
			t.Errorf("%s: the gate read %d qualifications of an unbound step; want none", name, got-before)
		}
		if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND event_type = 'GRANT_SPENT'`, gwTenant, g); n != 0 {
			t.Errorf("%s: %d GRANT_SPENT events", name, n)
		}
	}
}

// REQ-CAP-002, REQ-EXE-010, INV-05: a tier A record of the capability's own command at connector `gwsyn` lets each of the three writes through the gate, and the gate read that record and no other
// connector's. An autonomous write of the floor-B capabilities needs tier A, so tier A is used for the autonomous grants.
func TestAGwsynWriteWithATierARecordOfItsOwnCommandPassesAndReadsThatRecordOnly(t *testing.T) {
	r := newGwRig(t)
	for _, c := range []string{gwReverse, gwHold, gwChannel} {
		r.record(gwTenant, gwConnector, c, contracts.ConnectorQualificationRecordV1TierA)
	}
	for _, c := range []string{gwReverse, gwHold, gwChannel} {
		step, d := r.step(c, r.desc)
		g := r.grant(step, d, false)
		r.passed(g, r.run(g))
		if got, want := r.lastRead(), (gwRead{Tenant: gwTenant, Connector: gwConnector, Command: c, Tier: qconn.TierA}); got != want {
			t.Errorf("%s: the gate read %+v; want %+v", c, got, want)
		}
	}
	for _, rd := range r.reads.reads() {
		if rd.Connector != gwConnector || rd.Tenant != gwTenant || !strings.HasPrefix(rd.Command, "gwsyn.cap.") {
			t.Errorf("the gate read %+v, which is not a gwsyn command of the grant's tenant", rd)
		}
	}
}

// REQ-EXE-010, REQ-CAP-002: tier B meets the floor B of place_hold and update_channel but only after a recorded approval: an autonomous write on a B record is a CONFIRM, never a dispatch; the
// same write on a grant that follows an approval passes. Tier B does not meet the floor A of reverse_failed_entry whatever the approval says.
func TestATierBRecordMeetsAFloorBOnlyAfterAnApprovalAndNeverAFloorA(t *testing.T) {
	r := newGwRig(t)
	for _, c := range []string{gwReverse, gwHold, gwChannel} {
		r.record(gwTenant, gwConnector, c, contracts.ConnectorQualificationRecordV1TierB)
	}
	for _, c := range []string{gwHold, gwChannel} {
		step, d := r.step(c, r.desc)
		g := r.grant(step, d, false)
		r.refused(g, r.run(g), qconn.ActionConfirm, qconn.ReasonTierBelow)
		g = r.grant(step, d, true)
		r.passed(g, r.run(g))
	}
	step, d := r.step(gwReverse, r.desc)
	for _, approved := range []bool{false, true} { // a floor-A write is a hand-off on a B record: a CONFIRM could never satisfy it (the verdict is the work order)
		g := r.grant(step, d, approved)
		r.refused(g, r.run(g), qconn.ActionWorkOrder, qconn.ReasonTierBelow)
	}
}

// REQ-EXE-010, REQ-CAP-002, INV-05: a tier C record is never enough, for any of the three, approved or not.
func TestATierCRecordNeverQualifiesAGwsynWrite(t *testing.T) {
	r := newGwRig(t)
	for _, c := range []string{gwReverse, gwHold, gwChannel} {
		r.record(gwTenant, gwConnector, c, contracts.ConnectorQualificationRecordV1TierC)
		step, d := r.step(c, r.desc)
		for _, approved := range []bool{false, true} {
			g := r.grant(step, d, approved)
			r.refused(g, r.run(g), qconn.ActionWorkOrder, qconn.ReasonTierC)
		}
	}
}

// REQ-CAP-002, INV-05: a record qualifies the one command it names. A record of another gwsyn command, and a record of the finance pack's connector under the same command name, never qualify the
// write; and a gwsyn record never qualifies a finance write (the finance pack's own connector and command are read, and no gwsyn record answers them).
func TestARecordOfAnotherConnectorOrCommandNeverQualifiesAndAGwsynRecordNeverQualifiesAFinanceWrite(t *testing.T) {
	r := newGwRig(t)
	fin := finPack(t)
	finStep, finDesc := r.step("fin.cap.reverse_failed_debit", fin)
	if finStep.ConnectorRef == gwConnector {
		t.Fatal("the finance pack is bound to the gwsyn connector")
	}
	// Every finance record and every other gwsyn command's record is on file; the one write asked about has none.
	r.record(gwTenant, finStep.ConnectorRef, finStep.ConnectorCommand, contracts.ConnectorQualificationRecordV1TierA)
	r.record(gwTenant, finStep.ConnectorRef, gwHold, contracts.ConnectorQualificationRecordV1TierA) // a finance connector's record under a gwsyn command name
	r.record(gwTenant, gwConnector, gwReverse, contracts.ConnectorQualificationRecordV1TierA)
	r.record(gwTenant, gwConnector, gwChannel, contracts.ConnectorQualificationRecordV1TierA)
	step, d := r.step(gwHold, r.desc)
	g := r.grant(step, d, false)
	r.refused(g, r.run(g), qconn.ActionWorkOrder, qconn.ReasonMissing)
	if got, want := r.lastRead(), (gwRead{Tenant: gwTenant, Connector: gwConnector, Command: gwHold}); got != want {
		t.Errorf("the gate read %+v; want %+v with no record found", got, want)
	}
	// And the other way: only a gwsyn record under the finance command's name is on file.
	r2 := newGwRig(t)
	r2.record(gwTenant, gwConnector, finStep.ConnectorCommand, contracts.ConnectorQualificationRecordV1TierA)
	r2.record(gwTenant, gwConnector, gwHold, contracts.ConnectorQualificationRecordV1TierA)
	fg := r2.grant(finStep, finDesc, false)
	r2.refused(fg, r2.run(fg), qconn.ActionWorkOrder, qconn.ReasonMissing)
	if got, want := r2.lastRead(), (gwRead{Tenant: gwTenant, Connector: finStep.ConnectorRef, Command: finStep.ConnectorCommand}); got != want {
		t.Errorf("the gate read %+v; want %+v for the finance write", got, want)
	}
}

// REQ-SEC-004, INV-05: a record of another tenant never qualifies a write, even a correct tier A record of the right connector and command, signed by the right key.
func TestARecordOfAnotherTenantNeverQualifiesAGwsynWrite(t *testing.T) {
	r := newGwRig(t)
	r.record(gwOtherTenant, gwConnector, gwHold, contracts.ConnectorQualificationRecordV1TierA)
	step, d := r.step(gwHold, r.desc)
	g := r.grant(step, d, false)
	r.refused(g, r.run(g), qconn.ActionWorkOrder, qconn.ReasonMissing)
	r.record(gwTenant, gwConnector, gwHold, contracts.ConnectorQualificationRecordV1TierA)
	g = r.grant(step, d, false)
	r.passed(g, r.run(g))
}

// REQ-EXE-010, INV-34, A1024: the gate models expiry and an unverifiable newest record, not a void. A record whose validity has lapsed by the Controller's clock is refused (QUALIFICATION_EXPIRED);
// a newest record that does not verify is no qualification and the older valid one does not stand in for it.
func TestAnExpiredRecordAndAnUnverifiableNewestRecordAreRefused(t *testing.T) {
	r := newGwRig(t)
	r.record(gwTenant, gwConnector, gwHold, contracts.ConnectorQualificationRecordV1TierA)
	step, d := r.step(gwHold, r.desc)
	g := r.grant(step, d, false)
	r.passed(g, r.run(g))
	r.clk.jump(3 * clockLag) // beyond the record's valid_until, by the synthetic clock
	g = r.grant(step, d, false)
	r.refused(g, r.run(g), qconn.ActionWorkOrder, qconn.ReasonExpired)

	r2 := newGwRig(t)
	r2.record(gwTenant, gwConnector, gwChannel, contracts.ConnectorQualificationRecordV1TierA)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "qualification.hmac.1.key"), []byte(strings.Repeat("c3", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	foreign, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	r2.signer = foreign
	r2.recordAt(gwTenant, gwConnector, gwChannel, contracts.ConnectorQualificationRecordV1TierA, time.Second)
	step, d = r2.step(gwChannel, r2.desc)
	g = r2.grant(step, d, false)
	r2.refused(g, r2.run(g), qconn.ActionWorkOrder, qconn.ReasonMissing)
}

// recordAt is record with the qualified_at moved forward, so that it is the newest.
func (r *gwRig) recordAt(tenant, connectorID, command string, tier contracts.ConnectorQualificationRecordV1Tier, later time.Duration) {
	r.t.Helper()
	lag, now := int64(120), wallNow().UTC().Add(later)
	sealed, err := r.signer.Seal(contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: connectorID, Command: command, Tier: tier,
		QualifiedAt: contracts.CommonV1Timestamp(now.Add(-clockLag).Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(now.Add(2 * clockLag).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))})
	if err != nil {
		r.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := r.ops[tenant].Exec(ctx, `SELECT connector_qualification_provision($1)`, sealed); err != nil {
		r.t.Fatalf("provision: %v", err)
	}
}
