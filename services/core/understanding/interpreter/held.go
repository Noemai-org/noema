package interpreter

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// heldIDRe is the id part of a reference to a held subject: the characters of a resource reference, no path.
var heldIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// resolveHeld sets, in the compiled document, every slot the pack resolves from what the session's principal holds (A1396; REQ-INT-001, REQ-TRU-003; INV-02, INV-12, INV-19; AGENT-09). The
// model's value for such a slot is never kept: exactly one held subject of the slot's kind resolves it to that subject, and none or several leave it UNRESOLVED with no reference, for Trust
// to ask or hand off (it never guesses). A list that cannot be read, or that names a reference that is not `<kind>:<id>`, is ErrHeld. A node with no such slot is returned as it came.
func (i *Interpreter) resolveHeld(ctx context.Context, in Input, doc []byte) ([]byte, error) {
	if i.c.Pack == nil {
		return doc, nil
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(doc, &top) != nil || top == nil {
		return doc, nil // not an object: the gate refuses it
	}
	var nodeID string
	if json.Unmarshal(top["intent_node"], &nodeID) != nil {
		return doc, nil
	}
	node, ok := i.c.Pack.Node(nodeID)
	if !ok || len(node.Held) == 0 {
		return doc, nil
	}
	var slots map[string]json.RawMessage
	if json.Unmarshal(top["slots"], &slots) != nil || slots == nil {
		slots = map[string]json.RawMessage{}
	}
	names := make([]string, 0, len(node.Held))
	for name := range node.Held {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		kind := node.Held[name]
		refs, err := i.c.Held.Held(ctx, in.Session.TenantID, in.Session.PrincipalID, kind)
		if err != nil {
			return nil, wrap(ErrHeld, err)
		}
		for _, ref := range refs {
			if id, found := strings.CutPrefix(ref, kind+":"); !found || !heldIDRe.MatchString(id) || strings.Contains(id, "..") {
				return nil, wrap(ErrHeld, errHeldRef)
			}
		}
		slot := map[string]string{"type": "Resource", "status": "UNRESOLVED"}
		if len(refs) == 1 {
			slot = map[string]string{"type": "Resource", "status": "RESOLVED", "resolved_ref": refs[0]}
		}
		raw, err := json.Marshal(slot)
		if err != nil {
			return nil, wrap(ErrHeld, err)
		}
		slots[name] = raw
	}
	out, err := json.Marshal(slots)
	if err != nil {
		return nil, wrap(ErrHeld, err)
	}
	top["slots"] = out
	return json.Marshal(top)
}
