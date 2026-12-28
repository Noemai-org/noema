package replay

// SYNTHETIC rig of the replay tests: the shipped fintech pack, the real policy adapter and engine, and in-memory ports. The two sources with no production
// implementation yet (the admission time and the facts) are the test's own, as in the adapter's tests.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/policystore"
)

const (
	tenant   = "ten_aa"
	policyID = "fin.pol"
	node     = "fin.payments.exception.investigate"
	lookup   = "fin.cap.lookup_transaction"
	transfer = "fin.cap.transfer_funds"
)

var (
	t1   = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC).Unix()
	late = time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC).Unix()
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

func realPack(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// variantPack is the shipped pack with its policy at another version and rules added.
func variantPack(t testing.TB, version string, extra ...map[string]any) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(realPack(t), &m); err != nil {
		t.Fatal(err)
	}
	p := m["policy"].(map[string]any)
	p["version"] = version
	rules := p["rules"].([]any)
	for _, r := range extra {
		rules = append(rules, r)
	}
	p["rules"] = rules
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func rule(id, class, evalTime, target, cond, effect, reason string) map[string]any {
	return map[string]any{"rule_id": id, "class": class, "evaluation_time": evalTime, "applies_to": []any{target}, "condition": cond, "effect": effect, "reason_code": reason}
}

// publicationOf is the publication of the pack's policy version at time at, with the document hash the pack's own bytes give.
func publicationOf(t testing.TB, pack []byte, at int64) policystore.Publication {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal(pack, &top); err != nil {
		t.Fatal(err)
	}
	var head struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(top["policy"], &head); err != nil {
		t.Fatal(err)
	}
	h, err := policy.DocumentHash(top["policy"])
	if err != nil {
		t.Fatal(err)
	}
	return policystore.Publication{Version: head.Version, PublishedAt: at, DocumentHash: h}
}

// memPublications is the tenant's publication history in memory; it records every call and has no write method.
type memPublications struct {
	pubs  []policystore.Publication
	calls int
}

func (m *memPublications) Published(_ context.Context, _, _ string) ([]policystore.Publication, error) {
	m.calls++
	return append([]policystore.Publication(nil), m.pubs...), nil
}

type adm struct{ at int64 }

func (a adm) AdmittedAt(context.Context, string, string, int) (int64, error) { return a.at, nil }

type facts struct{ err error }

func (f facts) PolicyFacts(_ context.Context, _ intake.PolicyQuery, need intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	if f.err != nil {
		return intakeadapters.FactSet{}, f.err
	}
	master := map[string]predicate.Value{"subject_resource": predicate.Ref("txn_1"), "subject_resource.status": predicate.Enum("RESOLVED"),
		"logical_resolution_epoch": predicate.Int(1), "case_id": predicate.Ref("case_1")}
	out := intakeadapters.FactSet{Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	for _, v := range need.Variables {
		if val, ok := master[v]; ok {
			out.Variables[v] = val
		}
	}
	for _, e := range need.Entities {
		out.Entities[e] = []predicate.Row{}
	}
	return out, nil
}

// pinnedPolicies is the real adapter over the pack the tenant published at t1.
func pinnedPolicies(t testing.TB, f intakeadapters.FactSource) (intake.Policies, *memPublications) {
	t.Helper()
	pack := realPack(t)
	book, err := intakeadapters.LoadPolicyBook(pack)
	if err != nil {
		t.Fatal(err)
	}
	pubs := &memPublications{pubs: []policystore.Publication{publicationOf(t, pack, t1)}}
	p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Publications: pubs, Admissions: adm{at: t1 + 60}, Facts: f})
	if err != nil {
		t.Fatal(err)
	}
	return p, pubs
}

func composite(t testing.TB, version string) string {
	t.Helper()
	c, err := decide.CompositePolicyVersion([]decide.PolicyVersionRef{{PolicyID: policyID, Version: version}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func query(capability string) intake.PolicyQuery {
	return intake.PolicyQuery{TenantID: tenant, IntentID: "int_aa1", IntentVersion: 1, IntentNode: node, CapabilityID: capability, SnapshotID: "evs_aa1", Now: late}
}

// memSource is the recorded decisions in memory.
type memSource struct {
	decisions map[string]Recorded
	err       error
	calls     int
}

func (m *memSource) Decision(_ context.Context, tenantID, id string) (Recorded, error) {
	m.calls++
	if m.err != nil {
		return Recorded{}, m.err
	}
	d, ok := m.decisions[id]
	if !ok {
		return Recorded{}, errors.New("no such decision")
	}
	return d, nil
}

func newSource(ds ...Recorded) *memSource {
	m := &memSource{decisions: map[string]Recorded{}}
	for _, d := range ds {
		m.decisions[d.DecisionID] = d
	}
	return m
}

func recorded(id, outcome string, reasons []string, caps ...string) Recorded {
	r := Recorded{TenantID: tenant, DecisionID: id, Outcome: outcome, ReasonCodes: reasons, SnapshotID: "evs_aa1"}
	for _, c := range caps {
		r.Queries = append(r.Queries, query(c))
	}
	return r
}
