package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/outage"
)

// compose_signing_outage.go composes the signing-outage tracker (SEC-24; A2133, A2401, A2390a; REQ-AUD-001, REQ-SEC-001, REQ-SEC-004, REQ-SEC-009; INV-07, INV-12, INV-29, AGENT-16). The tracker
// keeps what a signing outage refused and writes the one summary Record event after recovery (record/outage). Here it is made once for each tenant, over that tenant's own login, and offered to the
// writers as one signoutage.Port.
//
// The login. One per tenant, in one file named by the tenant, mounted as a file and read through the checked secret reader (loginPools: a regular file you own, mode 0400, no link). It must be the
// ORCHESTRATOR's own login of that tenant (orchestrator_rw__<tenant>): the database grants EXECUTE on the five signing_outage functions to that group alone (migration 0237, A2390a), and the table
// itself to no login at all, so the login cannot read, update or delete an outage row; it can only call the five functions, and the one that marks a summary refuses an event that is not in the tenant's
// Record. A login of another power, another tenant, an emitter, a reader or a superuser is refused here as well as by the database. The model service has no database login and no part of this
// (INV-29): nothing in its tree or in its Compose service names these settings (compose_signing_outage_test.go).
//
// The timeout. The tracker's bound on each call to the database (Tracker.Timeout) comes from configuration and has no default in code (AGENT-16): with the logins mounted and the setting unset, the
// core refuses to start the tracker. The value is the Founder's (A2401, 10 s, SYNTHETIC) and lives in the deployment's configuration, not here.
const (
	// EnvSigningOutageDSNDir names a directory with one file per tenant, named by the tenant ID, each holding that tenant's orchestrator login.
	EnvSigningOutageDSNDir = "NOEMA_SIGNING_OUTAGE_DSN_DIR"
	// EnvSigningOutageTimeoutMS is the bound of each call the tracker makes to the database, in whole milliseconds. Required with the directory, no default (AGENT-16).
	EnvSigningOutageTimeoutMS = "NOEMA_SIGNING_OUTAGE_TIMEOUT_MS"

	// outageLoginGroup is the group role whose per-tenant login the tracker runs as (deploy/compose/postgres/init.sh: <group>__<tenant>).
	outageLoginGroup = "orchestrator_rw"
)

// ErrNoOutageTrackerForTenant marks a tenant that has no tracker: nothing is counted or written, and never on another tenant's login (INV-12).
var ErrNoOutageTrackerForTenant = errors.New("cmd/core: no signing-outage login is configured for this tenant")

// signingOutagePort is a signoutage.Port over one Tracker for each tenant.
type signingOutagePort struct {
	trackers map[string]*outage.Tracker
}

var _ signoutage.Port = (*signingOutagePort)(nil)

// For returns the tenant's own tracker, or an error. It never falls back to another tenant's tracker or to a default.
func (p *signingOutagePort) For(tenantID string) (*outage.Tracker, error) {
	if p == nil {
		return nil, ErrNoOutageTrackerForTenant
	}
	t, ok := p.trackers[tenantID]
	if !ok || !tenantFileRe.MatchString(tenantID) {
		return nil, ErrNoOutageTrackerForTenant
	}
	return t, nil
}

// Refused counts one refused piece of work of the class for the tenant.
func (p *signingOutagePort) Refused(ctx context.Context, tenantID string, class signoutage.Class) error {
	t, err := p.For(tenantID)
	if err != nil {
		return err
	}
	return t.Refused(ctx, tenantID, class)
}

// Recovered says that signing of the class worked for the tenant.
func (p *signingOutagePort) Recovered(ctx context.Context, tenantID string, class signoutage.Class) error {
	t, err := p.For(tenantID)
	if err != nil {
		return err
	}
	return t.Recovered(ctx, tenantID, class)
}

// Settle writes the summary events of the tenant's ended outages.
func (p *signingOutagePort) Settle(ctx context.Context, tenantID string) (int, error) {
	t, err := p.For(tenantID)
	if err != nil {
		return 0, err
	}
	return t.Settle(ctx, tenantID)
}

// Tenants lists the tenants that have a tracker, sorted.
func (p *signingOutagePort) Tenants() []string {
	if p == nil {
		return nil
	}
	out := make([]string, 0, len(p.trackers))
	for t := range p.trackers {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// buildSigningOutage builds the port from the two settings and the orchestrator's signer (the key of core-workflows, which signs the summary event), and returns a function that closes every pool
// (safe to call more than once). With neither setting it returns no port, a function that does nothing and no error. With one and not the other, with a value that is not a positive whole number of
// milliseconds, with no signer, or with any login that cannot be used safely, it returns an error that names the setting or the tenant and never a login, a password or a value (AGENT-13), with no
// port and no pool left open. Nothing is dialled here.
func buildSigningOutage(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, signer chain.Signer) (*signingOutagePort, func(), error) {
	noop := func() {}
	dir, rawTimeout := env.Getenv(EnvSigningOutageDSNDir), env.Getenv(EnvSigningOutageTimeoutMS)
	if dir == "" && rawTimeout == "" {
		return nil, noop, nil
	}
	if dir == "" {
		return nil, nil, fmt.Errorf("cmd/core: the signing-outage tracker needs %s as well: both settings or none", EnvSigningOutageDSNDir)
	}
	timeout, have, err := millis(env, EnvSigningOutageTimeoutMS)
	if err != nil {
		return nil, nil, err
	}
	if !have {
		return nil, nil, fmt.Errorf("cmd/core: the signing-outage tracker needs %s: its call timeout has no default", EnvSigningOutageTimeoutMS)
	}
	if signer == nil {
		return nil, nil, fmt.Errorf("cmd/core: the signing-outage tracker signs its summary as %s and needs the orchestrator's keys (%s)", orchestratorIdentity, EnvOrchestratorKeyDir)
	}
	pools, closer, err := loginPools(ctx, env, EnvSigningOutageDSNDir)
	if err != nil {
		return nil, nil, err
	}
	trackers := make(map[string]*outage.Tracker, len(pools))
	for tenant, pool := range pools {
		// INV-29, A2401: the file holds this tenant's own orchestrator login. The database refuses any other for these functions (migration 0237); this refuses it before a connection is made.
		if pool.Config().ConnConfig.User != outageLoginGroup+"__"+tenant { // exact, full login derived from the tenant id: never a prefix (SR on noema#2020)
			closer()
			return nil, nil, fmt.Errorf("cmd/core: %s: the login of tenant %s is not that tenant's %s login", EnvSigningOutageDSNDir, tenant, outageLoginGroup)
		}
		trackers[tenant] = &outage.Tracker{
			Pool: pool, Clock: clk, IDs: ids, WrittenBy: orchestratorIdentity, Timeout: timeout,
			// The summary's own appender reports to nobody: a tracker that reported to itself would count its own retries as refused work.
			Rec: &chain.Appender{Clock: clk, IDs: ids, Signers: map[string]chain.Signer{orchestratorIdentity: signer}},
		}
	}
	var once sync.Once
	return &signingOutagePort{trackers: trackers}, func() { once.Do(closer) }, nil
}
