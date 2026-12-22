package outcomee2e_test

// PLT-12 slice 3 (REQ-TST-007, REQ-TST-008, REQ-OPS-002, REQ-EXE-006, REQ-VER-003; INV-03, INV-04, INV-07, AGENT-07, AGENT-08, AGENT-21, EC-E16): the named failure tests that
// no test named before this slice. Each runs the real Execution controller, Outcome verifier, Record and PostgreSQL against the real mock-case, and each asserts the Record
// events and the target's own count of effects, never the controller's own account of itself. The faults are real: a database login the server refuses, a Record table another
// session holds locked, the target's FaultPlan, a credential the target does not know. status/PLT-12.md lists which named failure each existing test covers and which this file adds.
// SYNTHETIC.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func within(t testing.TB, d time.Duration) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return c
}

func (s *stack) executionLogin() string { return s.pools["execution_rw"].Config().ConnConfig.User }

func (s *stack) receiptID(t *testing.T, grant string) string {
	t.Helper()
	var id string
	if err := s.admin.QueryRow(bg(t), `SELECT receipt_id FROM execution_receipt WHERE tenant_id = $1 AND grant_id = $2 ORDER BY attempt DESC LIMIT 1`, tenant, grant).Scan(&id); err != nil {
		t.Fatalf("no receipt for %s: %v", grant, err)
	}
	return id
}

func (s *stack) chainClean(t *testing.T) {
	t.Helper()
	if _, err := chain.Verify(bg(t), s.admin, tenant); err != nil {
		t.Fatalf("the Record chain does not verify: %v", err)
	}
}

// Database failure during execution, before the spend (REQ-TST-008, INV-03, AGENT-08, EC-E16): the database refuses the execution power's login, so the controller cannot read the
// grant or spend it. Nothing is dispatched, nothing is spent, nothing is recorded; the error is the caller's to retry. When the database is back the same, still unspent grant runs
// once and leaves the whole chain.
func TestADatabaseFailureBeforeTheSpendDispatchesNothingAndTheGrantRunsOnceWhenTheDatabaseIsBack(t *testing.T) {
	s := newStack(t, startMockCase(t))
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	before := s.eventCounts(t)
	restore := s.cutLogin(t, s.executionLogin())

	out, err := s.ctl.Execute(within(t, 20*time.Second), tenant, grant)
	if err == nil || out.Receipt != nil || out.Void != "" || out.Replayed {
		t.Fatalf("Execute with the database down returned %+v, %v; want an error and no write", out, err)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the target received %d creates while the database was down, want 0", r)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
		t.Fatalf("%d grants spent while the database was down", n)
	}
	wantEvents(t, "after the failed execution", s.eventCounts(t), map[string]int{"GRANT_SPENT": before["GRANT_SPENT"], "DISPATCH_ATTEMPTED": 0, "RECEIPT": 0})

	restore()
	back := time.Now()
	out, err = s.ctl.Execute(within(t, 30*time.Second), tenant, grant)
	if err != nil || out.Receipt == nil || out.Void != "" || out.Replayed {
		t.Fatalf("the same grant after the database came back returned %+v, %v; want one write", out, err)
	}
	recovered := time.Since(back)
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d after the recovery, want 1 and 1", r, c)
	}
	wantEvents(t, "after the recovery", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1})
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=database_down_before_spend recovery_ms=%d (from the login restored to the first dispatch's receipt) clock=wall dataset=SYNTHETIC-sandbox", recovered.Milliseconds())
}

