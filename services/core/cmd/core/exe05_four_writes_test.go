package main

// EXE-05 (REQ-EXE-003, REQ-EXE-007, REQ-VER-001, REQ-RCV-002; INV-04, INV-07, INV-14, AGENT-07, AGENT-12, AGENT-21; A1949): each of the four write capabilities reaches ACHIEVED in a clean case and
// NOT_ACHIEVED in a planted failure. The capability of each write is the one the pack binds to its archetype. Real: the stack of rcv04_g2_partial_test.go (PostgreSQL with one login per power role, the
// synthetic target's own binary, the Execution side and the Outcome verifier as the composition builds them, with no setting that names a capability). Every fault is the target's own FaultPlan. A
// stand-in plays Trust and the planner: it signs and records each grant and decides nothing. All data is SYNTHETIC.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// fourWrite is one of the four writes: its archetype, the logical action of its key, the target's own name for the command and what is planned for it.
type fourWrite struct {
	kind              archetype
	action, operation string
	conditional       bool
	params            func(target string) map[string]any
}

// fourWrites are in the order a target goes through them. The parameter names are the ones of the shipped pack's input schemas.
var fourWrites = []fourWrite{
	{opensTarget, "ESCALATE_CASE", "create_case", false, func(string) map[string]any {
		return map[string]any{"transaction_ref": g2pSubject(), "reason_code": packReasons[0], "created_by_intent": g2pIntent, "epoch": int64(1)}
	}},
	{addsEvidence, "RECORD_EVIDENCE", "append_evidence", false, func(target string) map[string]any { return map[string]any{"case_id": target, "payload": g2pPayload} }},
	{routesTarget, "ROUTE_CASE", "route_case", true, func(target string) map[string]any {
		return map[string]any{"case_id": target, "owner_queue": g2pRouteQueue}
	}},
	{logsReference, "LOG_REFERENCE", "create_complaint", false, func(target string) map[string]any { return map[string]any{"case_id": target} }},
}

func theReference() fourWrite { return fourWrites[3] }

// referenceBound is the shipped pack with a SYNTHETIC binding for its reference capability, in these tests only. The shipped pack binds none (HO's ruling, status/EXE-16.md), so the composed core refuses that
// write (TestTheComplaintIsRefusedByTheComposedCoreAndNothingIsSent); with a binding, the write, its reads and its verdict must be right.
func referenceBound(t *testing.T) PackSource {
	t.Helper()
	return packOf(t, variant(t, func(doc map[string]any) {
		c := capabilityIn(t, doc, tstComplaint)
		if c["adapter_binding"] != nil {
			t.Fatal("the shipped pack binds the reference capability now: this test must use that binding")
		}
		c["adapter_binding"] = map[string]any{"connector_ref": capabilityIn(t, doc, tstEvidence)["adapter_binding"].(map[string]any)["connector_ref"], "command": "log_complaint", "param_map": map[string]any{"case_id": "case_id"}}
	}))
}

// send executes one write once and returns its grant and the run.
func (w *g2pWorld) send(t *testing.T, wr fourWrite, target string) (string, workflows.GrantRun) {
	t.Helper()
	grant, err := w.trust.issue(g2pCtx(t), packCap(t, wpPackBytes(t), wr.kind), wr.action, wr.params(target), wr.conditional)
	if err != nil {
		t.Fatal(err)
	}
	run, err := w.acts.ExecuteGrant(g2pCtx(t), g2pTenant, grant)
	if err != nil || run.ReceiptID == "" || run.Void != "" {
		t.Fatalf("%s did not reach a receipt: %+v, %v", wr.operation, run, err)
	}
	return grant, run
}

