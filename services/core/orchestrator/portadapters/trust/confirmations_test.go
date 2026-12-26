package trustport_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// TRU-12, the confirmation adapter conforming to the merged port of noema#757 (founder order of 19 Nov 2026, A341, interim, relayed, not yet committed). Proves REQ-TRU-009,
// REQ-AMB-004; INV-12, INV-17, INV-25. Status is PURE: the store has only a read method, so a write is impossible by construction; the tests pin what Status answers. The pack
// fixture is a test-only profile (no industry terms in core). All data is SYNTHETIC (AGENT-25).

var cpNow = time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)

const cpTTL = time.Hour

type cpPolicy struct {
	terms trustport.ConfirmationTerms
	err   error
}

func (p *cpPolicy) Terms(context.Context, intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	return p.terms, p.err
}

type cpStore struct {
	req   trustport.StoredRequest
	found bool
	err   error
	reads int
}

func (s *cpStore) Latest(context.Context, string, string, string, int) (trustport.StoredRequest, bool, error) {
	s.reads++
	return s.req, s.found, s.err
}

// cpPlanner is the Planner the adapter asks for the plan hash (A369, interim, relayed, not yet committed).
type cpPlanner struct {
	hash  string
	err   error
	calls []intake.PlanRequest
}

func (p *cpPlanner) Plan(_ context.Context, r intake.PlanRequest) (intake.Plan, error) {
	p.calls = append(p.calls, r)
	if p.err != nil {
		return intake.Plan{}, p.err
	}
	return intake.Plan{Hash: p.hash}, nil
}

type cpWorld struct {
	pol  *cpPolicy
	st   *cpStore
	pl   *cpPlanner
	path trustport.ConfirmationPath
}

func cpAdmitted() intake.AdmittedIntent {
	return intake.AdmittedIntent{TenantID: "ten_1", IntentID: "int_1", Version: 1, IntentNode: "node_1", IntentHash: "sha256:aa", PrincipalID: "prn_1", CorrelationID: "cor_1", TargetRef: "acct_1"}
}

func cpFresh() intake.FreshBinding {
	return intake.FreshBinding{ConfirmationBindingEvidenceHash: "sha256:cc", PolicyVersion: "pol_1"}
}

func cpBinding() confirm.BindingInput {
	return confirm.BindingInput{PrincipalID: "prn_1", IntentHash: "sha256:aa", CapabilityID: "cap_1", TargetRef: "acct_1", ParamsHash: "sha256:bb",
		EvidenceSetHash: "sha256:cc", PlanHash: "sha256:dd", PolicyVersion: "pol_1"}
}

func cpOpen(requirement string) trustport.StoredRequest {
	return trustport.StoredRequest{Request: confirm.Request{ID: "cfr_1", Binding: cpBinding(), Requirement: requirement, RequesterID: "prn_1", ExpiresAt: cpNow.Add(cpTTL).Unix()}, Signed: true}
}

func cpAnswered(requirement string, ev confirm.Event) trustport.StoredRequest {
	r := cpOpen(requirement)
	r.Answer = &trustport.StoredAnswer{EventID: "cfe_1", Event: ev}
	return r
}

func cpAccept(by string, roles ...string) confirm.Event {
	return confirm.Event{RequestID: "cfr_1", ApproverID: by, ApproverRoles: roles, Response: confirm.Accept, At: cpNow.Add(-time.Minute).Unix()}
}

func cpBuild(t *testing.T, requirement string, st *cpStore) *cpWorld {
	t.Helper()
	w := &cpWorld{pol: &cpPolicy{terms: trustport.ConfirmationTerms{Required: true, Requirement: requirement, ExpiresIn: cpTTL}}, st: st, pl: &cpPlanner{hash: "sha256:dd"}}
	p, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: w.pol, Store: w.st, Planner: w.pl, Clock: clock.NewManual(cpNow), Standing: cpAllInForce{}})
	if err != nil {
		t.Fatal(err)
	}
	w.path = p
	return w
}

func cpCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func cpNewRequest(requirement string) *intake.RequestSpec {
	return &intake.RequestSpec{Requirement: requirement, TTL: cpTTL}
}

func TestStatusNotRequiredWhenThePolicyAsksForNone(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{err: errors.New("must not be read")})
	w.pol.terms.Required = false
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationNotRequired}) || w.st.reads != 0 {
		t.Fatalf("got %+v %v reads %d", got, err, w.st.reads)
	}
}

func TestStatusNoRequestYetIsPendingWithANewRequestSpecAndNoID(t *testing.T) {
	w := cpBuild(t, "MAKER_CHECKER", &cpStore{})
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if err != nil || got.Status != intake.ConfirmationPending || got.RequestID != "" || got.EventID != "" || got.NewRequest == nil || *got.NewRequest != *cpNewRequest("MAKER_CHECKER") {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestStatusAnOpenUnexpiredRequestWithNoAnswerIsPendingWithItsIDAndNoNewRequest(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{req: cpOpen("SELF"), found: true})
	for i := 0; i < 3; i++ {
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
		if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationPending, RequestID: "cfr_1"}) {
			t.Fatalf("round %d: %+v %v", i, got, err)
		}
	}
}

func TestStatusAcceptThatResolvesToProceedIsGivenWithEventPlanHashAndRequestID(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationGiven, EventID: "cfe_1", PlanHash: "sha256:dd", RequestID: "cfr_1"}) {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestStatusIsPureAndRepeatable(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
	a, errA := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	b, errB := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if errA != nil || errB != nil || a != b || a.Status != intake.ConfirmationGiven || w.st.reads != 2 {
		t.Fatalf("%+v %v / %+v %v reads %d", a, errA, b, errB, w.st.reads)
	}
}

func TestStatusAGivenAnswerWithAnEmptyFreshValueIsRefusedNeverGiven(t *testing.T) {
	for name, f := range map[string]intake.FreshBinding{
		"no evidence hash":  {PolicyVersion: "pol_1"},
		"no policy version": {ConfirmationBindingEvidenceHash: "sha256:cc"},
		"both empty":        {},
	} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
			got, err := w.path.Status(cpCtx(t), cpAdmitted(), f)
			if !errors.Is(err, trustport.ErrBadAnswer) || got != (intake.Confirmation{}) {
				t.Fatalf("got %+v %v", got, err)
			}
		})
	}
}

func TestStatusDeclineIsDeclinedWithTheRequestIDEvenWithEmptyFreshValues(t *testing.T) {
	ev := cpAccept("prn_1")
	ev.Response = confirm.Decline
	for _, f := range []intake.FreshBinding{cpFresh(), {}} {
		w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", ev), found: true})
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), f)
		if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationDeclined, RequestID: "cfr_1"}) {
			t.Fatalf("got %+v %v", got, err)
		}
	}
}

func TestStatusExpiredIsPendingWithANewRequestAndNeverGiven(t *testing.T) {
	late := cpOpen("SELF")
	late.Request.ExpiresAt = cpNow.Add(-time.Second).Unix()
	answeredLate := cpAnswered("SELF", cpAccept("prn_1"))
	answeredLate.Request.ExpiresAt = cpNow.Add(-time.Second).Unix()
	answeredLate.Answer.Event.At = answeredLate.Request.ExpiresAt + 1
	usedLate := cpAnswered("SELF", cpAccept("prn_1"))
	usedLate.Request.ExpiresAt = cpNow.Add(-time.Second).Unix()
	usedLate.Answer.Event.At = usedLate.Request.ExpiresAt - 5
	for name, req := range map[string]trustport.StoredRequest{"no answer, past expiry": late, "answer after expiry": answeredLate, "accepted in time, used after expiry": usedLate} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", &cpStore{req: req, found: true})
			got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
			if err != nil || got.Status != intake.ConfirmationPending || got.RequestID != "" || got.EventID != "" || got.NewRequest == nil || *got.NewRequest != *cpNewRequest("SELF") {
				t.Fatalf("got %+v %v", got, err)
			}
		})
	}
}

