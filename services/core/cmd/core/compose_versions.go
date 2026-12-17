package main

// compose_versions.go gives the evidence reader the target's own version token of a governed write's subject (GW1, A1425; REQ-RES-001, REQ-EXE-004; INV-12, INV-17, INV-19). The token comes
// from the same connector as the revalidation's read, so the grant and the revalidation compare tokens of one scheme. The core treats it as opaque.

import (
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
)

// versionsFrom is the version port from the governed settings (NOEMA_GOVERNED_*); nil when none are given, so a deployment without a governed write reads exactly as before. An invalid setting
// is an error, as it is for the effects.
func versionsFrom(getenv func(string) string) (portread.Versions, error) {
	conn, _, err := effectsource.FromEnv(getenv)
	if err != nil || conn == nil {
		return nil, err
	}
	return portread.ScopedVersions{Connector: conn}, nil
}
