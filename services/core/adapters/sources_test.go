package adapters_test

// ReadSources and Topology (EVD-07 A5; REQ-CTX-001, REQ-EVD-001; INV-12, INV-14, INV-19). SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type caseStub struct{ page adapters.CasePage }

func (c caseStub) CreateCase(context.Context, adapters.CreateCaseInput) adapters.WriteResult {
	return adapters.WriteResult{}
}
func (c caseStub) RouteCase(context.Context, adapters.RouteCaseInput) adapters.WriteResult {
	return adapters.WriteResult{}
}
func (c caseStub) GetCase(context.Context, string, string) (adapters.CaseRecord, error) {
	return adapters.CaseRecord{}, nil
}
func (c caseStub) FindCases(context.Context, adapters.CaseQuery) (adapters.CasePage, error) {
	return c.page, nil
}

func topo() adapters.Topology {
	return adapters.Topology{
		Ledger:        sourceread.Target{Source: "x.src.a", ResourceKind: "x.tx"},
		Switch:        sourceread.Target{Source: "x.src.b", ResourceKind: "x.tx"},
		Destination:   sourceread.Target{Source: "x.src.c", ResourceKind: "x.tx"},
		CaseList:      sourceread.Target{Source: "x.src.d", ResourceKind: "x.case"},
		ComplaintList: sourceread.Target{Source: "x.src.d", ResourceKind: "x.complaint"},
	}
}

func TestATopologyNeedsDistinctNamedTargets(t *testing.T) {
	if err := topo().Validate(); err != nil {
		t.Fatalf("a whole topology: %v", err)
	}
	dup := topo()
	dup.Switch = dup.Ledger
	half := topo()
	half.Ledger = sourceread.Target{Source: "x.src.a"}
	for name, tp := range map[string]adapters.Topology{"repeated": dup, "half-named": half, "empty": {}} {
		if err := tp.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	partial := adapters.Topology{Ledger: topo().Ledger}
	if err := partial.Validate(); err != nil {
		t.Errorf("a deployment that uses one role: %v", err)
	}
}

func TestATargetOutsideTheTopologyOrWithNoPortIsRefused(t *testing.T) {
	r := &adapters.ReadSources{Topology: topo()}
	sc := sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}
	for name, tg := range map[string]sourceread.Target{
		"a target the topology does not name": {Source: "x.src.z", ResourceKind: "x.tx"},
		"a named role whose port is nil":      topo().CaseList,
		"the zero target":                     {},
	} {
		if _, err := r.Read(context.Background(), sc, tg, "TX1"); !errors.Is(err, adapters.ErrUnknownTarget) {
			t.Errorf("%s: %v, want ErrUnknownTarget", name, err)
		}
	}
}

func TestACaseListAnswerCarriesRowsKeysAndItsOwnCompleteness(t *testing.T) { // INV-19
	sc := sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}
	rec := adapters.CaseRecord{CaseID: "c1", Status: "OPEN", TenantID: "ten_aa", PrincipalID: "usr_ab12", TransactionRef: "TX1", CreatedAt: "2026-11-01T08:00:00Z", Epoch: 1}
	r := &adapters.ReadSources{Cases: caseStub{page: adapters.CasePage{Items: []adapters.CaseRecord{rec}, Complete: true, RawHash: "sha256:abc"}}, Topology: topo()}
	got, err := r.Read(context.Background(), sc, topo().CaseList, "TX1")
	if err != nil || got.Malformed || !got.Complete || got.Empty || len(got.Keys) != 1 || got.Keys[0] != "c1" || len(got.Rows) != 1 {
		t.Fatalf("answer %+v, err %v", got, err)
	}
	other := rec
	other.TenantID = "ten_bb" // a case that is not this tenant's makes the whole list unusable
	r.Cases = caseStub{page: adapters.CasePage{Items: []adapters.CaseRecord{other}, Complete: true}}
	if got, err = r.Read(context.Background(), sc, topo().CaseList, "TX1"); err != nil || !got.Malformed {
		t.Errorf("another tenant's case: %+v, %v; want malformed", got, err)
	}
	r.Cases = caseStub{page: adapters.CasePage{Complete: true}}
	if got, _ = r.Read(context.Background(), sc, topo().CaseList, "TX1"); !got.Empty || !got.Complete {
		t.Errorf("an empty complete list: %+v; want Empty", got)
	}
	r.Cases = caseStub{page: adapters.CasePage{Complete: false, NextCursor: "n"}}
	if got, _ = r.Read(context.Background(), sc, topo().CaseList, "TX1"); got.Empty || got.Complete {
		t.Errorf("an incomplete list: %+v; want neither Empty nor Complete", got)
	}
}
