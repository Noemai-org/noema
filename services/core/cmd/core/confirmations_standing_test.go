package main

// TRU-23 (REQ-TRU-017, REQ-TRU-009; SoT §39 approval invariants (a), (b), (c); INV-12, INV-25; SYNTHETIC): the approval route shows the approver's authority in force at the time of the
// answer and refuses the requester's own answer to a ROLE request. The fakes are SYNTHETIC; the duplicate and concurrent answers are tested against the real store in
// confirmations_concurrency_test.go.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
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

func errBodyOf(t *testing.T, body string) (code, corr string) {
	t.Helper()
	var env struct {
		Error struct {
			Code          string `json:"code"`
			CorrelationID string `json:"correlation_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return env.Error.Code, env.Error.CorrelationID
}

// stFake is a standing source the test controls. It records every question.
type stFake struct {
	mu    sync.Mutex
	by    map[string]confirm.Standing
	err   error
	asked []string
}

func (f *stFake) Standing(_ context.Context, tenant, principal string) (confirm.Standing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, tenant+"/"+principal)
	if f.err != nil {
		return "", f.err
	}
	return f.by[principal], nil
}

func (f *stFake) set(principal string, s confirm.Standing) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.by[principal] = s
}

type stRig struct {
	h         http.Handler
	iss       *edgetest.Issuer
	rq        *confRequests
	rc        *confAnswers
	src       *stFake
	log       *bytes.Buffer
	continued []string
}

func newStRig(t *testing.T, requirement string, src *stFake) *stRig {
	t.Helper()
	if src == nil {
		return newStRigSource(t, requirement, nil)
	}
	r := newStRigSource(t, requirement, src)
	r.src = src
	return r
}

// newStRigSource is the rig over any standing source; nil composes none (which the route refuses, A1787).
func newStRigSource(t *testing.T, requirement string, src confirm.StandingSource) *stRig {
	t.Helper()
	r := &stRig{iss: edgetest.NewIssuer(t), rq: confRequest(requirement), rc: &confAnswers{}, log: &bytes.Buffer{}}
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(t, r.iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Requests: r.rq, Answers: r.rc, Clock: clk, Timeout: time.Second, Evidence: confGate(r.rq), Logger: slog.New(slog.NewJSONHandler(r.log, nil)),
		Continue: func(_, requestID string) { r.continued = append(r.continued, requestID) }}
	cfg.Standing = src
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	r.h = h
	return r
}

func (r *stRig) answer(role session.Role, sub, response string) (int, string) {
	rec := confPost(r.h, confToken(r.iss, role, sub), confPath, confAnswer(confRequestID, response))
	return rec.Code, rec.Body.String()
}

func activeFor(ids ...string) *stFake {
	f := &stFake{by: map[string]confirm.Standing{}}
	for _, id := range ids {
		f.by[id] = confirm.StandingActive
	}
	return f
}

// (b) An approver revoked while the request waited is refused, for an ACCEPT and for a DECLINE, and nothing is recorded or continued.
func TestAnApproverRevokedWhileTheRequestWaitedIsRefused(t *testing.T) {
	for _, response := range []string{"ACCEPT", "DECLINE"} {
		src := activeFor("prn_apr")
		r := newStRig(t, "MAKER_CHECKER", src)
		src.set("prn_apr", confirm.StandingRevoked) // revoked after the request was made, before the answer
		code, body := r.answer(session.RoleApprover, "prn_apr", response)
		if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" {
			t.Fatalf("%s by a revoked approver: %d %s", response, code, body)
		}
		if r.rc.calls != 0 || len(r.continued) != 0 {
			t.Fatalf("%s: the store was called %d times and %d continuations ran after a refusal", response, r.rc.calls, len(r.continued))
		}
		if strings.Contains(body, "revok") || strings.Contains(r.log.String(), "revok") {
			t.Fatalf("the cause leaked: %s %s", body, r.log.String())
		}
		if !strings.Contains(r.log.String(), `"outcome":"standing"`) || strings.Count(r.log.String(), "\n") != 1 {
			t.Fatalf("log = %s, want one refusal line with outcome standing", r.log.String())
		}
	}
}

// (b) The standing asked is the session's tenant and principal, once, and an active approver is answered as before.
func TestAnActiveApproverIsAskedAboutOnceAndRecorded(t *testing.T) {
	src := activeFor("prn_apr")
	r := newStRig(t, "MAKER_CHECKER", src)
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	if len(src.asked) != 1 || src.asked[0] != confTenant+"/prn_apr" || len(r.rc.got) != 1 || len(r.continued) != 1 {
		t.Fatalf("asked %v, recorded %d, continued %d", src.asked, len(r.rc.got), len(r.continued))
	}
}

// (b) Fail closed: a principal the source does not know, an odd value and a failed source each refuse; a failed source is 503, not a verdict about the person.
func TestAnApproverNotShownInForceIsRefusedAndASourceFailureIsUnavailable(t *testing.T) {
	cases := map[string]struct {
		src  *stFake
		code int
		err  string
	}{
		"unknown":  {&stFake{by: map[string]confirm.Standing{}}, http.StatusForbidden, "APPROVER_NOT_ELIGIBLE"},
		"odd":      {&stFake{by: map[string]confirm.Standing{"prn_apr": "active"}}, http.StatusForbidden, "APPROVER_NOT_ELIGIBLE"},
		"failed":   {&stFake{err: errors.New("down")}, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE"},
		"revoked":  {&stFake{by: map[string]confirm.Standing{"prn_apr": confirm.StandingRevoked}}, http.StatusForbidden, "APPROVER_NOT_ELIGIBLE"},
		"someone":  {&stFake{by: map[string]confirm.Standing{"prn_other": confirm.StandingActive}}, http.StatusForbidden, "APPROVER_NOT_ELIGIBLE"},
		"revoked2": {&stFake{by: map[string]confirm.Standing{"prn_apr": confirm.StandingRevoked, "prn_req": confirm.StandingActive}}, http.StatusForbidden, "APPROVER_NOT_ELIGIBLE"},
	}
	for name, c := range cases {
		r := newStRig(t, "MAKER_CHECKER", c.src)
		code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT")
		if e, _ := errBodyOf(t, body); code != c.code || e != c.err || r.rc.calls != 0 || len(r.continued) != 0 {
			t.Errorf("%s: %d %s (store calls %d, continued %d)", name, code, body, r.rc.calls, len(r.continued))
		}
	}
}

// (b) The authority is shown again at a replay: an approver revoked after the first ACCEPT cannot replay it into a new continuation.
func TestARevokedApproverCannotReplayAnEarlierAcceptIntoAContinuation(t *testing.T) {
	src := activeFor("prn_apr")
	r := newStRig(t, "MAKER_CHECKER", src)
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	src.set("prn_apr", confirm.StandingRevoked)
	if code, _ := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusForbidden {
		t.Fatalf("the replay by a revoked approver: %d", code)
	}
	if len(r.continued) != 1 {
		t.Fatalf("%d continuations, want the first only", len(r.continued))
	}
}

// (a) Eligibility is judged before the source is asked: an approver who may not answer causes no lookup (no oracle on who is revoked), and the requester holding the role is refused.
func TestARequesterHoldingTheRoleIsRefusedWithoutALookup(t *testing.T) {
	src := activeFor("prn_req", "prn_apr")
	for _, sub := range []string{confRequester} {
		r := newStRig(t, "ROLE:approver", src)
		code, body := r.answer(session.RoleApprover, sub, "ACCEPT")
		if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" {
			t.Fatalf("the requester answering their own ROLE:approver request: %d %s", code, body)
		}
		if r.rc.calls != 0 || len(r.continued) != 0 || len(src.asked) != 0 {
			t.Fatalf("store calls %d, continued %d, lookups %v: want none", r.rc.calls, len(r.continued), src.asked)
		}
	}
	r := newStRig(t, "ROLE:approver", src)
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("another holder of the role: %d %s", code, body)
	}
}