func TestStatusPolicyChangedIsAPendingNewRequest(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
	f := cpFresh()
	f.PolicyVersion = "pol_2"
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), f)
	if err != nil || got.Status != intake.ConfirmationPending || got.RequestID != "" || got.EventID != "" || got.NewRequest == nil || *got.NewRequest != *cpNewRequest("SELF") {
		t.Fatalf("got %+v %v", got, err)
	}
}

// INV-25, A897 (SUBST_AUTH-01): an ACCEPT given for one binding, found against another (the evidence the approver saw changed after approval), is refused with the request it was
// given for; it is neither a grant nor a new request.
func TestStatusBindingChangedIsRefusedWithTheRequestAndNeverANewRequestOrAGrant(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
	f := cpFresh()
	f.ConfirmationBindingEvidenceHash = "sha256:ff"
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), f)
	if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: "cfr_1"}) {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestStatusNotEligibleAndWrongRequestFailClosed(t *testing.T) {
	other := cpAccept("prn_1")
	other.RequestID = "cfr_9"
	maybe := cpAccept("prn_1")
	maybe.Response = "MAYBE"
	cases := map[string]struct {
		req  trustport.StoredRequest
		want error
	}{
		"self, another approver":       {cpAnswered("SELF", cpAccept("prn_9")), trustport.ErrApproverNotEligible},
		"maker-checker, the requester": {cpAnswered("MAKER_CHECKER", cpAccept("prn_1")), trustport.ErrApproverNotEligible},
		"role missing":                 {cpAnswered("ROLE:checker", cpAccept("prn_9", "viewer")), trustport.ErrApproverNotEligible},
		"another request":              {cpAnswered("SELF", other), trustport.ErrWrongRequest},
		"unknown reply":                {cpAnswered("SELF", maybe), trustport.ErrWrongRequest},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", &cpStore{req: c.req, found: true})
			st, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
			if !errors.Is(err, c.want) || st != (intake.Confirmation{}) {
				t.Fatalf("status %+v %v", st, err)
			}
		})
	}
}

func TestStatusEligibilityBySelfMakerCheckerAndRole(t *testing.T) {
	cases := []struct {
		requirement string
		approver    string
		roles       []string
		given       bool
	}{
		{"SELF", "prn_1", nil, true}, {"SELF", "prn_2", nil, false},
		{"MAKER_CHECKER", "prn_2", []string{"approver"}, true}, {"MAKER_CHECKER", "prn_2", nil, false}, {"MAKER_CHECKER", "prn_2", []string{"customer"}, false}, {"MAKER_CHECKER", "prn_1", []string{"approver"}, false},
		{"ROLE:checker", "prn_2", []string{"checker"}, true}, {"ROLE:checker", "prn_2", []string{"other"}, false}, {"ROLE:checker", "prn_1", []string{"checker"}, false}, // TRU-23 (REQ-TRU-017 (a)): the requester prn_1 holds the role and still cannot approve their own request

	}
	for _, c := range cases {
		w := cpBuild(t, c.requirement, &cpStore{req: cpAnswered(c.requirement, cpAccept(c.approver, c.roles...)), found: true})
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
		if c.given && (err != nil || got.Status != intake.ConfirmationGiven) {
			t.Fatalf("%+v: got %+v %v", c, got, err)
		}
		if !c.given && !errors.Is(err, trustport.ErrApproverNotEligible) {
			t.Fatalf("%+v: got %+v %v", c, got, err)
		}
	}
}

