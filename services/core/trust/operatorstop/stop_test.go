package operatorstop_test

// TRU-14 (R21, R30 of 2 Jan 2027; REQ-TRU-010, REQ-SEC-006; INV-03, INV-12; A2409; SYNTHETIC): an operator stop is a core reason code, OPERATOR_STOP, outside the four outcomes. Who: an operator holding
// operator.stop. Scope: tenant, deployment or operation. Release: the same permission after a fresh sign-in; a stop never expires on its own. The tenant scope is the existing kill switch; another
// scope maps onto an EXE-12 brake only where a brake of that scope exists, and where none exists it is a named gap and never a guess.

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/operatorstop"
)

var now = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC) // SYNTHETIC clock

var cfg = operatorstop.Config{SignInMaxAge: 5 * time.Minute} // SYNTHETIC: injected, no default in code

func op(perms ...string) operatorstop.Operator {
	return operatorstop.Operator{ID: "opr_AAA", Permissions: perms, SignedInAt: now.Add(-time.Minute)}
}

func TestNoSignInAgeIsDefaulted(t *testing.T) {
	if err := (operatorstop.Config{}).Validate(); !errors.Is(err, operatorstop.ErrConfig) {
		t.Errorf("%v, want ErrConfig", err)
	}
	if err := (operatorstop.Config{SignInMaxAge: -1}).Validate(); !errors.Is(err, operatorstop.ErrConfig) {
		t.Errorf("%v, want ErrConfig", err)
	}
}

func TestOnlyAnOperatorWithTheStopPermissionMayStop(t *testing.T) {
	if err := operatorstop.MayStop(cfg, op("operator.stop"), now); err != nil {
		t.Errorf("a holder: %v", err)
	}
	for _, o := range []operatorstop.Operator{op(), op("hold.override"), op("operator.stops")} {
		if err := operatorstop.MayStop(cfg, o, now); !errors.Is(err, operatorstop.ErrNotPermitted) {
			t.Errorf("%v: %v, want ErrNotPermitted", o.Permissions, err)
		}
	}
}

// A stop needs no fresh sign-in: stopping must stay easy. A release needs the same permission and a sign-in inside the age.
func TestAReleaseNeedsTheSamePermissionAndAFreshSignIn(t *testing.T) {
	stale := op("operator.stop")
	stale.SignedInAt = now.Add(-6 * time.Minute)
	if err := operatorstop.MayStop(cfg, stale, now); err != nil {
		t.Errorf("a stop with an old sign-in: %v", err)
	}
	if err := operatorstop.MayRelease(cfg, stale, now); !errors.Is(err, operatorstop.ErrSignInStale) {
		t.Errorf("a release on an old sign-in: %v", err)
	}
	if err := operatorstop.MayRelease(cfg, op("operator.stop"), now); err != nil {
		t.Errorf("a release on a fresh sign-in: %v", err)
	}
	if err := operatorstop.MayRelease(cfg, op(), now); !errors.Is(err, operatorstop.ErrNotPermitted) {
		t.Errorf("a release without the permission: %v", err)
	}
	future := op("operator.stop")
	future.SignedInAt = now.Add(time.Hour)
	if err := operatorstop.MayRelease(cfg, future, now); !errors.Is(err, operatorstop.ErrSignInStale) {
		t.Errorf("a sign-in from the future: %v", err)
	}
	never := op("operator.stop")
	if err := operatorstop.MayRelease(cfg, never, now); err != nil {
		t.Error(err)
	}
	zero := operatorstop.Operator{ID: "opr_AAA", Permissions: []string{"operator.stop"}}
	if err := operatorstop.MayRelease(cfg, zero, now); !errors.Is(err, operatorstop.ErrSignInStale) {
		t.Errorf("no sign-in at all: %v", err)
	}
}

// R30: tenant is the kill switch; operation is a capability brake; deployment has no brake, so it is a named gap.
func TestTheScopesMapOntoTheExistingBrakesOnlyWhereOneExists(t *testing.T) {
	for scope, want := range map[operatorstop.Scope]string{operatorstop.ScopeTenant: "TENANT", operatorstop.ScopeOperation: "CAPABILITY"} {
		got, err := operatorstop.BrakeKind(scope)
		if err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", scope, got, err, want)
		}
	}
	if _, err := operatorstop.BrakeKind(operatorstop.ScopeDeployment); !errors.Is(err, operatorstop.ErrNoBrakeForScope) {
		t.Errorf("deployment: %v, want the named gap", err)
	}
	if _, err := operatorstop.BrakeKind("REGION"); !errors.Is(err, operatorstop.ErrNoBrakeForScope) {
		t.Errorf("an unknown scope: %v", err)
	}
	src, err := os.ReadFile("../../execution/brake/scope.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"TENANT"`, `"CAPABILITY"`} {
		if !strings.Contains(string(src), k) {
			t.Errorf("EXE-12 has no brake kind %s: the mapping is stale", k)
		}
	}
}

// Refusal first: a stop that covers the request refuses it with OPERATOR_STOP before anything else is evaluated; a stop that does not cover it changes nothing.
func TestAStopThatCoversARequestRefusesItWithOperatorStop(t *testing.T) {
	tenantStop := []operatorstop.Engaged{{Scope: operatorstop.ScopeTenant}}
	opStop := []operatorstop.Engaged{{Scope: operatorstop.ScopeOperation, Key: "fin.cap.create_escalation_case"}}
	for name, c := range map[string]struct {
		stops []operatorstop.Engaged
		want  bool
	}{"tenant stop": {tenantStop, true}, "covering operation stop": {opStop, true}, "another operation": {[]operatorstop.Engaged{{Scope: operatorstop.ScopeOperation, Key: "other.cap"}}, false},
		"no stop": {nil, false}, "an operation stop with no key covers nothing": {[]operatorstop.Engaged{{Scope: operatorstop.ScopeOperation}}, false}} {
		d := operatorstop.Evaluate(c.stops, "fin.cap.create_escalation_case")
		if d.Refused != c.want || (c.want && d.Reason != "OPERATOR_STOP") || (!c.want && d.Reason != "") {
			t.Errorf("%s: %+v, want refused=%v", name, d, c.want)
		}
	}
	if operatorstop.ReasonOperatorStop != "OPERATOR_STOP" {
		t.Error("the reason is not the core code")
	}
}

// A stop never expires on its own: it covers a request however long after it was engaged.
func TestAStopNeverExpires(t *testing.T) {
	e := operatorstop.Engaged{Scope: operatorstop.ScopeTenant, Since: now}
	for _, years := range []int{0, 1, 50} {
		_ = now.AddDate(years, 0, 0) // the clock is never read by the evaluation
		if d := operatorstop.Evaluate([]operatorstop.Engaged{e}, "any.cap"); !d.Refused {
			t.Errorf("after %d years the stop no longer refuses", years)
		}
	}
}

// A keyless operation stop and a request that names no capability never meet: nothing is refused on an empty match.
func TestAnEmptyKeyNeverMatchesAnEmptyCapability(t *testing.T) {
	if d := operatorstop.Evaluate([]operatorstop.Engaged{{Scope: operatorstop.ScopeOperation}}, ""); d.Refused {
		t.Errorf("%+v", d)
	}
}
