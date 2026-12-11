package main

// The per-tenant pack set of the composed core (TRU-19, N16; REQ-TRU-016; INV-14, INV-16). The seam is built; the database reader of the bindings, the manifest loader per pack_ref and the PACK_LOADED appender are the next slice.

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// packSetBindings reads the tenant's bindings (tenant_pack_set) through the tenant's own Trust login.
type packSetBindings interface {
	Bindings(ctx context.Context, tenantID string) ([]packset.Binding, error)
}

// packSetLoader loads the pack with this pack_ref through its manifest and returns what it verified.
type packSetLoader interface {
	Load(ref string) (packset.Verified, error)
}

// packSetRecorder appends PACK_LOADED for one pack of the tenant. If it fails, the set is not used (the Record comes first).
type packSetRecorder interface {
	PackLoaded(ctx context.Context, tenantID string, l packset.Loaded) error
}

// composePackSet reads the tenant's bindings, loads each bound pack, resolves the set and records PACK_LOADED for each pack, in the order of Set.Loaded.
func composePackSet(ctx context.Context, tenantID string, b packSetBindings, l packSetLoader, r packSetRecorder) (packset.Set, error) {
	bound, err := b.Bindings(ctx, tenantID)
	if err != nil {
		return packset.Set{}, fmt.Errorf("cmd/core: the tenant's pack bindings cannot be read: %w", err)
	}
	verified := make([]packset.Verified, 0, len(bound))
	for _, bd := range bound {
		v, err := l.Load(bd.Ref)
		if err != nil {
			return packset.Set{}, fmt.Errorf("cmd/core: a bound pack cannot be loaded: %w", err)
		}
		verified = append(verified, v)
	}
	set, err := packset.Resolve(bound, verified)
	if err != nil {
		return packset.Set{}, fmt.Errorf("cmd/core: the tenant's pack set does not resolve: %w", err)
	}
	for _, loaded := range set.Loaded() {
		if err := r.PackLoaded(ctx, tenantID, loaded); err != nil {
			return packset.Set{}, fmt.Errorf("cmd/core: PACK_LOADED could not be recorded: %w", err)
		}
	}
	return set, nil
}