// INV-25: a grant can follow only a Proceed. Whatever the stored answer and the fresh values, Given appears exactly when confirm.Resolve says Proceed against the binding
// rebuilt from the stored six values and f, and never otherwise. Seeded, so a failure reproduces.
func TestStatusPropertyNoGivenFromANonProceed(t *testing.T) {
	rng := rand.New(rand.NewSource(25))
	reqs := []string{"SELF", "MAKER_CHECKER", "ROLE:checker", "ROLE:", "BOGUS"}
	pick := func(xs ...string) string { return xs[rng.Intn(len(xs))] }
	for i := 0; i < 600; i++ {
		req := pick(reqs...)
		stored := cpAnswered(req, confirm.Event{RequestID: pick("cfr_1", "cfr_1", "cfr_2"), ApproverID: pick("prn_1", "prn_2", ""), ApproverRoles: []string{pick("checker", "viewer")},
			Response: confirm.Response(pick("ACCEPT", "ACCEPT", "DECLINE", "MAYBE", "")), At: cpNow.Add(time.Duration(rng.Intn(7200)-3600) * time.Second).Unix()})
		stored.Request.ExpiresAt = cpNow.Add(time.Duration(rng.Intn(7200)-3600) * time.Second).Unix()
		w := cpBuild(t, req, &cpStore{req: stored, found: true})
		f := intake.FreshBinding{ConfirmationBindingEvidenceHash: pick("sha256:cc", "sha256:c2", ""), PolicyVersion: pick("pol_1", "pol_2", "")}
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), f)
		fresh := cpBinding()
		fresh.EvidenceSetHash, fresh.PolicyVersion = f.ConfirmationBindingEvidenceHash, f.PolicyVersion
		res, rerr := confirm.Resolve(stored.Request, stored.Answer.Event, fresh)
		wantGiven := rerr == nil && res == confirm.Proceed && cpNow.Unix() <= stored.Request.ExpiresAt
		isGiven := err == nil && got.Status == intake.ConfirmationGiven
		if isGiven != wantGiven || (isGiven && (got.EventID == "" || got.RequestID != "cfr_1")) {
			t.Fatalf("iteration %d: %+v %+v %+v -> %+v %v; resolve %v %v", i, stored.Request, stored.Answer.Event, f, got, err, res, rerr)
		}
		if err == nil && got.Status == 0 {
			t.Fatalf("iteration %d: a zero status with no error", i)
		}
		if err == nil && got.Status != intake.ConfirmationPending && got.NewRequest != nil {
			t.Fatalf("iteration %d: NewRequest set on %v", i, got.Status)
		}
	}
}

func TestStatusEveryDependencyFailureIsAnErrorNeverPendingOrGiven(t *testing.T) {
	boom := errors.New("down")
	cases := map[string]func(*cpWorld){
		"policy": func(w *cpWorld) { w.pol.err = boom },
		"store":  func(w *cpWorld) { w.st.err = boom },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
			mutate(w)
			if st, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); !errors.Is(err, boom) || st != (intake.Confirmation{}) {
				t.Fatalf("status %+v %v", st, err)
			}
		})
	}
}

func TestStatusRefusesABadPolicyAndABadAdmittedIntent(t *testing.T) {
	for name, mutate := range map[string]func(*cpWorld){
		"unknown requirement": func(w *cpWorld) { w.pol.terms.Requirement = "ANYONE" },
		"no expiry":           func(w *cpWorld) { w.pol.terms.ExpiresIn = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", &cpStore{})
			mutate(w)
			got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
			if !errors.Is(err, trustport.ErrBadAnswer) || got != (intake.Confirmation{}) {
				t.Fatalf("got %+v %v", got, err)
			}
		})
	}
	for name, mutate := range map[string]func(*intake.AdmittedIntent){
		"tenant":    func(a *intake.AdmittedIntent) { a.TenantID = "" },
		"principal": func(a *intake.AdmittedIntent) { a.PrincipalID = "" },
		"intent":    func(a *intake.AdmittedIntent) { a.IntentID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			a := cpAdmitted()
			mutate(&a)
			w := cpBuild(t, "SELF", &cpStore{})
			if _, err := w.path.Status(cpCtx(t), a, cpFresh()); !errors.Is(err, trustport.ErrSession) {
				t.Fatalf("%v", err)
			}
		})
	}
	if _, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{}); !errors.Is(err, trustport.ErrConfig) {
		t.Fatalf("no ports: %v", err)
	}
	var zero trustport.ConfirmationPath
	if _, err := zero.Status(cpCtx(t), cpAdmitted(), cpFresh()); !errors.Is(err, trustport.ErrConfig) {
		t.Fatalf("zero value: %v", err)
	}
}

