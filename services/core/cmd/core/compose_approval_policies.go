package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_approval_policies.go chooses the evidence policy an approval is judged by (TRU-15; REQ-TRU-009, REQ-TRU-016; INV-16, INV-25): the one of the pack that owns the request's capability in
// the request's tenant. No owner, two owners or an owner with no document is the empty policy, which refuses every approval (A1774). Everything is read once, when the process starts.

// capabilityPolicies is the policy of each capability of one tenant's packs.
type capabilityPolicies map[string]confirm.EvidencePolicy

// add gives every capability the pack declares its policy. A capability another pack of the tenant declared has two owners, so it is left with the empty policy.
func (c capabilityPolicies) add(capabilities []string, pol confirm.EvidencePolicy) {
	for _, id := range capabilities {
		if _, taken := c[id]; taken {
			c[id] = confirm.EvidencePolicy{}
			continue
		}
		c[id] = pol
	}
}

// approvalPolicies reads the policies of the tenants' pack sets, or of the one pack when the process has none (sets is nil). With pack sets the one pack is never consulted.
func approvalPolicies(paths []string, one packload.Pack, sets map[string]packset.Set) (func(tenant, capability string) confirm.EvidencePolicy, error) {
	for _, p := range paths {
		if p == "" {
			return nil, fmt.Errorf("cmd/core: %s names an empty path", EnvApprovalEvidencePath)
		}
	}
	if sets == nil {
		caps, pol, err := packApprovalPolicy(paths, one.Pack, one.Limits)
		if err != nil {
			return nil, err
		}
		all := capabilityPolicies{}
		all.add(caps, pol)
		return func(_, capability string) confirm.EvidencePolicy { return all[capability] }, nil
	}
	byTenant := make(map[string]capabilityPolicies, len(sets))
	for tenant, set := range sets {
		byTenant[tenant] = capabilityPolicies{}
		for _, ref := range set.Refs() {
			raw, _ := set.Member(ref, "pack")
			files := map[string][]byte{}
			for _, name := range set.MemberNames(ref) {
				if path, isLimits := strings.CutPrefix(name, "limits:"); isLimits {
					files[path], _ = set.Member(ref, name)
				}
			}
			caps, pol, err := packApprovalPolicy(paths, raw, files)
			if err != nil {
				return nil, err
			}
			byTenant[tenant].add(caps, pol)
		}
	}
	return func(tenant, capability string) confirm.EvidencePolicy { return byTenant[tenant][capability] }, nil
}

// packApprovalPolicy is what one verified pack says: the capabilities it declares and the policy of the one listed document it pins (files are its bytes by pinned path). A pack that pins none has
// the empty policy; one that pins two, or a document that is not valid or names another pack, stops the process.
func packApprovalPolicy(paths []string, pack []byte, files map[string][]byte) ([]string, confirm.EvidencePolicy, error) {
	var head struct {
		PackID       string `json:"pack_id"`
		Capabilities []struct {
			ID string `json:"capability_id"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(pack, &head); err != nil || head.PackID == "" {
		return nil, confirm.EvidencePolicy{}, errors.New("cmd/core: the pack's id cannot be read to check its approval-evidence policy")
	}
	declared := map[string]bool{"": true} // an empty id is the pack's own error and owns nothing
	var caps []string
	for _, c := range head.Capabilities {
		if !declared[c.ID] {
			declared[c.ID] = true
			caps = append(caps, c.ID)
		}
	}
	document := ""
	for _, p := range paths {
		if _, pinned := files[p]; !pinned {
			continue
		}
		if document != "" {
			return nil, confirm.EvidencePolicy{}, fmt.Errorf("cmd/core: %s names two documents of one pack", EnvApprovalEvidencePath)
		}
		document = p
	}
	pol, err := confirm.LoadEvidencePolicy(files, document, head.PackID, approvalAgeSchemaMaxSeconds)
	if err != nil {
		return nil, confirm.EvidencePolicy{}, fmt.Errorf("cmd/core: the pack's approval-evidence document: %w", err)
	}
	pol.MaxAge = stricterLoginAge(pol.MaxAge, files)
	if pol.Channel == "" {
		pol = confirm.EvidencePolicy{} // the Record keeps the channel of every approval (TRU-15): with none declared no approval can be recorded, so every one is refused
	}
	return caps, pol, nil
}

// approvalAgeSchemaMaxSeconds is the maximum that `packs/schemas/approval_evidence.v1.json` states for max_age_seconds (a test compares it with the schema file). It is the schema's bound, not a limit set here (AGENT-16).
const approvalAgeSchemaMaxSeconds int64 = 86400
