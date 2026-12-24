package outcomee2e_test

// TRU-08 (A297, D8; US-08, US-20; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09, INV-26): the whole of US-08 in one run. An intent is admitted and decided under 3.1; 3.2 is published before the
// grant is spent; the grant is voided (POLICY_SUPERSEDED) with nothing dispatched; the next decision is made under 3.2 and keeps 3.1's AT_ADMISSION rule; its grant runs once; the Record shows, for
// each decision, each rule beside the version it came from. The rules are the real engine's answer over the real publication store and the pack's own document, and the writer, the ledger, the
// controller and PostgreSQL are real. The facts the rules read and the enterprise are SYNTHETIC stand-ins.

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/policystore"
)

const (
	docPolicy    = "fin.pol"
	admittedRule = "fin.pol.tenant.admitted"
	permitRule   = "fin.pol.default.permit_case_writes"
)

// policyWorld is the real writer's world with the pack's policy evaluated from the tenant's own publications.
type policyWorld struct {
	*realGrantWorld
	policies *intakeadapters.Policies
	hashes   map[string]string
	admitted int64
}

// packAt is the shipped pack with its policy at a version and one AT_ADMISSION rule that permits the case write.
func packAt(t *testing.T, version string) ([]byte, string) {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	p := m["policy"].(map[string]any)
	p["version"] = version
	p["rules"] = append(p["rules"].([]any), map[string]any{"rule_id": admittedRule, "class": "TENANT_SECURITY", "evaluation_time": "AT_ADMISSION", "applies_to": []any{bridge.CapCreateEscalationCase},
		"condition": "true", "effect": "PERMIT", "reason_code": "fin.reason.permitted"})
	doc, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := policy.DocumentHash(doc)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	return raw, h
}

func (w *policyWorld) For(string) (policystore.Querier, error) { return w.pools["trust_rw"], nil }

func (w *policyWorld) AdmittedAt(context.Context, string, string, int) (int64, error) {
	return w.admitted, nil
}

// PolicyFacts gives what the rules ask for: a resolved subject and no open case.
func (w *policyWorld) PolicyFacts(_ context.Context, _ intake.PolicyQuery, need intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	all := map[string]predicate.Value{"subject_resource": predicate.Ref("txn_1"), "subject_resource.status": predicate.Enum("RESOLVED"), "logical_resolution_epoch": predicate.Int(1),
		"case_id": predicate.Ref("case_1")}
	out := intakeadapters.FactSet{Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	for _, name := range need.Variables {
		out.Variables[name] = all[name]
	}
	for _, name := range need.Entities {
		out.Entities[name] = []predicate.Row{}
	}
	return out, nil
}

func newPolicyWorld(t *testing.T) *policyWorld {
	t.Helper()
	w := &policyWorld{realGrantWorld: newRealGrantWorld(t), hashes: map[string]string{}}
	w.useStoreBinder(t)
	var packs [][]byte
	for _, v := range []string{"3.1", "3.2"} {
		raw, h := packAt(t, v)
		packs, w.hashes[v] = append(packs, raw), h
	}
	book, err := intakeadapters.LoadPolicyBook(packs...)
	if err != nil {
		t.Fatal(err)
	}
	if w.policies, err = intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Publications: intakeadapters.StorePublications{DBs: w}, Admissions: w, Facts: w}); err != nil {
		t.Fatal(err)
	}
	return w
}

// publishDoc publishes a version with its own document's hash, as the tenant's Trust login, at the stack's own time: the store takes the database's clock, which the stack's SYNTHETIC clock is not.
func (w *policyWorld) publishDoc(t *testing.T, version string) {
	t.Helper()
	if _, err := w.pools["trust_rw"].Exec(bg(t), `INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, published_at, document_hash)
		VALUES ($1, $2, $3, policy_version_key($3), 'adm_synth01', $4, $5)`, tenant, docPolicy, version, w.clk.Now(), w.hashes[version]); err != nil {
		t.Fatal(err)
	}
}