// Database failure during execution, after the dispatch (REQ-TST-008, INV-07, AGENT-07, AGENT-08): the database is lost between the target's answer and the receipt. The target
// holds the case; the Record holds the spend and the attempt and no receipt. The controller returns an error and never retries. Recovery writes OUTCOME_UNKNOWN without dispatching,
// and Outcome finds the case by its key.
func TestADatabaseFailureAfterTheDispatchLeavesNoReceiptAndRecoveryNeverDispatchesAgain(t *testing.T) {
	s := newStack(t, startMockCase(t))
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	var restore func()
	s.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterDispatch && restore == nil {
			restore = s.cutLogin(t, s.executionLogin())
		}
		return nil
	}
	out, err := s.ctl.Execute(within(t, 30*time.Second), tenant, grant)
	s.ctl.Boundary = nil
	if restore == nil {
		t.Fatal("the dispatch was never reached: the database was not cut")
	}
	if err == nil || out.Receipt != nil {
		t.Fatalf("Execute with the database lost after the dispatch returned %+v, %v; want an error and no receipt", out, err)
	}
	restore()
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 1: the write reached it before the database went", r, c)
	}
	if got := s.receiptStates(t, grant); len(got) != 0 {
		t.Fatalf("receipts %v after the failure, want none", got)
	}
	wantEvents(t, "after the failure", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 0})

	back := time.Now()
	if n, err := s.ctl.Recover(bg(t), tenant); err != nil || n != 1 {
		t.Fatalf("Recover wrote %d receipts (%v), want 1", n, err)
	}
	if got := s.receiptStates(t, grant); len(got) != 1 || got[0] != "OUTCOME_UNKNOWN" {
		t.Fatalf("receipts after recovery %v, want one OUTCOME_UNKNOWN", got)
	}
	if r, _ := s.totalCreates(t); r != 1 {
		t.Fatalf("recovery dispatched: the target received %d creates, want 1", r)
	}
	res, err := s.verify(t, s.receiptID(t, grant))
	if err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("verification by key: %+v, %v; want ACHIEVED (the case is there)", res, err)
	}
	recovered := time.Since(back)
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("after verification the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	wantEvents(t, "after recovery and verification", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1, "VERDICT": 1})
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=database_down_after_dispatch recovery_ms=%d (from the login restored to a verified verdict) clock=wall dataset=SYNTHETIC-sandbox", recovered.Milliseconds())
}

// Record storage outage (PERD §32.4, EC-E16, REQ-AUD-001): the Record cannot take the next append, because the Record table is held locked by another session, so the spend's
// GRANT_SPENT append waits until the caller's deadline. The Record comes first: nothing is dispatched and nothing is spent. When the Record is back the same grant runs once.
func TestARecordStoreThatStopsAnsweringStopsTheWriteBeforeTheSpendAndNothingIsDispatched(t *testing.T) {
	s := newStack(t, startMockCase(t))
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	var release func()
	s.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE7 && release == nil {
			release = s.stallRecord(t) // the revalidation has passed and been recorded; the spend's own append is next
		}
		return nil
	}
	began := time.Now()
	out, err := s.ctl.Execute(within(t, 3*time.Second), tenant, grant)
	s.ctl.Boundary = nil
	if release == nil {
		t.Fatal("the stall was never set")
	}
	if err == nil || out.Receipt != nil || out.Replayed {
		t.Fatalf("Execute with the Record stalled returned %+v, %v; want an error and no write", out, err)
	}
	if waited := time.Since(began); waited < 2*time.Second {
		t.Fatalf("Execute returned after %s: it did not wait on the Record, so the stall was not what stopped it", waited)
	}
	release()
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the target received %d creates while the Record could not be written, want 0 (the Record comes first)", r)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
		t.Fatalf("%d grants spent although GRANT_SPENT could not be recorded", n)
	}
	wantEvents(t, "after the stalled attempt", s.eventCounts(t), map[string]int{"REVALIDATION_PASSED": 1, "GRANT_SPENT": 0, "DISPATCH_ATTEMPTED": 0, "RECEIPT": 0})

	back := time.Now()
	out, err = s.ctl.Execute(within(t, 30*time.Second), tenant, grant)
	if err != nil || out.Receipt == nil || out.Void != "" || out.Replayed {
		t.Fatalf("the same grant with the Record back returned %+v, %v; want one write", out, err)
	}
	recovered := time.Since(back)
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d after the Record came back, want 1 and 1", r, c)
	}
	wantEvents(t, "after the Record came back", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1})
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=record_outage recovery_ms=%d (from the stall ended to the first dispatch's receipt) clock=wall dataset=SYNTHETIC-sandbox", recovered.Milliseconds())
}

