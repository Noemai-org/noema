package main

// EXE-18 (A2125; REQ-TRU-013, REQ-RES-001; INV-14, INV-32; A1067): Trust asks the pack's effect table by the core's twelve names, and the pack's file keeps the four old ones, so the table reads each old name as the
// name it was given in A1067. Without that an effect that is already corrected reads as "not enough evidence". SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func TestA2125EveryRowOfThePacksEffectTableIsFoundByTheCoresName(t *testing.T) {
	g := govGate(t, fakeMeter{declared: true, limit: 1_000_000})
	var doc struct {
		Classifications []struct {
			Classification string `json:"classification"`
			State          string `json:"state"`
		} `json:"classifications"`
	}
	for path, raw := range g.pack.LimitsFiles() {
		if filepath.Base(path) == "effect_lattice.json" {
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(doc.Classifications) != 12 {
		t.Fatalf("%d rows in the pack's table, want the twelve", len(doc.Classifications))
	}
	for _, row := range doc.Classifications {
		c, ok := reconcile.ParseClassification(row.Classification)
		if !ok {
			t.Errorf("%s is not a classification", row.Classification)
		}
		if d := g.declared(string(c), ""); d.State != lattice.State(row.State) {
			t.Errorf("%s (the pack's %s) reads as %s, want %s", c, row.Classification, d.State, row.State)
		}
	}
}

// Two rows that A1067 gives one name leave no answer to which of them counts: no gate is built. A row the core has no name for is never asked for, and stops nothing.
func TestA2125TwoRowsOfOneNameAreRefusedAndAnUnknownRowIsNot(t *testing.T) {
	v, err := packload.Load(psrcCopy(t), psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		to    string
		built bool
	}{"one name twice": {"COMPENSATION_CONFIRMED", false}, "a name the core does not know": {"SYNTHETIC_ONE", true}, "as committed": {"INSUFFICIENT_EVIDENCE", true}} {
		limits := map[string][]byte{}
		for path, raw := range v.Limits {
			limits[path] = bytes.Replace(raw, []byte(`"classification": "INSUFFICIENT_EVIDENCE"`), []byte(`"classification": "`+c.to+`"`), 1)
		}
		p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, limits)
		if err != nil {
			t.Fatal(err)
		}
		if g, err := newGovernedGate(p, fakeMeter{}); (err == nil) != c.built || (g != nil) != c.built {
			t.Errorf("%s: %v, %v; want it built: %v", name, g != nil, err, c.built)
		}
	}
}

func TestA2125AnEffectAlreadyCorrectedIsRefusedForThatReasonAndNoRenamedClassAllowsAWrite(t *testing.T) {
	g := govGate(t, fakeMeter{declared: true, limit: 1_000_000})
	r := g.table.Reasons()
	for class, want := range map[reconcile.Classification]struct {
		disposition finality.Disposition
		code        string
	}{
		reconcile.CompensationConfirmed:               {finality.Reject, r.Reject},
		reconcile.CompensationPending:                 {finality.Wait, r.NotEstablished},
		reconcile.FinalityPending:                     {finality.Wait, r.NotEstablished},
		reconcile.OriginAppliedCounterpartUnconfirmed: {finality.Wait, r.NotEstablished},
	} {
		a, err := g.Evaluate(t.Context(), govQuery(string(class), 100, g.limits.Limits.Unit))
		if err != nil || !a.Governed || a.Disposition != want.disposition || a.ReasonCode != want.code || a.Reserve != 0 {
			t.Errorf("%s: %+v, %v; want %s for %s", class, a, err, want.disposition, want.code)
		}
	}
}
