// Package ports holds the generic ports of the core (A1052; REQ-CAP-002, REQ-CAP-007, REQ-NFR-006; INV-14): the three interfaces across the connector boundary. It names no industry, no country, no pack and no connector;
// a connector under adapters/<target>/ implements them, and Execution and Evidence depend on this package and never on a connector.
//
//   - SourceReader reads source records by subject reference and query (platform/sourceread, A1083). The sources are the ones the pack declares (A1052).
//   - ActionConnector runs one operation of one command on a target: the write half of action-connector.v1.
//   - TargetRecordReader reads the target's own record of a subject, fresh and with the read credential: the read half, used to revalidate before a write and to verify after it (INV-04, INV-38).
//
// May import: the standard library, internal/contracts and platform/sourceread. Must never: import a connector, a power (trust, execution, outcome, record) or a pack.
package ports

import (
	"context"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// SourceReader is platform/sourceread's Reader, the one definition of the source read (A1083).
type SourceReader = sourceread.Reader

// ActionConnector is the write of a connector: one apply, as action-connector.v1 defines it. It makes exactly one call and never retries (REQ-EXE-006); what the call meant is Execution's and
// Outcome's to say (INV-04, AGENT-21).
type ActionConnector interface {
	Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse
}

// TargetRecordReader is the read of a connector. ReadState is the target's own state of one subject with its version token, for E7 (REQ-EXE-004). FindEffect looks for the effect of a
// key on the target, for verification (REQ-VER-001). Neither writes.
type TargetRecordReader interface {
	ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error)
	FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse
}
