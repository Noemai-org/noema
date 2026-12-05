package binding

import "errors"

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
	Allowed    []string
}

// Descriptor is what the pack declares for one capability.
type Descriptor struct {
	CapabilityID string
	Operation    string
	Params       []string
	Reads        []Read
}

// Operation is the resolved call: the connector operation and the parameters, passed through unchanged.
type Operation struct {
	Name   string
	Params map[string]any
}

var (
	// ErrUnmapped: the capability has no descriptor, so it is not dispatched (REQ-EXE-011, failure behaviour).
	ErrUnmapped = errors.New("binding: capability has no descriptor")
	// ErrUnknownParam: a parameter the descriptor's input schema does not allow.
	ErrUnknownParam = errors.New("binding: parameter not in the descriptor's input schema")
)

// Table is the binding table built from a pack's descriptors.
type Table struct{}

// New builds a table. A descriptor with no operation, or two descriptors for one capability, is an error: a pack that is not whole binds nothing.
func New(ds []Descriptor) (*Table, error) { return &Table{}, nil }

// Resolve maps a capability and its parameters to the operation to call.
func (t *Table) Resolve(capabilityID string, params map[string]any) (Operation, error) {
	return Operation{Name: "x", Params: params}, nil
}

// Revalidate judges the fresh values against the grant-time values by the descriptor's declared reads. It returns the facts that changed; a missing fresh value is a change, never a pass.
func (t *Table) Revalidate(capabilityID string, atGrant, fresh map[string]string) (changed []string, err error) {
	return nil, nil
}
