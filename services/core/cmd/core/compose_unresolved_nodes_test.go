package main

// AMB-02 (A1971; REQ-AMB-004, REQ-AMB-006, REQ-AUD-004, US-02): whatever the pack's intent, whatever part the message leaves open, and whichever way the turn is run, a message that needs input ends with the
// pack's question on the Record or with a decision that says who has it now. It never ends in silence. The nodes and the slots are the shipped pack's; the texts and the messages are SYNTHETIC.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

func TestAMB02NoOpenMessageOfAnyIntentEndsInSilence(t *testing.T) {
	t.Parallel()
	var pack struct {
		Nodes []struct {
			ID       string   `json:"node_id"`
			Outcomes []string `json:"outcome_definitions"`
			Slots    []struct {
				Name     string `json:"name"`
				Required bool   `json:"required"`
			} `json:"slots"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &pack); err != nil || len(pack.Nodes) == 0 {
		t.Fatalf("the pack's nodes: %v", err)
	}
	type message struct {
		name   string
		change func(map[string]any)
	}
	for _, n := range pack.Nodes {
		node, outcomes, required := n.ID, n.Outcomes, false
		declared := map[string]bool{}
		for _, s := range n.Slots {
			declared[s.Name], required = true, required || s.Required
		}
		of := func(doc map[string]any) {
			doc["intent_node"], doc["desired_outcome_refs"] = node, append([]string{}, outcomes[:min(1, len(outcomes))]...)
			for name := range docSlots(doc) {
				if !declared[name] {
					delete(docSlots(doc), name)
				}
			}
		}
		messages := []message{{"says nothing but its kind, with a doubt", func(d map[string]any) {
			of(d)
			d["slots"] = map[string]any{}
			d["ambiguity_flags"] = []any{"INTENT_AMBIGUOUS"}
		}}}
		if required {
			messages = append(messages, message{"says nothing but its kind", func(d map[string]any) { of(d); d["slots"] = map[string]any{} }}, message{"leaves the subject open", of},
				message{"gives no time to search in", func(d map[string]any) { of(d); delete(docSlots(d), "when") }})
		}
		for _, m := range messages {
			for _, way := range []string{"RunWrite", "RunRead"} {
				t.Run(node+"/"+m.name+"/"+way, func(t *testing.T) { // a world of its own: its connections close when it ends, not when every world has run
					t.Parallel()
					w := newUnrWorld(t, m.change)
					w.storedGates()
					before := len(w.events())
					turn := orchestrator.Turn{InvestigationID: unrInv, CorrelationID: unrCorr, Text: "what happened to the one this morning", InputReceivedRef: unrInput, RequestID: resRequest}
					run := w.runner.RunWrite
					if way == "RunRead" {
						run = w.runner.RunRead
					}
					res, err := run(clzCtx(t), unrSession, turn)
					ev := w.since(before)
					asked := strings.Contains(ev, "DECISION_MADE CLARIFICATION_REQUESTED") && w.state() == "AWAITING_CLARIFICATION"
					told := strings.Contains(ev, "DECISION_MADE") && !strings.Contains(ev, "CLARIFICATION_REQUESTED") && (w.state() == "ESCALATING" || w.state() == "REJECTED")
					if err != nil || asked == told || string(res.Investigation.State) != w.state() {
						t.Errorf("%s: a message that %s, %s: %s in %s, %v; want one question or one recorded decision", node, m.name, way, ev, w.state(), err)
					}
					w.ungranted()
				})
			}
		}
	}
}

// storedGates gives Trust the production readers of the message: the intent as the store holds it, and the pack's own write rule over it. The kill switch stays on.
func (w *unrWorld) storedGates() {
	w.t.Helper()
	intents, err := trustport.NewStoredIntents(trustport.PoolsOf(w.trust), w.pack.Pack, 5*time.Second)
	if err != nil {
		w.t.Fatal(err)
	}
	pack, err := trustpack.LoadVerifiedWithLimits(w.pack.Pack, w.pack.ActionGraphs, w.pack.Limits)
	if err != nil {
		w.t.Fatal(err)
	}
	whens, err := pack.WriteWhens()
	if err != nil {
		w.t.Fatal(err)
	}
	rule, err := trustport.NewPackWriteRule(whens)
	if err != nil {
		w.t.Fatal(err)
	}
	if w.svc.Ports.Writes, err = trustport.NewWrites(w.gates, rule); err != nil {
		w.t.Fatal(err)
	}
	w.svc.Ports.Intents = intents
}
