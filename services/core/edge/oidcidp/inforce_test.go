package oidcidp_test

// TRU-RELEASE-2b (A2029; REQ-TRU-017 (b) and (d); INV-12, INV-16, INV-17; SoT v1.18 §39 approval invariants): whether a person is in force at the identity provider, asked of the provider over HTTP. A person who is
// no longer active is refused; a provider that cannot answer refuses (fail closed); an answer is reused for no longer than the bound the enterprise sets, which has no default. SYNTHETIC.

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
)

func (r *rig) inForce(tenant, sub string) (bool, error) {
	return r.a.InForce(context.Background(), tenant, sub)
}

func TestAnActivePersonIsInForceAndAnInactiveOrUnknownOneIsNot(t *testing.T) {
	r := newRig(t, options{})
	r.p.SetActive(tenantA, "usr-1", true)
	r.p.SetActive(tenantA, "usr-2", false)
	if in, err := r.inForce(tenantA, "usr-1"); err != nil || !in {
		t.Errorf("active: %v %v", in, err)
	}
	if in, err := r.inForce(tenantA, "usr-2"); err != nil || in {
		t.Errorf("inactive: %v %v", in, err)
	}
	if in, err := r.inForce(tenantA, "usr-unknown"); err != nil || in {
		t.Errorf("unknown to the provider: %v %v", in, err)
	}
}

// The question carries the tenant and the subject and the adapter's service credential, and never the person's session.
func TestTheQuestionNamesTheTenantTheSubjectAndTheServiceCredentialOnly(t *testing.T) {
	r := newRig(t, options{})
	r.p.SetActive(tenantA, "usr-1", true)
	if _, err := r.inForce(tenantA, "usr-1"); err != nil {
		t.Fatal(err)
	}
	if q := r.p.Questions(); len(q) != 1 || q[0] != tenantA+"/usr-1" {
		t.Errorf("questions %v", q)
	}
	if c := r.p.Credentials(); len(c) != 1 || c[0] != "Bearer "+r.cred {
		t.Errorf("credentials %v", c)
	}
}

// Whatever the provider does instead of an answer is an error and never "in force": a server fault, a refusal, a redirect, silence, junk, a missing or mistyped "active", an answer about another person or
// tenant, a body far over any answer's size, and a reply that is not JSON.
func TestAProviderThatCannotAnswerRefuses(t *testing.T) {
	for name, f := range map[string]idptest.Fault{"500": idptest.FaultStatus500, "403": idptest.FaultStatus403, "a redirect": idptest.FaultRedirect, "a redirect to an open answer": idptest.FaultRedirectToOpen, "silence": idptest.FaultHang, "junk": idptest.FaultJunk,
		"no active": idptest.FaultNoActive, "active as a string": idptest.FaultActiveAString, "another subject": idptest.FaultWrongSubject, "another tenant": idptest.FaultWrongTenant,
		"a huge body": idptest.FaultHuge, "not JSON": idptest.FaultHTML} {
		r := newRig(t, options{})
		r.p.SetActive(tenantA, "usr-1", true)
		r.p.SetFault(f)
		type answer struct {
			in  bool
			err error
		}
		done := make(chan answer, 1)
		go func() { in, err := r.inForce(tenantA, "usr-1"); done <- answer{in, err} }()
		select {
		case a := <-done:
			if a.err == nil || a.in {
				t.Errorf("%s: in force %v, err %v", name, a.in, a.err)
			}
		case <-time.After(5 * timeout):
			t.Errorf("%s: no answer within five times the bound %v", name, timeout)
		}
	}
}

// The service credential cannot be read: the question is not asked, and the error never holds the credential.
func TestACredentialThatCannotBeReadIsAnErrorAndTheProviderIsNotAsked(t *testing.T) {
	r := newRig(t, options{})
	r.cred = ""
	r.p.SetActive(tenantA, "usr-1", true)
	a, err := r.configWith(func(context.Context) (string, error) { return "", errCred })
	if err != nil {
		t.Fatal(err)
	}
	in, err := a.InForce(context.Background(), tenantA, "usr-1")
	if err == nil || in || len(r.p.Questions()) != 0 || strings.Contains(err.Error(), "secret") {
		t.Errorf("%v %v questions %v", in, err, r.p.Questions())
	}
}

// A person asked about with no identifier, or in a tenant the deployment does not serve, is not in force and the provider is not asked.
func TestAQuestionThatIsNotOneIsNotAskedOfTheProvider(t *testing.T) {
	r := newRig(t, options{tenants: []string{tenantA}})
	r.p.SetActive(tenantB, "usr-1", true)
	for _, c := range [][2]string{{"", "usr-1"}, {tenantA, ""}, {tenantB, "usr-1"}, {tenantA, "a/b"}, {tenantA, "a b"}, {tenantA, strings.Repeat("a", 65)}} {
		in, err := r.inForce(c[0], c[1])
		if in || err != nil {
			t.Errorf("%v: %v %v", c, in, err)
		}
	}
	if q := r.p.Questions(); len(q) != 0 {
		t.Errorf("the provider was asked %v", q)
	}
}