// Connector failure before the dispatch (REQ-EXE-006, INV-03): the target answers 503 to the revalidation read of E7. The write is not made on a guess: the grant is voided
// (REVALIDATION_UNAVAILABLE), nothing is spent or dispatched, the Record says so, and the voided grant is never used again. Trust's new grant, with the target back, writes once.
func TestAConnectorThatFailsBeforeTheDispatchVoidsTheGrantAndNothingIsWritten(t *testing.T) {
	s := newStack(t, startMockCase(t))
	s.bench.loadPlan(t, planWith(t, "fp_plt12_revalidation_5xx_v1", faultAt("find_cases", "HTTP_5XX", 1, map[string]any{"status": 503})))
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.ctl.Execute(bg(t), tenant, grant)
	if err != nil || out.Receipt != nil || out.Void != controller.VoidRevalidationFailed {
		t.Fatalf("Execute with the target down at E7 returned %+v, %v; want the void %s and no write", out, err, controller.VoidRevalidationFailed)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the target received %d creates, want 0", r)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
		t.Fatalf("%d grants spent", n)
	}
	wantEvents(t, "after the voided grant", s.eventCounts(t), map[string]int{"GRANT_VOIDED": 1, "GRANT_SPENT": 0, "DISPATCH_ATTEMPTED": 0, "RECEIPT": 0})
	again, err := s.ctl.Execute(bg(t), tenant, grant)
	if err != nil || again.Receipt != nil || (again.Void == "" && !again.Replayed) {
		t.Fatalf("the voided grant executed again returned %+v, %v; want a refusal and no write", again, err)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the voided grant reached the target: %d creates", r)
	}

	fresh, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err = s.ctl.Execute(bg(t), tenant, fresh)
	if err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("the new grant with the target back returned %+v, %v; want one write", out, err)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	s.chainClean(t)
}

// credentials builds the core's case client twice over one target: the credential it holds and a credential the target does not know, which is what a revoked credential is to
// the target.
func (s *stack) credentials(t *testing.T, mc mockCase) (good, revoked *synthetic_tushe.CaseClient) {
	t.Helper()
	bad := filepath.Join(t.TempDir(), "revoked_credential")
	if err := os.WriteFile(bad, []byte(randomHex(t)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var err error
	if good, err = synthetic_tushe.NewCaseClient(mc.URL, mc.TokenFile, nil); err != nil {
		t.Fatal(err)
	}
	if revoked, err = synthetic_tushe.NewCaseClient(mc.URL, bad, nil); err != nil {
		t.Fatal(err)
	}
	return good, revoked
}

// Credential revocation before the dispatch (REQ-EXE-006, INV-03, AGENT-08): the credential of the core's case connector is revoked at the target. The revalidation read is refused
// (401), so the grant is voided and nothing is written; no part of the core falls back to another credential. With the credential back, a new grant writes once.
func TestARevokedConnectorCredentialVoidsTheGrantAtRevalidationAndNothingIsWritten(t *testing.T) {
	mc := startMockCase(t)
	s := newStack(t, mc)
	good, bad := s.credentials(t, mc)
	revoked := true
	sw := swappedCase{good: good, revokedClient: bad, revoked: func() bool { return revoked }}
	ctl := *s.ctl
	ctl.Reval, ctl.Out = bridge.CaseRevalidator{Case: sw}, bridge.CaseDispatcher{Case: sw}

	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := ctl.Execute(bg(t), tenant, grant)
	if err != nil || out.Receipt != nil || out.Void != controller.VoidRevalidationFailed {
		t.Fatalf("Execute with the credential revoked returned %+v, %v; want the void %s and no write", out, err, controller.VoidRevalidationFailed)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the target received %d creates with a revoked credential, want 0", r)
	}
	wantEvents(t, "after the revoked credential", s.eventCounts(t), map[string]int{"GRANT_VOIDED": 1, "GRANT_SPENT": 0, "DISPATCH_ATTEMPTED": 0})

	revoked = false // the connector's credential is replaced
	fresh, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	if out, err = ctl.Execute(bg(t), tenant, fresh); err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("the new grant with a valid credential returned %+v, %v; want one write", out, err)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	s.chainClean(t)
}

// Credential revocation after the spend and before the write lands (REQ-EXE-006, INV-07, AGENT-08): the credential is revoked at the moment between the spend and the dispatch. The
// target refuses the write (401), so it holds nothing; the grant is spent and never dispatched again; Outcome verifies by key that the case is absent (NOT_ACHIEVED) and a
// RecoveryRequest is raised. Only a new grant, once the credential is replaced, writes, and the target ends with one case.
func TestAConnectorCredentialRevokedBetweenTheSpendAndTheWriteWritesNothingAndTheGrantIsNeverRetried(t *testing.T) {
	mc := startMockCase(t)
	s := newStack(t, mc)
	good, bad := s.credentials(t, mc)
	revoked := false
	sw := swappedCase{good: good, revokedClient: bad, revoked: func() bool { return revoked }}
	ctl := *s.ctl
	ctl.Reval, ctl.Out = bridge.CaseRevalidator{Case: sw}, bridge.CaseDispatcher{Case: sw}
	ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			revoked = true
		}
		return nil
	}
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := ctl.Execute(bg(t), tenant, grant)
	if err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("Execute with the credential revoked after the spend returned %+v, %v; want a receipt", out, err)
	}
	if out.Receipt.State == controller.StateAcknowledged {
		t.Fatalf("the receipt says %s although the target refused the write", out.Receipt.State)
	}
	t.Logf("the receipt of the refused write: state %s, transport %s", out.Receipt.State, out.Receipt.TransportResult)
	if r, c := s.totalCreates(t); r != 0 || c != 0 {
		t.Fatalf("the target's command log holds %d creates and %d committed with a revoked credential, want none (it refuses the credential before routing)", r, c)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, grant); n != 1 {
		t.Fatalf("grant_spend rows %d, want 1: the spend had committed", n)
	}
	wantEvents(t, "after the refused write", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1})
	ctl.Boundary = nil

	// The same grant is never dispatched again, whatever the credential now is.
	revoked = false
	again, err := ctl.Execute(bg(t), tenant, grant)
	if err != nil || again.Receipt != nil || !(again.Replayed || again.Void != "") {
		t.Fatalf("the spent grant executed again returned %+v, %v; want a replay or a void and no write", again, err)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the target received %d creates after the replay, want 0: the spent grant is never dispatched again", r)
	}
	res, err := s.verify(t, out.Receipt.ReceiptID)
	if err != nil || res.Verdict != verifier.NotAchieved {
		t.Fatalf("verification: %+v, %v; want NOT_ACHIEVED: the target holds nothing", res, err)
	}
	if n := s.recoveryFor(t, res.VerdictID); n != 1 {
		t.Fatalf("open recovery requests %d, want 1", n)
	}
	fresh, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	if out, err = ctl.Execute(bg(t), tenant, fresh); err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("the new grant with the credential replaced returned %+v, %v; want one write", out, err)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 1 (the new grant's)", r, c)
	}
	s.chainClean(t)
}

