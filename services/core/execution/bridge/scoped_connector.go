package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// scoped_connector.go lets the generic dispatcher and revalidator carry a write that is not governed: the create of a work item and the writes that follow it (EXE-16; REQ-EXE-003, REQ-EXE-004,
// REQ-EXE-007, REQ-EXE-011; INV-03, INV-07, INV-12, INV-14, INV-17; A1315, A1860). Such a write needs what the messages of action-connector.v1 have no member for: the grant's principal, the planned
// parameters at the fresh read, and the raw status beside the class. They are given as the scope of the connector, so every message stays the contract's own.

// ScopedConnector is a connector for one planned write.
//
// ReadState answers for that write: `version_token` is the version the write is conditional on, or NoVersion, and `state` holds each declared read as FactUnchanged or FactChanged.
//
// ApplyReport is the contract's apply answer with what the transport saw: its class, its raw code (REQ-EXE-007) and whether the target refused the key with another payload (EC-E06). The answer
// decides; the report only names it more closely (see refine).
type ScopedConnector interface {
	StateReader
	ApplyReport(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) (answer contracts.ActionConnectorV1ApplyResponse, class, rawCode string, keyCollision bool)
}

// Scope gives the connector of one planned write: the grant's principal (from the authenticated session, INV-12; never a parameter), the descriptor's command, the parameters under the connector's
// names, and the dispatch timeout (0 for a read, which the context bounds).
type Scope func(principalID, command string, params map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, timeout time.Duration) ScopedConnector

// NoVersion is the version of a write that is conditional on none. The contract requires a version on every message, and a create has none.
const NoVersion = "none"

// The two answers a scoped ReadState gives for a declared read. The connector compares, because the grant binds no fact value and the target's words are the connector's.
const (
	FactUnchanged = "unchanged"
	FactChanged   = "changed"
)

var (
	rawCodeRe     = regexp.MustCompile(`\A[A-Z0-9][A-Z0-9_:]{0,63}\z`)
	notInFactName = regexp.MustCompile(`[^a-z0-9_]`)
)

// FactName is the name a declared read has in `state`: the contract allows lower-case letters, digits and underscores, so every other character is an underscore.
func FactName(read string) string { return notInFactName.ReplaceAllString(read, "_") }

// encodeParams encodes the resolved parameters. Only the value types of a plan are taken (a string, an integer, a boolean, null), and text that is not UTF-8 is refused: the encoder would rewrite
// it, and the value sent would not be the value the grant's hash covers.
func encodeParams(in map[string]any) (map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, bool) {
	out := make(map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, len(in))
	for name, v := range in {
		switch x := v.(type) {
		case nil, bool, int64:
		case string:
			if !utf8.ValidString(x) {
				return nil, false
			}
		default:
			return nil, false
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		out[name] = b
	}
	return out, true
}

// resolveDefect is the raw code of a request the binding table refuses. Nothing was sent.
func resolveDefect(err error) controller.TransportResult {
	switch {
	case errors.Is(err, binding.ErrUnknownParam):
		return defect("UNKNOWN_PARAMETER")
	case errors.Is(err, binding.ErrValueHash):
		return defect("MISSING_VALUE_HASH")
	}
	return defect("NO_ADAPTER_FOR_CAPABILITY")
}

// dispatchScoped is the one write of a planned write that is not governed. It has no effect slot, so its own key is its slot; it names the version the revalidation read for it, or NoVersion.
func (d ConnectorDispatcher) dispatchScoped(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if d.Table == nil || req.TargetRef == "" || req.IdempotencyKey == "" || req.TenantID == "" || req.PrincipalID == "" {
		return defect("NO_ADAPTER_FOR_CAPABILITY")
	}
	op, err := d.Table.Resolve(req.CapabilityID, req.Params)
	if err != nil {
		return resolveDefect(err)
	}
	params, ok := encodeParams(op.Params)
	if !ok {
		return defect("PARAMETER_NOT_ENCODABLE")
	}
	conn := d.Scope(req.PrincipalID, op.Name, params, time.Duration(req.TimeoutMS)*time.Millisecond)
	if conn == nil {
		return defect("NO_ADAPTER_FOR_CAPABILITY")
	}
	slot, expected := req.SlotKey, NoVersion
	if slot == "" {
		slot = req.IdempotencyKey
	}
	for _, v := range req.ExpectedFrom {
		if v.ResourceRef != req.TargetRef || v.VersionToken == "" {
			continue
		}
		if expected != NoVersion {
			return defect("TWO_EXPECTED_VERSIONS") // which one the write is conditional on would be a guess
		}
		expected = v.VersionToken
	}
	answer, class, raw, collision := conn.ApplyReport(ctx, contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: contracts.CommonV1TenantId(req.TenantID),
		SubjectRef: contracts.CommonV1ResourceRef(req.TargetRef), Command: op.Name, IdempotencyKey: contracts.CommonV1IdempotencyKeyId(req.IdempotencyKey), ExpectedVersion: expected, SlotKey: slot, Params: params})
	return refine(fromApply(answer), controller.TransportClass(class), raw, collision)
}

