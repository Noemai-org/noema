package main

// The per-tenant pack set of the composed core (TRU-19, N16; REQ-TRU-016; INV-14, INV-16). Not built yet: the red tests in compose_packset_test.go fail on this stub.

import (
	"context"
	"errors"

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
	return packset.Set{}, errors.New("cmd/core: the pack set composition is not built")
}
