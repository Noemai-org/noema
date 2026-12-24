package main

// compose_versions.go gives the evidence reader the target's own version token of a governed write's subject (GW1, A1425; REQ-RES-001, REQ-EXE-004; INV-12, INV-17, INV-19). The token comes
// from the same connector as the revalidation's read, so the grant and the revalidation compare tokens of one scheme. The core treats it as opaque.

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"unicode"

	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// versionsFrom is the version port from the governed settings (NOEMA_GOVERNED_*); nil when none are given, so a deployment without a governed write reads exactly as before. An invalid setting
// is an error, as it is for the effects.
func versionsFrom(getenv func(string) string, log *slog.Logger) (sourceread.Versions, error) {
	conn, _, err := effectsource.FromEnv(getenv)
	if err != nil || conn == nil {
		return nil, err
	}
	v := sourceread.Versions(portread.ScopedVersions{Connector: conn})
	if log != nil {
		v = portread.Observed(v, versionRefusalLogger(log))
	}
	return v, nil
}

// versionRefusalLogger says, once per version token the evidence read could not get, which refusal it was: a fixed word and the tenant, never the error's text or the subject (A1310, AGENT-13). The read
// marks the payload incomplete, so no grant is issued from it (INV-19); this changes no answer.
func versionRefusalLogger(log *slog.Logger) func(tenantID, tok string, err error) {
	return func(tenantID, tok string, err error) {
		class := ""
		switch {
		case errors.Is(err, effectsource.ErrNoVersion):
			class = "NO_VERSION"
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			class = "DEADLINE"
		case errors.Is(err, effectsource.ErrSubjectNotHeld):
			class = "SUBJECT_NOT_HELD"
		case errors.Is(err, effectsource.ErrNotSynthetic):
			class = "NOT_SYNTHETIC"
		case errors.As(err, new(effectsource.ReadStatusError)):
			class = "READ_STATUS"
		case err != nil:
			class = "OTHER"
		case tok == "" || strings.ContainsFunc(tok, unicode.IsControl):
			class = "BAD_TOKEN"
		}
		if class != "" {
			layers, leaf := errorLayers(err)
			status := 0
			var rs effectsource.ReadStatusError
			if errors.As(err, &rs) {
				status = rs.Status
			}
			log.Warn("version token refused", "tenant_id", tenantID, "class", class, "read_status", status, "error_layers", layers, "error_leaf_class", leaf)
		}
	}
}
