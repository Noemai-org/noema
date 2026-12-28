package main

// RES-04, A1965 (REQ-RES-004; US-13; INV-04, INV-19, INV-20, AGENT-08): a listed LOG_REFERENCE write during a contradiction or an unknown outcome, and a compensation that lands between the
// dispatch and the verification. The stack is res04_world_test.go's; the Outcome verifier is the one completeVerifierSeam builds. SYNTHETIC.

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// A1965: with the state in doubt a LOG_REFERENCE write goes out when the pack lists it, and is stopped as a state that is not known when it does not. The compensation then stops the next one.
func TestAReferenceGoesOutWhileTheStateIsInDoubtOnlyWhenThePackListsIt(t *testing.T) {
	t.Parallel()
	for state, doubt := range r4Load(t).Doubts {
		t.Run(state, func(t *testing.T) {
			listed := newR4World(t, true, r4Capability(t, "LOG_REFERENCE"))
			listed.openTarget(t)
			grant := listed.reference(t)
			listed.src.disagree(t, doubt)
			if out := listed.execute(t, grant); out.Void != "" || out.Receipt == nil || listed.commands(t, "create_complaint") != 1 {
				t.Fatalf("listed: outcome %+v; want one dispatched write", out)
			}

			shipped := newR4World(t, true)
			shipped.openTarget(t)
			grant = shipped.reference(t)
			shipped.src.disagree(t, doubt)
			shipped.mustBeVoid(t, grant, shipped.execute(t, grant), controller.VoidRevalidationFailed, "")
		})
	}
}

// A2119, A2048 (INV-20; US-14): the pack's list is for a frozen target, and the shipped one is empty. A contradiction therefore stops the pack's own case step too. An outcome that is not known freezes nothing,
// so there the case step goes out as it did before, although no list names it.
func TestACaseStepGoesOutOnAnUnknownOutcomeAndNeverOnAFrozenTarget(t *testing.T) {
	t.Parallel()
	doubts := r4Load(t).Doubts
	unknown := newR4World(t, true)
	unknown.openTarget(t)
	grant := unknown.evidence(t)
	unknown.src.disagree(t, doubts["EXECUTION_OUTCOME_UNKNOWN"])
	if out := unknown.execute(t, grant); out.Void != "" || out.Receipt == nil || unknown.commands(t, "append_evidence") != 1 {
		t.Errorf("an unknown outcome: %+v; want the case step sent once", out)
	}
	frozen := newR4World(t, true)
	frozen.openTarget(t)
	grant = frozen.evidence(t)
	frozen.src.disagree(t, doubts["CONTRADICTORY_STATE"])
	frozen.mustBeVoid(t, grant, frozen.execute(t, grant), controller.VoidRevalidationFailed, "")
}

// verdictOf asks the composed Outcome verifier for the verdict of the grant's write. Its clock starts an hour after Execution's, so no real time is waited (both SYNTHETIC).
func (w *r4World) verdictOf(t *testing.T, grantID string) string {
	t.Helper()
	settings := envMap{casesource.EnvURL: w.tg.URL, casesource.EnvExecutionTokenFile: w.tg.TokenFile, "NOEMA_CASE_READ_TOKEN_FILE": w.tg.TokenFile, "NOEMA_DB_SERIALIZATION_ATTEMPTS": "3",
		EnvOutcomeKeyDir: w.outDir, EnvOutcomeKeyMaxActive: "1", EnvOutcomeReadBackoffs: "100,200", EnvOutcomeReadMaxPages: "5", EnvOutcomeRollbackTimeout: "5000", EnvOutcomeVerifyTimeout: "30000"}
	clk := &g2pClock{now: w.clk.Now().Add(time.Hour)}
	seams, gaps, err := completeVerifierSeam(Env{Getenv: settings.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}, verifierIn{Parts: w.parts, Clock: clk, IDs: ids.New(clk, nil), Pack: wpPack(t)}, writePathSeams{})
	if err != nil || len(gaps) > 0 || seams.Verifier == nil {
		t.Fatalf("verifier: %v %v", gaps, err)
	}
	v, err := seams.Verifier.Verify(g2pCtx(t), orchestrator.Session{TenantID: g2pTenant, PrincipalID: r4Principal}, g2pDecision, grantID)
	if err != nil {
		t.Fatal(err)
	}
	return string(v)
}

// admit stores the intent the verifier binds the subject and the epoch from.
func (w *r4World) admit(t *testing.T) {
	t.Helper()
	var head struct {
		IntentNodes []struct {
			NodeID string `json:"node_id"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &head); err != nil || len(head.IntentNodes) == 0 {
		t.Fatalf("pack head: %v", err)
	}
	node := head.IntentNodes[0].NodeID
	doc := `{"intent_id":"` + g2pIntent + `","tenant_id":"` + g2pTenant + `","correlation_id":"` + g2pCorr + `","version":1,"status":"VALIDATED","intent_node":"` + node + `"}`
	if _, err := w.admin.Exec(g2pCtx(t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, 1, $7)`, g2pTenant, g2pIntent, node, g2pHash(1), g2pCorr, doc, g2pSubject()); err != nil {
		t.Fatalf("admit the intent: %v", err)
	}
}

// US-13: the compensation posts after the write was dispatched and before Outcome verifies it. The verdict is still what the target system holds, the compensation neither fails nor repeats the
// write, and every grant that was already issued for the target is void.
func TestACompensationBetweenTheDispatchAndTheVerificationStopsEveryLaterWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true, r4Capability(t, "LOG_REFERENCE"))
	w.admit(t)
	first := w.opening(t)
	if out := w.execute(t, first); out.Void != "" || out.Receipt == nil {
		t.Fatalf("the first write: %+v", out)
	}
	w.opened = w.tg.state(t).Cases[0].CaseID
	evidence, reference := w.evidence(t), w.reference(t)

	w.src.compensate(t, "POSTED")

	if v := w.verdictOf(t, first); v != "ACHIEVED" {
		t.Fatalf("verdict %s; want ACHIEVED: the write is on the target system", v)
	}
	w.stoppedByCompensation(t, evidence)
	w.stoppedByCompensation(t, reference)
	w.execute(t, first) // the spent grant, presented again
	if n := w.commands(t, "create_case"); n != 1 {
		t.Errorf("the target system received the first write %d times; want once", n)
	}
	if n := w.count(t, `SELECT count(*) FROM recovery_request WHERE tenant_id = $1 AND grant_id = $2`, g2pTenant, first); n != 0 {
		t.Errorf("%d recovery requests for the write that was achieved; want none", n)
	}
	if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}
