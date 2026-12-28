package interpreter

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/Noemai-org/noema/services/core/platform/namedref"
)

// OwnerQuery asks whether the session's principal owns one resource the person named.
type OwnerQuery struct {
	TenantID, PrincipalID, CorrelationID string
	IntentNode                           string
	Ref                                  string // `<kind>:<id>`
}

// Owner answers from the principal-scoped read of what the principal owns, the one T8 asks (REQ-TRU-003, INV-12). A resource of somebody else and one that does not exist are the same answer: not
// owned. known is false when the read cannot tell (the principal has more than one answer holds): then the name settles nothing. An error is a read that failed.
type Owner interface {
	Owns(ctx context.Context, q OwnerQuery) (owned, known bool, err error)
}

// ErrNamed is a turn that names a resource whose owner could not be read. Nothing is guessed and nothing is saved.
var ErrNamed = errors.New(prefix + "the owner of the named resource could not be read")

// resolveNamed settles the slot a person named by its written reference (AMB-01; US-07, EC-A13; REQ-AMB-001, REQ-TRU-003; INV-02, INV-06, INV-12; AGENT-09), from their own typed words and never from
// the model's. The named resource takes the place of whatever the model found. When the principal owns it, the slot is resolved to it and the pack's flags that say the reference is not settled go
// with it. When they do not, or there is no such resource, the slot names nothing but keeps the reference as its words, and Trust answers. A turn that names none, or more than one, or that was
// spoken (digits can be misheard) is left as it was compiled, except that the words of its slot are never a bare reference: only this code writes those, so Trust can rely on them.
func (i *Interpreter) resolveNamed(ctx context.Context, in Input, doc []byte) ([]byte, error) {
	if len(i.c.Named) == 0 {
		return doc, nil
	}
	var top map[string]json.RawMessage
	var node string
	if json.Unmarshal(doc, &top) != nil || json.Unmarshal(top["intent_node"], &node) != nil {
		return doc, nil // the gate refuses it
	}
	named, ok := i.c.Named[node]
	if !ok {
		return doc, nil
	}
	var slots map[string]json.RawMessage
	if json.Unmarshal(top["slots"], &slots) != nil || slots == nil {
		slots = map[string]json.RawMessage{}
	}
	ref, owned, err := i.nameIn(ctx, in, node, named)
	if err != nil {
		return nil, err
	}
	switch value, has := slots[named.Name]; {
	case ref != "":
		slot := map[string]string{"type": "Resource", "status": "UNRESOLVED", "surface_form": named.ID(ref)}
		if owned {
			slot["status"], slot["resolved_ref"] = "RESOLVED", ref
			if err := settle(top, i.c.SettledFlags); err != nil {
				return nil, wrap(ErrCompile, err)
			}
		}
		if slots[named.Name], err = json.Marshal(slot); err != nil {
			return nil, wrap(ErrNamed, err)
		}
	case has:
		slots[named.Name] = named.Unnamed(value)
	default:
		return doc, nil
	}
	if top["slots"], err = json.Marshal(slots); err != nil {
		return nil, wrap(ErrNamed, err)
	}
	return json.Marshal(top)
}

// nameIn is the one resource of the slot the person typed the reference of, and whether it is theirs. It is empty when the turn names none, when it was spoken, and when the owner cannot be told.
func (i *Interpreter) nameIn(ctx context.Context, in Input, node string, named namedref.Slot) (ref string, owned bool, err error) {
	if in.Spoken {
		return "", false, nil
	}
	var turn struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(in.Request.CanonicalInput, &turn) != nil {
		return "", false, wrap(ErrCompile, errBadSource)
	}
	ref, ok := named.In(turn.Text)
	if !ok {
		return "", false, nil
	}
	owned, known, err := i.c.Owner.Owns(ctx, OwnerQuery{TenantID: in.Session.TenantID, PrincipalID: in.Session.PrincipalID, CorrelationID: in.CorrelationID, IntentNode: node, Ref: ref})
	if err != nil {
		return "", false, wrap(ErrNamed, err)
	}
	if !known {
		return "", false, nil
	}
	return ref, owned, nil
}

// settle takes the flags a settled reference answers out of the document; every other flag stays (A1969). Flags that are not a list stay for the gate to refuse.
func settle(top map[string]json.RawMessage, settled []string) error {
	var flags []string
	if json.Unmarshal(top["ambiguity_flags"], &flags) != nil || flags == nil {
		return nil
	}
	out, err := json.Marshal(slices.DeleteFunc(flags, func(f string) bool { return slices.Contains(settled, f) }))
	if err != nil {
		return err
	}
	top["ambiguity_flags"] = out
	return nil
}
