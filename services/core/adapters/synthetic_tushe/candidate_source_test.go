package synthetic_tushe_test

// PCK-07 B3 (A1108, A1184; REQ-CTX-006, REQ-ENV-001; INV-12, INV-19): the connector answers the role-keyed candidate search (sourceread.Searcher) over the stand-in's principal-scoped
// transaction search. SYNTHETIC rows only. The core asks by role; this is where a role becomes a field of the stand-in and a row becomes values by role.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const csHash = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

type txns struct {
	got  []finread.TransactionQuery
	page finread.CandidatePage
	err  error
}

func (t *txns) FindCandidates(_ context.Context, _ finread.Scope, q finread.TransactionQuery) (finread.CandidatePage, error) {
	t.got = append(t.got, q)
	return t.page, t.err
}

func csRow() finread.Candidate {
	return finread.Candidate{TransactionRef: "txn_synth0001", AccountRef: "acct_synth_00001234", Direction: finread.DirectionOutgoing, AmountMinor: 500000, Currency: "UAA",
		Counterparty: "Tunde Synthetic", CounterpartySuffix: "9876", OccurredAt: "2026-11-01T08:00:00Z"}
}

func csReq(bounds ...sourceread.Bound) sourceread.SearchRequest {
	return sourceread.SearchRequest{Target: sourceread.Target{Source: "src.one", ResourceKind: "x.kind"}, Bounds: bounds, Limit: 21}
}

var csScope = sourceread.Scope{TenantID: "ten_synth01", PrincipalID: "usr_synthA1"}

func TestTheSearchAsksTheStandInByTheRolesBounds(t *testing.T) {
	tx := &txns{page: finread.CandidatePage{Complete: true, Provenance: finread.Provenance{RawHash: csHash, DataSource: "stand-in", Synthetic: true}}}
	_, err := synthetic_tushe.CandidateSource{Transactions: tx}.Search(context.Background(), csScope, csReq(
		sourceread.Bound{Role: sourceread.RoleOccurredAt, Min: "2026-11-01T00:00:00Z", Max: "2026-11-02T00:00:00Z"},
		sourceread.Bound{Role: sourceread.RoleQuantityMinor, Min: "100", Max: "900"}))
	if err != nil {
		t.Fatal(err)
	}
	want := finread.TransactionQuery{From: "2026-11-01T00:00:00Z", To: "2026-11-02T00:00:00Z", AmountMinMinor: 100, AmountMaxMinor: 900, Limit: 21}
	if len(tx.got) != 1 || tx.got[0] != want {
		t.Errorf("asked %+v; want one query %+v", tx.got, want)
	}
}

func TestARowBecomesItsValuesByRole(t *testing.T) {
	tx := &txns{page: finread.CandidatePage{Items: []finread.Candidate{csRow()}, Complete: true, Provenance: finread.Provenance{RawHash: csHash, DataSource: "stand-in", Synthetic: true}}}
	ans, err := synthetic_tushe.CandidateSource{Transactions: tx}.Search(context.Background(), csScope, csReq(sourceread.Bound{Role: sourceread.RoleOccurredAt, Min: "2026-11-01T00:00:00Z"}))
	if err != nil {
		t.Fatal(err)
	}
	if !ans.Complete || ans.NextCursor != "" || len(ans.Records) != 1 {
		t.Fatalf("answer %+v", ans)
	}
	r := ans.Records[0]
	want := map[sourceread.SourceRole]string{sourceread.RoleQuantityMinor: "500000", sourceread.RoleUnit: "UAA", sourceread.RoleOccurredAt: "2026-11-01T08:00:00Z", sourceread.RoleDirection: "OUTGOING",
		sourceread.RolePartyName: "Tunde Synthetic", sourceread.RoleContainerSuffix: "1234", sourceread.RolePartySuffix: "9876"}
	if r.Ref != "x.kind:txn_synth0001" || len(r.Values) != len(want) {
		t.Fatalf("record %+v", r)
	}
	for role, v := range want {
		if r.Values[role] != v {
			t.Errorf("%s = %q; want %q", role, r.Values[role], v)
		}
	}
	if err := sourceread.CheckSearch(csReq(sourceread.Bound{Role: sourceread.RoleOccurredAt, Min: "2026-11-01T00:00:00Z"}), ans); err != nil {
		t.Errorf("the answer does not pass the port's own check: %v", err)
	}
}

