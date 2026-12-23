package main

// TRU-24 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; A1789, A1787; SYNTHETIC): the route notes a refusal that is attributable to the verified principal (an ineligible approver, a self-approval, an approver
// not in force) with the session's own tenant, request, principal and role, and the store records it once for each principal and request. A refusal never changes because the note failed. The route counts
// every refusal in a metric hook. An answer on a synthetic standing source carries the label to the store.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

type refusalSink struct {
	mu    sync.Mutex
	got   []ConfirmationRefusal
	err   error
	calls int
}

func (s *refusalSink) NoteRefusal(_ context.Context, r ConfirmationRefusal) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.err != nil {
		return false, s.err
	}
	s.got = append(s.got, r)
	return true, nil
}

type metricSink struct {
	mu  sync.Mutex
	got []string
}

func (m *metricSink) ConfirmationRefused(outcome string, recorded bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.got = append(m.got, outcome)
}

type labels struct {
	label string
	err   error
}

func (l labels) LabelFor(context.Context, string) (string, error) { return l.label, l.err }

func refusalRig(t *testing.T, requirement string, src confirm.StandingSource, sink ConfirmationRefusals, m RefusalMetrics, l StandingLabels) *stRig {
	t.Helper()
	r := &stRig{iss: edgetest.NewIssuer(t), rq: confRequest(requirement), rc: &confAnswers{}}
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(t, r.iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Requests: r.rq, Answers: r.rc, Clock: clk, Timeout: time.Second, Evidence: confGate(r.rq), Standing: src, Refusals: sink, Metrics: m, Labels: l,
		Continue: func(_, requestID string) { r.continued = append(r.continued, requestID) }}
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	r.h = h
	return r
}

func TestARefusalOfAVerifiedPrincipalIsNotedWithTheSessionsOwnValues(t *testing.T) { // A1789, INV-12
	for name, tc := range map[string]struct {
		requirement string
		role        session.Role
		sub         string
		src         confirm.StandingSource
		outcome     string
	}{
		"an end user answering a request that is not theirs": {"MAKER_CHECKER", session.RoleEndUser, "prn_cust", activeFor("prn_cust"), "not_eligible"},
		"the requester answering their own ROLE request":     {"ROLE:approver", session.RoleApprover, confRequester, activeFor(confRequester), "not_eligible"},
		"an approver not in force":                           {"MAKER_CHECKER", session.RoleApprover, "prn_apr", &stFake{by: map[string]confirm.Standing{"prn_apr": confirm.StandingRevoked}}, "standing"},
		"an approver with no source composed":                {"MAKER_CHECKER", session.RoleApprover, "prn_apr", nil, "standing"},
	} {
		sink, met := &refusalSink{}, &metricSink{}
		r := refusalRig(t, tc.requirement, tc.src, sink, met, nil)
		code, _ := r.answer(tc.role, tc.sub, "ACCEPT")
		if code != http.StatusForbidden || r.rc.calls != 0 {
			t.Fatalf("%s: %d (store calls %d)", name, code, r.rc.calls)
		}
		if len(sink.got) != 1 || sink.got[0].TenantID != confTenant || sink.got[0].RequestID != confRequestID || sink.got[0].PrincipalID != tc.sub || sink.got[0].PrincipalKind != string(tc.role) ||
			sink.got[0].Outcome != tc.outcome {
			t.Errorf("%s: noted %+v", name, sink.got)
		}
		if len(met.got) != 1 || met.got[0] != tc.outcome {
			t.Errorf("%s: metric %v", name, met.got)
		}
	}
}

func TestAFailedNoteNeverChangesTheRefusal(t *testing.T) { // fail closed: the answer stays refused
	sink := &refusalSink{err: errors.New("the Record is down")}
	r := refusalRig(t, "MAKER_CHECKER", &stFake{by: map[string]confirm.Standing{}}, sink, nil, nil)
	code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" || sink.calls != 1 {
		t.Fatalf("%d %s (note calls %d)", code, body, sink.calls)
	}
}

func TestNothingIsNotedForAnAnswerThatIsNotRefusedOrForAnUnavailableSource(t *testing.T) { // A1789: no Record line for an outage or a success
	sink, met := &refusalSink{}, &metricSink{}
	r := refusalRig(t, "MAKER_CHECKER", activeFor("prn_apr"), sink, met, nil)
	if code, _ := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatal(code)
	}
	down := refusalRig(t, "MAKER_CHECKER", &stFake{err: errors.New("down")}, sink, met, nil)
	if code, _ := down.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusServiceUnavailable {
		t.Fatal(code)
	}
	if sink.calls != 0 || len(met.got) != 0 {
		t.Fatalf("noted %d, counted %v", sink.calls, met.got)
	}
}

func TestAFloodOfRefusalsIsNotedByEveryAttemptToTheStoreWhichRecordsOnce(t *testing.T) { // A1789: the once is the store's (trustpg2 NoteRefusal)
	sink := &refusalSink{}
	r := refusalRig(t, "MAKER_CHECKER", &stFake{by: map[string]confirm.Standing{}}, sink, nil, nil)
	for i := 0; i < 5; i++ {
		if code, _ := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusForbidden {
			t.Fatal(code)
		}
	}
	if sink.calls != 5 {
		t.Fatalf("%d notes", sink.calls)
	}
}

func TestTheSyntheticSourcesLabelReachesTheStoreAndAFailedLabelIsUnavailable(t *testing.T) { // A1787
	r := refusalRig(t, "MAKER_CHECKER", activeFor("prn_apr"), nil, nil, labels{label: "revocation not tested against a real source"})
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	if len(r.rc.got) != 1 || r.rc.got[0].StandingLabel != "revocation not tested against a real source" {
		t.Fatalf("%+v", r.rc.got)
	}
	plain := refusalRig(t, "MAKER_CHECKER", activeFor("prn_apr"), nil, nil, labels{})
	_, _ = plain.answer(session.RoleApprover, "prn_apr", "ACCEPT")
	if len(plain.rc.got) != 1 || plain.rc.got[0].StandingLabel != "" {
		t.Fatalf("%+v", plain.rc.got)
	}
	bad := refusalRig(t, "MAKER_CHECKER", activeFor("prn_apr"), nil, nil, labels{err: errors.New("down")})
	if code, _ := bad.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusServiceUnavailable || bad.rc.calls != 0 {
		t.Fatalf("%d (store calls %d)", code, bad.rc.calls)
	}
}
