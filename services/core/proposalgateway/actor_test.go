package proposalgateway

// BEN-39 P6 (EC-E16; INV-12, INV-21): the actor of the gate's refusal of a proposal is one the chain admits. INTENT_REJECTED_AT_GATE is a record-event.v3 type, written at
// "3.0", whose principal kind for an end user is the v1..v4 name (chain.StoredKind, A1072), as Mode 1's gateway identity writes it. An actor the chain refuses makes the
// refusal UNDETERMINED (refusedAfter), never the refusal the agent is owed. The row is built by the chain's own Body and Hash and checked by chain.VerifyRows; no database is
// read. SYNTHETIC data only (AGENT-25).

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

func TestTheGateRefusalOfAProposalIsWrittenWithAnActorTheChainAdmits(t *testing.T) {
	const tenant = "ten_synth01"
	kind, ok := session.PrincipalTypeOf(string(session.RoleEndUser))
	if !ok {
		t.Fatal("the end user's role has no principal type")
	}
	s := understanding.AgentSession{Session: understanding.Session{PrincipalID: "usr_SYNTH01", TenantID: tenant, PrincipalType: kind}}
	actor := actorOf(s)
	if actor != chain.StoredKind(s.PrincipalType)+":usr_SYNTH01" {
		t.Errorf("the actor of a proposal's v3 events is %q, want the stored kind of the principal (as Mode 1 writes it)", actor)
	}
	payload := map[string]any{"reason_codes": []any{"SYNTHETIC_REASON"}}
	ph, canon, err := chain.PayloadHash(payload)
	if err != nil {
		t.Fatal(err)
	}
	prev := chain.GenesisHash(tenant)
	ev := chain.Event{TenantID: tenant, CorrelationID: "corr_synth01", WrittenBy: "core-workflows", Actor: actor, EventType: "INTENT_REJECTED_AT_GATE", ObjectRef: "int_synth01@1", Payload: payload}
	body := chain.Body(ev, "recev_synth0001", 1, prev, ph, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	hash, err := chain.Hash(prev, body)
	if err != nil {
		t.Fatal(err)
	}
	bodyJSON, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	sv, _ := body["schema_version"].(string)
	row := chain.Row{Seq: 1, EventID: "recev_synth0001", PrevHash: prev, Hash: hash, WrittenBy: ev.WrittenBy, Actor: actor, EventType: ev.EventType, ObjectRef: ev.ObjectRef,
		PayloadHash: ph, CorrelationID: ev.CorrelationID, SchemaVersion: sv, Body: string(bodyJSON)}
	if c, ok := canon.(string); ok {
		row.Payload = &c
	}
	if _, err := chain.VerifyRows(tenant, []chain.Row{row}); err != nil {
		t.Fatalf("the chain refuses the gate refusal of a proposal (it would answer UNDETERMINED): %v", err)
	}
}
