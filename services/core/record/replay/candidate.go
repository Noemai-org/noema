package replay

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/policystore"
)

// candidatePublications is a publication history of one version, in memory. It has no write method: nothing a replay does can publish.
type candidatePublications struct{ pub policystore.Publication }

func (c candidatePublications) Published(context.Context, string, string) ([]policystore.Publication, error) {
	return []policystore.Publication{c.pub}, nil
}

// NewCandidatePolicies builds the policy source of a candidate from the bytes of a pack. The candidate is the only version of its policy, published at time 1
// in memory: nothing is written to the publication store, and no other version applies. adm and facts are the ports the real adapter needs.
func NewCandidatePolicies(pack []byte, adm intakeadapters.Admissions, facts intakeadapters.FactSource) (intake.Policies, error) {
	if adm == nil || facts == nil {
		return nil, ErrConfig
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(pack, &top); err != nil {
		return nil, fmt.Errorf("%w: the pack is not JSON", ErrPack)
	}
	var head struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(top["policy"], &head); err != nil || head.Version == "" {
		return nil, fmt.Errorf("%w: the pack has no policy version", ErrPack)
	}
	hash, err := policy.DocumentHash(top["policy"])
	if err != nil {
		return nil, fmt.Errorf("%w: the policy document has no single reading", ErrPack)
	}
	book, err := intakeadapters.LoadPolicyBook(pack)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPack, err)
	}
	p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{
		Book:         book,
		Publications: candidatePublications{pub: policystore.Publication{Version: head.Version, PublishedAt: 1, DocumentHash: hash}},
		Admissions:   adm,
		Facts:        facts,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfig, err)
	}
	return p, nil
}