// Partial dependency failure (INV-07, AGENT-07, AGENT-08): the target's write path is down (a 503 on the create) while its read path works. The 503 is not a failure to rely on:
// the receipt is OUTCOME_UNKNOWN, the write is never retried blind, and the verification by key (which can read) finds nothing and says NOT_ACHIEVED with a RecoveryRequest. The
// target holds no case until a new grant writes, and then it holds one.
func TestATargetWhoseWritePathIsDownAndReadPathIsUpIsVerifiedByKeyAndNeverRetriedBlind(t *testing.T) {
	s := newStack(t, startMockCase(t))
	s.bench.loadPlan(t, planWith(t, "fp_plt12_write_path_5xx_v1", fault("create_case", "HTTP_5XX", map[string]any{"status": 503})))
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.ctl.Execute(bg(t), tenant, grant)
	if err != nil || out.Receipt == nil || out.Receipt.State != controller.StateOutcomeUnknown {
		t.Fatalf("Execute with a 503 on the create returned %+v, %v; want a receipt in state OUTCOME_UNKNOWN", out, err)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 0 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 0 (one attempt, never retried blind)", r, c)
	}
	res, err := s.verify(t, out.Receipt.ReceiptID)
	if err != nil || res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonVerifiedAbsent {
		t.Fatalf("verification: %+v, %v; want NOT_ACHIEVED/VERIFIED_ABSENT: the read path works and the case is absent", res, err)
	}
	if n := s.recoveryFor(t, res.VerdictID); n != 1 {
		t.Fatalf("open recovery requests %d, want 1", n)
	}
	wantEvents(t, "after the 503", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1, "VERDICT": 1})
	fresh, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	if out, err = s.ctl.Execute(bg(t), tenant, fresh); err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("the new grant with the write path back returned %+v, %v", out, err)
	}
	if r, c := s.totalCreates(t); r != 2 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 2 and 1 (the refused one and the one under the new grant)", r, c)
	}
	s.chainClean(t)
}

