package handoffconn

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

const (
	contractVersion = "1.0"
	command         = connector.HandoffCommand
	// SubjectPrefix makes a handoff's reference the subject a connector knows it by.
	SubjectPrefix = "noema.handoff:"
	handoffParam  = "handoff_ref"
	slotPrefix    = "handoff:"
)

// params is the closed set of apply parameters: codes and references, never prose (A1873). The connector checks them again.
var params = map[string]*regexp.Regexp{
	handoffParam:    regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`),
	"decision_ref":  regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,40}\z`),
	"reason":        regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`),
	"unresolved":    regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`),
	"evidence_refs": regexp.MustCompile(`\A([A-Za-z0-9_.:*-]{1,64}(,[A-Za-z0-9_.:*-]{1,64})*)?\z`),
	"target_ref":    regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[*]{0,8}[A-Za-z0-9]{1,4}\z`),
}

// Dispatcher sends a handoff to the tenant's own connector (REQ-EXE-006, REQ-EXE-007). One call is at most one apply; it never retries. A request that cannot be sent as it stands is an adapter
// defect and nothing is sent.
type Dispatcher struct {
	Registry *Registry
	// ConnectorRef gives the connector the step names, the one whose qualification was gated. It is a function until controller.DispatchRequest carries the reference itself.
	ConnectorRef func(controller.DispatchRequest) string
}

var _ controller.Dispatcher = Dispatcher{}

// binder is a connector that must prove its credential and its target before it writes. The SDK's engine is one.
type binder interface {
	Bind(ctx context.Context) error
}

func defect(code string) controller.TransportResult {
	return controller.TransportResult{Class: controller.TransportDefect, RawCode: code}
}

// notSent is a definite refusal before anything was sent: the same class a connector's own refusal has.
func notSent(code string) controller.TransportResult {
	return controller.TransportResult{Class: controller.TransportRejected4xx, RawCode: code}
}

// Dispatch implements controller.Dispatcher.
func (d Dispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if d.ConnectorRef == nil || req.IdempotencyKey == "" || req.TimeoutMS <= 0 {
		return defect("REQUEST_INCOMPLETE")
	}
	tenant := contracts.CommonV1TenantId(req.TenantID)
	conn, ok := d.Registry.Connector(tenant, d.ConnectorRef(req))
	if !ok {
		return defect("NO_CONNECTOR_FOR_TENANT")
	}
	sent, handoff, ok := closedParams(req.Params)
	if !ok || (strings.HasPrefix(req.TargetRef, SubjectPrefix) && req.TargetRef != SubjectPrefix+handoff) {
		return defect("PARAMETER_INVALID")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(req.TimeoutMS)*time.Millisecond)
	defer cancel()
	if b, ok := conn.(binder); ok && b.Bind(ctx) != nil {
		return notSent("NOT_BOUND")
	}
	subject := contracts.CommonV1ResourceRef(SubjectPrefix + handoff)
	version, ok := expected(ctx, conn, req, tenant, subject)
	if !ok {
		return notSent("STATE_UNREADABLE")
	}
	slot := req.SlotKey
	if slot == "" { // a handoff is not a governed write and takes no slot, but the contract requires a key: the handoff is its own
		slot = slotPrefix + handoff
	}
	return fromOutcome(connectorsdk.Classify(conn.Apply(ctx, contracts.ActionConnectorV1ApplyRequest{SchemaVersion: contractVersion, Operation: "apply", Kind: "request", TenantId: tenant,
		SubjectRef: subject, Command: command, IdempotencyKey: contracts.CommonV1IdempotencyKeyId(req.IdempotencyKey), ExpectedVersion: version, SlotKey: slot, Params: sent})))
}

// ErrNoVersion is a destination whose state of a handoff could not be read. It names no cause: that may hold a value of the destination's.
var ErrNoVersion = errors.New("handoffconn: the destination's state of the handoff cannot be read")

// Version reads what the tenant's connector holds of a handoff now, so that a send can be conditional on it: whatever happened to it since refuses the send. It writes nothing.
func (d Dispatcher) Version(ctx context.Context, tenantID, connectorID, handoffRef string) (subject, token string, err error) {
	tenant := contracts.CommonV1TenantId(tenantID)
	conn, ok := d.Registry.Connector(tenant, connectorID)
	if !ok || !params[handoffParam].MatchString(handoffRef) {
		return "", "", ErrNoVersion
	}
	if b, ok := conn.(binder); ok && b.Bind(ctx) != nil {
		return "", "", ErrNoVersion
	}
	token, ok = expected(ctx, conn, controller.DispatchRequest{}, tenant, contracts.CommonV1ResourceRef(SubjectPrefix+handoffRef))
	if !ok {
		return "", "", ErrNoVersion
	}
	return SubjectPrefix + handoffRef, token, nil
}

// closedParams takes exactly the named parameters, each a text of its own shape. One more, one fewer or another type refuses the request; nothing is dropped.
func closedParams(in map[string]any) (map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, string, bool) {
	if len(in) != len(params) {
		return nil, "", false
	}
	out := map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{}
	for name, shape := range params {
		v, ok := in[name].(string)
		if !ok || !shape.MatchString(v) {
			return nil, "", false
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, "", false
		}
		out[name] = contracts.ActionConnectorV1ApplyRequestParamsValue(raw)
	}
	handoff, _ := in[handoffParam].(string)
	return out, handoff, true
}

// expected is the version the write is conditional on: the grant's own for this handoff, or the one read now. A handoff that already has a delivery is refused or answered DUPLICATE by the
// connector whatever version is named, so reading it here cannot make a second one.
func expected(ctx context.Context, c connectorsdk.Connector, req controller.DispatchRequest, tenant contracts.CommonV1TenantId, subject contracts.CommonV1ResourceRef) (string, bool) {
	for _, v := range req.ExpectedFrom {
		if v.ResourceRef == string(subject) {
			return v.VersionToken, v.VersionToken != ""
		}
	}
	s, err := c.ReadState(ctx, contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: contractVersion, Operation: "read_state", Kind: "request", TenantId: tenant, SubjectRef: subject})
	return s.VersionToken, err == nil && s.VersionToken != ""
}

// fromOutcome is the transport class of a connector's answer (PERD 27.1). An answer that fits no option of the contract, and an unknown outcome of any other kind, is silence.
func fromOutcome(o connectorsdk.Outcome) controller.TransportResult {
	switch o.Class {
	case connectorsdk.ClassApplied:
		return controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: o.Effect.EffectRef}
	case connectorsdk.ClassDuplicate:
		return controller.TransportResult{Class: controller.TransportDuplicate409, ExternalAck: o.Effect.EffectRef}
	case connectorsdk.ClassVersionConflict:
		return controller.TransportResult{Class: controller.TransportVersionConflict}
	case connectorsdk.ClassRefused:
		return notSent(o.Code)
	}
	switch o.Transport {
	case contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT:
		return controller.TransportResult{Class: controller.TransportTimeout}
	case contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET:
		return controller.TransportResult{Class: controller.TransportConnectionReset}
	case contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR:
		return controller.TransportResult{Class: controller.TransportServer5xx}
	}
	return controller.TransportResult{Class: controller.TransportNoResponse}
}