func TestAValueTheSourceDoesNotSayIsAbsentNotEmpty(t *testing.T) {
	c := csRow()
	c.CounterpartySuffix, c.AccountRef = "", "acct_synth_xx"
	tx := &txns{page: finread.CandidatePage{Items: []finread.Candidate{c}, Complete: true, Provenance: finread.Provenance{RawHash: csHash, DataSource: "stand-in", Synthetic: true}}}
	ans, err := synthetic_tushe.CandidateSource{Transactions: tx}.Search(context.Background(), csScope, csReq())
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []sourceread.SourceRole{sourceread.RolePartySuffix, sourceread.RoleContainerSuffix} {
		if v, ok := ans.Records[0].Values[role]; ok {
			t.Errorf("%s is %q; want absent", role, v)
		}
	}
}

func TestARowThePortRefusesIsAMalformedAnswerNotAnOrdinaryOne(t *testing.T) {
	bad := csRow()
	bad.Direction = "SIDEWAYS"
	tx := &txns{page: finread.CandidatePage{Items: []finread.Candidate{bad}, Complete: true, Provenance: finread.Provenance{RawHash: csHash, DataSource: "stand-in", Synthetic: true}}}
	_, err := synthetic_tushe.CandidateSource{Transactions: tx}.Search(context.Background(), csScope, csReq())
	if re := sourceread.ErrorOf(err); re == nil || re.Failure != sourceread.FailureMalformed || re.RawHash != csHash {
		t.Errorf("err = %v; want MALFORMED carrying the hash", err)
	}
}

func TestARoleThisSourceCannotBoundIsRefusedAndNothingIsAsked(t *testing.T) {
	tx := &txns{}
	_, err := synthetic_tushe.CandidateSource{Transactions: tx}.Search(context.Background(), csScope, csReq(sourceread.Bound{Role: sourceread.RoleDirection, Min: "OUTGOING", Max: "OUTGOING"}))
	if re := sourceread.ErrorOf(err); re == nil || re.Failure != sourceread.FailureInvalid || len(tx.got) != 0 {
		t.Errorf("err = %v, asked %d times; want INVALID and no call", err, len(tx.got))
	}
}

func TestAnIncompleteOrCursoredPageIsNotWhole(t *testing.T) {
	prov := finread.Provenance{RawHash: csHash, DataSource: "stand-in", Synthetic: true}
	for name, page := range map[string]finread.CandidatePage{"not complete": {Provenance: prov}, "next cursor": {Complete: true, NextCursor: "c2", Provenance: prov}} {
		ans, err := synthetic_tushe.CandidateSource{Transactions: &txns{page: page}}.Search(context.Background(), csScope, csReq())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if page.NextCursor != ans.NextCursor || page.Complete != ans.Complete {
			t.Errorf("%s: answer says complete=%v cursor=%q; the page said %v %q", name, ans.Complete, ans.NextCursor, page.Complete, page.NextCursor)
		}
	}
}

func TestAReadFailureCrossesTheBridgeUnchanged(t *testing.T) {
	boom := &finread.ReadError{Failure: finread.ReadUnavailable, RawCode: "503"}
	_, err := synthetic_tushe.CandidateSource{Transactions: &txns{err: boom}}.Search(context.Background(), csScope, csReq())
	if !errors.Is(err, boom) {
		t.Errorf("err = %v; want the stand-in's own error", err)
	}
	if re := sourceread.ErrorOf(err); re == nil || re.Failure != sourceread.FailureUnavailable {
		t.Errorf("the port does not read it as UNAVAILABLE: %v", re)
	}
}

func TestAScopeWithNoPrincipalAsksNothing(t *testing.T) {
	tx := &txns{}
	_, err := synthetic_tushe.CandidateSource{Transactions: tx}.Search(context.Background(), sourceread.Scope{TenantID: "ten_synth01"}, csReq())
	if err == nil || len(tx.got) != 0 {
		t.Errorf("err = %v, asked %d times", err, len(tx.got))
	}
}
