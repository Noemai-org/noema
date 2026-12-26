package decide

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"regexp"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// ErrEnvelopeIncomplete is returned by EnvelopeHash for an envelope that misses an element that can change the answer (decision-envelope.v1: a missing element gives a
// refusal, a hand-over or unknown, never ALLOW). Nothing is hashed, so no decision can be recorded from it.
var ErrEnvelopeIncomplete = errors.New("decide: the decision envelope is incomplete")

const envelopeHashDomain = "noema/decision-envelope/v1"

// codeVersionForm is decision-envelope.v1's code_version: a full commit SHA.
var codeVersionForm = regexp.MustCompile(`^[0-9a-f]{40}$`)

// EnvelopeHash is the hash of the complete, frozen decision envelope (ING-17; A2077, A2078; design v4.3 §10.1; REQ-TRU-025; INV-21): "sha256:" and the SHA-256 of
// LP(domain tag) LP(the envelope's RFC 8785 form), each LP a 4-byte big-endian length then the bytes. Every member of the envelope is in its canonical form, so any one
// element that changes changes the hash. An envelope that misses an element is refused first.
func EnvelopeHash(e contracts.DecisionEnvelopeV1) (string, error) {
	if !envelopeComplete(e) {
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

// envelopeComplete: every element the contract requires and that can change Trust's answer is present. The lists (evidence, switches, limits read, value origins, the
// delegation chain) may be empty, because a decision can read none; the proof of intent and the attestation pass are optional in the contract.
func envelopeComplete(e contracts.DecisionEnvelopeV1) bool {
	a := e.Authority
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
