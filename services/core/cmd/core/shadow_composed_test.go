package main

// TRU-RELEASE-2b (A2026; REQ-TRU-001, REQ-TRU-017, REQ-EXE-008, REQ-AUD-001; INV-03, INV-17; SoT v1.18 §39 "SHADOW"): through the production Recorder adapter over a real database, with the Execution side as the
// core composes it and the synthetic case target's own binary behind it, a capability in SHADOW is decided and recorded and nothing else happens: the Record holds the decision Trust would have made with the mode
// SHADOW, no grant is issued, no dispatch is attempted and no command reaches the target. The same decision under GOVERNED issues its grant and is dispatched, so the test would notice a rig that cannot write.
// All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// swtGate is the mode gate of this rig: one answer for every step. SHADOW refuses the step the way the production gate does (modes.AuthorizeStep), GOVERNED binds nothing the rig does not already bind.
type swtGate struct{ mode modes.Mode }

func (g swtGate) Authorize(_ context.Context, _ pgx.Tx, s trustrecorder.ModeStep) (modes.Binding, error) {
	if g.mode == modes.Shadow {
		return modes.Binding{}, &modes.Refusal{Code: modes.CodeModeInsufficient, Reason: "synthetic", InForce: modes.Shadow}
	}
	return modes.Binding{TenantID: s.TenantID, CapabilityID: s.CapabilityID, ConfigVersion: 1, Effective: g.mode}, nil
}

func (swtGate) Bind(context.Context, pgx.Tx, string, string, modes.Binding) error { return nil }

// withMode is the Recorder adapter of the rig with a mode gate: the same ports and keys as newSwtWorld builds, and nothing else changed.
func (w *swtWorld) withMode(t *testing.T, g swtGate) *trustport.RecorderAdapter {
	t.Helper()
	signers := recordsig.Local("rcv04", nil, trustRecordIdentity, "admin")
	gen := ids.New(w.trust.clk, nil)
	a, err := trustport.NewRecorderAdapter(trustport.RecorderConfig{Begin: swtBegin{w.trust.pool}, Facts: swtFacts{}, Signer: w.trust.keys,
		Appender: &chain.Appender{Clock: w.trust.clk, IDs: gen, Signers: signers}, Clock: w.trust.clk, IDs: gen, Entropy: bytes.NewReader(bytes.Repeat([]byte("synthetic entropy, not a secret; "), 64)),
		GrantLifetime: swtLifetime, RecordLifetime: swtLifetime, Escalation: trustrecorder.NewEscalationSet(bridge.CapCreateEscalationCase), TxTimeout: 10 * time.Second, Modes: g})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (w *swtWorld) madePayload(t *testing.T, decisionID string) map[string]any {
	t.Helper()
	var raw string
	if err := w.admin.QueryRow(g2pCtx(t), `SELECT payload::text FROM record_event WHERE tenant_id = $1 AND event_type = 'DECISION_MADE' AND object_ref = $2`, g2pTenant, decisionID).Scan(&raw); err != nil {
		t.Fatalf("the DECISION_MADE of %s: %v", decisionID, err)
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAShadowCapabilityIsDecidedAndRecordedAndNothingReachesTheTarget(t *testing.T) {
	w := newSwtWorld(t)
	shadow := w.withMode(t, swtGate{mode: modes.Shadow})
	issued, attempts, spent, commands := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), w.eventsOf(t, "GRANT_SPENT", ""), len(w.tg.commands(t))
	wr := w.newWrite(t)
	needed := true
	wr.req.WriteNeeded = &needed
	res, err := shadow.Record(g2pCtx(t), wr.req)
	if err != nil || !res.Shadow || len(res.GrantIDs) != 0 || res.DecisionID == "" {
		t.Fatalf("a SHADOW decision: %+v %v; want it recorded with no grant", res, err)
	}
	p := w.madePayload(t, res.DecisionID)
	if p["mode"] != "SHADOW" || p["write_needed"] != true || p["decision_outcome"] != "ALLOW" {
		t.Errorf("the DECISION_MADE of a SHADOW decision: %v", p)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record WHERE tenant_id = $1 AND decision_id = $2`, g2pTenant, res.DecisionID); n != 1 {
		t.Errorf("%d Decision Records of the decision it would have made, want 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND decision_id = $2`, g2pTenant, res.DecisionID); n != 0 {
		t.Errorf("%d grants stand for a SHADOW decision", n)
	}
	if i, a, s, c := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), w.eventsOf(t, "GRANT_SPENT", ""), len(w.tg.commands(t)); i != issued || a != attempts || s != spent || c != commands {
		t.Errorf("GRANT_ISSUED %d to %d, DISPATCH_ATTEMPTED %d to %d, GRANT_SPENT %d to %d, commands at the target %d to %d; want no change", issued, i, attempts, a, spent, s, commands, c)
	}
	// Nothing in the Record lets Execution spend what was never issued: a grant ID that does not exist is not run, and the target still has no command.
	if run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), g2pTenant, "grt_shadow0001"); err == nil && run.Acknowledged() {
		t.Errorf("a grant that was never issued was run: %+v", run)
	}
	if n := len(w.tg.commands(t)); n != commands {
		t.Errorf("the target received %d commands, want none", n-commands)
	}
	if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}

// The same rig under GOVERNED writes: a grant, a dispatch and a command at the target, and DECISION_MADE says GOVERNED. A rig that could not write would make the test above vacuous.
func TestTheSameWriteUnderGovernedIsGrantedAndDispatchedAndRecordsTheMode(t *testing.T) {
	w := newSwtWorld(t)
	governed := w.withMode(t, swtGate{mode: modes.Governed})
	wr := w.newWrite(t)
	needed := true
	wr.req.WriteNeeded = &needed
	res, err := governed.Record(g2pCtx(t), wr.req)
	if err != nil || res.Shadow || len(res.GrantIDs) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if err := w.trust.bindToMode(g2pCtx(t), wr.plan.CapabilityID, res.GrantIDs[0]); err != nil {
		t.Fatal(err)
	}
	w.trust.mu.Lock()
	w.trust.plans[res.GrantIDs[0]] = wr.plan
	w.trust.mu.Unlock()
	w.dispatched(t, "governed", res.GrantIDs[0])
	if p := w.madePayload(t, res.DecisionID); p["mode"] != "GOVERNED" || p["write_needed"] != true {
		t.Errorf("%v", p)
	}
}
