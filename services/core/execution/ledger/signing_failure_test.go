package ledger_test

// SEC-24 step 5 (A2018; REQ-EXE-001, REQ-EXE-006, REQ-AUD-001; INV-03, INV-07, AGENT-07, AGENT-08; PERD §27.1, §32.4; SoT §47.4; SYNTHETIC keys, AGENT-25): a managed key service that cannot sign.
//
//	E8  (before dispatch): the Record event cannot be signed, so nothing is spent and nothing is sent: a refusal, with the grant unspent and still usable.
//	E11 (after dispatch):  the receipt cannot be signed, so the attempt stays open (DISPATCHING), nothing is re-sent, the sweeper later closes it with OUTCOME_UNKNOWN, and one alert is raised after recovery.
//
// The service is the in-process double (platform/signer/keyservicetest) behind the managed signer, so the fault is a real failed HTTPS call, not a stub of the code under test. Every Record event of the
// path is signed through the service.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

const execRef = "<provider-key-reference-execution-2>"

type fixedCreds struct{ c managed.Credentials }

func (f fixedCreds) Credentials(context.Context) (managed.Credentials, error) { return f.c, nil }

type alertSink struct {
	mu   sync.Mutex
	list []string
}

func (a *alertSink) AttemptRecovered(tenantID, grantID string) {
	a.mu.Lock()
	a.list = append(a.list, tenantID+"/"+grantID)
	a.mu.Unlock()
}
func (a *alertSink) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.list...)
}

// serviceWorld puts Execution's Record events and receipts behind the managed signer and the double, under key version 2 of core-execution (registered for the database check).
func serviceWorld(t *testing.T) (*world, *keyservicetest.Service, *alertSink) {
	t.Helper()
	w := newWorld(t)
	svc := keyservicetest.New(t, "ledger-e8", execRef)
	if _, err := w.admin.Exec(ctx(t), `SELECT key_register($1, 2, $2)`, "core-execution", []byte(svc.Public(execRef))); err != nil {
		t.Fatal(err)
	}
	ms, err := managed.NewForTest(managed.Config{KeyID: "core-execution.ed25519.2", ProviderKey: execRef, Public: svc.Public(execRef), Region: "eu-west-1",
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 400 * time.Millisecond, Attempts: 2, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute},
		Creds:    fixedCreds{c: managed.Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}, Clock: clock.NewManual(time.Now()), HTTP: svc.Client(),
		Sleep: func(context.Context, time.Duration) error { return nil }}, svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	sv := signing.ServiceSigner{S: ms}
	w.led.Rec.Signers["core-execution"] = sv
	w.ctl.Receipts = sv
	al := &alertSink{}
	w.ctl.Alerts = al
	return w, svc, al
}

// afterDispatch runs f when the dispatcher has answered: the point between E9 and E11.
type afterDispatch struct {
	inner controller.Dispatcher
	f     func()
}

func (a afterDispatch) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	r := a.inner.Dispatch(ctx, req)
	a.f()
	return r
}

func spentCount(t *testing.T, w *world, grantID string) int {
	return w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, grantID)
}

func openAttempts(t *testing.T, w *world) int {
	return w.count(t, `SELECT count(*) FROM idempotency_record WHERE status = 'DISPATCHING'`)
}

// INV-03, AGENT-08: a signing failure before dispatch is a refusal. The grant is not spent, nothing is sent, no Record event of the spend exists, and the same grant works when the service is back.
func TestASigningFailureAtE8IsARefusalAndTheGrantStaysUnspent(t *testing.T) {
	for _, fault := range []keyservicetest.Fault{keyservicetest.FaultDropConnection, keyservicetest.FaultSlow, keyservicetest.FaultThrottled, keyservicetest.FaultDenied, keyservicetest.FaultDisabled,
		keyservicetest.FaultWrongKey, keyservicetest.FaultShortSignature} {
		w, svc, _ := serviceWorld(t)
		g := w.issue(t, 1)
		svc.SetFault(fault)
		_, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if err == nil || !errors.Is(err, signer.ErrUnavailable) {
			t.Fatalf("fault %d: Execute returned %v; want an error wrapping signer.ErrUnavailable", fault, err)
		}
		if n := w.target.count(); n != 0 {
			t.Fatalf("fault %d: %d dispatches although the spend could not be signed", fault, n)
		}
		if n := spentCount(t, w, g.GrantID); n != 0 {
			t.Fatalf("fault %d: the grant was spent without a signed Record event", fault)
		}
		for _, e := range w.events(t) {
			if e == "GRANT_SPENT" || e == "DISPATCH_ATTEMPTED" || e == "RECEIPT" {
				t.Fatalf("fault %d: the Record holds %s for a refused spend", fault, e)
			}
		}
		if n := openAttempts(t, w); n != 0 {
			t.Fatalf("fault %d: %d attempts are open", fault, n)
		}
		svc.SetFault(keyservicetest.FaultNone)
		out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if err != nil || out.Receipt == nil {
			t.Fatalf("fault %d: the same grant, once the service is back: out=%+v err=%v", fault, out, err)
		}
		if n := w.target.count(); n != 1 {
			t.Fatalf("fault %d: %d dispatches after recovery, want 1", fault, n)
		}
	}
}

