package outcomee2e_test

// EXE-05 (REQ-EXE-003, REQ-EXE-007, REQ-VER-001, REQ-RCV-002; INV-04, INV-07, AGENT-07, AGENT-12, AGENT-21): each of the four write capabilities of the case system reaches ACHIEVED in a clean
// case and NOT_ACHIEVED in a planted failure. Real: the Execution Controller over its ledger and the bridge, a migrated PostgreSQL with one login per power role, the synthetic case target's own
// binary, the adapter, the production readers of evidence/caseread, Outcome's verifier over its own store, and the pack's own predicates. Every fault is the target's own FaultPlan. Trust and the
// planner are played by a stand-in that signs and records each grant and decides nothing. All data is SYNTHETIC.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/outcome/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	wvPayload = "synthetic evidence packet of the four writes"
	wvQueue   = "DISPUTES" // a queue the target knows (SYNTHETIC)
)

// aWrite is one of the four writes: what is planned, what its outcome is bound to, and what the target calls the command.
type aWrite struct {
	capability, action, operation, outcome string
	conditional                            bool
	params                                 func(caseID string) map[string]any
	bindings                               func(t *testing.T, caseID string) map[string]string
	subject                                func(caseID string) string
}

func theTransaction(string) string { return txRef }
func theCase(caseID string) string { return caseID }

// theWrites are the four, in the order a case goes through them. The follow-ups act on the case a clean create made.
var theWrites = []aWrite{
	{capability: bridge.CapCreateEscalationCase, action: "ESCALATE_CASE", operation: "create_case", outcome: caseOpened, subject: theTransaction,
		params: func(string) map[string]any {
			return map[string]any{"transaction_ref": txRef, "reason_code": reasonCode, "created_by_intent": intentRef, "epoch": int64(1)}
		},
		bindings: func(*testing.T, string) map[string]string {
			return map[string]string{"subject_resource": txRef, "intent_id": intentRef}
		}},
	{capability: bridge.CapRecordInvestigationEvidence, action: "RECORD_EVIDENCE", operation: "append_evidence", outcome: evidenceOutcome, subject: theCase,
		params: func(caseID string) map[string]any { return map[string]any{"case_id": caseID, "payload": wvPayload} },
		bindings: func(t *testing.T, caseID string) map[string]string {
			h, err := crypto.HashOf(wvPayload)
			if err != nil {
				t.Fatal(err)
			}
			return map[string]string{"case_id": caseID, "planned_payload_hash": h}
		}},
	{capability: bridge.CapRouteToInternalOwner, action: "ROUTE_CASE", operation: "route_case", outcome: routeOutcome, conditional: true, subject: theTransaction,
		params: func(caseID string) map[string]any { return map[string]any{"case_id": caseID, "owner_queue": wvQueue} },
		bindings: func(_ *testing.T, caseID string) map[string]string {
			return map[string]string{"subject_resource": txRef, "case_id": caseID, "planned_queue": wvQueue}
		}},
	{capability: bridge.CapLogComplaintReference, action: "LOG_COMPLAINT", operation: "create_complaint", outcome: "fin.outcome.exception.complaint_logged", subject: theTransaction,
		params: func(caseID string) map[string]any { return map[string]any{"case_id": caseID} },
		bindings: func(*testing.T, string) map[string]string { // the epoch as the request source binds it: text (A740)
			return map[string]string{"subject_resource": txRef, "logical_resolution_epoch": "1"}
		}},
}

func theComplaint() aWrite { return theWrites[3] }

// writes is the stack of the package with the records half of the case adapter in Execution and the three production readers in Outcome.
type writes struct {
	*stack
	mc   mockCase
	ctl  *controller.Controller
	v    *verifier.Verifier
	pack predicate.Pack
	n    int
}