// Delayed read-back (REQ-VER-003, INV-04, AGENT-21): the target commits and the reply is lost, and then Outcome's own read-back is slower than the delivery's deadline. A read that
// has not answered is never a verdict of absence and never of success: the delivery ends in an error, nothing decisive is stored, and no recovery request is opened. The outbox
// delivers the same verification again, and when the target answers it finds the case by its key: ACHIEVED, with the target's count of effects still one.
func TestAReadBackThatIsSlowerThanTheDeadlineIsNeitherSuccessNorAbsenceAndTheNextDeliveryFindsTheCase(t *testing.T) {
	s := newStack(t, startMockCase(t))
	s.bench.loadPlan(t, planWith(t, "fp_plt12_delayed_readback_v1",
		fault("create_case", "TIMEOUT_AFTER_COMMIT", map[string]any{"delay_ms": 3500}),
		faultAt("find_cases", "LATENCY", outcomesFirstRead, map[string]any{"delay_ms": 4000})))
	rc := s.dispatch(t)
	s.clk.jump(time.Duration(s.def.SettleWindowSecs+1) * time.Second)
	req := s.request
	req.ReceiptID = rc.ReceiptID
	req.VerificationID = "obx_" + rc.ReceiptID[len("rcp_"):]

	res, err := s.v.Verify(within(t, 1500*time.Millisecond), req)
	if err == nil {
		t.Fatalf("a read-back slower than the delivery's deadline returned the verdict %s/%s and no error", res.Verdict, res.Reason)
	}
	if res.Verdict == verifier.Achieved || res.Verdict == verifier.NotAchieved {
		t.Fatalf("a read-back that had not answered gave the verdict %s/%s", res.Verdict, res.Reason)
	}
	if n := s.count(t, `SELECT count(*) FROM outcome_verdict`); n != 0 {
		t.Fatalf("%d verdicts stored from a read-back that never answered", n)
	}
	if n := s.count(t, `SELECT count(*) FROM recovery_request WHERE status = 'OPEN'`); n != 0 {
		t.Fatalf("%d recovery requests opened from a read-back that never answered", n)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	res, err = s.v.Verify(bg(t), req) // the same verification, delivered again
	if err != nil || res.Verdict != verifier.Achieved || res.Replayed {
		t.Fatalf("the next delivery returned %+v, %v; want a first ACHIEVED verdict", res, err)
	}
	if n := s.count(t, `SELECT count(*) FROM outcome_verdict`); n != 1 {
		t.Fatalf("%d verdicts after the next delivery, want 1", n)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("after the next delivery the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	s.chainClean(t)
}

// Restart after a deployment (REQ-OPS-002, INV-07, AGENT-08, EC-E09): the old release dies after the dispatch, with the target's case committed and no receipt, while another grant
// for the same write is waiting. The new release (a controller started fresh, with no memory of the old one) recovers from the Record alone: it writes the one OUTCOME_UNKNOWN
// receipt without dispatching, Outcome verifies the case by its key, the waiting grant is refused because the case now exists, and the target ends with one case.
func TestARestartedReleaseFinishesWhatTheOldOneStartedAndRepeatsNothing(t *testing.T) {
	s := newStack(t, startMockCase(t))
	first, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	old := *s.ctl
	old.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterDispatch {
			return controller.ErrCrash // the old release is gone from here on
		}
		return nil
	}
	if _, err := old.Execute(bg(t), tenant, first); err != controller.ErrCrash {
		t.Fatalf("the old release returned %v, want the injected crash", err)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d before the restart, want 1 and 1", r, c)
	}

	restarted := time.Now()
	fresh := *s.ctl // the new release: no Boundary, no state of its own
	fresh.Boundary = nil
	if n, err := fresh.Recover(bg(t), tenant); err != nil || n != 1 {
		t.Fatalf("the new release's Recover wrote %d receipts (%v), want 1", n, err)
	}
	if got := s.receiptStates(t, first); len(got) != 1 || got[0] != "OUTCOME_UNKNOWN" {
		t.Fatalf("receipts after the restart %v, want one OUTCOME_UNKNOWN", got)
	}
	res, err := s.verify(t, s.receiptID(t, first))
	if err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("verification by key after the restart: %+v, %v; want ACHIEVED", res, err)
	}
	out, err := fresh.Execute(bg(t), tenant, waiting)
	if err != nil || out.Receipt != nil || out.Void != controller.VoidStateChanged {
		t.Fatalf("the waiting grant after the restart returned %+v, %v; want the void %s and no write: the case exists", out, err, controller.VoidStateChanged)
	}
	recovered := time.Since(restarted)
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("after the restart the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	wantEvents(t, "after the restart", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1, "VERDICT": 1, "GRANT_VOIDED": 1})
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=restart_after_deployment recovery_ms=%d (from the new release started to the waiting grant refused and the case verified) clock=wall dataset=SYNTHETIC-sandbox", recovered.Milliseconds())
}
