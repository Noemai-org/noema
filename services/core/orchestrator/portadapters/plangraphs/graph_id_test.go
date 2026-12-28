package plangraphs_test

// PLN-03 (REQ-AG-003; A1956; SYNTHETIC): the graph's ID goes from the pack to the plan, for the event that records it.

import "testing"

func TestTheGraphKeepsThePacksIDOfIt(t *testing.T) {
	pg := packGraph()
	pg.GraphID = "sim.graph.synthetic"
	_, a := build(pg, intent())
	g, err := graph(a, req())
	if err != nil || g.GraphID != pg.GraphID {
		t.Fatalf("graph id %q, %v; want %q", g.GraphID, err, pg.GraphID)
	}
}
