// Package effectsource builds the connector of a governed capability from its binding data and hands it to the core as the plain ports the core defines (GW1, A1330; A949, A1225; REQ-EXE-010,
// REQ-VER-001; INV-14). It is the one place of the evidence layer that imports the reference adapters, as evidence/caseread and execution/casesource do for the stand-in and the case source;
// cmd/core calls Build and imports no adapter. May import: adapters/native, evidence/effectread, internal/contracts.
package effectsource

import (
	"context"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Target is one system of the binding: its address, the files of its two credentials and the client to reach it with. The write credential is optional and is never the read credential.
type Target struct {
	BaseURL        string
	ReadTokenFile  string
	WriteTokenFile string
	HTTP           *http.Client
}

// Connector is the connector built from a binding. It is the effectread.Source of the verdict (find_effect with the read credential) and the holder of the connector for the ports built in
// this package.
type Connector struct {
	native *native.Connector
}

var _ effectread.Source = (*Connector)(nil)

// Build parses the binding (data, never code) and builds its connector. A missing tenant, an empty or malformed binding, an unbound kind and a target that is not completely configured are errors.
func Build(tenant contracts.CommonV1TenantId, binding []byte, targets map[string]Target) (*Connector, error) {
	if tenant == "" || len(binding) == 0 {
		return nil, errors.New("effectsource: there is no tenant or no binding")
	}
	b, err := native.ParseBinding(binding)
	if err != nil {
		return nil, err
	}
	in := make(map[string]native.Target, len(targets))
	for name, t := range targets {
		in[name] = native.Target{BaseURL: t.BaseURL, ReadTokenFile: t.ReadTokenFile, WriteTokenFile: t.WriteTokenFile, HTTP: t.HTTP}
	}
	c, err := native.New(tenant, b, in)
	if err != nil {
		return nil, err
	}
	return &Connector{native: c}, nil
}

// EffectRows is effectread.Source: the target's own answer to find_effect by key, with the read credential.
func (c *Connector) EffectRows(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref, key string) (string, string, []map[string]any, error) {
	return c.native.EffectRows(ctx, tenant, entity, ref, key)
}

// Apply is bridge.Applier: one write through the connector, with the write credential. The connector answers every failure as a contract answer, never an error (REQ-EXE-011).
func (c *Connector) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	return c.native.Apply(ctx, req)
}

// ReadState is bridge.StateReader: the target's own state of one resource with the read credential, which E7 compares with the grant's version.
func (c *Connector) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	return c.native.ReadState(ctx, req)
}
