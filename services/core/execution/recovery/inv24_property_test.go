package recovery_test

// INV-24 (property): retry-safety NONE is never auto-retried; a retry is authorised only when the capability's declared retry_safety explicitly allows it, and only
// as an authorisation that still needs a new grant (AGENT-08). A2297. Everything is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/recovery"
)

// lookup is one drawn answer of the registry: a declared value, a failure, a panic, or no registry at all.
type lookup struct {
	declared string
	err      error
	panic    bool
	absent   bool
}

func (l lookup) RetrySafety(context.Context, string, string) (string, error) {
	if l.panic {
		panic("the registry blew up")
	}
	return l.declared, l.err
}

// run is one case of the property: the answer of the registry, the capability the finding names and the outcome Trust gave. fatalf reports a failure.
func run(t *testing.T, fatalf func(string, ...any), l lookup, capability, outcome string) {
	f := absence()
	f.Capability = capability
	var reg recovery.RetrySafety = l
	if l.absent {
		reg = nil
	}
	al := &alerts{}
	res, err := (recovery.Handler{Trust: &trust{dec: recovery.Decision{DecisionID: "dec_9", Outcome: outcome}}, Alerts: al, Findings: always(f), RetrySafety: reg}).Handle(ctx(t), req())
	if err != nil {
		fatalf("err = %v", err)
	}
	allowed := (l.declared == "NATIVE_IDEMPOTENT" || l.declared == "QUERYABLE_BY_KEY") && l.err == nil && !l.panic && !l.absent && capability != ""
	want := outcome == "ALLOW" && allowed
	if got := res.Action == recovery.RetryAuthorised; got != want {
		fatalf("outcome %s, declared %q, lookup %+v, capability %q: result %+v, want retry = %v", outcome, l.declared, l, capability, res, want)
	}
	if l.declared == "NONE" && res.Action == recovery.RetryAuthorised {
		fatalf("NONE was retried: %+v", res)
	}
	if outcome == "ALLOW" && !allowed && (len(al.got) != 1 || al.got[0].Cause != "RETRY_NOT_ALLOWED") {
		fatalf("a denied retry raised %+v, want one RETRY_NOT_ALLOWED alert", al.got)
	}
}

var declaredValues = []string{"NATIVE_IDEMPOTENT", "QUERYABLE_BY_KEY", "NONE", "", "none", "SAFE", " QUERYABLE_BY_KEY", "NATIVE_IDEMPOTENT "}

func TestINV24ARetryIsAuthorisedOnlyWhenTheDeclaredRetrySafetyAllowsItAndAnythingElseIsDenied(t *testing.T) {
	// Every declared value under every way the registry can fail, a named and an unnamed capability, and every outcome: the cases that matter are rare among random draws, so they are all run first.
	for _, d := range declaredValues {
		for _, mode := range []string{"ok", "err", "panic", "absent"} {
			for _, capability := range []string{"src.cap.reverse", ""} {
				for _, outcome := range []string{"ALLOW", "CONFIRM", "WAIT", "REJECT", "ESCALATE", "UNKNOWN"} {
					l := lookup{declared: d, err: map[bool]error{true: errors.New("registry down")}[mode == "err"], panic: mode == "panic", absent: mode == "absent"}
					run(t, t.Fatalf, l, capability, outcome)
				}
			}
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		l := lookup{declared: rapid.OneOf(rapid.SampledFrom(declaredValues), rapid.StringN(0, 12, 24)).Draw(rt, "declared")}
		switch rapid.IntRange(0, 5).Draw(rt, "failure") {
		case 0:
			l.err = errors.New("registry down")
		case 1:
			l.panic = true
		case 2:
			l.absent = true
		}
		capability := rapid.SampledFrom([]string{"src.cap.reverse", "src.cap.reverse", ""}).Draw(rt, "capability")
		outcome := rapid.SampledFrom([]string{"ALLOW", "ALLOW", "ALLOW", "CONFIRM", "WAIT", "REJECT", "ESCALATE", "UNKNOWN"}).Draw(rt, "outcome")
		run(t, rt.Fatalf, l, capability, outcome)
	})
}
