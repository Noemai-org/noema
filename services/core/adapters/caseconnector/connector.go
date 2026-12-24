// Package caseconnector is the Action Connector of a case system (EXE-16; REQ-EXE-011, REQ-CAP-007; INV-14; A1860): the four operations of action-connector.v1 over the ports adapters.Case and
// adapters.CaseRecords. The case system's words (its commands, parameters, statuses and the reads a case write rests on) are here and nowhere in Execution, which reaches this connector through the
// pack's descriptor only.
//
// It only translates: one call per write, no retry, no policy. Silence is never an effect and never an absence (INV-07, INV-37).
//
// A connector is made for one planned write (System.For): the principal comes from the grant (INV-12), and a write is refused when its parameters lead to another subject than the grant's.
//
// May import: the standard library, adapters, platform/clock and internal/contracts.
package caseconnector

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// The commands this connector serves (a descriptor's adapter_binding.command).
const (
	CommandCreate    = "create_case"
	CommandRoute     = "route_case"
	CommandEvidence  = "append_evidence"
	CommandComplaint = "log_complaint"
)

// Param is one parameter as the contract carries it.
type Param = contracts.ActionConnectorV1ApplyRequestParamsValue

// System is one case system. Records is its evidence and complaint half; with none, those two commands have no path. Description is what the composition states about the system (its horizon,
// its deduplication window): this package holds no such number.
type System struct {
	Case        adapters.Case
	Records     adapters.CaseRecords
	Clock       clock.Clock
	Description contracts.ActionConnectorV1DescribeResponse
}

// Unread is the declared revalidation reads this connector does not make, by command. A read of the subject itself belongs to the subject's own system, not to the case system, and the queue of a
// case has no value in the grant to compare with. Neither was read before this connector existed.
func Unread() map[string][]string {
	return map[string][]string{CommandCreate: {"subject_resource.status"}, CommandRoute: {"current_queue"}}
}

// Connector serves one planned write of one principal.
type Connector struct {
	sys       System
	principal string
	command   string
	params    map[string]Param
	timeout   time.Duration
}

// For is the connector of one planned write. Timeout is the capability's own and bounds the write; a read is bounded by its context.
func (s System) For(principalID, command string, params map[string]Param, timeout time.Duration) *Connector {
	return &Connector{sys: s, principal: principalID, command: command, params: params, timeout: timeout}
}

var errNotBuilt = errors.New("caseconnector: not built")

// Describe is not built.
func (c *Connector) Describe(context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	return contracts.ActionConnectorV1DescribeResponse{}, errNotBuilt
}

// ReadState is not built.
func (c *Connector) ReadState(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	return contracts.ActionConnectorV1ReadStateResponse{}, errNotBuilt
}

// FindEffect is not built.
func (c *Connector) FindEffect(context.Context, contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	return []byte(`{"schema_version":"1.0","operation":"find_effect","kind":"response","result":"NOT_YET_KNOWN"}`)
}

// Apply is not built.
func (c *Connector) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	answer, _, _, _ := c.ApplyReport(ctx, req)
	return answer
}

// ApplyReport is not built.
func (c *Connector) ApplyReport(context.Context, contracts.ActionConnectorV1ApplyRequest) (contracts.ActionConnectorV1ApplyResponse, string, string, bool) {
	return []byte(`{"schema_version":"1.0","operation":"apply","kind":"response","result":"REFUSED","code":"NOT_BUILT"}`), string(adapters.ClassDefect), "NOT_BUILT", false
}
