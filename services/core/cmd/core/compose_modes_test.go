package main

// TRU-21 (REQ-TRU-017; SoT v1.18 §39): the production composition never builds a Recorder or a Controller without the mode gate. SYNTHETIC.

import (
	"context"
	"testing"
)

// The Recorder's configuration carries the Trust side of the mode gate, built from the loaded pack.
func TestTheRecordersConfigurationCarriesTheModeGate(t *testing.T) {
	cfg, missing, err := decisionRecorderConfig(decInputs(t, nil))
	if err != nil || len(missing) > 0 {
		t.Fatalf("config: %v, %v", err, missing)
	}
	if cfg.Modes == nil {
		t.Fatal("the Recorder is composed without the mode gate: a grant would be issued with no mode check")
	}
}

// Every per-tenant Controller of the write path carries the Execution side (E6b).
func TestEveryControllerOfTheWritePathCarriesTheModeGate(t *testing.T) {
	st := sideStub{}
	in := wpEnv(wpIn(t, "ten_aa"))
	in.Seams = writePathSeams{Dispatcher: &countingDispatcher{}, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	w, err := buildWritePath(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.side.Controllers) == 0 {
		t.Fatal("no controller was built")
	}
	for tenant, c := range w.side.Controllers {
		if c.Modes == nil {
			t.Errorf("the controller of %s has no mode gate: a grant would be spent with no mode check", tenant)
		}
	}
}