// refine names the contract's answer more closely with the connector's report. A report can never move the answer to another meaning: a class that means something else than the answer drops the
// whole report, so an unknown outcome stays unknown and a refusal never becomes an effect (INV-07, AGENT-21).
func refine(answer controller.TransportResult, class controller.TransportClass, raw string, collision bool) controller.TransportResult {
	if !slices.Contains(sameMeaning(answer), class) {
		return answer
	}
	answer.Class = class
	answer.RawCode = ""
	if rawCodeRe.MatchString(raw) {
		answer.RawCode = raw
	}
	answer.KeyCollision = collision && class == controller.TransportRejected4xx
	return answer
}

// sameMeaning is the classes that say what the answer says.
func sameMeaning(answer controller.TransportResult) []controller.TransportClass {
	switch answer.Class {
	case controller.TransportAck2xx, controller.TransportDuplicate409:
		return []controller.TransportClass{controller.TransportAck2xx, controller.TransportDuplicate409}
	case controller.TransportVersionConflict:
		return []controller.TransportClass{controller.TransportVersionConflict}
	case controller.TransportRejected4xx: // nothing was written
		return []controller.TransportClass{controller.TransportRejected4xx, controller.TransportDuplicateCreate, controller.TransportDefect}
	}
	// Unknown. An acknowledgement with no reference is one of them: it is OUTCOME_UNKNOWN (REQ-EXE-007), and the answer holds no reference here.
	return []controller.TransportClass{controller.TransportTimeout, controller.TransportConnectionReset, controller.TransportServer5xx, controller.TransportNoResponse, controller.TransportAck2xx}
}

// revalidateScoped reads the target fresh for this planned write and judges every read the descriptor declares, in the pack's order. A capability with no descriptor, one that declares no read the
// connector makes, a fact the connector did not answer and a read that failed are errors: the grant is void, never passed.
func (r ConnectorRevalidator) revalidateScoped(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	if r.Table == nil || g.TenantID == "" || g.PrincipalID == "" || g.TargetRef == "" {
		return controller.Revalidation{}, errors.New("bridge: the revalidation has no binding table, or the grant names no tenant, principal or target")
	}
	op, err := r.Table.Resolve(step.CapabilityID, step.Params)
	if err != nil {
		return controller.Revalidation{}, err
	}
	params, ok := encodeParams(op.Params)
	if !ok {
		return controller.Revalidation{}, errors.New("bridge: a parameter of the plan step cannot be encoded")
	}
	conn := r.Scope(g.PrincipalID, op.Name, params, 0)
	if conn == nil {
		return controller.Revalidation{}, errors.New("bridge: there is no connector to revalidate through")
	}
	s, err := conn.ReadState(ctx, contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: contracts.CommonV1TenantId(g.TenantID),
		SubjectRef: contracts.CommonV1ResourceRef(g.TargetRef)})
	if err != nil {
		return controller.Revalidation{}, err
	}
	if s.VersionToken == "" {
		return controller.Revalidation{}, errors.New("bridge: the target gave no version")
	}
	changed, err := judge(r.Table.Reads(step.CapabilityID), r.Unread[op.Name], s.State)
	if err != nil {
		return controller.Revalidation{}, err
	}
	if len(changed) > 0 {
		return controller.Revalidation{ChangedFacts: changed}, nil
	}
	out := controller.Revalidation{Passed: true}
	if s.VersionToken != NoVersion {
		out.ExpectedFrom = []controller.TargetVersion{{ResourceRef: g.TargetRef, Source: step.ConnectorRef, VersionToken: s.VersionToken}}
	}
	return out, nil
}

// judge gives the facts that changed: the declared reads in the declared order, then every other fact the connector says has changed, by name. A pack that does not declare a read, or a read this path
// does not make, never hides a change the connector saw.
func judge(reads []binding.Read, unread []string, state map[string]contracts.ActionConnectorV1ReadStateResponseStateValue) ([]string, error) {
	var changed []string
	judged, seen := 0, map[string]bool{}
	for _, read := range reads {
		if slices.Contains(unread, read.Fact) {
			continue
		}
		if read.Comparison != binding.EqualsGrant { // the connector answers changed or unchanged against the grant and nothing else
			return nil, fmt.Errorf("bridge: the declared read %q has a comparison this path does not make", read.Fact)
		}
		var said string
		if json.Unmarshal(state[FactName(read.Fact)], &said) != nil || (said != FactUnchanged && said != FactChanged) {
			return nil, fmt.Errorf("bridge: the connector did not answer the declared read %q", read.Fact)
		}
		judged++
		seen[FactName(read.Fact)] = true
		if said == FactChanged {
			changed = append(changed, read.Fact)
		}
	}
	if judged == 0 {
		return nil, errors.New("bridge: no declared read was made, so nothing was revalidated")
	}
	for _, name := range slices.Sorted(maps.Keys(state)) {
		var said string
		if !seen[name] && json.Unmarshal(state[name], &said) == nil && said == FactChanged {
			changed = append(changed, name)
		}
	}
	return changed, nil
}