// decide asks the real policy set at the present reading and records the decision its answer gives, on evidence of its own.
func (w *policyWorld) decide(t *testing.T, snapshot string) (decisionID, grantID string) {
	t.Helper()
	now := w.clk.Now().Unix()
	got, err := w.policies.Evaluate(bg(t), intake.PolicyQuery{TenantID: tenant, IntentID: "int_realgrant", IntentVersion: 2, IntentNode: "fin.payments.exception.investigate",
		CapabilityID: bridge.CapCreateEscalationCase, SnapshotID: snapshot, Now: now})
	if err != nil || got.Effect != policy.Permit {
		t.Fatalf("the policy answered %+v, %v; want PERMIT", got, err)
	}
	bb, err := decide.NewBasisBuilder("fintech@1.0", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordEvidence(snapshot, []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: now - 30, Source: "fin.src.ledger", AgeSeconds: 30, EffectiveLimitSeconds: 300,
		LimitSetBy: decide.LimitByTrustProfile}}); err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordPolicy(got.Rules); err != nil {
		t.Fatal(err)
	}
	resolved, _ := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	d, err := resolved.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		t.Fatal(err)
	}
	if d, err = bb.Attach(d); err != nil {
		t.Fatal(err)
	}
	w.req.Decision, w.req.Evaluated, w.req.PolicyID = d, bb, docPolicy
	res := w.write(t)
	return string(res.Record.DecisionId), string(res.Grants[0].GrantId)
}

// rulesOnTheRecord is each rule of the decision's POLICY_EVALUATED events beside the version its own event names.
func (w *policyWorld) rulesOnTheRecord(t *testing.T, decisionID string) map[string]string {
	t.Helper()
	rows, err := w.admin.Query(bg(t), `SELECT payload FROM record_event WHERE event_type = 'POLICY_EVALUATED' AND object_ref = $1 ORDER BY seq`, decisionID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var p contracts.RecordEventV4PolicyEvaluatedPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		for _, r := range p.RuleIds {
			out[string(r)] = p.PolicyVersion
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestASupersededGrantIsVoidedAndTheNextDecisionUsesTheNewVersionAndKeepsTheAdmissionRule(t *testing.T) {
	w := newPolicyWorld(t)
	w.publishDoc(t, "3.1")
	w.clk.jump(time.Second)
	w.admitted = w.clk.Now().Unix()
	w.clk.jump(time.Second)

	first, g1 := w.decide(t, "evs_01FST")
	if got, want := w.rulesOnTheRecord(t, first), map[string]string{admittedRule: docPolicy + "@3.1", permitRule: docPolicy + "@3.1"}; !maps.Equal(got, want) {
		t.Fatalf("the first decision's rules %v; want %v", got, want)
	}
	w.publishDoc(t, "3.2")
	w.clk.jump(time.Second)
	out, err := w.ctl.Execute(bg(t), tenant, g1)
	if err != nil || out.Void != controller.VoidPolicySuperseded || out.Receipt != nil {
		t.Fatalf("the superseded grant: %+v, %v; want POLICY_SUPERSEDED and no receipt", out, err)
	}

	second, g2 := w.decide(t, "evs_02SND")
	if second == first || g2 == g1 {
		t.Fatalf("the next decision %s with grant %s is the first one again", second, g2)
	}
	if got, want := w.rulesOnTheRecord(t, second), map[string]string{admittedRule: docPolicy + "@3.1", permitRule: docPolicy + "@3.2"}; !maps.Equal(got, want) {
		t.Fatalf("the next decision's rules %v; want %v (the admission rule keeps its version, D8)", got, want)
	}
	if out, err := w.ctl.Execute(bg(t), tenant, g2); err != nil || out.Void != "" || out.Receipt == nil {
		t.Fatalf("the new grant: %+v, %v; want a receipt", out, err)
	}
	if out, err := w.ctl.Execute(bg(t), tenant, g1); out.Receipt != nil { // a replay of the voided grant
		t.Fatalf("the voided grant ran on a replay: %+v, %v", out, err)
	}
	var dispatched []string
	rows, err := w.admin.Query(bg(t), `SELECT object_ref FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			t.Fatal(err)
		}
		dispatched = append(dispatched, ref)
	}
	if !slices.Equal(dispatched, []string{g2}) {
		t.Fatalf("dispatched %v; want the new grant once and the voided one never", dispatched)
	}
}
