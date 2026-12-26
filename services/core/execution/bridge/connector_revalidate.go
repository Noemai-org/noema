package bridge

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// StateReader is the connector's read: the target's own state of one subject, with its version, with the read credential. A connector built from binding data satisfies it.
type StateReader interface {
	ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error)
}

// ConnectorRevalidator is E7 of a governed write (GW1, A1320; REQ-EXE-004; INV-03, INV-17): the target is read fresh, and the revalidation passes only while the version the grant was issued
// against is the version now. A version is the target's own account of "nothing changed under this subject", so a changed version names every read the descriptor declares, in the pack's
// order (A1207 (5)); the first of them is the one the failure names. A read that cannot be made, a grant with no version for its target and a target that gives none are errors: the grant
// is void, never passed.
//
// With Table and Scope it revalidates the writes that are not governed by their declared reads (scoped_connector.go) and Connector is not used. Unread is the declared reads the connector does not
// make, by connector command: data of the connector, so that a read nobody makes is listed and never silently passed.
type ConnectorRevalidator struct {
	Connector StateReader
	Table     *binding.Table
	Scope     Scope
	Unread    map[string][]string
}

var _ controller.Revalidator = ConnectorRevalidator{}

// Revalidate implements controller.Revalidator.
func (r ConnectorRevalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	if r.Scope != nil {
		return r.revalidateScoped(ctx, g, step)
	}
	if r.Connector == nil {
		return controller.Revalidation{}, errors.New("bridge: there is no connector to revalidate through")
	}
	var bound string
	for _, v := range g.TargetVersions {
		if v.ResourceRef == g.TargetRef {
			bound = v.VersionToken
		}
	}
	if bound == "" {
		return controller.Revalidation{}, errors.New("bridge: the grant holds no version of its target")
	}
	s, err := r.Connector.ReadState(ctx, contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: contracts.CommonV1TenantId(g.TenantID),
		SubjectRef: contracts.CommonV1ResourceRef(g.TargetRef)})
	if err != nil {
		return controller.Revalidation{}, err
	}
	if s.VersionToken == "" {
		return controller.Revalidation{}, errors.New("bridge: the target gave no version")
	}
	if s.VersionToken == bound {
		return controller.Revalidation{Passed: true}, nil
	}
	return controller.Revalidation{ChangedFacts: append([]string(nil), step.RevalidationReads...)}, nil
}
