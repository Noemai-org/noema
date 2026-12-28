package recorder_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// A1116 item 1, A1086, REQ-EXE-009, INV-37 (EXE-14; SYNTHETIC data): the production grant path issues a decision-grant.v2 for a governed step. Its slot key is the one slotkey.Derive
// forms from the slot family and the step's evidence-resolved target, and from nothing else; its slot epoch is the step's; it is signed under the v2 label, stored with its slot members,
// and a retry of the same input returns that stored v2 grant instead of a second one. A step with no slot still gets a v1 grant.
func TestAGovernedStepIsIssuedAV2GrantWhoseSlotKeyIsDerivedFromItsFamilyAndTarget(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	gov := step(t)
	gov.Slot = &grants.GovernedSlot{Family: "zed.slot.original", SubjectRef: target, Epoch: 1}
	plain := step(t)
	plain.PlanStep = 2
	r := request(t, decision(t, decide.Allow, b), b, gov, plain)
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GrantsV2) != 1 || len(res.Grants) != 1 {
		t.Fatalf("the result holds %d v2 grants and %d v1 grants; want one of each", len(res.GrantsV2), len(res.Grants))
	}
	g := res.GrantsV2[0]
	want, err := slotkey.Derive("zed.slot.original", target)
	if err != nil {
		t.Fatal(err)
	}
	if g.SlotKey == nil || string(*g.SlotKey) != want || g.SlotEpoch == nil || *g.SlotEpoch != 1 || g.SchemaVersion != "2.0" {
		t.Fatalf("the v2 grant carries slot %v epoch %v schema %q; want %q epoch 1 schema 2.0", g.SlotKey, g.SlotEpoch, g.SchemaVersion, want)
	}
	if err := w.keys.VerifyV2(g); err != nil {
		t.Fatalf("the stored v2 grant does not verify under its own label: %v", err)
	}
	var key, ep, schema string
	if err := w.admin.QueryRow(ctx(t), `SELECT json ->> 'slot_key', json ->> 'slot_epoch', json ->> 'schema_version' FROM decision_grant WHERE grant_id = $1`, string(g.GrantId)).Scan(&key, &ep, &schema); err != nil {
		t.Fatal(err)
	}
	if key != want || ep != "1" || schema != "2.0" {
		t.Fatalf("the stored grant document holds slot %q epoch %q schema %q", key, ep, schema)
	}
	// the Record: one GRANT_ISSUED for each grant, as for a v1 grant
	if ev := w.events(t); len(ev) != 4 {
		t.Fatalf("events %v; want POLICY_EVALUATED, DECISION_MADE and two GRANT_ISSUED", ev)
	}
	// a retry of the same input returns the stored grants, the v2 one among them, and writes no second grant
	again, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.GrantsV2) != 1 || again.GrantsV2[0].GrantId != g.GrantId || len(again.Grants) != 1 {
		t.Fatalf("a retry returned %d v2 and %d v1 grants; want the stored ones", len(again.GrantsV2), len(again.Grants))
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant`); n != 2 {
		t.Fatalf("%d grants after a retry, want 2", n)
	}
}

// A slot that cannot be bound (no family, an epoch below 1) refuses the whole write: no record, no grant, no event (EC-E16, INV-17).
func TestAGovernedStepWhoseSlotCannotBeBoundWritesNothing(t *testing.T) {
	for name, slot := range map[string]*grants.GovernedSlot{
		"no family":     {Family: "", SubjectRef: target, Epoch: 1},
		"epoch zero":    {Family: "zed.slot.original", SubjectRef: target, Epoch: 0},
		"no subject":    {Family: "zed.slot.original", SubjectRef: "", Epoch: 1},
		"space in ref":  {Family: "zed.slot.original", SubjectRef: "zed.transaction: TX88213", Epoch: 1},
		"family colon":  {Family: "fin:slot", SubjectRef: target, Epoch: 1},
		"over long ref": {Family: "zed.slot.original", SubjectRef: string(make([]byte, 300)), Epoch: 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			b := evaluated(t)
			s := step(t)
			s.Slot = slot
			if _, err := w.write(t, request(t, decision(t, decide.Allow, b), b, s), true); err == nil {
				t.Fatal("a slot that cannot be bound was written")
			}
			if n := w.count(t, `SELECT count(*) FROM decision_grant`); n != 0 {
				t.Fatalf("%d grants written", n)
			}
		})
	}
}

// BEN-39 P5b (A1490 D5 and D13, S4, A1677, REQ-EXE-008; SYNTHETIC data): an agent's step, governed or not, is issued a decision-grant.v2 that carries, signed and stored, the actor kind AGENT and the
// delegation and the SESSION assurance, so that Execution's last check before the commit reads the grant as an agent's. A person's plain step in the same decision still gets a v1 grant.
func TestAnAgentsStepIsIssuedAV2GrantThatCarriesTheActorAndTheDelegation(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	agent := step(t)
	agent.Agent = &grants.AgentActor{DelegationRef: "dlg_synth01"}
	r := request(t, decision(t, decide.Allow, b), b, agent)
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GrantsV2) != 1 || len(res.Grants) != 0 {
		t.Fatalf("the result holds %d v2 grants and %d v1 grants; want one v2 grant", len(res.GrantsV2), len(res.Grants))
	}
	g := res.GrantsV2[0]
	if g.ActorKind == nil || string(*g.ActorKind) != "AGENT" || g.DelegationRef == nil || string(*g.DelegationRef) != "dlg_synth01" || g.SlotKey != nil {
		t.Fatalf("the agent's grant carries actor %v delegation %v slot %v", g.ActorKind, g.DelegationRef, g.SlotKey)
	}
	if g.Assurance == nil || string(*g.Assurance) != "SESSION" { // A1677: the grant carries AGENT, the delegation and SESSION assurance
		t.Fatalf("the agent's grant carries assurance %v; want SESSION", g.Assurance)
	}
	if err := w.keys.VerifyV2(g); err != nil {
		t.Fatalf("the stored agent grant does not verify: %v", err)
	}
	var kind, dlg, assurance string
	if err := w.admin.QueryRow(ctx(t), `SELECT json ->> 'actor_kind', json ->> 'delegation_ref', json ->> 'assurance' FROM decision_grant WHERE grant_id = $1`, string(g.GrantId)).Scan(&kind, &dlg, &assurance); err != nil {
		t.Fatal(err)
	}
	if kind != "AGENT" || dlg != "dlg_synth01" || assurance != "SESSION" {
		t.Fatalf("the stored grant document holds actor %q delegation %q assurance %q", kind, dlg, assurance)
	}
}
