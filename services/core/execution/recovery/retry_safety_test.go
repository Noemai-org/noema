package recovery_test

// INV-24, A2297: recovery may authorise a retry only when the capability's retry_safety explicitly allows it, and only with a new grant
// (AGENT-08); anything else is denied by default. REQ-RCV-001, REQ-EXE-006, INV-24, AGENT-08. Everything is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/recovery"
)

// safety answers the declared retry_safety of a capability for a tenant; a missing capability is an error.
type safety struct {
	by    map[string]string
	err   error
	panic bool
	asked []string
}

func (s *safety) RetrySafety(_ context.Context, _, capability string) (string, error) {
	s.asked = append(s.asked, capability)
	if s.panic {
		panic("the registry blew up")
	}
	if s.err != nil {
		return "", s.err
	}
	v, ok := s.by[capability]
	if !ok {
		return "", errors.New("not registered")
	}
	return v, nil
}

// allowsRetry is a registry that declares QUERYABLE_BY_KEY for every capability: the tests of RCV-05 are about the absence, not the declaration.
func allowsRetry() recovery.RetrySafety { return everyCapability("QUERYABLE_BY_KEY") }

type everyCapability string

func (e everyCapability) RetrySafety(context.Context, string, string) (string, error) {
	return string(e), nil
}

// withCapability is the synthetic authoritative absence of a write of the capability named c.
func withCapability(c string) recovery.Finding {
	f := absence()
	f.Capability = c
	return f
}

// INV-24: the two declared values that make a retry safe allow it; the result is still only an authorisation, never a write.
func TestARetryIsAuthorisedWhenTheCapabilityDeclaresItSafe(t *testing.T) {
	for _, declared := range []string{"NATIVE_IDEMPOTENT", "QUERYABLE_BY_KEY"} {
		al := &alerts{}
		s := &safety{by: map[string]string{"src.cap.reverse": declared}}
		res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: always(withCapability("src.cap.reverse")), RetrySafety: s}).Handle(ctx(t), req())
		if err != nil || res.Action != recovery.RetryAuthorised || res.DecisionID != "dec_9" || len(al.got) != 0 || len(s.asked) == 0 || s.asked[0] != "src.cap.reverse" {
			t.Fatalf("%s: result = %+v, err = %v, alerts = %+v, asked = %v; want RETRY_AUTHORISED for the finding's capability", declared, res, err, al.got, s.asked)
		}
	}
}

// INV-24: every other answer is denied by default: NONE, an empty or unknown value, a failed or panicking lookup, an unregistered capability, a
// finding that names no capability, and no registry at all.
func TestARetryIsDeniedUnlessTheCapabilityExplicitlyAllowsIt(t *testing.T) {
	cases := map[string]struct {
		f recovery.Finding
		s recovery.RetrySafety
	}{
		"NONE":                         {withCapability("src.cap.reverse"), &safety{by: map[string]string{"src.cap.reverse": "NONE"}}},
		"an empty value":               {withCapability("src.cap.reverse"), &safety{by: map[string]string{"src.cap.reverse": ""}}},
		"a value nobody knows":         {withCapability("src.cap.reverse"), &safety{by: map[string]string{"src.cap.reverse": "SAFE"}}},
		"a lower-case value":           {withCapability("src.cap.reverse"), &safety{by: map[string]string{"src.cap.reverse": "queryable_by_key"}}},
		"a failed lookup":              {withCapability("src.cap.reverse"), &safety{err: errors.New("registry down")}},
		"a panicking lookup":           {withCapability("src.cap.reverse"), &safety{panic: true}},
		"an unregistered capability":   {withCapability("src.cap.other"), &safety{by: map[string]string{"src.cap.reverse": "QUERYABLE_BY_KEY"}}},
		"a finding with no capability": {withCapability(""), &safety{by: map[string]string{"": "QUERYABLE_BY_KEY"}}},
		"no registry":                  {withCapability("src.cap.reverse"), nil},
	}
	for name, c := range cases {
		al := &alerts{}
		res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: always(c.f), RetrySafety: c.s}).Handle(ctx(t), req())
		if err != nil || res.Action != recovery.Escalate || res.DecisionID != "" || len(al.got) != 1 || al.got[0].Cause != "RETRY_NOT_ALLOWED" {
			t.Errorf("%s: result = %+v, err = %v, alerts = %+v; want ESCALATE, no decision, RETRY_NOT_ALLOWED", name, res, err, al.got)
		}
	}
}

// INV-24: the retry-safety check never replaces the absence check: no proof of absence is still ABSENCE_NOT_PROVEN, and the registry is not asked.
func TestTheRetrySafetyCheckComesAfterTheAbsenceCheck(t *testing.T) {
	al := &alerts{}
	s := &safety{by: map[string]string{"src.cap.reverse": "QUERYABLE_BY_KEY"}}
	res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: always(recovery.Finding{Capability: "src.cap.reverse"}), RetrySafety: s}).Handle(ctx(t), req())
	if err != nil || res.Action != recovery.Escalate || len(al.got) != 1 || al.got[0].Cause != "ABSENCE_NOT_PROVEN" || len(s.asked) != 0 {
		t.Fatalf("result = %+v, err = %v, alerts = %+v, asked = %v; want ESCALATE, ABSENCE_NOT_PROVEN, no lookup", res, err, al.got, s.asked)
	}
}

// INV-24: a Trust outcome other than ALLOW never reaches the registry and never authorises a retry, whatever the capability declares.
func TestNoOtherTrustOutcomeAsksTheRegistryOrAuthorisesARetry(t *testing.T) {
	for _, out := range []string{"CONFIRM", "CLARIFY", "WAIT", "REJECT", "ESCALATE"} {
		s := &safety{by: map[string]string{"src.cap.reverse": "QUERYABLE_BY_KEY"}}
		tr := &trust{dec: recovery.Decision{DecisionID: "dec_2", Outcome: out}}
		res, err := (recovery.Handler{Trust: tr, Alerts: &alerts{}, Findings: always(withCapability("src.cap.reverse")), RetrySafety: s}).Handle(ctx(t), req())
		if err != nil || res.Action != recovery.Escalate || len(s.asked) != 0 {
			t.Errorf("%s: result = %+v, err = %v, asked = %v; want ESCALATE and no lookup", out, res, err, s.asked)
		}
	}
}

// cancelling declares a safe value but ends the context while it answers: the answer arrived too late to rely on (INV-07, INV-24).
type cancelling struct{ cancel context.CancelFunc }

func (c cancelling) RetrySafety(context.Context, string, string) (string, error) {
	c.cancel()
	return "QUERYABLE_BY_KEY", nil
}

func TestARetrySafetyAnswerThatArrivesAfterTheContextEndedIsNoPermission(t *testing.T) {
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	al := &alerts{}
	res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: always(withCapability("src.cap.reverse")), RetrySafety: cancelling{cancel}}).Handle(c, req())
	if err != nil || res.Action != recovery.Escalate || len(al.got) != 1 || al.got[0].Cause != "RETRY_NOT_ALLOWED" {
		t.Fatalf("result = %+v, err = %v, alerts = %+v; want ESCALATE and RETRY_NOT_ALLOWED", res, err, al.got)
	}
}
