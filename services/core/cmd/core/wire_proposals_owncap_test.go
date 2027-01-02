package main

// BEN-39 P6b, A2250 (case 35 of run 51774892399): the composed admission refused the permitted proposal of case 35 with INTENT_INVALID. The cause was the
// builder's NO_CAPABILITY_SLOT. The pack's write nodes name no capability slot of their own; Trust reads such a node as asking for its own graph's one write
// (GW1, A1390, A1394: trustpack.Pack.OwnCapability). So a proposal naming exactly that capability asks Trust for nothing other than what the agent named,
// and it is built. A parameter that is no slot of the node is still refused, and a node whose graph gives no single write answers none. The pack is the
// repository's own, read as data: no node, capability or term of it is written here (INV-14). REQ-TRU-011, REQ-INT-001; INV-01, INV-02. SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
)

// ownWorld is the repository's pack, its Trust reading, and each node whose graph gives one own write, with the resource kind of its subject.
type ownWorld struct {
	raw   []byte
	pk    *trustpack.Pack
	nodes map[string]string // node id -> subject resource kind, for each node with an own write
}

func newOwnWorld(t *testing.T) ownWorld {
	t.Helper()
	p, err := packload.Load(psrcCopy(t), psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := trustpack.LoadVerifiedWithLimits(p.Pack, p.ActionGraphs, p.Limits)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		IntentNodes []struct {
			NodeID      string  `json:"node_id"`
			SubjectSlot *string `json:"subject_slot"`
			Slots       []struct {
				Name         string `json:"name"`
				ResourceKind string `json:"resource_kind"`
			} `json:"slots"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(p.Pack, &doc); err != nil {
		t.Fatal(err)
	}
	w := ownWorld{raw: p.Pack, pk: pk, nodes: map[string]string{}}
	for _, n := range doc.IntentNodes {
		if pk.OwnCapability(n.NodeID) == "" || n.SubjectSlot == nil {
			continue
		}
		for _, s := range n.Slots {
			if s.Name == *n.SubjectSlot {
				w.nodes[n.NodeID] = s.ResourceKind
			}
		}
	}
	if len(w.nodes) == 0 {
		t.Fatal("the pack has no node with an own write: the tests below would show nothing")
	}
	return w
}

func (w ownWorld) admission(t *testing.T, s composeStores) proposalgateway.Admission {
	t.Helper()
	return proposalAdmission(newPackRegistry(composeParts(t, string(w.raw), false)), s, ownCapabilityFrom(w.pk, nil))
}

func ownProposal(t *testing.T, capability, target string, params map[string]string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"request_id": "0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a81", "capability_id": capability, "target_ref": target, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A2250: a proposal naming a node's own write, with only its target, is built, admitted at the gate and stored, for every such node of the pack (case 35's
// node among them). Before the fix the builder refused each with NO_CAPABILITY_SLOT.
func TestAProposalNamingItsNodesOwnWriteIsAdmitted(t *testing.T) {
	w := newOwnWorld(t)
	for node, kind := range w.nodes {
		s := newComposeStores()
		ref, err := composeAdmit(t, w.admission(t, s), ownProposal(t, w.pk.OwnCapability(node), kind+":SYNTH1", map[string]string{}))
		if err != nil || ref != "int_SYNTH01@1" {
			t.Errorf("%s: admitted %q, %v; want int_SYNTH01@1 (case 35 of run 51774892399 was refused here)", node, ref, err)
			continue
		}
		if len(s.saver.saved) != 1 || len(s.rej.reasons) != 0 || s.saver.saved[0].IntentNode != node {
			t.Errorf("%s: %d saved, refusals %v; want the node's intent saved", node, len(s.saver.saved), s.rej.reasons)
		}
	}
}

// A parameter that is no slot of the node is still refused and recorded: nothing is guessed.
func TestAProposalWithAParameterThatIsNoSlotIsStillRefused(t *testing.T) {
	w := newOwnWorld(t)
	for node, kind := range w.nodes {
		s := newComposeStores()
		body := ownProposal(t, w.pk.OwnCapability(node), kind+":SYNTH1", map[string]string{"synth_no_such_slot": "SYNTH"})
		if ref, err := composeAdmit(t, w.admission(t, s), body); err == nil || ref != "" {
			t.Errorf("%s: admitted %q; want a refusal", node, ref)
		}
		if len(s.saver.saved) != 0 || len(s.rej.reasons) != 1 {
			t.Errorf("%s: %d saved, %d refusals recorded; want one recorded refusal", node, len(s.saver.saved), len(s.rej.reasons))
		}
	}
}

// ownCapabilityFrom answers as Trust reads: through the router for a tenant bound to a set (the pack that declares the node), and from the process's one pack
// otherwise. An unknown node, and a tenant with neither, answer none.
func TestTheOwnWriteIsReadFromTheSamePackTrustReads(t *testing.T) {
	w := newOwnWorld(t)
	single := ownCapabilityFrom(w.pk, nil)
	for node := range w.nodes {
		if got := single("ten_zz", node); got == "" || got != w.pk.OwnCapability(node) {
			t.Errorf("the process's pack, %s: %q; want %q", node, got, w.pk.OwnCapability(node))
		}
	}
	if got := single("ten_zz", "synth.no.such.node"); got != "" {
		t.Errorf("an unknown node: %q; want none", got)
	}
	for node := range w.nodes {
		if got := ownCapabilityFrom(nil, nil)("ten_zz", node); got != "" {
			t.Errorf("no pack and no router, %s: %q; want none", node, got)
		}
	}
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	routed := ownCapabilityFrom(nil, r)
	seen := 0
	for node := range w.nodes {
		rp, err := r.PackOfNode("ten_aa", node)
		if err != nil {
			continue // the route world's packs need not declare every node of the repository's pack
		}
		tp, err := rp.TrustPack()
		if err != nil {
			t.Fatal(err)
		}
		want := tp.OwnCapability(node)
		if want == "" {
			continue
		}
		seen++
		if got := routed("ten_aa", node); got != want {
			t.Errorf("a tenant bound to a set, %s: %q; want the route's own answer %q", node, got, want)
		}
	}
	if seen == 0 {
		t.Fatal("no node of the route world has an own write: the routed branch is not shown")
	}
	if got := ownCapabilityFrom(w.pk, r)("ten_aa", "synth.no.such.node"); got != "" {
		t.Errorf("a node the tenant's set does not declare: %q; want none, never the process's pack", got)
	}
}
