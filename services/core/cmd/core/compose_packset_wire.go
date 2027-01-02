package main

// compose_packset_wire.go builds the pack set of each tenant that has bindings and appends PACK_LOADED for each pack of each set (TRU-19, A1141; REQ-TRU-016, REQ-AUD-001, REQ-SEC-004;
// INV-12, INV-14, INV-16; EC-E16; AGENT-13, AGENT-16). The bindings are read as the tenant's own Trust login, each pack is loaded from `<NOEMA_PACK_SET_ROOT>/<pack_ref>` through its own manifest,
// and the event is appended as core-trust in the tenant's own transaction before the set is returned: if the append fails, no set is built. A tenant with no binding has no set and nothing stands
// in for it. With no NOEMA_PACK_SET_ROOT nothing is built and nothing is written (the named gap). The sets are built and recorded here; the consumers still take the one pack.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// packSetsIn is what the sets are built from.
type packSetsIn struct {
	Env     Env
	Clock   clock.Clock
	Pools   map[string]*pgxpool.Pool // the Trust login of each tenant
	Tenants []string
	Signers map[string]chain.Signer // the Record signers by emitter identity; PACK_LOADED is written as trustRecordIdentity
	Timeout time.Duration           // the deadline of each tenant's build
	Obs     *obsMetrics             // the process's metrics: PACK_LOADED reports a signing refusal to the outage tracker (SEC-24); nil reports nothing
}

// errPackSetBuild is the fixed text of a build whose inputs are not all there; it names no value.
var errPackSetBuild = errors.New("cmd/core: the tenant pack sets cannot be built")

// buildPackSets returns the set of each tenant that has bindings. No root is no sets and no error. A tenant with no binding is left out. Any other failure (a binding that cannot be read, a pack
// that does not verify, a hash that differs, an event that cannot be appended) returns no sets and the error.
func buildPackSets(ctx context.Context, in packSetsIn) (map[string]packset.Set, error) {
	if in.Env.Getenv == nil || in.Env.Getenv(EnvPackSetRoot) == "" {
		return nil, nil
	}
	loader, err := newDirPackLoader(in.Env)
	if err != nil {
		return nil, err
	}
	if in.Timeout <= 0 || in.Clock == nil || len(in.Pools) == 0 {
		return nil, fmt.Errorf("%w: the deadline, the clock and the Trust logins are required", errPackSetBuild)
	}
	app := in.Obs.appender(&chain.Appender{Clock: in.Clock, IDs: ids.New(in.Clock, nil), Signers: in.Signers})
	rec := packLoadedRecorder{begin: trustBegin(in.Pools), app: app}
	bindings := tenantPackBindings(in.Pools)
	out := map[string]packset.Set{}
	for _, tenant := range in.Tenants {
		if in.Pools[tenant] == nil {
			continue
		}
		tctx, cancel := context.WithTimeout(ctx, in.Timeout)
		set, err := composePackSet(tctx, tenant, bindings, loader, rec)
		cancel()
		switch {
		case errors.Is(err, packset.ErrEmpty):
			continue
		case err != nil:
			return nil, err
		}
		out[tenant] = set
	}
	return out, nil
}

// tenantPackBindings reads each tenant's bindings through that tenant's own Trust login.
type tenantPackBindings map[string]*pgxpool.Pool

func (b tenantPackBindings) Bindings(ctx context.Context, tenantID string) ([]packset.Binding, error) {
	p, ok := b[tenantID]
	if !ok || p == nil {
		return nil, errPackBindingsRead
	}
	return pgPackBindings{db: p}.Bindings(ctx, tenantID)
}

// packLoadedRecorder appends PACK_LOADED in the tenant's own transaction.
type packLoadedRecorder struct {
	begin trustBegin
	app   *chain.Appender
}

var _ packSetRecorder = packLoadedRecorder{}

// PackLoaded appends one PACK_LOADED for the pack and commits. The payload names the ref and the hash of the manifest that was loaded; no path, file name or content.
func (r packLoadedRecorder) PackLoaded(ctx context.Context, tenantID string, l packset.Loaded) error {
	corr, err := r.app.IDs.ID("corr")
	if err != nil {
		return errors.New("cmd/core: PACK_LOADED could not be appended")
	}
	tx, err := r.begin.Begin(ctx, tenantID)
	if err != nil {
		return errors.New("cmd/core: PACK_LOADED could not be appended")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = r.app.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: trustRecordIdentity, Actor: trustRecordIdentity, EventType: "PACK_LOADED",
		ObjectRef: "pack_" + strings.Replace(l.Ref, "@", "_v", 1), Payload: map[string]any{"pack_ref": l.Ref, "manifest_sha256": l.ManifestSHA256}})
	if err != nil {
		return errors.New("cmd/core: PACK_LOADED could not be appended")
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.New("cmd/core: PACK_LOADED could not be appended")
	}
	return nil
}

// wirePackSets builds the tenants' pack sets for the Trust wiring. Without the root it builds none and asks for nothing. With it, the Trust signing settings and the database deadline are
// required, because PACK_LOADED is written as core-trust before a set is used; a missing one stops the composition and is named (never a value).
func wirePackSets(in trustWiringIn, timeout time.Duration, timeoutGiven bool) (map[string]packset.Set, error) {
	if in.Env.Getenv == nil || in.Env.Getenv(EnvPackSetRoot) == "" {
		return nil, nil
	}
	ring, missing, err := decisionSigningRing(in.Env)
	if err != nil {
		return nil, err
	}
	if !timeoutGiven {
		missing = append(missing, EnvTrustDBTimeout)
	}
	if ring == nil || len(missing) > 0 {
		return nil, fmt.Errorf("%w: missing %s", errPackSetBuild, strings.Join(missing, ", "))
	}
	return buildPackSets(context.Background(), packSetsIn{Env: in.Env, Clock: in.Clock, Pools: in.Pools, Tenants: in.Tenants,
		Signers: map[string]chain.Signer{trustRecordIdentity: ring}, Timeout: timeout, Obs: in.Obs})
}