func newWrites(t *testing.T) *writes {
	t.Helper()
	mc := startMockCase(t)
	s := newStack(t, mc)
	pack := loadPack(t)
	ctl := *s.ctl
	ctl.Reval, ctl.Out = bridge.CaseRevalidator{Case: s.cases, Records: s.cases}, bridge.CaseDispatcher{Case: s.cases, Records: s.cases}
	gen := ids.New(s.clk, nil)
	signers := recordsig.For(t, s.admin, "outcome-e2e", nil, "core-outcome")
	v, err := verifier.New(verifier.Config{Clock: s.clk, Waiter: waiter{s.clk}, IDs: gen,
		Targets: map[string]verifier.TargetReader{"case": caseread.Reader{Cases: s.cases}, "attachment": caseread.AttachmentReader{Records: s.cases}, "complaint_ref": caseread.ComplaintReader{Records: s.cases}},
		Store:   &store.Store{Pool: s.pools["outcome_rw"], Clock: s.clk, IDs: gen, Rec: &chain.Appender{Clock: s.clk, IDs: gen, Signers: signers}, RollbackTimeout: 5 * time.Second},
		Signer:  outcomeSigner{crypto.NewKeyRing(map[string][]byte{outcomeKeyID: []byte("synthetic-outcome-key-not-a-secret")})}, Authenticity: receiptsig.Checker{Keys: s.pubs}, Scope: pack.Scope,
		Budget: verifier.ReadBudget{Backoffs: []time.Duration{time.Second, 3 * time.Second}, MaxPages: 3}})
	if err != nil {
		t.Fatal(err)
	}
	return &writes{stack: s, mc: mc, ctl: &ctl, v: v, pack: pack}
}

