package decide

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// ErrEnvelopeIncomplete is returned by EnvelopeHash for an envelope that misses an element that can change the answer, or holds one that is not in its contract's form
// (decision-envelope.v1: a missing element gives a refusal, a hand-over or unknown, never ALLOW). Nothing is hashed, so no decision can be recorded from it.
var ErrEnvelopeIncomplete = errors.New("decide: the decision envelope is incomplete")

const envelopeHashDomain = "noema/decision-envelope/v1"

var (
	// codeVersionForm is decision-envelope.v1's code_version: a full commit SHA.
	codeVersionForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// versionedRefForm is decision-envelope.v1's Versioned.ref: a switch or limit reference.
	versionedRefForm = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z]{2,32}$`)
)

// EnvelopeHash is the hash of the complete, frozen decision envelope (ING-17; A2077, A2078; design v4.3 §10.1; REQ-TRU-025; INV-21): "sha256:" and the SHA-256 of
// LP(domain tag) LP(the envelope's RFC 8785 form), each LP a 4-byte big-endian length then the bytes. Every member of the envelope is in its canonical form, so any one
// element that changes changes the hash. The evidence, switch and limit reads are sets: they are hashed sorted (evidence by its ID, switches and limits by their
// reference), so the order a builder filled them in never changes the hash, and a read named twice is refused. The delegation chain keeps its order: each link carries
// its position. An envelope that misses an element, or holds one that is not in its contract's form, is refused first. The caller's envelope is never changed.
func EnvelopeHash(e contracts.DecisionEnvelopeV1) (string, error) {
	if !envelopeComplete(e) || !envelopeConsistent(e) || !readsWellFormed(e) {
		return "", ErrEnvelopeIncomplete
	}
	e.Evidence = slices.Clone(e.Evidence)
	slices.SortFunc(e.Evidence, func(a, b contracts.DecisionEnvelopeV1EvidenceRead) int {
		return strings.Compare(string(a.EvidenceId), string(b.EvidenceId))
	})
	e.Switches, e.LimitsRead = sortedVersioned(e.Switches), sortedVersioned(e.LimitsRead)
	if !decodesAsTheContract(e) {
		return "", ErrEnvelopeIncomplete
	}
	canon, err := crypto.CanonicalJSON(e)
	if err != nil {
		return "", ErrEnvelopeIncomplete
	}
	h := sha256.New()
	for _, part := range [][]byte{[]byte(envelopeHashDomain), canon} {
		h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(part))))
		h.Write(part)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// envelopeComplete: every element the contract requires and that can change Trust's answer is present. A list (evidence, switches, limits read, value origins, the
// delegation chain) may be empty, because a decision can read none, but never absent: a nil list is a builder that never read it (SR2 on #1859). The proof of intent and
// the attestation pass are optional in the contract.
func envelopeComplete(e contracts.DecisionEnvelopeV1) bool {
	a := e.Authority
	if e.Evidence == nil || e.Switches == nil || e.LimitsRead == nil || e.ValueOrigins == nil || a.DelegationChain == nil {
		return false
	}
	present := []string{
		e.SchemaVersion, string(e.DecisionId), string(e.TenantId),
		string(e.Deployment.DeploymentId), string(e.Deployment.KeyId), string(e.Deployment.KeyStatus),
		a.SchemaVersion, string(a.TenantId), string(a.DeploymentId), string(a.Profile), string(a.ActingPrincipal.Kind), string(a.ActingPrincipal.PrincipalId),
		string(a.PrincipalSource), string(a.AffectedParty.Kind), string(a.AffectedParty.PrincipalId), string(a.InteractionId), string(a.ResourceScope),
		string(a.PermissionId), string(a.SignIn.Issuer), string(a.SignIn.Strength), string(a.SignIn.SignedInAt),
		string(e.ProposalId), string(e.ProposalHash), string(e.Operation.Name), string(e.Operation.ContractVersion), string(e.TargetRef), e.TargetVersion,
		string(e.PolicyVersion), string(e.PackVersion), string(e.Mode), e.ConnectorQualificationRef, string(e.WriteBoundaryLevel),
		string(e.EvaluatedAt), string(e.ClockQuality),
	}
	for _, s := range present {
		if s == "" {
			return false
		}
	}
	return a.PermissionVersion > 0 && e.ConfigurationVersion > 0 && codeVersionForm.MatchString(e.CodeVersion)
}

// envelopeConsistent: the envelope does not disagree with itself. Its authority is the envelope's own tenant's and deployment's (SR2 on #1859, finding 2).
func envelopeConsistent(e contracts.DecisionEnvelopeV1) bool {
	return e.Authority.TenantId == e.TenantId && e.Authority.DeploymentId == e.Deployment.DeploymentId
}

// readsWellFormed: every entry of every list holds each member its contract requires, in its form, and no read is named twice.
func readsWellFormed(e contracts.DecisionEnvelopeV1) bool {
	evidence := map[contracts.CommonV3EvidenceId]bool{}
	for _, r := range e.Evidence {
		if r.EvidenceId == "" || r.SourceRef == "" || r.ReadAt == "" || r.FreshUntil == "" || evidence[r.EvidenceId] {
			return false
		}
		evidence[r.EvidenceId] = true
	}
	for _, list := range [][]contracts.DecisionEnvelopeV1Versioned{e.Switches, e.LimitsRead} {
		refs := map[string]bool{}
		for _, v := range list {
			if !versionedRefForm.MatchString(v.Ref) || v.Version <= 0 || refs[v.Ref] {
				return false
			}
			refs[v.Ref] = true
		}
	}
	for name := range e.ValueOrigins {
		if name == "" {
			return false
		}
	}
	for _, l := range e.Authority.DelegationChain {
		if l.Position < 0 || l.PermissionId == "" || l.PermissionVersion <= 0 || l.GrantedBy.Kind == "" || l.GrantedBy.PrincipalId == "" ||
			l.ToDeployment == "" || l.ExpiresAt == "" {
			return false
		}
	}
	return true
}

// decodesAsTheContract: the envelope's JSON form is accepted by the generated decoder, which refuses a member that is missing, null or not allowed, and every enumerated
// value that is not one of its contract's values (the mode, the clock quality, the key status, the profile, the boundary level, each value origin and the rest).
func decodesAsTheContract(e contracts.DecisionEnvelopeV1) bool {
	raw, err := json.Marshal(e)
	if err != nil {
		return false
	}
	var back contracts.DecisionEnvelopeV1
	return json.Unmarshal(raw, &back) == nil
}

func sortedVersioned(list []contracts.DecisionEnvelopeV1Versioned) []contracts.DecisionEnvelopeV1Versioned {
	out := slices.Clone(list)
	slices.SortFunc(out, func(a, b contracts.DecisionEnvelopeV1Versioned) int { return strings.Compare(a.Ref, b.Ref) })
	return out
}
