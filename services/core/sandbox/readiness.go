package sandbox

import (
	"errors"
	"time"
)

// RunBy says who ran a readiness test. Only a run by Decurrent counts; a developer's own run is a rehearsal (design v3.2 section 10).
type RunBy string

const (
	RunByDecurrent RunBy = "decurrent"
	RunByDeveloper RunBy = "developer"
)

var (
	ErrRehearsal    = errors.New("sandbox: a developer's own run is a rehearsal and issues no attestation")
	ErrNotAllPassed = errors.New("sandbox: Read, Ask, Act and unknown-result handling must all pass")
	ErrNoLifetime   = errors.New("sandbox: the readiness lifetime is a Founder value and must be set")
)

// ReadinessRun is the result of one readiness test against one deployment and its live configuration.
type ReadinessRun struct {
	DeploymentID string
	ConfigHash   string
	RunBy        RunBy
	Read         Status
	Ask          Status
	Act          Status
	Unknown      Status
}

// Attestation is dated, expiring and bound to one deployment and one configuration.
type Attestation struct {
	DeploymentID string
	ConfigHash   string
	IssuedAt     time.Time
	ExpiresAt    time.Time
}

// SufficientToActAlone is always false: readiness is required for acting alone and is never enough.
func (Attestation) SufficientToActAlone() bool { return false }

// Valid holds for the same deployment and configuration, from the instant of issue up to, not including, the instant of expiry.
func (a Attestation) Valid(deploymentID, configHash string, now time.Time) bool {
	return a.DeploymentID == deploymentID && a.ConfigHash == configHash && !now.Before(a.IssuedAt) && now.Before(a.ExpiresAt)
}

// Issue makes an attestation only for a Decurrent-run test in which all four parts passed, with a lifetime that was set.
func Issue(r ReadinessRun, now time.Time, ttl time.Duration) (Attestation, error) {
	if r.RunBy != RunByDecurrent {
		return Attestation{}, ErrRehearsal
	}
	if ttl <= 0 {
		return Attestation{}, ErrNoLifetime
	}
	for _, s := range []Status{r.Read, r.Ask, r.Act, r.Unknown} {
		if s != StatusPassed {
			return Attestation{}, ErrNotAllPassed
		}
	}
	return Attestation{DeploymentID: r.DeploymentID, ConfigHash: r.ConfigHash, IssuedAt: now, ExpiresAt: now.Add(ttl)}, nil
}