// issue plays Trust and the planner for one write: a signed grant for a recorded ALLOW decision, and the plan step the Controller reads.
func (w *writes) issue(ctx context.Context, wr aWrite, caseID string) (string, error) {
	w.n++
	params := wr.params(caseID)
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		return "", err
	}
	now := w.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_fw%04d", w.n), DecisionID: "dec_fourwrites", PrincipalID: principal, IntentHash: hash(1),
		CapabilityID: wr.capability, TargetRef: txRef, ParamsHash: paramsHash, EvidenceSetHash: hash(2), PlanHash: hash(3), PlanStep: int64(w.n),
		PolicyVersion: policyScope + "@1.0", PackVersion: "fintech@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_fw%04d", w.n), SingleUse: true, TenantID: tenant, CorrelationID: correlation}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", err
	}
	sig, err := w.trust.keys.SignWith(execKeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		return "", err
	}
	if _, err := w.trust.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`,
		g.DecisionID, tenant, testpg.DecisionDocJSON(g.DecisionID, tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID)); err != nil {
		return "", fmt.Errorf("store decision: %w", err)
	}
	if _, err := w.trust.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, tenant, g.DecisionID, g.Nonce, string(canon), policyScope, g.ExpiresAt, execKeyID, sig); err != nil {
		return "", fmt.Errorf("store grant: %w", err)
	}
	w.trust.mu.Lock()
	defer w.trust.mu.Unlock()
	w.trust.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: wr.capability, Registered: true, AdapterExists: true, Params: params, Conditional: wr.conditional,
		KeyFields: controller.KeyFields{SubjectRef: txRef, LogicalAction: wr.action, ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"}, TimeoutMS: dispatchMS}
	return g.GrantID, nil
}

// send executes one write once and returns its receipt.
func (w *writes) send(t *testing.T, wr aWrite, caseID string) *controller.Receipt {
	t.Helper()
	g, err := w.issue(bg(t), wr, caseID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.ctl.Execute(bg(t), tenant, g)
	if err != nil {
		t.Fatal(err)
	}
	if out.Receipt == nil || out.Void != "" || out.Replayed {
		t.Fatalf("%s did not reach a receipt: %+v", wr.operation, out)
	}
	return out.Receipt
}

// verdict jumps past the settle window and asks Outcome about the receipt.
func (w *writes) verdict(t *testing.T, wr aWrite, caseID string, rc *controller.Receipt) verifier.Result {
	t.Helper()
	def := w.pack.Definitions[wr.outcome]
	w.clk.jump(time.Duration(def.SettleWindowSecs+1) * time.Second)
	res, err := w.v.Verify(bg(t), verifier.Request{TenantID: tenant, ReceiptID: rc.ReceiptID, VerificationID: "obx_" + strings.TrimPrefix(rc.ReceiptID, "rcp_"), TransactionRef: wr.subject(caseID), QueryableByKey: true,
		FollowUp: wr.capability == bridge.CapRouteToInternalOwner, Bindings: wr.bindings(t, caseID),
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// openCase makes the case a follow-up acts on by a clean create of its own; the create itself has none.
func (w *writes) openCase(t *testing.T, wr aWrite) string {
	t.Helper()
	if wr.operation == theWrites[0].operation {
		return ""
	}
	if rc := w.send(t, theWrites[0], ""); rc.State != "ACKNOWLEDGED" {
		t.Fatalf("the create of the case: %+v", rc)
	}
	held := w.bench.cases(t)
	if len(held) != 1 {
		t.Fatalf("the target holds %d cases; want 1", len(held))
	}
	return held[0].CaseID
}

// received counts the commands of the operation the target got and committed, and the fault it applied to the last of them.
func (w *writes) received(t *testing.T, operation string) (got, committed int, effect string) {
	t.Helper()
	for _, c := range w.bench.commands(t) {
		if c.Operation != operation {
			continue
		}
		got++
		if c.Committed {
			committed++
		}
		if c.FaultEffect != nil {
			effect = *c.FaultEffect
		}
	}
	return got, committed, effect
}

// The matrix of the done_when. Each verdict is stored once with its two reads on the Record; a verdict that is not ACHIEVED raises one recovery request and an ACHIEVED one raises none; nothing
// is dispatched twice; the Record's chain verifies.
func TestEachWriteCapabilityIsAchievedWhenCleanAndNotAchievedWhenTheTargetFails(t *testing.T) {
	before503 := map[string]any{"status": 503, "after_commit": false}
	type run struct {
		name, effect string // the target's own fault, "" for a clean case
		params       map[string]any
		state        controller.ExecutionState
		committed    int
		verdict      verifier.Verdict
		reason       verifier.Reason
	}
	clean := run{"clean", "", nil, "ACKNOWLEDGED", 1, verifier.Achieved, verifier.ReasonPredicateTrue}
	failed := run{"503 before commit", "HTTP_5XX", before503, controller.StateOutcomeUnknown, 0, verifier.NotAchieved, verifier.ReasonVerifiedAbsent}
	runs := map[string][]run{}
	for _, wr := range theWrites {
		runs[wr.operation] = []run{clean, failed}
	}
	complaint := theComplaint().operation
	runs[complaint] = append(runs[complaint],
		run{"committed and the reply lost", "TIMEOUT_AFTER_COMMIT", map[string]any{"delay_ms": 3500}, controller.StateOutcomeUnknown, 1, verifier.Achieved, verifier.ReasonPredicateTrue},
		run{"200 pending and nothing created", "HTTP_200_SEMANTIC_PENDING", map[string]any{}, controller.StateOutcomeUnknown, 0, verifier.NotAchieved, verifier.ReasonVerifiedAbsent})

	for _, wr := range theWrites {
		for _, r := range runs[wr.operation] {
			t.Run(wr.operation+"/"+r.name, func(t *testing.T) {
				w := newWrites(t)
				if r.effect != "" {
					w.bench.loadPlan(t, planWith(t, "fp_exe05_"+wr.operation+"_v1", fault(wr.operation, r.effect, r.params)))
				}
				caseID := w.openCase(t, wr)
				rc := w.send(t, wr, caseID)
				if rc.State != r.state {
					t.Fatalf("receipt %+v; want %s", rc, r.state)
				}
				got, committed, effect := w.received(t, wr.operation)
				if got != 1 || committed != r.committed || effect != r.effect {
					t.Fatalf("the target received %d, committed %d, fault %q; want 1, %d, %q", got, committed, effect, r.committed, r.effect)
				}
				events := len(w.eventTypes(t))
				res := w.verdict(t, wr, caseID, rc)
				if res.Verdict != r.verdict || res.Reason != r.reason {
					t.Fatalf("verdict %s/%s; want %s/%s", res.Verdict, res.Reason, r.verdict, r.reason)
				}
				want, recoveries := []string{"VERIFICATION_READ", "VERIFICATION_READ", "VERDICT"}, 0
				if r.verdict != verifier.Achieved {
					want, recoveries = append(want, "RECOVERY_REQUESTED"), 1
				}
				if tail := w.eventTypes(t)[events:]; !slices.Equal(tail, want) {
					t.Errorf("the Record after the receipt: %v; want %v", tail, want)
				}
				if n := w.recoveryFor(t, res.VerdictID); n != recoveries {
					t.Errorf("%d recovery requests; want %d", n, recoveries)
				}
				if again, _, _ := w.received(t, wr.operation); again != 1 {
					t.Errorf("the target received %d commands after the verdict; want still 1", again)
				}
				if _, err := chain.Verify(bg(t), w.admin, tenant); err != nil {
					t.Errorf("the Record does not verify: %v", err)
				}
			})
		}
	}
}

// caseOfEpoch puts a case of another resolution epoch of the same subject at the target, with a complaint of its own.
func (w *writes) caseOfEpoch(t *testing.T, epoch int64) {
	t.Helper()
	made := w.cases.CreateCase(bg(t), adapters.CreateCaseInput{IdempotencyKey: fmt.Sprintf("idk_other_case_%d", epoch), TenantID: tenant, PrincipalID: principal, TransactionRef: txRef, ReasonCode: reasonCode,
		CreatedByIntent: intentRef, Epoch: epoch, Timeout: 5 * time.Second})
	if made.Class != adapters.ClassAck2xx || made.Case == nil {
		t.Fatalf("the other epoch's case: %+v", made)
	}
	if res := w.cases.LogComplaint(bg(t), adapters.LogComplaintInput{IdempotencyKey: fmt.Sprintf("idk_other_complaint_%d", epoch), TenantID: tenant, CaseID: made.Case.CaseID, Timeout: 5 * time.Second}); res.Class != adapters.ClassAck2xx {
		t.Fatalf("the other epoch's complaint: %+v", res)
	}
}

// INV-04, AGENT-21: a complaint of another epoch of the same subject is neither counted against ours nor taken for it.
func TestAComplaintOfAnotherEpochNeitherCountsNorStandsInForOurs(t *testing.T) {
	t.Run("ours is there", func(t *testing.T) {
		w := newWrites(t)
		caseID := w.openCase(t, theComplaint())
		w.caseOfEpoch(t, 2)
		if res := w.verdict(t, theComplaint(), caseID, w.send(t, theComplaint(), caseID)); res.Verdict != verifier.Achieved || res.Reason != verifier.ReasonPredicateTrue {
			t.Fatalf("verdict %+v; want ACHIEVED", res)
		}
	})
	t.Run("ours never landed", func(t *testing.T) {
		w := newWrites(t)
		caseID := w.openCase(t, theComplaint())
		w.caseOfEpoch(t, 2)
		w.bench.loadPlan(t, planWith(t, "fp_exe05_complaint_other_epoch_v1", fault("create_complaint", "HTTP_5XX", map[string]any{"status": 503, "after_commit": false})))
		if res := w.verdict(t, theComplaint(), caseID, w.send(t, theComplaint(), caseID)); res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonVerifiedAbsent {
			t.Fatalf("verdict %+v; want NOT_ACHIEVED", res)
		}
	})
}

// unconditionalComplaint logs a complaint as another client of the target would, without the precondition the core always sends.
func (w *writes) unconditionalComplaint(t *testing.T, caseID, key string) {
	t.Helper()
	tok, err := os.ReadFile(w.mc.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(bg(t), http.MethodPost, w.mc.URL+"/v1/cases/"+caseID+"/complaints", strings.NewReader(`{"tenant_id":"`+tenant+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("the other client's complaint: %d", resp.StatusCode)
	}
}