func (w *g2pWorld) verdictOf(t *testing.T, grant string) string {
	t.Helper()
	v, err := w.acts.VerifyRead(g2pCtx(t), workflows.VerifyRequest{TenantID: g2pTenant, CorrelationID: g2pCorr, GrantID: grant, DispositionDecisionID: g2pDecision})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// reasonOf is the reason stored with the one verdict of the receipt.
func (w *g2pWorld) reasonOf(t *testing.T, receipt string) string {
	t.Helper()
	var reason string
	if err := w.admin.QueryRow(g2pCtx(t), `SELECT reason FROM outcome_verdict WHERE receipt_id = $1`, receipt).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

// opened opens the target a follow-up acts on by a clean write of its own; the opening write itself needs none.
func (w *g2pWorld) opened(t *testing.T, wr fourWrite) string {
	t.Helper()
	if wr.kind == opensTarget {
		return ""
	}
	if _, run := w.send(t, fourWrites[0], ""); run.State != "ACKNOWLEDGED" {
		t.Fatalf("the opening write: %+v", run)
	}
	held := w.tg.state(t).Cases
	if len(held) != 1 {
		t.Fatalf("the target system holds %d; want 1", len(held))
	}
	return held[0].CaseID
}

// received counts the commands of the operation the target got and committed, and names the fault it applied to them.
func (w *g2pWorld) received(t *testing.T, operation string) (got, committed int, effect string) {
	t.Helper()
	for _, c := range w.tg.commands(t) {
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

// planted loads a FaultPlan of the target with one fault.
func (w *g2pWorld) planted(t *testing.T, id, operation, effect string, nth int, params map[string]any) {
	t.Helper()
	var plan map[string]any
	if err := json.Unmarshal(g2pRoutePlan(t), &plan); err != nil {
		t.Fatal(err)
	}
	plan["fault_plan_id"] = "fp_exe05_" + id + "_v1"
	plan["faults"] = []any{map[string]any{"target": "mock-case", "operation": operation, "match": map[string]any{"nth_call": nth}, "effect": effect, "params": params}}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	w.tg.bench(t, http.MethodPut, "/control/v1/fault-plan", raw)
}

var before503 = map[string]any{"status": 503, "after_commit": false}

// The matrix of the done_when. A verdict is stored once with its two reads on the Record; one that is not ACHIEVED raises one recovery request and an ACHIEVED one raises none; nothing is dispatched
// twice; the Record's chain verifies.
func TestEachOfTheFourWritesIsAchievedWhenCleanAndNotAchievedWhenTheTargetFails(t *testing.T) {
	t.Parallel()
	type run struct {
		name, effect string // the target's own fault, "" for a clean case
		params       map[string]any
		state        string
		committed    int
		verdict      string
		reason       string
	}
	runs := map[archetype][]run{}
	for _, wr := range fourWrites {
		runs[wr.kind] = []run{{"clean", "", nil, "ACKNOWLEDGED", 1, "ACHIEVED", "PREDICATE_TRUE"}, {"503 before commit", "HTTP_5XX", before503, "OUTCOME_UNKNOWN", 0, "NOT_ACHIEVED", "VERIFIED_ABSENT"}}
	}
	runs[logsReference] = append(runs[logsReference],
		run{"committed and the reply lost", "TIMEOUT_AFTER_COMMIT", map[string]any{"delay_ms": g2pDispatchMS + 500}, "OUTCOME_UNKNOWN", 1, "ACHIEVED", "PREDICATE_TRUE"},
		run{"200 pending and nothing created", "HTTP_200_SEMANTIC_PENDING", map[string]any{}, "OUTCOME_UNKNOWN", 0, "NOT_ACHIEVED", "VERIFIED_ABSENT"})
	for _, wr := range fourWrites {
		for _, r := range runs[wr.kind] {
			t.Run(string(wr.kind)+"/"+r.name, func(t *testing.T) {
				w := newG2PWorldOver(t, referenceBound(t), nil)
				if r.effect != "" {
					w.planted(t, wr.operation, wr.operation, r.effect, 1, r.params)
				}
				target := w.opened(t, wr)
				grant, got := w.send(t, wr, target)
				if got.State != r.state {
					t.Fatalf("receipt %+v; want %s", got, r.state)
				}
				if n, committed, effect := w.received(t, wr.operation); n != 1 || committed != r.committed || effect != r.effect {
					t.Fatalf("the target received %d, committed %d, fault %q; want 1, %d, %q", n, committed, effect, r.committed, r.effect)
				}
				before := len(w.events(t))
				if v := w.verdictOf(t, grant); v != r.verdict || w.reasonOf(t, got.ReceiptID) != r.reason {
					t.Fatalf("verdict %s/%s; want %s/%s", v, w.reasonOf(t, got.ReceiptID), r.verdict, r.reason)
				}
				want, recoveries := []string{"VERIFICATION_READ", "VERIFICATION_READ", "VERDICT"}, 0
				if r.verdict != "ACHIEVED" {
					want, recoveries = append(want, "RECOVERY_REQUESTED"), 1
				}
				if tail := w.events(t)[before:]; !slices.Equal(tail, want) {
					t.Errorf("the Record after the receipt: %v; want %v", tail, want)
				}
				if n := w.count(t, `SELECT count(*) FROM outcome_verdict WHERE receipt_id = $1`, got.ReceiptID); n != 1 {
					t.Errorf("%d verdicts of the receipt; want 1", n)
				}
				if n := w.count(t, `SELECT count(*) FROM recovery_request WHERE tenant_id = $1`, g2pTenant); n != recoveries {
					t.Errorf("%d recovery requests; want %d", n, recoveries)
				}
				if n, _, _ := w.received(t, wr.operation); n != 1 {
					t.Errorf("the target received %d commands after the verdict; want still 1", n)
				}
				if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
					t.Errorf("the Record does not verify: %v", err)
				}
			})
		}
	}
}

// otherClient writes to the target as another client of it would, past the core and without the core's precondition.
func (w *g2pWorld) otherClient(t *testing.T, path, key string, body map[string]any) map[string]any {
	t.Helper()
	tok, err := os.ReadFile(filepath.Clean(w.tg.TokenFile))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(g2pCtx(t), http.MethodPost, w.tg.URL+path, strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	if path == "/v1/cases" { // the target opens one only if absent
		req.Header.Set("If-None-Match", "*")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if resp.StatusCode != http.StatusCreated || json.Unmarshal(answer, &out) != nil {
		t.Fatalf("the other client's write: %d %s", resp.StatusCode, answer)
	}
	return out
}

// INV-04, AGENT-21: a reference logged under another epoch of the same subject is neither counted against ours nor taken for it.
func TestAReferenceOfAnotherEpochNeitherCountsNorStandsInForOurs(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lost    bool
		verdict string
	}{"ours is there": {false, "ACHIEVED"}, "ours never landed": {true, "NOT_ACHIEVED"}} {
		t.Run(name, func(t *testing.T) {
			w := newG2PWorldOver(t, referenceBound(t), nil)
			target := w.opened(t, theReference())
			other := w.otherClient(t, "/v1/cases", "idk_other_epoch", map[string]any{"tenant_id": g2pTenant, "principal_id": g2pPrincipal, "transaction_ref": g2pSubject(), "reason_code": packReasons[0],
				"created_by_intent": g2pIntent, "epoch": 2})
			w.otherClient(t, "/v1/cases/"+fmt.Sprint(other["case_id"])+"/complaints", "idk_other_epoch_ref", map[string]any{"tenant_id": g2pTenant})
			if tc.lost {
				w.planted(t, "other_epoch", theReference().operation, "HTTP_5XX", 1, before503)
			}
			grant, _ := w.send(t, theReference(), target)
			if v := w.verdictOf(t, grant); v != tc.verdict {
				t.Fatalf("verdict %s; want %s", v, tc.verdict)
			}
		})
	}
}

// The outcome is exactly one reference of the subject and epoch: with a second one, made by another client, an acknowledged write is NOT_ACHIEVED. When the target splits the list (its own PAGINATE
// fault) the rest is unknown, so the verdict is UNKNOWN and never a count of the part that was read (INV-19).
func TestASecondReferenceIsNotAchievedAndAPartialListIsUnknown(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		split           bool
		verdict, reason string
	}{"both are read": {false, "NOT_ACHIEVED", "POSTCONDITION_UNVERIFIED"}, "the list is split": {true, "UNKNOWN", "INCOMPLETE_READ"}} {
		t.Run(name, func(t *testing.T) {
			w := newG2PWorldOver(t, referenceBound(t), nil)
			target := w.opened(t, theReference())
			grant, run := w.send(t, theReference(), target)
			w.otherClient(t, "/v1/cases/"+target+"/complaints", "idk_another_client", map[string]any{"tenant_id": g2pTenant})
			if tc.split {
				w.planted(t, "split", "find_complaints", "PAGINATE", 2, map[string]any{"page_size": 1})
			}
			if v := w.verdictOf(t, grant); v != tc.verdict || w.reasonOf(t, run.ReceiptID) != tc.reason {
				t.Fatalf("verdict %s/%s; want %s/%s", v, w.reasonOf(t, run.ReceiptID), tc.verdict, tc.reason)
			}
		})
	}
}