// MaxAnswerAge 0: every question goes to the provider. A person deactivated between the approval and the grant is refused at the grant.
func TestWithNoReuseTheGrantAsksAgainAndRefusesAPersonDeactivatedSinceTheApproval(t *testing.T) {
	r := newRig(t, options{maxAnswerAge: 0})
	r.p.SetActive(tenantA, "usr-1", true)
	if in, err := r.inForce(tenantA, "usr-1"); err != nil || !in { // the approval
		t.Fatalf("at the approval: %v %v", in, err)
	}
	r.p.SetActive(tenantA, "usr-1", false)
	if in, err := r.inForce(tenantA, "usr-1"); err != nil || in { // the grant
		t.Errorf("at the grant: %v %v, want refused", in, err)
	}
	if n := len(r.p.Questions()); n != 2 {
		t.Errorf("%d questions, want 2", n)
	}
}

// MaxAnswerAge d: an "active" answer is reused for at most d, measured on the adapter's clock, and then the provider is asked again. Nothing else is cached: an "inactive" answer is never reused.
func TestAnActiveAnswerIsReusedForAtMostTheBoundAndAnInactiveOneNever(t *testing.T) {
	const age = 5 * time.Minute
	r := newRig(t, options{maxAnswerAge: age})
	r.p.SetActive(tenantA, "usr-1", true)
	ask := func() bool {
		in, err := r.inForce(tenantA, "usr-1")
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	if !ask() || !ask() || len(r.p.Questions()) != 1 {
		t.Fatalf("within the bound the provider is asked once, asked %d", len(r.p.Questions()))
	}
	r.p.SetActive(tenantA, "usr-1", false)
	r.clk.Advance(age) // exactly the bound: still the same answer
	if !ask() || len(r.p.Questions()) != 1 {
		t.Errorf("at the bound the answer is reused, questions %d", len(r.p.Questions()))
	}
	r.clk.Advance(time.Second) // past the bound: the provider is asked, and says no
	if ask() || len(r.p.Questions()) != 2 {
		t.Errorf("past the bound the provider must be asked and refuse, questions %d", len(r.p.Questions()))
	}
	if ask() || len(r.p.Questions()) != 3 {
		t.Errorf("an inactive answer is never reused, questions %d", len(r.p.Questions()))
	}
	r.p.SetActive(tenantA, "usr-1", true)
	if !ask() {
		t.Error("a person made active again is found at the next question")
	}
}

// A provider that goes silent after an answer was cached: within the bound the cached answer stands (that is what the bound means), past it the person is refused.
func TestAProviderThatFailsAfterAnAnswerWasCachedIsRefusedPastTheBound(t *testing.T) {
	const age = time.Minute
	r := newRig(t, options{maxAnswerAge: age})
	r.p.SetActive(tenantA, "usr-1", true)
	if in, err := r.inForce(tenantA, "usr-1"); err != nil || !in {
		t.Fatal(in, err)
	}
	r.p.SetFault(idptest.FaultStatus500)
	if in, err := r.inForce(tenantA, "usr-1"); err != nil || !in {
		t.Errorf("within the bound: %v %v", in, err)
	}
	r.clk.Advance(age + time.Second)
	if in, err := r.inForce(tenantA, "usr-1"); err == nil || in {
		t.Errorf("past the bound with the provider down: %v %v, want refused", in, err)
	}
}

// A clock that moves backwards never makes an old answer young.
func TestAClockThatMovesBackwardsNeverMakesAnAnswerYoung(t *testing.T) {
	r := newRig(t, options{maxAnswerAge: 10 * time.Minute})
	r.p.SetActive(tenantA, "usr-1", true)
	r.clk.Advance(time.Hour)
	if _, err := r.inForce(tenantA, "usr-1"); err != nil {
		t.Fatal(err)
	}
	r.p.SetActive(tenantA, "usr-1", false)
	r.clk.Set(epoch) // an hour back
	if in, err := r.inForce(tenantA, "usr-1"); err != nil || in {
		t.Errorf("after the clock went back: %v %v, want the provider asked and the person refused", in, err)
	}
}

// One person's answer is never another's, in the same tenant or in another.
func TestAnAnswerIsOnlyForItsTenantAndItsPerson(t *testing.T) {
	r := newRig(t, options{maxAnswerAge: time.Hour})
	r.p.SetActive(tenantA, "usr-1", true)
	if in, _ := r.inForce(tenantA, "usr-1"); !in {
		t.Fatal("not in force")
	}
	if in, err := r.inForce(tenantB, "usr-1"); err != nil || in {
		t.Errorf("the same subject in another tenant: %v %v", in, err)
	}
	if in, err := r.inForce(tenantA, "usr-2"); err != nil || in {
		t.Errorf("another subject: %v %v", in, err)
	}
}

// Many questions at once: the same answers, and no race (run with -race).
func TestManyQuestionsAtOnceGiveTheSameAnswers(t *testing.T) {
	r := newRig(t, options{maxAnswerAge: time.Minute})
	r.p.SetActive(tenantA, "usr-1", true)
	var wg sync.WaitGroup
	var mu sync.Mutex
	bad := 0
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sub := "usr-1"
			if i%2 == 1 {
				sub = "usr-2"
			}
			in, err := r.inForce(tenantA, sub)
			mu.Lock()
			defer mu.Unlock()
			if err != nil || in != (sub == "usr-1") {
				bad++
			}
		}(i)
	}
	wg.Wait()
	if bad != 0 {
		t.Errorf("%d wrong answers", bad)
	}
}

// A request that ends while the provider is being asked ends the question: an error, never an answer.
func TestACancelledQuestionIsAnError(t *testing.T) {
	r := newRig(t, options{})
	r.p.SetActive(tenantA, "usr-1", true)
	release := r.p.Hold()
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := r.a.InForce(ctx, tenantA, "usr-1"); done <- err }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a cancelled question answered")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the question did not end")
	}
}