// INV-07, AGENT-07, AGENT-08, PERD §32.4: a receipt that cannot be signed after dispatch leaves the attempt open. The grant is spent, so it is not sent again (a replay is refused as one); the sweeper cannot
// close the attempt while the service is down; when it is back the sweeper writes OUTCOME_UNKNOWN (never an invented outcome), nothing is re-sent, and exactly one alert is raised.
func TestASigningFailureAtE11LeavesTheAttemptOpenAndIsClosedAsUnknown(t *testing.T) {
	w, svc, alerts := serviceWorld(t)
	g := w.issue(t, 1)
	w.ctl.Out = afterDispatch{inner: w.target, f: func() { svc.SetFault(keyservicetest.FaultDropConnection) }}

	_, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err == nil || !errors.Is(err, signer.ErrUnavailable) {
		t.Fatalf("Execute returned %v; want an error wrapping signer.ErrUnavailable", err)
	}
	if w.target.count() != 1 || spentCount(t, w, g.GrantID) != 1 || openAttempts(t, w) != 1 {
		t.Fatalf("dispatches=%d spent=%d open=%d; want 1, 1, 1", w.target.count(), spentCount(t, w, g.GrantID), openAttempts(t, w))
	}
	if n := w.count(t, `SELECT count(*) FROM execution_receipt`); n != 0 {
		t.Fatalf("%d receipts were stored for an unsigned receipt", n)
	}

	// Presented again while the service is down, the grant is refused (its Record events cannot be signed) and nothing is sent.
	if _, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); err == nil || w.target.count() != 1 {
		t.Fatalf("a spent grant presented while the service is down: err=%v dispatches=%d; want an error and 1 dispatch", err, w.target.count())
	}

	// The sweeper cannot close it while the service is down: no receipt, no alert.
	n, err := w.ctl.Recover(ctx(t), tenant)
	if err == nil || n != 0 || len(alerts.all()) != 0 || openAttempts(t, w) != 1 {
		t.Fatalf("Recover while down: n=%d err=%v alerts=%v open=%d; want it to fail with nothing written", n, err, alerts.all(), openAttempts(t, w))
	}

	// The service is back. The spent grant presented again is a replay and nothing is sent.
	svc.SetFault(keyservicetest.FaultNone)
	if out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); err != nil || !out.Replayed || w.target.count() != 1 {
		t.Fatalf("a spent grant presented again: out=%+v err=%v dispatches=%d; want a replay and 1 dispatch", out, err, w.target.count())
	}
	// OUTCOME_UNKNOWN, no new dispatch, one alert.
	n, err = w.ctl.Recover(ctx(t), tenant)
	if err != nil || n != 1 {
		t.Fatalf("Recover after recovery: n=%d err=%v", n, err)
	}
	if got := w.count(t, `SELECT count(*) FROM execution_receipt WHERE execution_state = 'OUTCOME_UNKNOWN'`); got != 1 {
		t.Fatalf("%d OUTCOME_UNKNOWN receipts, want 1", got)
	}
	if w.target.count() != 1 || openAttempts(t, w) != 0 {
		t.Fatalf("after recovery: dispatches=%d open=%d; want 1 and 0", w.target.count(), openAttempts(t, w))
	}
	if again, err := w.ctl.Recover(ctx(t), tenant); err != nil || again != 0 {
		t.Fatalf("a second sweep wrote %d receipts (err=%v)", again, err)
	}
	if got := alerts.all(); len(got) != 1 || got[0] != tenant+"/"+g.GrantID {
		t.Fatalf("alerts after recovery: %v; want exactly one for the grant", got)
	}
}

// A crash or a signing fault at every step: the service goes down at each step boundary of PERD §27.1, comes back, and the system recovers. At no point is anything sent twice, no attempt is left open
// after the sweep, and a Record event exists only if it was signed (the database refuses the rest).
func TestAServiceThatFailsAtEveryStepNeverCausesASecondDispatch(t *testing.T) {
	for _, p := range controller.Points() {
		w, svc, _ := serviceWorld(t)
		g := w.issue(t, 1)
		w.ctl.Boundary = func(at controller.Point) error {
			if at == p {
				svc.SetFault(keyservicetest.FaultDropConnection)
			}
			return nil
		}
		_, _ = w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if w.target.count() > 1 {
			t.Fatalf("point %d: %d dispatches during the failure", p, w.target.count())
		}
		svc.SetFault(keyservicetest.FaultNone)
		w.ctl.Boundary = nil
		if _, err := w.ctl.Recover(ctx(t), tenant); err != nil {
			t.Fatalf("point %d: Recover after recovery: %v", p, err)
		}
		_, _ = w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if n := w.target.count(); n > 1 {
			t.Fatalf("point %d: %d dispatches after recovery: a grant was used twice", p, n)
		}
		if n := openAttempts(t, w); n != 0 {
			t.Fatalf("point %d: %d attempts are still open after recovery", p, n)
		}
		if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_SPENT'`); n > 1 {
			t.Fatalf("point %d: %d GRANT_SPENT events", p, n)
		}
	}
}
