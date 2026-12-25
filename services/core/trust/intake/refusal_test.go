package intake_test

// TRU-14, A2156 (Interim; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-12, EC-E16): a refusal at T1 with no admitted intent asks the Refusals port for exactly one record before it is returned, and a refusal with an
// intent never does. Every value is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

var recKey = regexp.MustCompile(`\A[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\z`) // UUID version 8

type refusalSpy struct {
	got []intake.RefusalRequest
	err error
}

func (r *refusalSpy) RecordRefusal(_ context.Context, q intake.RefusalRequest) error {
	r.got = append(r.got, q)
	return r.err
}

func hashOf(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestA2156ARefusalWithNoIntentIsRecordedOnceWithTheSessionAndTheHashOfTheRawReference(t *testing.T) {
	for name, raw := range map[string]string{"an unknown intent": intentRef, "empty": "", "malformed": "int_synth0001", "not text": "\x00\xff\n", "huge": strings.Repeat("9", 1<<20)} {
		s, r := newSpy(), &refusalSpy{}
		s.getErr = intake.ErrNotFound // so is another tenant's intent: the port cannot tell them apart (REQ-SEC-004)
		svc := s.service()
		svc.Refusals = r
		q := request()
		q.IntentRef, q.TurnID = raw, rejTurn
		res, err := svc.Evaluate(ctx(t), q)
		if err != nil {
			t.Fatal(err)
		}
		want(t, name, res, decide.Reject, "INTENT_INVALID", decide.T1AdmittedIntent)
		if res.DecisionID != "" {
			t.Errorf("%s: a decision %s", name, res.DecisionID)
		}
		record := intake.RefusalRequest{TenantID: tenant, PrincipalID: principal, CorrelationID: "corr_synth0001", ReasonCodes: []string{"INTENT_INVALID"}, ReferenceHash: hashOf(raw), Key: rejTurn}
		if !reflect.DeepEqual(r.got, []intake.RefusalRequest{record}) {
			t.Errorf("%s: recorded %+v, want one %+v", name, r.got, record)
		}
	}
}

func TestA2156ARefusalThatIsNotOnTheRecordIsUnknownAndSaysSo(t *testing.T) { // EC-E16: never a REJECT nobody can prove, never an acceptance
	for _, raw := range []string{intentRef, "malformed"} {
		s := newSpy()
		s.getErr = intake.ErrNotFound
		svc := s.service()
		svc.Refusals = &refusalSpy{err: errFault}
		q := request()
		q.IntentRef = raw
		res, err := svc.Evaluate(ctx(t), q)
		if err != nil {
			t.Fatal(err)
		}
		if res.Decision.Outcome() != decide.Unknown || !reflect.DeepEqual(reasons(res.Decision), []string{"INTERNAL_ERROR"}) || res.FailedBecause != "RECORD" || res.FailedError == nil ||
			len(res.Trace) == 0 || last(res).Result != decide.StepFailed {
			t.Errorf("%q: %s %v because %q (%v), trace %v", raw, res.Decision.Outcome(), reasons(res.Decision), res.FailedBecause, res.FailedError, res.Trace)
		}
	}
}

// Every REJECT that has an intent has its Decision Record and the TRUST_REFUSED beside it: a second event would count it twice.
func TestA2156ARefusalWithAnIntentIsNotRecordedHere(t *testing.T) {
	for name, set := range map[string]func(*spy){"a newer version": func(s *spy) { s.latest = 3 }, "another person's": func(s *spy) { s.intent.PrincipalID = "usr_synth02" }, "the kill switch": func(s *spy) { s.enabled = false },
		"the store is down": func(s *spy) { s.getErr = errFault }} {
		s, r := newSpy(), &refusalSpy{}
		set(s)
		svc := s.service()
		svc.Refusals = r
		if _, err := svc.Evaluate(ctx(t), request()); err != nil {
			t.Fatal(err)
		}
		if len(r.got) != 0 {
			t.Errorf("%s: %+v", name, r.got)
		}
	}
}

func TestA2156WithNoTenantOrNoPrincipalThereIsNoRecordToWriteTo(t *testing.T) {
	for _, session := range []intake.Session{{PrincipalID: principal}, {TenantID: tenant}} {
		r := &refusalSpy{err: errFault}
		svc := newSpy().service()
		svc.Refusals = r
		q := request()
		q.Session, q.IntentRef = session, "malformed"
		res, err := svc.Evaluate(ctx(t), q)
		if err != nil || res.Decision.Outcome() == decide.Allow || len(r.got) != 0 {
			t.Errorf("%+v: %s (%v), %d recorded", session, res.Decision.Outcome(), err, len(r.got))
		}
	}
}

func TestA2156ALaterStepWithNoIntentIsOneRefusalUnderAKeyOfItsOwn(t *testing.T) {
	ask := func(change func(*intake.ContinuationRequest)) string {
		s, r := newSpy(), &refusalSpy{}
		s.needsWrite, s.getErr = true, intake.ErrNotFound
		q := stepOf(request())
		q.Request.IntentRef = "\xff not text"
		change(&q)
		svc := s.service()
		svc.Refusals, svc.Ports.Capabilities = r, rejCaps{s}
		res, err := svc.EvaluateStep(ctx(t), q)
		if err != nil {
			t.Fatal(err)
		}
		want(t, "a step", res, decide.Reject, "INTENT_INVALID", decide.T1AdmittedIntent)
		if len(r.got) != 1 || !recKey.MatchString(r.got[0].Key) {
			t.Fatalf("recorded %+v", r.got)
		}
		return r.got[0].Key
	}
	key := ask(func(*intake.ContinuationRequest) {})
	if again := ask(func(q *intake.ContinuationRequest) { q.Request.TurnID = rejTurn }); again != key {
		t.Errorf("the same step again: %s, want %s", again, key)
	}
	for name, change := range map[string]func(*intake.ContinuationRequest){
		"another capability": func(q *intake.ContinuationRequest) { q.CapabilityID = "syn.cap.other" }, "another fact": func(q *intake.ContinuationRequest) { q.Facts["ref"] = "case_synth0002" },
		"another prior decision": func(q *intake.ContinuationRequest) { q.DispositionDecisionID = "dec_synthdisp02" }, "another reference": func(q *intake.ContinuationRequest) { q.Request.IntentRef = "\xfe not text" },
		"another investigation": func(q *intake.ContinuationRequest) { q.Request.CorrelationID = "corr_synth0002" }, "another person": func(q *intake.ContinuationRequest) { q.Request.Session.PrincipalID = "usr_synth02" },
		"another tenant": func(q *intake.ContinuationRequest) { q.Request.Session.TenantID = "ten_zz" },
	} {
		if ask(change) == key {
			t.Errorf("%s has the same key", name)
		}
	}
}
