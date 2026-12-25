package main

import (
	"io"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// OUT-04 (REQ-RES-005, REQ-API-008; AGENT-16): the composed process ends a wait at its time, and pulls notices when they are configured; a setting that is given alone stops the start. SYNTHETIC.
func TestOUT04TheWholeCoreEndsAWait(t *testing.T) {
	t.Parallel()
	start := func(edit func(envMap)) (*Process, error) {
		e := fullEnv(t)
		edit(e)
		clk := clock.NewManual(clzNow)
		d := productionDeps()
		d.StandingStart = noStandingStart
		wire := d.WireTrust
		d.WireTrust = func(in trustWiringIn) (trustWired, error) {
			w, err := wire(in)
			w.PackSets = map[string]packset.Set{fullTenant: realSetBoundTo(t, "en-NG")}
			return w, err
		}
		d.Surfaces.Recovery = &sfReader{}
		var log []string
		d.WorkerDial = mcWorkerDeps(&log, nil, false).WorkerDial
		p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), io.Discard, d)
		if p != nil && p.Close != nil {
			t.Cleanup(p.Close)
		}
		return p, err
	}
	p, err := start(func(envMap) {})
	if err != nil {
		t.Fatal(err)
	}
	w := p.Surfaces.Waits
	if w == nil || w.notices != nil || w.waits.log == nil || p.Components.Messages.lapses.waits != w.waits || w.done == nil {
		t.Errorf("the waits are %+v", w)
	}
	if _, err := start(func(e envMap) { e[EnvNoticePage] = "10" }); err == nil || !strings.Contains(err.Error(), EnvNoticeRelayURL) {
		t.Errorf("one setting alone: %v", err)
	}
}
