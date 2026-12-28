package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	ownershipport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ownership"
	"github.com/Noemai-org/noema/services/core/platform/namedref"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

// compose_named.go gives the Interpreter what it needs for a resource a person names by its written reference (AMB-01; US-07, EC-A13; REQ-TRU-003; INV-12, INV-14): the pack's formats and Trust's own
// Ownership, so that the name is judged by the read T8 makes and by no other.

// namedOwner is Trust's Ownership for the Interpreters, which are built before it. Until it is set no name can be judged, and a message with one is taken as before.
type namedOwner struct {
	mu  sync.RWMutex
	own intake.Ownership
}

var _ interpreter.Owner = (*namedOwner)(nil)

func (n *namedOwner) set(o intake.Ownership) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.own = o
}

// judgeNamesBy gives the Interpreters the Ownership of the composed Trust.
func (r *packRegistry) judgeNamesBy(o intake.Ownership) {
	if r != nil && r.owner != nil {
		r.owner.set(o)
	}
}

func (n *namedOwner) Owns(ctx context.Context, q interpreter.OwnerQuery) (owned, known bool, err error) {
	n.mu.RLock()
	own := n.own
	n.mu.RUnlock()
	if isNilValue(own) {
		return false, false, nil
	}
	// The question is about a message, before any version of an intent is stored: the id and the version only say that it is one intent's (the adapter asks for them to be there).
	owned, err = own.OwnsTarget(ctx, q.TenantID, q.PrincipalID, intake.AdmittedIntent{TenantID: q.TenantID, PrincipalID: q.PrincipalID, IntentID: "int_unsaved", Version: 1, CorrelationID: q.CorrelationID,
		IntentNode: q.IntentNode, TargetRef: q.Ref})
	switch {
	case errors.Is(err, intake.ErrNotFound):
		return false, true, nil
	case errors.Is(err, ownershipport.ErrInconclusive): // more of theirs than one answer holds: the name settles nothing, whoever's it is
		return false, false, nil
	case err != nil:
		return false, false, err
	}
	return owned, true, nil
}

// withNamed adds the pack's reference formats, its settled flags and the owner read to an Interpreter's configuration. A pack that declares no format changes nothing.
func withNamed(cfg interpreter.Config, pack []byte, owner interpreter.Owner) (interpreter.Config, error) {
	named, err := namedref.Parse(pack)
	if err != nil || len(named) == 0 {
		return cfg, err
	}
	cfg.Named, cfg.Owner, cfg.SettledFlags = named, owner, stateFlagsOf(pack)
	return cfg, nil
}

// stateFlagsOf are the ambiguity flags the pack's Understanding raises when its ranking could not settle the reference (`understanding.state_flags`, A1969).
func stateFlagsOf(raw []byte) []string {
	var pack struct {
		Understanding struct {
			StateFlags map[string]string `json:"state_flags"`
		} `json:"understanding"`
	}
	if json.Unmarshal(raw, &pack) != nil {
		return nil
	}
	flags := make([]string, 0, len(pack.Understanding.StateFlags))
	for _, f := range pack.Understanding.StateFlags {
		flags = append(flags, f)
	}
	return flags
}
