package synthetic_tushe_test

// EVD-07 slice 4 (A1250, A1399, A1766; REQ-CTX-001; INV-12, INV-19, AGENT-25): the case and complaint lists behind the generic list port. The rows are written out in full: they are the bytes the
// sealed evidence held before the port, and a changed byte is a changed digest. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type clPorts struct {
	cases      adapters.CasePage
	complaints adapters.ComplaintPage
	err        error
	asked      []any
}

func (p *clPorts) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	p.asked = append(p.asked, q)
	return p.cases, p.err
}

func (p *clPorts) FindComplaints(_ context.Context, q adapters.RecordQuery) (adapters.ComplaintPage, error) {
	p.asked = append(p.asked, q)
	return p.complaints, p.err
}

var (
	clCases      = sourceread.Target{Source: "acme.src.desk", ResourceKind: "acme.job"}
	clComplaints = sourceread.Target{Source: "acme.src.desk", ResourceKind: "acme.note"}
)

func clNew() (*clPorts, synthetic_tushe.CaseLists) {
	p := &clPorts{cases: adapters.CasePage{Complete: true, RawHash: tsHash, Items: []adapters.CaseRecord{{CaseID: "c2", Reference: "R <2>", Status: "ROUTED", OwnerQueue: "q.ops", Priority: "NORMAL",
		IdempotencyKey: "idk_1", RouteIdempotencyKey: "idk_2", VersionToken: "v1", CreatedAt: "2026-11-11T09:00:00+01:00", TenantID: "ten_aa", PrincipalID: "usr_ab12", TransactionRef: tsRef, ReasonCode: "DEBIT_NO_CREDIT",
		CreatedByIntent: "int_aa", Epoch: 3}}},
		complaints: adapters.ComplaintPage{Complete: false, NextCursor: "cur_2", RawHash: tsHash, Items: []adapters.ComplaintRecord{{ComplaintRef: "cmp_1", CaseID: "c2", IdempotencyKey: "idk_3",
			LoggedAt: "2026-11-11T08:31:00Z", ClockStartedAt: "2026-11-11T08:30:00Z", TenantID: "ten_aa"}}}}
	return p, synthetic_tushe.CaseLists{Ports: p, Cases: clCases, Complaints: clComplaints}
}

func TestACaseAndAComplaintAreListedAsTheyCame(t *testing.T) {
	p, s := clNew()
	prov := sourceread.Provenance{RawHash: tsHash, DataSource: "stand-in", Synthetic: true}
	for _, c := range []struct {
		name string
		req  sourceread.ListRequest
		want sourceread.List
		ask  any
	}{
		{"cases", sourceread.ListRequest{Target: clCases, SubjectRef: tsRef}, sourceread.List{Provenance: prov, Complete: true, Records: []sourceread.Listed{{ID: "c2", SubjectRef: tsRef, TenantID: "ten_aa", PrincipalID: "usr_ab12",
			Status: "ROUTED", Epoch: 3, At: time.Date(2026, 11, 11, 8, 0, 0, 0, time.UTC),
			Row: []byte(`{"case_id":"c2","created_at":"2026-11-11T09:00:00+01:00","created_by_intent":"int_aa","epoch":3,"owner_queue":"q.ops","priority":"NORMAL","reason_code":"DEBIT_NO_CREDIT","reference":"R \u003c2\u003e","status":"ROUTED","transaction_ref":"acme.transaction:TX1"}`)}}},
			adapters.CaseQuery{TenantID: "ten_aa", PrincipalID: "usr_ab12", TransactionRef: tsRef}},
		{"complaints", sourceread.ListRequest{Target: clComplaints, SubjectRef: "c2"}, sourceread.List{Provenance: prov, NextCursor: "cur_2", Records: []sourceread.Listed{{ID: "cmp_1", SubjectRef: "c2", TenantID: "ten_aa",
			At: time.Date(2026, 11, 11, 8, 31, 0, 0, time.UTC), Row: []byte(`{"case_id":"c2","clock_started_at":"2026-11-11T08:30:00Z","complaint_ref":"cmp_1","logged_at":"2026-11-11T08:31:00Z"}`)}}},
			adapters.RecordQuery{TenantID: "ten_aa", CaseID: "c2"}},
	} {
		p.asked = nil
		got, err := s.List(context.Background(), tsScope, c.req)
		for i := range got.Records {
			got.Records[i].At = got.Records[i].At.UTC()
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", c.name, err, got, c.want)
		}
		if !reflect.DeepEqual(p.asked, []any{c.ask}) {
			t.Errorf("%s: asked %+v; want one find in the session's scope, %+v", c.name, p.asked, c.ask)
		}
	}
}

