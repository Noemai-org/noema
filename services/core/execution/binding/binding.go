package binding

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Comparison says how a revalidation read is judged.
type Comparison string

const (
	// EqualsGrant: the fresh value must equal the value the grant was issued against.
	EqualsGrant Comparison = "EQUALS_GRANT"
	// InSet: the fresh value must be one of the listed values.
	InSet Comparison = "IN_SET"
)

// Read is one declared revalidation read.
type Read struct {
	Fact       string
	Comparison Comparison
}

// Descriptor is what the pack declares for one capability.
type Descriptor struct {
	CapabilityID string
	ConnectorRef string
	Operation    string
	ParamMap     map[string]string // the capability's parameter name to the name the connector receives (adapter_binding.param_map)
	Reads        []Read
}

// Operation is the resolved call: the connector operation and the parameters under the names the connector receives (the param_map targets).
type Operation struct {
	Name   string
	Params map[string]any
}

var (
	// ErrUnmapped: the capability has no descriptor, so it is not dispatched (REQ-EXE-011, failure behaviour).
	ErrUnmapped = errors.New("binding: capability has no descriptor")
	// ErrUnknownParam: a parameter the descriptor's input schema does not allow.
	ErrUnknownParam = errors.New("binding: parameter not in the descriptor's input schema")
	// ErrDuplicateTarget: two of a capability's parameters map to one connector parameter, so one value would be lost and which one is sent could change from run to run.
	ErrDuplicateTarget = errors.New("binding: two parameters map to one connector parameter")
)

// Table is the binding table built from a pack's descriptors.
type Table struct{ byCap map[string]Descriptor }

// New builds a table. A descriptor with no operation, or two descriptors for one capability, is an error: a pack that is not whole binds nothing.
func New(ds []Descriptor) (*Table, error) {
	m := make(map[string]Descriptor, len(ds))
	for _, d := range ds {
		if d.CapabilityID == "" || d.Operation == "" {
			return nil, errors.New("binding: a descriptor needs a capability and an operation")
		}
		if _, dup := m[d.CapabilityID]; dup {
			return nil, fmt.Errorf("binding: duplicate descriptor for %q", d.CapabilityID)
		}
		if err := checkParamMap(d.CapabilityID, d.ParamMap); err != nil {
			return nil, err
		}
		for _, r := range d.Reads {
			switch r.Comparison {
			case EqualsGrant:
			case InSet:
			default:
				return nil, fmt.Errorf("binding: read %q of %q has no known comparison", r.Fact, d.CapabilityID)
			}
		}
		m[d.CapabilityID] = d
	}
	return &Table{byCap: m}, nil
}

// checkParamMap refuses a map that sends two of a capability's parameters to one connector parameter (ErrDuplicateTarget): Resolve would keep one of the two values, and which one would
// depend on the order a map is ranged, so the value the grant's parameters hash covered might not be the one sent.
func checkParamMap(capabilityID string, pm map[string]string) error {
	seen := make(map[string]string, len(pm))
	for _, src := range slices.Sorted(maps.Keys(pm)) {
		target := pm[src]
		if first, dup := seen[target]; dup {
			return fmt.Errorf("%w: %q and %q of %q both map to %q", ErrDuplicateTarget, first, src, capabilityID, target)
		}
		seen[target] = src
	}
	return nil
}

// ValueHashParam is the parameter a descriptor names in its param_map to bind a write to the hash of the value that was approved (A1373 D6). A descriptor that names it makes the write refuse
// without it: the target compares the hash with the value it is asked to apply.
const ValueHashParam = "value_hash"

// ErrValueHash is a write whose descriptor binds a value hash and whose parameters carry none that is one (64 lower-case hexadecimal characters).
var ErrValueHash = errors.New("binding: the write is bound to a value hash and carries none")

var valueHashRe = regexp.MustCompile(`\A[0-9a-f]{64}\z`)

// Resolve maps a capability and its parameters to the operation to call.
func (t *Table) Resolve(capabilityID string, params map[string]any) (Operation, error) {
	d, ok := t.byCap[capabilityID]
	if !ok {
		return Operation{}, ErrUnmapped
	}
	if _, bound := d.ParamMap[ValueHashParam]; bound {
		if h, isText := params[ValueHashParam].(string); !isText || !valueHashRe.MatchString(h) {
			return Operation{}, ErrValueHash
		}
	}
	out := make(map[string]any, len(params))
	for k, v := range params {
		target, ok := d.ParamMap[k]
		if !ok {
			return Operation{}, fmt.Errorf("%w: %q", ErrUnknownParam, k)
		}
		out[target] = v
	}
	return Operation{Name: d.Operation, Params: out}, nil
}

// Reads is the capability's declared revalidation reads, in the pack's order; none for a capability with no descriptor.
func (t *Table) Reads(capabilityID string) []Read {
	return slices.Clone(t.byCap[capabilityID].Reads)
}

// FromDescriptor reads a binding descriptor from a capability-descriptor.v3 (A869): the connector reference and command of its adapter_binding, its parameter names, and its revalidation reads.
func FromDescriptor(d *contracts.CapabilityDescriptorV3) (Descriptor, error) {
	if d == nil || d.AdapterBinding == nil {
		return Descriptor{}, ErrUnmapped
	}
	out := Descriptor{CapabilityID: string(d.CapabilityId), ConnectorRef: d.AdapterBinding.ConnectorRef, Operation: d.AdapterBinding.Command}
	if len(d.AdapterBinding.ParamMap) > 0 {
		out.ParamMap = maps.Clone(d.AdapterBinding.ParamMap)
		if err := checkParamMap(out.CapabilityID, out.ParamMap); err != nil {
			return Descriptor{}, err
		}
	}
	if d.RevalidationReads != nil {
		for _, r := range *d.RevalidationReads {
			switch r.Comparison {
			case contracts.CapabilityDescriptorV3RevalidationReadsItemComparisonEQUALSGRANT:
				out.Reads = append(out.Reads, Read{Fact: r.Name, Comparison: EqualsGrant})
			case contracts.CapabilityDescriptorV3RevalidationReadsItemComparisonINSET:
				out.Reads = append(out.Reads, Read{Fact: r.Name, Comparison: InSet})
			default:
				return Descriptor{}, fmt.Errorf("binding: read %q has no known comparison", r.Name)
			}
		}
	}
	return out, nil
}

// Revalidate judges the fresh values by the descriptor's declared reads against the values the grant bound: for each read the fresh value must be present and one of the bound values, and an
// EQUALS_GRANT read must have been bound to exactly one. It returns the facts that changed; a missing fresh value or a missing bound value is a change, never a pass.
func (t *Table) Revalidate(capabilityID string, bound map[string][]string, fresh map[string]string) (changed []string, err error) {
	d, ok := t.byCap[capabilityID]
	if !ok {
		return nil, ErrUnmapped
	}
	for _, r := range d.Reads {
		f, have := fresh[r.Fact]
		set, hadBound := bound[r.Fact]
		if !have || !hadBound || !slices.Contains(set, f) || (r.Comparison == EqualsGrant && len(set) != 1) {
			changed = append(changed, r.Fact)
		}
	}
	return changed, nil
}
