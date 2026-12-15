// Package effectsource builds the connector of a governed capability from its binding data and hands it to the core as the plain ports the core defines (GW1, A1330; A949, A1225; REQ-EXE-010,
// REQ-VER-001; INV-14). It is the one place of the evidence layer that imports the reference adapters, as evidence/caseread and execution/casesource do for the stand-in and the case source;
// cmd/core calls Build and imports no adapter. May import: adapters/native, evidence/effectread, internal/contracts, outcome/effectfinding, outcome/effectverify.
package effectsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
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

// FindEffect is effectfinding.EffectReader: the target's own answer to find_effect for one idempotency key, with the read credential and no other. Only the three answers of the contract are passed on;
// anything else, silence included, is NOT_YET_KNOWN, never an absence (INV-37). It has no write method (INV-38).
func (c *Connector) FindEffect(ctx context.Context, q effectfinding.Query) (effectfinding.Answer, error) {
	raw := c.native.FindEffect(ctx, contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: contracts.CommonV1TenantId(q.TenantID),
		SubjectRef: contracts.CommonV1ResourceRef(q.SubjectRef), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(q.IdempotencyKey)})
	notYet := effectfinding.Answer{Kind: effectverify.NotYetKnown}
	var head struct {
		Result string `json:"result"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return notYet, nil
	}
	switch head.Result {
	case "FOUND":
		var f contracts.ActionConnectorV1FindEffectResponseOption1
		if json.Unmarshal(raw, &f) != nil {
			return notYet, nil
		}
		at, err := time.Parse(time.RFC3339Nano, string(f.Effect.AppliedAt))
		if err != nil {
			return notYet, nil
		}
		return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: f.Effect.Command, EffectRef: f.Effect.EffectRef, AppliedAt: at.UTC()}}, nil
	case "ABSENT_AUTHORITATIVE":
		var a contracts.ActionConnectorV1FindEffectResponseOption2
		if json.Unmarshal(raw, &a) != nil {
			return notYet, nil
		}
		asOf, err := time.Parse(time.RFC3339Nano, string(a.AsOf))
		if err != nil {
			return notYet, nil
		}
		return effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: asOf.UTC()}, nil
	}
	return notYet, nil
}
