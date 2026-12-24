package outcomee2e_test

// A1316 (REQ-VER-001, REQ-VER-002, REQ-EXE-006; INV-04, INV-07, INV-12, AGENT-13, AGENT-21): the evidence write and the route are verified by key against the REAL mock-case, through the real adapter,
// the real readers and the real verifier, with faults from the target's own FaultPlan (TIMEOUT_AFTER_COMMIT: the target commits and the reply is lost), never a mocked failure. The create is verified
// again after the route, so one case is found exactly once under each of its two keys. Identifiers are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/outcome/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

const (
	subjectRef  = "sim.transaction:TX1"
	evidenceKey = "idk_follow_ev"
	routeKey    = "idk_follow_route"
	createKey   = "idk_follow_create"
	evidencePay = "synthetic evidence packet for the follow-up test"
)

// memStore keeps what one verification stores; the real store is exercised by the DB-backed tests of this package.
type memStore struct {
	receipt verifier.Receipt
	found   map[string]verifier.Found
}

func (m *memStore) LoadReceipt(context.Context, string, string) (verifier.Receipt, error) {
	return m.receipt, nil
}
func (m *memStore) FindVerdict(_ context.Context, tenantID, id string) (verifier.Found, bool, error) {
	f, ok := m.found[tenantID+"/"+id]
	return f, ok, nil
}
func (m *memStore) RecordVerdict(_ context.Context, w verifier.Write) error {
	if m.found == nil {
		m.found = map[string]verifier.Found{}
	}
	m.found[w.Verdict.TenantID+"/"+w.Verdict.VerificationID] = verifier.Found{Result: verifier.Result{VerdictID: w.Verdict.VerdictID, Verdict: w.Verdict.Verdict, Reason: w.Verdict.Reason}, ReceiptID: w.Verdict.ReceiptID}
	return nil
}

type fixedSigner struct{}

func (fixedSigner) Sign(context.Context, []byte) (verifier.Sig, error) {
	return verifier.Sig{KeyID: "k_test", Value: "sig"}, nil
}

type validAuth struct{}

func (validAuth) Check(context.Context, verifier.Receipt) (verifier.Authenticity, error) {
	return verifier.AuthValid, nil
}

type noWait struct{}

func (noWait) Wait(context.Context, time.Duration) error { return nil }

func loadPack(t *testing.T) predicate.Pack {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	pack, err := predicate.LoadPack(raw)
	if err != nil {
		t.Fatal(err)
	}
	return pack
}

type followUp struct {
	t       *testing.T
	bench   bench
	cases   *synthetic_tushe.CaseClient
	pack    predicate.Pack
	clk     *clock.Manual
	caseID  string
	version string
	n       int
}

func newFollowUp(t *testing.T, plan any) *followUp {
	t.Helper()
	mc := startMockCase(t)
	cases, err := synthetic_tushe.NewCaseClient(mc.URL, mc.TokenFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := newBench(t, mc)
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	b.loadPlan(t, raw)
	pack := loadPack(t)
	f := &followUp{t: t, bench: b, cases: cases, pack: pack, clk: clock.NewManual(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))}
	res := cases.CreateCase(bg(t), adapters.CreateCaseInput{IdempotencyKey: createKey, TenantID: tenant, PrincipalID: principal, TransactionRef: subjectRef,
		ReasonCode: reasonCode, CreatedByIntent: intentRef, Epoch: 1, Timeout: 5 * time.Second})
	if res.Class != adapters.ClassAck2xx || res.Case == nil {
		t.Fatalf("the create: %+v", res)
	}
	f.caseID, f.version = res.Case.CaseID, res.Case.VersionToken
	return f
}

func timeoutAfterCommit(op string) map[string]any {
	return map[string]any{"target": "mock-case", "operation": op, "match": map[string]any{"nth_call": 1}, "effect": "TIMEOUT_AFTER_COMMIT", "params": map[string]any{"delay_ms": 3500}}
}

