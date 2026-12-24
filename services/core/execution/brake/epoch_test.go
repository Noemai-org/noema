package brake_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// EXE-12 (N5; REQ-EXE-008; INV-03; A835, A866; SYNTHETIC): an engage voids the grants issued before it, so a clear does not bring them back. A scope stops a spend while it is engaged, and
// after a clear it still stops every grant issued at or before its last engage. Identifiers are made up.

var (
	never   = time.Unix(0, 0).UTC() // a scope never engaged
	issued  = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	capKey  = brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}
	prnKey  = brake.Scope{Kind: brake.Principal, Key: "usr_1"}
	earlier = issued.Add(-time.Second)
	later   = issued.Add(time.Second)
)

func TestAnEngagedScopeStopsAGrantWhenIssued(t *testing.T) { // REQ-EXE-008
	got, ok := brake.Stopped([]brake.Mark{{Scope: capKey, Engaged: true, LastEngagedAt: earlier}}, "x.cap.alpha", "usr_1", issued)
	if !ok || got != capKey {
		t.Fatalf("stopped %v, scope %+v; want the capability scope", ok, got)
	}
}

func TestAClearedScopeStillStopsAGrantIssuedBeforeItsLastEngage(t *testing.T) { // the engage voids what was open
	for name, at := range map[string]time.Time{"after": later, "the same instant": issued} {
		got, ok := brake.Stopped([]brake.Mark{{Scope: prnKey, Engaged: false, LastEngagedAt: at}}, "x.cap.alpha", "usr_1", issued)
		if !ok || got != prnKey {
			t.Errorf("%s: stopped %v, scope %+v; want the principal scope", name, ok, got)
		}
	}
}

func TestAClearedScopeDoesNotStopAGrantIssuedAfterItsLastEngage(t *testing.T) {
	if got, ok := brake.Stopped([]brake.Mark{{Scope: capKey, Engaged: false, LastEngagedAt: earlier}}, "x.cap.alpha", "usr_1", issued); ok {
		t.Fatalf("stopped by %+v", got)
	}
}

func TestAScopeNeverEngagedStopsNothing(t *testing.T) {
	if got, ok := brake.Stopped([]brake.Mark{{Scope: capKey, LastEngagedAt: never}, {Scope: prnKey, LastEngagedAt: never}}, "x.cap.alpha", "usr_1", issued); ok {
		t.Fatalf("stopped by %+v", got)
	}
}

func TestAScopeOfAnotherCapabilityOrPrincipalStopsNothingEvenWhenEngagedLater(t *testing.T) { // A866: a scope never touches another
	marks := []brake.Mark{{Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}, Engaged: true, LastEngagedAt: later}, {Scope: brake.Scope{Kind: brake.Principal, Key: "usr_2"}, LastEngagedAt: later}}
	if got, ok := brake.Stopped(marks, "x.cap.alpha", "usr_1", issued); ok {
		t.Fatalf("stopped by %+v", got)
	}
}

func TestTheCapabilityScopeIsReportedBeforeThePrincipalScope(t *testing.T) { // A835 lock order
	marks := []brake.Mark{{Scope: prnKey, Engaged: true, LastEngagedAt: earlier}, {Scope: capKey, Engaged: false, LastEngagedAt: later}}
	got, ok := brake.Stopped(marks, "x.cap.alpha", "usr_1", issued)
	if !ok || got != capKey {
		t.Fatalf("stopped %v, scope %+v; want the capability scope first", ok, got)
	}
}

func TestNoMarksStopNothing(t *testing.T) {
	if _, ok := brake.Stopped(nil, "x.cap.alpha", "usr_1", issued); ok {
		t.Fatal("stopped by nothing")
	}
}