func TestStatusAStoredRequestOfAnotherPrincipalOrIntentIsANewRequestNeverGiven(t *testing.T) {
	for name, mutate := range map[string]func(*trustport.StoredRequest){
		"principal": func(r *trustport.StoredRequest) { r.Request.Binding.PrincipalID = "prn_9" },
		"requester": func(r *trustport.StoredRequest) { r.Request.RequesterID = "prn_9" },
		"intent":    func(r *trustport.StoredRequest) { r.Request.Binding.IntentHash = "sha256:99" },
	} {
		t.Run(name, func(t *testing.T) {
			req := cpAnswered("SELF", cpAccept("prn_1"))
			mutate(&req)
			w := cpBuild(t, "SELF", &cpStore{req: req, found: true})
			got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
			if err != nil || got.Status != intake.ConfirmationPending || got.NewRequest == nil || got.EventID != "" {
				t.Fatalf("got %+v %v", got, err)
			}
		})
	}
}

// The hand-over: what the Recorder persists for a Pending answer with a NewRequest. The requester is the admitted intent's principal (INV-12), never taken from the spec; the plan
// hash is the one the Planner gives now (A369), never one supplied by a caller.
func TestNewRequestForCarriesThePrincipalOfTheAdmittedIntentTheSpecAndThePlannersHash(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{})
	got, err := w.path.NewRequestFor(cpCtx(t), cpAdmitted(), cpNewRequest("ROLE:checker"))
	want := trustport.NewConfirmationRequest{TenantID: "ten_1", CorrelationID: "cor_1", IntentID: "int_1", IntentVersion: 1, IntentHash: "sha256:aa", RequesterID: "prn_1",
		Requirement: "ROLE:checker", TTL: cpTTL, PlanHash: "sha256:dd"}
	if err != nil || got != want {
		t.Fatalf("got %+v %v want %+v", got, err, want)
	}
	w.pl.err = intake.ErrPlanInvalid
	if got, err := w.path.NewRequestFor(cpCtx(t), cpAdmitted(), cpNewRequest("SELF")); !errors.Is(err, intake.ErrPlanInvalid) || got != (trustport.NewConfirmationRequest{}) {
		t.Fatalf("planner refusal: %+v %v", got, err)
	}
	w.pl.err, w.pl.hash = nil, ""
	if _, err := w.path.NewRequestFor(cpCtx(t), cpAdmitted(), cpNewRequest("SELF")); !errors.Is(err, trustport.ErrBadAnswer) {
		t.Fatalf("empty plan hash: %v", err)
	}
}

// A369: the adapter ASKS the Planner for the plan hash, with the request derived from the admitted intent exactly as T14 builds it (a confirmation is for one write).
func TestStatusAsksThePlannerWithTheRequestOfTheAdmittedIntent(t *testing.T) {
	want := intake.PlanRequest{TenantID: "ten_1", CorrelationID: "cor_1", IntentID: "int_1", IntentVersion: 1, IntentHash: "sha256:aa", IntentNode: "node_1", WriteRequired: true, Facts: map[string]string{intake.IntentIDFact: "int_1"}}
	for name, st := range map[string]*cpStore{"no request": {}, "open": {req: cpOpen("SELF"), found: true}, "answered": {req: cpAnswered("SELF", cpAccept("prn_1")), found: true}} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", st)
			if _, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); err != nil {
				t.Fatal(err)
			}
			if len(w.pl.calls) != 1 || !reflect.DeepEqual(w.pl.calls[0], want) {
				t.Fatalf("planner calls %+v", w.pl.calls)
			}
		})
	}
	w := cpBuild(t, "SELF", &cpStore{})
	w.pol.terms.Required = false
	if _, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); err != nil || len(w.pl.calls) != 0 {
		t.Fatalf("not required must not ask the planner: %v %+v", err, w.pl.calls)
	}
}