func planOf(faults ...map[string]any) map[string]any {
	return map[string]any{"fault_plan_id": "fp_follow_up_timeout_after_commit_v1", "scenario_id": "SCN-EXEC-001", "seed": 42, "deterministic": true, "source": "MOCK_CASE", "faults": append([]map[string]any{}, faults...),
		"clock": map[string]any{"start": "2026-10-01T09:40:00+01:00", "advances": []any{}}}
}

// verify runs one verification, on the receipt of the write under key, with the real readers.
func (f *followUp) verify(outcomeID, key string, tx string, bindings map[string]string) verifier.Result {
	f.t.Helper()
	f.n++
	def := f.pack.Definitions[outcomeID]
	st := &memStore{receipt: verifier.Receipt{ReceiptID: "rcp_follow", TenantID: tenant, GrantID: "grt_follow", PrincipalID: principal, Attempt: 1, IdempotencyKey: key, LogicalAction: "FOLLOW_UP",
		State: "OUTCOME_UNKNOWN", CorrelationID: correlation, DispatchedAt: f.clk.Now()}}
	f.clk.Advance(time.Duration(def.SettleWindowSecs+1) * time.Second)
	v, err := verifier.New(verifier.Config{Clock: f.clk, Waiter: noWait{}, IDs: ids.New(f.clk, nil), Store: st, Signer: fixedSigner{}, Authenticity: validAuth{}, Scope: f.pack.Scope,
		Targets: map[string]verifier.TargetReader{"case": caseread.Reader{Cases: f.cases}, "attachment": caseread.AttachmentReader{Records: f.cases}},
		Budget:  verifier.ReadBudget{Backoffs: []time.Duration{time.Second}, MaxPages: 3}})
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := v.Verify(bg(f.t), verifier.Request{TenantID: tenant, ReceiptID: "rcp_follow", VerificationID: "vrf_follow_" + string(rune('a'+f.n)), TransactionRef: tx, QueryableByKey: true, FollowUp: outcomeID == routeOutcome, Bindings: bindings,
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}})
	if err != nil {
		f.t.Fatalf("verify %s: %v", outcomeID, err)
	}
	return res
}

func (f *followUp) evidenceBindings(payload string) map[string]string {
	h, err := crypto.HashOf(payload)
	if err != nil {
		f.t.Fatal(err)
	}
	return map[string]string{"case_id": f.caseID, "planned_payload_hash": h}
}

func (f *followUp) routeBindings(queue string) map[string]string {
	return map[string]string{"subject_resource": subjectRef, "case_id": f.caseID, "planned_queue": queue}
}

const (
	evidenceOutcome = "fin.outcome.exception.evidence_recorded"
	routeOutcome    = "fin.outcome.exception.case_routed"
)

func lostReply(t *testing.T, res adapters.WriteResult) {
	t.Helper()
	if res.Class != adapters.ClassTimeout {
		t.Fatalf("the reply was not lost (the target commits, the client gives up): %+v", res)
	}
}

// INV-07, REQ-RCV-002: the target commits the evidence and the reply is lost; the write is OUTCOME_UNKNOWN and Outcome finds it by its key. The same key with another payload is a collision that never verifies.
func TestAnEvidenceWriteWhoseReplyIsLostIsVerifiedByKeyAndACollisionNeverVerifies(t *testing.T) {
	f := newFollowUp(t, planOf(timeoutAfterCommit("append_evidence")))
	lostReply(t, f.cases.AppendEvidence(bg(t), adapters.AppendEvidenceInput{IdempotencyKey: evidenceKey, TenantID: tenant, CaseID: f.caseID, Payload: evidencePay, Timeout: time.Second}))
	if got := f.verify(evidenceOutcome, evidenceKey, f.caseID, f.evidenceBindings(evidencePay)); got.Verdict != verifier.Achieved || got.Reason != verifier.ReasonPredicateTrue {
		t.Fatalf("evidence whose reply was lost: %+v, want ACHIEVED by key", got)
	}
	// The same key for another payload is the target's collision, and the verification of that other payload is never ACHIEVED.
	if res := f.cases.AppendEvidence(bg(t), adapters.AppendEvidenceInput{IdempotencyKey: evidenceKey, TenantID: tenant, CaseID: f.caseID, Payload: "another payload", Timeout: 5 * time.Second}); res.Class == adapters.ClassAck2xx {
		t.Fatalf("the same key with another payload was acknowledged: %+v", res)
	}
	if got := f.verify(evidenceOutcome, evidenceKey, f.caseID, f.evidenceBindings("another payload")); got.Verdict == verifier.Achieved {
		t.Fatalf("a key collision verified: %+v", got)
	}
	// Nothing landed under another key: not ACHIEVED, and the other attachment is never taken as ours.
	if got := f.verify(evidenceOutcome, "idk_never_written", f.caseID, f.evidenceBindings(evidencePay)); got.Verdict == verifier.Achieved {
		t.Fatalf("an attachment under another key verified: %+v", got)
	}
}

