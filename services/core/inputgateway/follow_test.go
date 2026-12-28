package inputgateway_test

// INP-01, A1973 (REQ-INP-004; INV-12, INV-16, EC-E16): where a message on an existing conversation is recorded. The rule itself is cmd/core's; the gateway asks it once, for the session's own identity,
// and records the input where it says, or nothing. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/inputgateway"
)

const followBody = `{"request_id":"1b8f3c1e-52a4-4d7e-9a61-3c0f5d2e7b19","channel":"text","text":"it was earlier","conversation_ref":"inv_SYNTH0001"}`

func TestINP01AMessageIsRecordedWhereTheCoreSaysAndNowhereElse(t *testing.T) {
	for name, c := range map[string]struct {
		corr    string
		refuse  error
		want    error
		started bool
		linked  any
	}{
		"the conversation is open":      {corr: "corr_SYNTHOPEN01", started: true},
		"the conversation has ended":    {started: true, linked: "inv_SYNTH0001"},
		"it is nobody's or another's":   {refuse: inputgateway.ErrNoConversation, want: inputgateway.ErrNoConversation},
		"the core cannot say (INV-16)":  {refuse: errors.New("synthetic: the store is down"), want: inputgateway.ErrStart},
		"an answer with an error wins":  {corr: "corr_SYNTHOPEN01", refuse: errors.New("synthetic"), want: inputgateway.ErrStart},
		"a refusal is one, not a chain": {corr: "corr_SYNTHOPEN01", refuse: inputgateway.ErrNoConversation, want: inputgateway.ErrNoConversation},
	} {
		w, sp := newWorld(t), &spy{}
		g := w.gateway(tenantA, sp)
		var asked []string
		g.SetBind(func(_ context.Context, id inputgateway.Identity, ref string) (string, error) {
			asked = append(asked, id.TenantID+" "+id.PrincipalID+" "+ref)
			return c.corr, c.refuse
		})
		_, err := g.Accept(ctx(t), identity(tenantA, "usr_synthetic01"), []byte(followBody))
		if len(asked) != 1 || asked[0] != tenantA+" usr_synthetic01 inv_SYNTH0001" {
			t.Errorf("%s: asked %v", name, asked)
		}
		if !c.started {
			if !errors.Is(err, c.want) || len(sp.turns) != 0 || len(w.events("INPUT_RECEIVED")) != 0 {
				t.Errorf("%s: %v, %d turns, %d events; want %v and nothing recorded", name, err, len(sp.turns), len(w.events("INPUT_RECEIVED")), c.want)
			}
			continue
		}
		ev := w.events("INPUT_RECEIVED")
		if err != nil || len(ev) != 1 || len(sp.turns) != 1 {
			t.Fatalf("%s: %v, %d events, %d turns", name, err, len(ev), len(sp.turns))
		}
		if got := ev[0].Payload["linked_investigation_id"]; got != c.linked {
			t.Errorf("%s: linked %v, want %v", name, got, c.linked)
		}
		if c.corr != "" && ev[0].Corr != c.corr || c.corr == "" && ev[0].Corr == "corr_SYNTHOPEN01" {
			t.Errorf("%s: recorded under %s, want %q", name, ev[0].Corr, c.corr)
		}
	}
}