// A record the core must refuse is passed on, never dropped and never repaired: dropping one would show a whole list that is not (INV-19).
func TestARecordThatCannotBeUsedIsPassedOnWithNoTime(t *testing.T) {
	p, s := clNew()
	bad := p.cases.Items[0]
	bad.CreatedAt, bad.TenantID, bad.CaseID = "2026-11-11T08:00:00", "ten_bb", ""
	p.cases.Items = append(p.cases.Items, bad)
	got, err := s.List(context.Background(), tsScope, sourceread.ListRequest{Target: clCases, SubjectRef: tsRef})
	if err != nil || len(got.Records) != 2 || !got.Records[1].At.IsZero() || got.Records[1].TenantID != "ten_bb" || got.Records[1].ID != "" {
		t.Errorf("%v, %+v", err, got.Records)
	}
	for _, change := range []func(*adapters.ComplaintRecord){func(c *adapters.ComplaintRecord) { c.LoggedAt = "soon" }, func(c *adapters.ComplaintRecord) { c.ClockStartedAt = "" }} {
		p, s := clNew()
		change(&p.complaints.Items[0])
		if got, err := s.List(context.Background(), tsScope, sourceread.ListRequest{Target: clComplaints, SubjectRef: "c2"}); err != nil || len(got.Records) != 1 || !got.Records[0].At.IsZero() {
			t.Errorf("a complaint with one unreadable time: %v, %+v; want no time", err, got.Records)
		}
	}
	p, s = clNew()
	p.complaints.Items[0].ClockStartedAt = "2026-11-12T00:00:00Z"
	if got, _ := s.List(context.Background(), tsScope, sourceread.ListRequest{Target: clComplaints, SubjectRef: "c2"}); len(got.Records) != 1 || !got.Records[0].At.Equal(time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("the time of a complaint is the later of its two: %+v", got.Records)
	}
}

func TestAFailedFindIsItsOwnErrorAndARequestForAnotherListReadsNothing(t *testing.T) {
	p, s := clNew()
	p.err = &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503", RawHash: tsHash}
	for _, req := range []sourceread.ListRequest{{Target: clCases, SubjectRef: tsRef}, {Target: clComplaints, SubjectRef: "c2"}} {
		got, err := s.List(context.Background(), tsScope, req)
		if re := sourceread.ErrorOf(err); !errors.Is(err, p.err) || re == nil || re.Failure != sourceread.FailureUnavailable || re.RawHash != tsHash || !reflect.DeepEqual(got, sourceread.List{}) {
			t.Errorf("%+v: %v, %+v; want the find's own error and no list", req.Target, err, got)
		}
	}
	p, s = clNew()
	same := s
	same.Complaints = same.Cases
	for name, c := range map[string]struct {
		s     synthetic_tushe.CaseLists
		scope sourceread.Scope
		req   sourceread.ListRequest
	}{
		"another source":      {s, tsScope, sourceread.ListRequest{Target: sourceread.Target{Source: "acme.src.other", ResourceKind: "acme.job"}, SubjectRef: tsRef}},
		"another kind":        {s, tsScope, sourceread.ListRequest{Target: sourceread.Target{Source: "acme.src.desk", ResourceKind: "acme.thing"}, SubjectRef: tsRef}},
		"no subject":          {s, tsScope, sourceread.ListRequest{Target: clCases}},
		"no principal":        {s, sourceread.Scope{TenantID: "ten_aa"}, sourceread.ListRequest{Target: clCases, SubjectRef: tsRef}},
		"two lists, one name": {same, tsScope, sourceread.ListRequest{Target: clCases, SubjectRef: tsRef}},
		"no ports":            {synthetic_tushe.CaseLists{Cases: clCases, Complaints: clComplaints}, tsScope, sourceread.ListRequest{Target: clCases, SubjectRef: tsRef}},
	} {
		if _, err := c.s.List(context.Background(), c.scope, c.req); sourceread.ErrorOf(err) == nil || sourceread.ErrorOf(err).Failure != sourceread.FailureInvalid || len(p.asked) != 0 {
			t.Errorf("%s: %v, %d finds; want INVALID and nothing read", name, err, len(p.asked))
		}
	}
}
