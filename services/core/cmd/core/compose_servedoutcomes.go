package main

// compose_servedoutcomes.go is the Outcome side over several served packs (GW1, A1397; REQ-VER-001, REQ-OUT-001; INV-04, INV-12, INV-14): the outcome of a capability is the one the pack that
// binds it defines, and a verification is made by the verifier of the pack that defines its outcome, with that pack's own predicate scope. Two packs that bind one capability or define one
// outcome are refused, never merged.

import (
	"context"
	"errors"

	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// servedOutcomes is request.Outcomes over the served packs.
type servedOutcomes struct{ packs []*packOutcomes }

var _ request.Outcomes = (*servedOutcomes)(nil)

var errServedOutcomes = errors.New("cmd/core: two served packs bind one capability or define one outcome")

// newServedOutcomes reads each pack's outcomes. A capability bound by two packs, or an outcome defined by two, is an error and no Outcomes.
func newServedOutcomes(raws [][]byte) (*servedOutcomes, error) {
	out := &servedOutcomes{}
	capabilities, outcomes := map[string]bool{}, map[string]bool{}
	for _, raw := range raws {
		o, err := newPackOutcomes(raw)
		if err != nil {
			return nil, err
		}
		for c := range o.bindings {
			if capabilities[c] {
				return nil, errServedOutcomes
			}
			capabilities[c] = true
		}
		for id := range o.defs {
			if outcomes[id] {
				return nil, errServedOutcomes
			}
			outcomes[id] = true
		}
		out.packs = append(out.packs, o)
	}
	return out, nil
}

// For implements request.Outcomes: the pack that binds the capability gives its outcome; none does, ErrOutcomeBinding.
func (s *servedOutcomes) For(ctx context.Context, tenantID, capabilityID string) (request.Outcome, error) {
	if s == nil || tenantID == "" {
		return request.Outcome{}, ErrOutcomeBinding
	}
	for _, o := range s.packs {
		if _, bound := o.bindings[capabilityID]; bound {
			return o.For(ctx, tenantID, capabilityID)
		}
	}
	return request.Outcome{}, ErrOutcomeBinding
}

// packVerifier is the verifier of one served pack and the outcomes that pack defines.
type packVerifier struct {
	outcomes map[string]bool
	v        verifierport.Verifier
}

// packVerifiers sends a verification to the verifier of the pack that defines the request's outcome, and to no other. An outcome no served pack defines is ErrOutcomeBinding: nothing is read.
type packVerifiers struct{ by []packVerifier }

var _ verifierport.Verifier = packVerifiers{}

// Verify implements verifierport.Verifier.
func (p packVerifiers) Verify(ctx context.Context, r outcomeverifier.Request) (outcomeverifier.Result, error) {
	for _, one := range p.by {
		if one.outcomes[r.Definition.OutcomeID] {
			return one.v.Verify(ctx, r)
		}
	}
	return outcomeverifier.Result{}, ErrOutcomeBinding
}