// A369: the plan the Planner gives NOW is the one compared with the stored request's, so a plan that drifted supersedes the request and a Given answer is never spent on it.
func TestStatusAPlanThatDriftedSupersedesAnOpenRequestAndRefusesAnAnsweredOne(t *testing.T) {
	for name, st := range map[string]*cpStore{"open": {req: cpOpen("SELF"), found: true}, "answered": {req: cpAnswered("SELF", cpAccept("prn_1")), found: true}} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "SELF", st)
			w.pl.hash = "sha256:ee"
			got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
			if name == "answered" { // A897: an ACCEPT found against another plan is refused, not turned into a new request
				if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: "cfr_1"}) {
					t.Fatalf("got %+v %v", got, err)
				}
				return
			}
			if err != nil || got.Status != intake.ConfirmationPending || got.RequestID != "" || got.EventID != "" || got.NewRequest == nil || *got.NewRequest != *cpNewRequest("SELF") {
				t.Fatalf("got %+v %v", got, err)
			}
		})
	}
}

// A369: a Planner error is an error the intake turns into UNKNOWN, on every path that needs the hash; ErrPlanInvalid stays recognisable. Never Given, never Pending.
func TestStatusAPlannerErrorIsAnErrorNeverGivenOrPending(t *testing.T) {
	boom := errors.New("planner down")
	for name, want := range map[string]error{"invalid": intake.ErrPlanInvalid, "dependency": boom} {
		for sname, st := range map[string]*cpStore{"no request": {}, "open": {req: cpOpen("SELF"), found: true}, "answered": {req: cpAnswered("SELF", cpAccept("prn_1")), found: true}} {
			t.Run(name+"/"+sname, func(t *testing.T) {
				w := cpBuild(t, "SELF", st)
				w.pl.err = want
				got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
				if !errors.Is(err, want) || got != (intake.Confirmation{}) {
					t.Fatalf("got %+v %v", got, err)
				}
			})
		}
	}
	w := cpBuild(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true})
	w.pl.hash = ""
	if got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); !errors.Is(err, trustport.ErrBadAnswer) || got != (intake.Confirmation{}) {
		t.Fatalf("empty plan hash: %+v %v", got, err)
	}
	if _, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: w.pol, Store: w.st, Clock: clock.NewManual(cpNow)}); !errors.Is(err, trustport.ErrConfig) {
		t.Fatalf("no planner: %v", err)
	}
}

// A365: the evidence-set hash is over the CONTENT of the evidence (payload hashes), so two snapshots with the same ids and different content have different hashes, and the
// adapter, given the changed hash, supersedes the request; the same content gives the same hash and the answer stands.
func TestStatusChangedEvidenceContentSupersedesTheRequest(t *testing.T) {
	h := func(c string) string {
		sum := sha256.Sum256([]byte(c))
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	set := func(a, b string) string {
		v, err := snapshot.SetHash([]snapshot.Pair{{EvidenceID: "evd_1", PayloadHash: h(a)}, {EvidenceID: "evd_2", PayloadHash: h(b)}})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	before, same, changed := set("balance=10", "limit=5"), set("balance=10", "limit=5"), set("balance=99", "limit=5")
	if before != same || before == changed {
		t.Fatalf("same ids with different content must differ: %s %s %s", before, same, changed)
	}
	req := cpAnswered("SELF", cpAccept("prn_1"))
	req.Request.Binding.EvidenceSetHash = before
	w := cpBuild(t, "SELF", &cpStore{req: req, found: true})
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), intake.FreshBinding{ConfirmationBindingEvidenceHash: same, PolicyVersion: "pol_1"})
	if err != nil || got.Status != intake.ConfirmationGiven {
		t.Fatalf("same content: %+v %v", got, err)
	}
	got, err = w.path.Status(cpCtx(t), cpAdmitted(), intake.FreshBinding{ConfirmationBindingEvidenceHash: changed, PolicyVersion: "pol_1"})
	if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: "cfr_1"}) { // A897: an ACCEPT found against changed content is refused
		t.Fatalf("changed content: %+v %v", got, err)
	}
	open := cpOpen("SELF")
	open.Request.Binding.EvidenceSetHash = before
	w = cpBuild(t, "SELF", &cpStore{req: open, found: true})
	got, err = w.path.Status(cpCtx(t), cpAdmitted(), intake.FreshBinding{ConfirmationBindingEvidenceHash: changed, PolicyVersion: "pol_1"})
	if err != nil || got.Status != intake.ConfirmationPending || got.RequestID != "" || got.NewRequest == nil {
		t.Fatalf("open request, changed content: %+v %v", got, err)
	}
}

