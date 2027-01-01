package ports_test

// PCK-07 B2 (A1052; REQ-CAP-002, REQ-CAP-007, REQ-NFR-006; INV-14): the core's generic ports are three: SourceReader (reads source records by subject reference and query), ActionConnector (runs one
// operation of a command) and TargetRecordReader (the read half, for revalidation and verification). The ports name no industry, no country and no connector. A connector satisfies them
// and the powers depend on them. These tests pin that the ports are exactly the shapes main's code already uses, so moving the callers onto them changes no behaviour.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
	"github.com/Noemai-org/noema/services/core/ports"
)

// The SourceReader is platform/sourceread's reader, one definition (A1083).
var _ ports.SourceReader = sourceread.Reader(nil)

// A qualified connector, as the SDK builds one, is an ActionConnector and a TargetRecordReader.
var (
	_ ports.ActionConnector    = connectorsdk.Connector(nil)
	_ ports.TargetRecordReader = connectorsdk.Connector(nil)
)

// The bridge's own two ports are the ports', not a second copy: a value of one is a value of the other with no conversion.
var (
	_ bridge.Applier        = ports.ActionConnector(nil)
	_ ports.ActionConnector = bridge.Applier(nil)
	_ bridge.StateReader    = ports.TargetRecordReader(nil)
)

type connector struct{ applied, read, found int }

func (c *connector) Apply(context.Context, contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	c.applied++
	return nil
}

func (c *connector) ReadState(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	c.read++
	return contracts.ActionConnectorV1ReadStateResponse{}, nil
}

func (c *connector) FindEffect(context.Context, contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	c.found++
	return nil
}

func TestAConnectorIsBothPortsAndEachPortCallsOneOperation(t *testing.T) {
	c := &connector{}
	var w ports.ActionConnector = c
	var r ports.TargetRecordReader = c
	w.Apply(context.Background(), contracts.ActionConnectorV1ApplyRequest{})
	if _, err := r.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{}); err != nil {
		t.Fatal(err)
	}
	r.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{})
	if c.applied != 1 || c.read != 1 || c.found != 1 {
		t.Errorf("calls: apply %d, read %d, find %d; want one each", c.applied, c.read, c.found)
	}
}