// The outcome is exactly one complaint of the subject and epoch: with a second one, made by another client of the target, an acknowledged write is NOT_ACHIEVED. When the target splits the list
// (its own PAGINATE fault) the rest is unknown, so the verdict is UNKNOWN and never a count of the part that was read (INV-19).
func TestASecondComplaintOfTheCaseIsNotAchievedAndAPartialListIsUnknown(t *testing.T) {
	for _, c := range []struct {
		name    string
		split   bool
		verdict verifier.Verdict
		reason  verifier.Reason
	}{{"both are read", false, verifier.NotAchieved, verifier.ReasonPostconditionUnchecked}, {"the list is split", true, verifier.Unknown, verifier.ReasonIncompleteRead}} {
		t.Run(c.name, func(t *testing.T) {
			w := newWrites(t)
			caseID := w.openCase(t, theComplaint())
			rc := w.send(t, theComplaint(), caseID)
			w.unconditionalComplaint(t, caseID, "idk_another_client")
			if c.split {
				w.bench.loadPlan(t, planWith(t, "fp_exe05_complaints_split_v1", faultAt("find_complaints", "PAGINATE", 2, map[string]any{"page_size": 1})))
			}
			if res := w.verdict(t, theComplaint(), caseID, rc); res.Verdict != c.verdict || res.Reason != c.reason {
				t.Fatalf("verdict %+v; want %s/%s", res, c.verdict, c.reason)
			}
		})
	}
}