// A1337 (REQ-TRU-015; INV-34): when the governed gate found the write above the approval threshold, the policy's governed terms decide, and they carry the packet terms into the request spec; a
// policy that gives none (or cannot be asked) ends the evaluation in an error, never in NotRequired.
type cpGovPolicy struct {
	cpPolicy
	gov trustport.ConfirmationTerms
}

func (p *cpGovPolicy) GovernedTerms(context.Context, intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	return p.gov, nil
}

func TestStatusForAGovernedApprovalUsesTheGovernedTermsAndCarriesThePacketTerms(t *testing.T) {
	pol := &cpGovPolicy{gov: trustport.ConfirmationTerms{Required: true, Requirement: "MAKER_CHECKER", ExpiresIn: cpTTL, Packet: &intake.PacketTerms{Summary: "Post one entry"}}}
	pol.terms = trustport.ConfirmationTerms{} // no policy rule asks for a confirmation
	p, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: pol, Store: &cpStore{}, Planner: &cpPlanner{hash: "sha256:dd"}, Clock: clock.NewManual(cpNow)})
	if err != nil {
		t.Fatal(err)
	}
	f := cpFresh()
	f.ConfirmRequired = true
	got, err := p.Status(cpCtx(t), cpAdmitted(), f)
	if err != nil || got.Status != intake.ConfirmationPending || got.NewRequest == nil || got.NewRequest.Requirement != "MAKER_CHECKER" || got.NewRequest.Packet == nil || got.NewRequest.Packet.Summary != "Post one entry" {
		t.Fatalf("got %+v %v", got, err)
	}
	pol.gov = trustport.ConfirmationTerms{}
	if _, err := p.Status(cpCtx(t), cpAdmitted(), f); err == nil {
		t.Fatal("a governed approval with no terms from the pack was answered; want an error")
	}
	plain, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: &cpPolicy{}, Store: &cpStore{}, Planner: &cpPlanner{hash: "sha256:dd"}, Clock: clock.NewManual(cpNow)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plain.Status(cpCtx(t), cpAdmitted(), f); err == nil {
		t.Fatal("a policy that cannot give governed terms answered; want an error")
	}
}

// A1377, N3 (REQ-CAP-006, INV-25; SYNTHETIC): the plan hash a confirmation is bound to is asked for with the sealed facts T10 kept, as T14 asks for the plan, so the two are the same plan.
func TestStatusAsksThePlannerForTheHashWithTheSealedFactsT10Kept(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{})
	f := cpFresh()
	f.SealedFacts = &intake.FactSet{Facts: map[string]string{"pending_text": "sealed@example.test"}}
	if _, err := w.path.Status(cpCtx(t), cpAdmitted(), f); err != nil {
		t.Fatal(err)
	}
	if len(w.pl.calls) != 1 || w.pl.calls[0].Facts["pending_text"] != "sealed@example.test" {
		t.Fatalf("planner asked %+v: the sealed fact is missing", w.pl.calls)
	}
}