// The same for the route, which is a keyed update of a case that already exists; the create is verified again after it and the one case is found once under each of its keys.
func TestARouteWhoseReplyIsLostIsVerifiedByKeyAndTheCreateStillVerifiesAfterIt(t *testing.T) {
	f := newFollowUp(t, planOf(timeoutAfterCommit("route_case")))
	lostReply(t, f.cases.RouteCase(bg(t), adapters.RouteCaseInput{IdempotencyKey: routeKey, TenantID: tenant, CaseID: f.caseID, OwnerQueue: "DISPUTES", ExpectedVersionToken: f.version, Timeout: time.Second}))
	if got := f.verify(routeOutcome, routeKey, subjectRef, f.routeBindings("DISPUTES")); got.Verdict != verifier.Achieved || got.Reason != verifier.ReasonPredicateTrue {
		t.Fatalf("a route whose reply was lost: %+v, want ACHIEVED by key", got)
	}
	if got := f.verify(caseOpened, createKey, subjectRef, map[string]string{"subject_resource": subjectRef, "intent_id": intentRef}); got.Verdict != verifier.Achieved {
		t.Fatalf("the create, after its case was routed: %+v, want ACHIEVED under its own key", got)
	}
	// A route to another queue under the same key is a collision at the target, and the other queue is never verified.
	again := f.cases.RouteCase(bg(t), adapters.RouteCaseInput{IdempotencyKey: routeKey, TenantID: tenant, CaseID: f.caseID, OwnerQueue: "FRAUD_REVIEW", ExpectedVersionToken: "v2", Timeout: 5 * time.Second})
	if again.Class == adapters.ClassAck2xx {
		t.Fatalf("the same route key for another queue was acknowledged: %+v", again)
	}
	if got := f.verify(routeOutcome, routeKey, subjectRef, f.routeBindings("FRAUD_REVIEW")); got.Verdict == verifier.Achieved {
		t.Fatalf("a route key collision verified: %+v", got)
	}
}

// VERIFIED_ABSENT: a write that never reached the target ends NOT_ACHIEVED by the reads, never ACHIEVED and never a guess.
func TestAWriteThatNeverLandedIsVerifiedAbsent(t *testing.T) {
	f := newFollowUp(t, planOf())
	if got := f.verify(evidenceOutcome, "idk_never", f.caseID, f.evidenceBindings(evidencePay)); got.Verdict != verifier.NotAchieved || got.Reason != verifier.ReasonVerifiedAbsent {
		t.Fatalf("evidence that never landed: %+v, want NOT_ACHIEVED VERIFIED_ABSENT", got)
	}
	// The case exists, was created under createKey, and was never routed: a route under another key is not ours, whatever queue it sits in.
	if got := f.verify(routeOutcome, routeKey, subjectRef, f.routeBindings("PAYMENTS_OPERATIONS")); got.Verdict == verifier.Achieved {
		t.Fatalf("a route that never landed verified: %+v", got)
	}
}
