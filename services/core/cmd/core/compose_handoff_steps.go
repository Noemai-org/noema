package main

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// plugHandoffSteps tells Trust which capabilities deliver a handoff: the DELIVER_HANDOFF steps the served packs declare, and no other step of a handoff (EXE-18; REQ-TRU-010; INV-14; A1853,
// A1884). Trust lets such a step past a freeze, stale evidence or a breached clock only when the Record holds the ESCALATE it follows, so the reader of that Record is plugged with it. With no
// declared handoff, no Trust login or no timeout the service stays as it was, and no step is a delivery (fail closed). A pack whose handoff cannot be read stops the start.
func plugHandoffSteps(d composeDeps, env Env, c Components, parts TrustParts) error {
	if parts.Service == nil || len(c.TrustLogins) == 0 {
		return nil
	}
	packs, err := servedPacks(env, d.Pack, c.PackSets)
	if err != nil {
		return err
	}
	var ids []string
	for _, p := range packs {
		h, err := packdoc.HandoffOf(p.PackBytes())
		if err != nil {
			return fmt.Errorf("cmd/core: a served pack's handoff: %w", err)
		}
		ids = append(ids, h.Deliveries()...)
	}
	timeout, err := recorderSettingMS(env, EnvTrustDBTimeout)
	if len(ids) == 0 || err != nil {
		return nil // the setting's own reader names a missing timeout
	}
	pools, err := trustpg.NewPools(c.TrustLogins)
	if err != nil {
		return fmt.Errorf("cmd/core: the Record of dispositions: %w", err)
	}
	disp, err := trustpg.NewDispositions(pools, timeout)
	if err != nil {
		return fmt.Errorf("cmd/core: the Record of dispositions: %w", err)
	}
	parts.Service.HandoffSteps, parts.Service.Dispositions = trustrecorder.NewEscalationSet(ids...), disp
	return nil
}
