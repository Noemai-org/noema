package store_test

// RCV-02, ruling A1964 (PERD 30.2 and 32.2; SoT US-16, INV-04, INV-07, EC-E16): an outcome nobody could prove raises the operator alert the Record already names, OPS_ALERT_RAISED, in the
// verdict's own transaction. Two verdicts are unproved: UNKNOWN, and NOT_ACHIEVED with POSTCONDITION_UNVERIFIED (the target said yes and shows nothing). An outcome that was read and
// understood raises none. The alert carries no payload: it points at the verdict, which holds the reason. All data is SYNTHETIC.

import (
	"fmt"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

const (
	ackedReceipt = "rcp_acked1"
	ackedGrant   = "grt_acked1"
)

// acked points the flow at a write the target acknowledged.
func (f *flow) acked(t *testing.T) {
	t.Helper()
	f.seedState(t, tenant, ackedGrant, ackedReceipt, "ACKNOWLEDGED", verifiedAt)
	f.req.ReceiptID, f.req.VerificationID = ackedReceipt, "vrf_acked1"
}

func (f *flow) alerts(t *testing.T) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED'`)
}

func (f *flow) wantOneAlertOf(t *testing.T, verdictID string) {
	t.Helper()
	if n := f.alerts(t); n != 1 {
		t.Fatalf("operator alerts = %d, want 1 (Record %v)", n, f.events(t))
	}
	if n := f.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'OPS_ALERT_RAISED' AND tenant_id = $1 AND correlation_id = $2 AND object_ref = $3 AND written_by = 'core-outcome'`,
		tenant, corr, verdictID); n != 1 {
		t.Fatalf("no operator alert of Outcome's names the verdict %s in its own correlation", verdictID)
	}
	f.verifyChain(t)
}

// PERD 30.2, US-16: the target acknowledged the write and shows nothing: the operator is alerted, once, after the verdict and its request.
func TestAnAcknowledgedWriteWithNoEffectRaisesOneOperatorAlert(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	f.acked(t)
	f.pages.byKey, f.pages.byTx = []verifier.TargetPage{done()}, []verifier.TargetPage{done()}
	res, err := f.v.Verify(ctx(t), f.req)
	if err != nil || res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonPostconditionUnchecked {
		t.Fatalf("%+v %v", res, err)
	}
	if got := f.events(t); !eq(got, []string{"VERIFICATION_READ", "VERIFICATION_READ", "VERDICT", "RECOVERY_REQUESTED", "OPS_ALERT_RAISED"}) {
		t.Fatalf("events = %v", got)
	}
	f.wantOneAlertOf(t, res.VerdictID)
	// The same verification again answers from the stored verdict: no second alert.
	if again, err := f.v.Verify(ctx(t), f.req); err != nil || !again.Replayed {
		t.Fatalf("%+v %v", again, err)
	}
	f.wantOneAlertOf(t, res.VerdictID)
}

// PERD 30.2: the reads ran out, or the receipt cannot be trusted: UNKNOWN, and an operator is told.
func TestAnUnknownOutcomeRaisesOneOperatorAlert(t *testing.T) {
	for name, c := range map[string]struct {
		auth verifier.Authenticity
		err  error
	}{
		"the reads ran out":             {verifier.AuthValid, &verifier.ReadError{Kind: verifier.ReadUnavailable}},
		"the receipt cannot be trusted": {verifier.AuthInvalid, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFlow(t, c.auth, 0)
			f.pages.err = c.err
			res, err := f.v.Verify(ctx(t), f.req)
			if err != nil || res.Verdict != verifier.Unknown {
				t.Fatalf("%+v %v", res, err)
			}
			f.wantOneAlertOf(t, res.VerdictID)
		})
	}
}

// An outcome that was read and understood is not an alert: the work goes on through the RecoveryRequest, the watch or the answer.
func TestAProvedOutcomeRaisesNoOperatorAlert(t *testing.T) {
	for name, c := range map[string]struct {
		page   verifier.TargetPage
		reason verifier.Reason
	}{
		"achieved":                  {done(theCase("OPEN")), verifier.ReasonPredicateTrue},
		"absent, the write unknown": {done(), verifier.ReasonVerifiedAbsent},
		"another state":             {done(theCase("CLOSED")), verifier.ReasonPredicateFalse},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFlow(t, verifier.AuthValid, 0)
			f.pages.byKey, f.pages.byTx = []verifier.TargetPage{c.page}, []verifier.TargetPage{c.page}
			res, err := f.v.Verify(ctx(t), f.req)
			if err != nil || res.Reason != c.reason {
				t.Fatalf("%+v %v", res, err)
			}
			if n := f.alerts(t); n != 0 {
				t.Fatalf("operator alerts = %d for %s (Record %v)", n, c.reason, f.events(t))
			}
		})
	}
}

// EC-E16, PERD 32.4: the alert is part of the verdict's transaction. If any append fails, the alert's included, nothing is stored, so an unproved outcome never exists without its alert.
func TestAFailedAlertAppendStoresNoVerdict(t *testing.T) {
	for failAt := int32(1); failAt <= 5; failAt++ { // 2 reads + VERDICT + RECOVERY_REQUESTED + OPS_ALERT_RAISED
		t.Run(fmt.Sprintf("append %d", failAt), func(t *testing.T) {
			f := newFlow(t, verifier.AuthValid, failAt)
			f.acked(t)
			f.pages.byKey, f.pages.byTx = []verifier.TargetPage{done()}, []verifier.TargetPage{done()}
			if _, err := f.v.Verify(ctx(t), f.req); err == nil {
				t.Fatal("Verify reported success although a Record append failed")
			}
			for _, q := range []string{`SELECT count(*) FROM outcome_verdict`, `SELECT count(*) FROM recovery_request WHERE verdict_id IS NOT NULL`, `SELECT count(*) FROM outbox_event`, `SELECT count(*) FROM record_event`} {
				if n := f.count(t, q); n != 0 {
					t.Fatalf("%s = %d after a failed append", q, n)
				}
			}
		})
	}
}

// At least once delivery, concurrently: one verdict, one alert.
func TestConcurrentVerificationsOfAnUnprovedOutcomeRaiseOneAlert(t *testing.T) {
	f := newFlow(t, verifier.AuthValid, 0)
	f.acked(t)
	f.pages.byKey, f.pages.byTx = []verifier.TargetPage{done()}, []verifier.TargetPage{done()}
	const callers = 6
	results, errs := make([]verifier.Result, callers), make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = f.v.Verify(ctx(t), f.req)
		}()
	}
	wg.Wait()
	for i := range results {
		if errs[i] != nil || results[i].VerdictID != results[0].VerdictID {
			t.Fatalf("caller %d: %+v %v", i, results[i], errs[i])
		}
	}
	f.wantOneAlertOf(t, results[0].VerdictID)
}
