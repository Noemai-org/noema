package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/injection"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// EnvEvidenceRecordTimeout bounds one append of the injection Recorder, in whole milliseconds (A754). Required once the evidence login is configured, no default (AGENT-16).
const EnvEvidenceRecordTimeout = "NOEMA_EVIDENCE_RECORD_TIMEOUT_MS"

// evidenceIdentity is the Record identity of the Evidence Layer: the emitter of the injection event, signed under an ACTIVE key of this identity (migration 0004).
const evidenceIdentity = "core-evidence"

// tenantInjectionRecorder gives each tenant's events to that tenant's own recorder, over that tenant's own evidence login; a tenant with no login has no recorder and the event is an error.
type tenantInjectionRecorder map[string]*injection.RecordRecorder

// Record appends the event for the subject's tenant only (INV-11).
func (t tenantInjectionRecorder) Record(ctx context.Context, s injection.Subject, r injection.Result) error {
	rec, ok := t[s.TenantID]
	if !ok {
		return fmt.Errorf("cmd/core: no evidence login for this tenant")
	}
	return rec.Record(ctx, s, r)
}

// buildEvidenceRecorder builds the injection Recorder from the evidence login's settings (A722, A754). With none of the three settings it returns no recorder and no error (the screen is
// built for its Alert side only and /readyz names the gap); with them it needs the record timeout, which has no default, and an invalid timeout or key is an error that names the setting.
func buildEvidenceRecorder(ctx context.Context, env Env, clk clock.Clock, gen chain.IDSource, procObs *obsMetrics) (injection.Recorder, func(), error) {
	set, missing, err := evidenceSettingsFrom(env)
	if err != nil {
		return nil, nil, err
	}
	if len(missing) > 0 {
		return nil, nil, nil
	}
	raw := env.Getenv(EnvEvidenceRecordTimeout)
	if raw == "" {
		return nil, nil, fmt.Errorf("cmd/core: %s is required with the evidence login and has no default", EnvEvidenceRecordTimeout)
	}
	timeout, err := recorderSettingMS(env, EnvEvidenceRecordTimeout)
	if err != nil {
		return nil, nil, err
	}
	// The record timeout is inside the investigation run it happens in: not less than the run timeout (A770), when that is given.
	if run := env.Getenv(EnvInvestigationRunTimeout); run != "" {
		if bound, err := recorderSettingMS(env, EnvInvestigationRunTimeout); err == nil && timeout >= bound {
			return nil, nil, fmt.Errorf("cmd/core: %s must be less than %s", EnvEvidenceRecordTimeout, EnvInvestigationRunTimeout)
		}
	}
	ring, err := signing.LoadRing(evidenceIdentity, filepath.Dir(set.KeyFile), signing.Options{MaxActive: set.KeyMaxActive})
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded", EnvEvidenceKeyFile)
	}
	pools, closer, err := loginPools(ctx, env, EnvEvidenceDSNDir)
	if err != nil {
		return nil, nil, err
	}
	return perTenant(pools, procObs.appender(&chain.Appender{Clock: clk, IDs: gen, Signers: map[string]chain.Signer{evidenceIdentity: ring}}), timeout), closer, nil
}

func perTenant(pools map[string]*pgxpool.Pool, app *chain.Appender, timeout time.Duration) tenantInjectionRecorder {
	out := tenantInjectionRecorder{}
	for tenant, pool := range pools {
		out[tenant] = &injection.RecordRecorder{Pool: pool, Appender: app, Timeout: timeout}
	}
	return out
}
