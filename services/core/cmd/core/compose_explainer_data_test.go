package main

// The explainer's candidate reader (A1175; REQ-EXP-002, REQ-CTX-006; INV-11, INV-12, AGENT-16). SYNTHETIC data throughout.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type candReadFake struct {
	got  contracts.CandidatesRequestV2
	resp contracts.CandidatesResponseV3
	err  error
}

func (f *candReadFake) Read(_ context.Context, r contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	f.got = r
	return f.resp, f.err
}

func adapterFor(t *testing.T, f *candReadFake) candidateAdapter {
	t.Helper()
	fields, err := candidatefields.Parse(wpPackBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))
	return candidateAdapter{read: f, fields: fields, kind: "x.thing", label: "Synthetic source", now: clk.Now}
}

var scopeA = factsource.Scope{TenantID: "ten_aa", PrincipalID: "usr_100", CorrelationID: "corr_abc123"}

func TestTheExplainersCandidateReadIsAskedAsTheCallersPrincipalOverEveryTimeUpToNow(t *testing.T) {
	f := &candReadFake{resp: contracts.CandidatesResponseV3{TenantId: "ten_aa", CorrelationId: "corr_abc123", Candidates: []contracts.CandidatesResponseV3Candidate{{CandidateId: "c1", ResourceRef: "x.thing:tx_1"}, {CandidateId: "c2", ResourceRef: "x.thing:tx_2"}}}}
	a := adapterFor(t, f)
	item, found, err := a.Resolved(factsource.WithScope(context.Background(), scopeA), "ten_aa", "x.thing:tx_2")
	if err != nil || !found || item.Candidate.CandidateId != "c2" || item.TenantID != "ten_aa" || item.Status != contracts.EnumsV1FactStatusKNOWN {
		t.Fatalf("item %+v found %v err %v", item, found, err)
	}
	g := f.got
	if g.TenantId != "ten_aa" || g.PrincipalRef != "usr_100" || g.CorrelationId != "corr_abc123" || g.ResourceKind != "x.thing" {
		t.Fatalf("request %+v", g)
	}
	key, _ := a.fields.Key(sourceread.RoleOccurredAt)
	var w struct{ Kind, From, To string }
	if err := json.Unmarshal(g.Filters[key], &w); err != nil || w.Kind != "WINDOW" || w.From != "1970-01-01T00:00:00Z" || w.To != "2026-12-12T09:00:00Z" || len(g.Filters) != 1 {
		t.Fatalf("filters %v (%v)", g.Filters, err)
	}
}

func TestTheExplainersCandidateReadRefusesWithoutAScopeOrForAnotherTenantsScope(t *testing.T) {
	a := adapterFor(t, &candReadFake{})
	if _, _, err := a.Resolved(context.Background(), "ten_aa", "x.thing:tx_1"); !errors.Is(err, errCandidateScope) {
		t.Errorf("no scope: %v", err)
	}
	if _, _, err := a.Resolved(factsource.WithScope(context.Background(), scopeA), "ten_bb", "x.thing:tx_1"); !errors.Is(err, errCandidateScope) {
		t.Errorf("another tenant: %v", err)
	}
}

func TestTheExplainersCandidateReadIsNeverAnEmptyAnswerWhenTheReadFailsOrAnswersForAnotherTenant(t *testing.T) {
	boom := errors.New("read failed")
	if _, found, err := adapterFor(t, &candReadFake{err: boom}).Resolved(factsource.WithScope(context.Background(), scopeA), "ten_aa", "x.thing:tx_1"); !errors.Is(err, boom) || found {
		t.Errorf("a failed read: found %v err %v", found, err)
	}
	other := &candReadFake{resp: contracts.CandidatesResponseV3{TenantId: "ten_bb"}}
	if _, found, err := adapterFor(t, other).Resolved(factsource.WithScope(context.Background(), scopeA), "ten_aa", "x.thing:tx_1"); !errors.Is(err, errCandidateTenant) || found {
		t.Errorf("another tenant's answer: found %v err %v", found, err)
	}
	none := &candReadFake{resp: contracts.CandidatesResponseV3{TenantId: "ten_aa"}}
	if _, found, err := adapterFor(t, none).Resolved(factsource.WithScope(context.Background(), scopeA), "ten_aa", "x.thing:tx_9"); found || err != nil {
		t.Errorf("a subject not in the answer: found %v err %v", found, err)
	}
}

// A1402 for the explanation (gw1-run-22, the second tenant of a deployment that serves several): the explainer's candidate read is one read per served tenant, never the first tenant's read
// for every tenant. A request of the second tenant reaches its own read (it fails there on the dial, not at the tenant check). SYNTHETIC.
func TestTheExplainersCandidateReadServesEveryTenantTheDeploymentServes(t *testing.T) {
	dir := t.TempDir()
	tok, key := filepath.Join(dir, "token"), filepath.Join(dir, "key")
	for _, f := range []string{tok, key} {
		if err := os.WriteFile(f, []byte("synthetic-"+filepath.Base(f)+"-value\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	v := tiVerified(t)
	set := envMap{standinsource.EnvURL: "http://127.0.0.1:1", standinsource.EnvTenantID: "ten_aa", standinsource.EnvTenantURLs: "ten_aa=http://127.0.0.1:1,ten_bb=http://127.0.0.1:1", standinsource.EnvRuntimeTokenFile: tok, standinsource.EnvPrincipalKeyFile: key,
		EnvReadTimeoutMS: "200", EnvExplainerSourceLabel: "SYNTHETIC records"}
	r, err := explainerCandidates(Env{Getenv: set.get}, clock.NewManual(time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)), v, v.Pack)
	if err != nil || r == nil {
		t.Fatalf("the read was not built: %v", err)
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		ctx := factsource.WithScope(context.Background(), factsource.Scope{TenantID: tenant, PrincipalID: "usr_100", CorrelationID: "corr_abc123"})
		_, _, err := r.Resolved(ctx, tenant, "x.thing:T1")
		if errors.Is(err, errReadTenant) {
			t.Fatalf("%s: the read was refused as another tenant's", tenant)
		}
	}
}