// A1565 (REQ-TRU-015; INV-17): when T11 found no policy rule asking for a confirmation (NoPolicyConfirm), a capability that has a CONFIRM rule is not asked to confirm; a governed approval still is.
func TestTheConfirmationPathServesAPolicyConfirm(t *testing.T) {
	p, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: &cpPolicy{}, Store: &cpStore{}, Planner: &cpPlanner{hash: "sha256:dd"}, Clock: clock.NewManual(cpNow)})
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := any(p).(interface{ ServesPolicyConfirm() bool }); !ok || !s.ServesPolicyConfirm() {
		t.Fatal("the confirmation path does not say it records a policy CONFIRM (A1565)")
	}
}

func TestStatusNoPolicyConfirmIsNotRequiredAndAGovernedApprovalStillIs(t *testing.T) {
	pol := &cpGovPolicy{gov: trustport.ConfirmationTerms{Required: true, Requirement: "MAKER_CHECKER", ExpiresIn: cpTTL, Packet: &intake.PacketTerms{Summary: "Post one entry"}}}
	pol.terms = trustport.ConfirmationTerms{Required: true, Requirement: "SELF", ExpiresIn: cpTTL}
	p, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: pol, Store: &cpStore{}, Planner: &cpPlanner{hash: "sha256:dd"}, Clock: clock.NewManual(cpNow)})
	if err != nil {
		t.Fatal(err)
	}
	f := cpFresh()
	if got, err := p.Status(cpCtx(t), cpAdmitted(), f); err != nil || got.Status != intake.ConfirmationPending {
		t.Fatalf("a CONFIRM rule with no T11 answer: %+v %v, want Pending", got, err)
	}
	f.NoPolicyConfirm = true
	if got, err := p.Status(cpCtx(t), cpAdmitted(), f); err != nil || got.Status != intake.ConfirmationNotRequired {
		t.Fatalf("no policy rule asked: %+v %v, want NotRequired", got, err)
	}
	f.ConfirmRequired = true
	if got, err := p.Status(cpCtx(t), cpAdmitted(), f); err != nil || got.Status != intake.ConfirmationPending || got.NewRequest.Requirement != "MAKER_CHECKER" {
		t.Fatalf("a governed approval: %+v %v, want Pending MAKER_CHECKER", got, err)
	}
}

// A1565 (REQ-CAP-006, INV-25): the plan hash is asked for with T11's policy params, as T14 asks for the plan, so a graph with a policy param plans and the two plans are the same plan.
func TestStatusAsksThePlannerForTheHashWithThePolicyParamsT11Kept(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{})
	f := cpFresh()
	f.PolicyParams = &intake.ParamSet{ByCapability: map[string]map[string]string{"cap_1": {"subject": "declared"}}}
	if _, err := w.path.Status(cpCtx(t), cpAdmitted(), f); err != nil {
		t.Fatal(err)
	}
	if len(w.pl.calls) != 1 || w.pl.calls[0].PolicyParams["cap_1"]["subject"] != "declared" {
		t.Fatalf("planner calls %+v, want the policy params of T11", w.pl.calls)
	}
}

// A1565 (REQ-CAP-006, INV-25): the plan hash is asked for with the capabilities T14 names, so a Planner with a runnable set does not refuse the request.
func TestStatusAsksThePlannerForTheHashWithTheCapabilitiesT14Names(t *testing.T) {
	w := cpBuild(t, "SELF", &cpStore{})
	f := cpFresh()
	f.Capabilities = &intake.CapabilitySet{IDs: []string{"cap_1"}}
	if _, err := w.path.Status(cpCtx(t), cpAdmitted(), f); err != nil {
		t.Fatal(err)
	}
	if len(w.pl.calls) != 1 || len(w.pl.calls[0].Capabilities) != 1 || w.pl.calls[0].Capabilities[0] != "cap_1" {
		t.Fatalf("planner calls %+v, want the capabilities T14 names", w.pl.calls)
	}
}
