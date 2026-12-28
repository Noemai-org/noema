package understanding

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// The proposal rule of the schema gate (BEN-39 P5; REQ-TRU-011; A1490 D2; A1499; A1512). An agent's proposal is built into an intent-object.v5 by the core's deterministic builder
// (understanding/proposal), never by a model, and goes through this gate like every intent: the same closed decode, the same pack, node, slot and outcome checks. What differs is
// the identity rule. There is no model output to overwrite: the principal must equal the verified agent session member for member, the actor is AGENT, and assurance SESSION stands
// only with all nine verification facts. Mode 1's Admit is unchanged and still refuses MODE_2.

// ReasonPrincipal: the intent's principal, agent members or tenant differ from the verified agent session.
const ReasonPrincipal Reason = "PRINCIPAL_MISMATCH"

const proposalSchemaVersion = "5.0"

var (
	sessionAgentRe      = regexp.MustCompile(`^agt_[0-9A-Za-z]{2,32}$`)
	sessionDelegationRe = regexp.MustCompile(`^dlg_[0-9A-Za-z]{2,32}$`)
	proposalRawRefRe    = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)
)

// AgentSession is a verified agent session as the edge established it (BEN-39 P3 and P6): the represented principal, the agent, the one delegation and the facts the edge
// checked before any evidence was read. None of it comes from a body or a model.
type AgentSession struct {
	Session
	AgentID       string
	DelegationRef string
	Facts         []contracts.EnumsV4AgentVerificationFact
}

// AllAgentFacts is the nine facts assurance SESSION requires (A1512), sorted.
func AllAgentFacts() []contracts.EnumsV4AgentVerificationFact {
	return SortedFacts([]contracts.EnumsV4AgentVerificationFact{
		contracts.EnumsV4AgentVerificationFactSIGNATUREVALID, contracts.EnumsV4AgentVerificationFactKEYBOUNDTOTOKEN, contracts.EnumsV4AgentVerificationFactKEYBOUNDTOAGENT,
		contracts.EnumsV4AgentVerificationFactFRESHNESSVALID, contracts.EnumsV4AgentVerificationFactAUDIENCEMATCH, contracts.EnumsV4AgentVerificationFactTENANTMATCH,
		contracts.EnumsV4AgentVerificationFactDELEGATIONPRESENT, contracts.EnumsV4AgentVerificationFactDELEGATIONUNEXPIRED, contracts.EnumsV4AgentVerificationFactDELEGATIONUNREVOKED,
	})
}

// SortedFacts is a sorted copy.
func SortedFacts(f []contracts.EnumsV4AgentVerificationFact) []contracts.EnumsV4AgentVerificationFact {
	out := slices.Clone(f)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Complete reports whether every member has its shape and the facts are exactly the nine: the edge builds no proposal intent for less.
func (a AgentSession) Complete() bool {
	return a.Session.valid() && sessionAgentRe.MatchString(a.AgentID) && sessionDelegationRe.MatchString(a.DelegationRef) && slices.Equal(SortedFacts(a.Facts), AllAgentFacts())
}

// ProposalIntent is a proposal-built intent that passed the gate. Only AdmitProposal makes one.
type ProposalIntent struct {
	obj  contracts.IntentObjectV5
	hash string
	raw  []byte
}

// Object is a copy of the admitted object.
func (p ProposalIntent) Object() contracts.IntentObjectV5 { return p.obj }

// Hash is "sha256:" and the SHA-256 of the canonical form.
func (p ProposalIntent) Hash() string { return p.hash }

// JSON is the canonical form the hash was taken over.
func (p ProposalIntent) JSON() []byte { return append([]byte(nil), p.raw...) }

// AdmitProposal runs the gate on a proposal-built intent. enabled is the deployment's Mode 2 setting (A1499): absent or off, every proposal is MODE_NOT_ENABLED (REQ-TRU-011).
// On any failure the error is a *Rejection and nothing is admitted; nothing is repaired.
func (g *Gate) AdmitProposal(raw []byte, a AgentSession, correlationID string, enabled bool) (ProposalIntent, error) {
	if !enabled {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonModeNotEnabled}}
	}
	if !a.Complete() || !correlationRe.MatchString(correlationID) {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonIdentityNotInOrder}}
	}
	if len(raw) == 0 || len(raw) > g.maxBytes {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonSize}}
	}
	if err := wholeDocument(raw); err != nil {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonNotJSON}}
	}
	var o contracts.IntentObjectV5
	if err := json.Unmarshal(raw, &o); err != nil {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonShape}}
	}
	var r reasonSet
	if o.SchemaVersion != proposalSchemaVersion {
		r.add(ReasonSchemaVersion)
	}
	if o.Version != 1 || o.Supersedes != nil {
		r.add(ReasonVersion) // a proposal is answered once; a changed proposal is a new proposal, never a new version (D6)
	}
	if len(o.AmbiguityFlags) != 0 {
		r.add(ReasonAmbiguityFlag) // the builder maps exactly or refuses; it never flags
	}
	checkProposalIdentity(o, a, &r)
	checkProposalSource(o.Source, &r)
	shared, ok := sharedView(raw)
	if !ok {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonShape}}
	}
	g.check(&shared, correlationID, &r)
	if !r.empty() {
		return ProposalIntent{}, r.rejection()
	}
	canon, err := canonicalAny(raw)
	if err != nil {
		return ProposalIntent{}, &Rejection{Reasons: []Reason{ReasonHashUnavailable}}
	}
	return ProposalIntent{obj: o, hash: hashOf(canon), raw: canon}, nil
}

// checkProposalIdentity holds the principal to the verified session, member for member (INV-12), and the agent members to A1490 D2 and A1512.
func checkProposalIdentity(o contracts.IntentObjectV5, a AgentSession, r *reasonSet) {
	p := o.Principal
	switch {
	case string(o.TenantId) != a.TenantID,
		string(p.PrincipalId) != a.PrincipalID, string(p.AuthnRef) != a.AuthnRef, p.PrincipalType != a.PrincipalType, p.AssertedBy != a.AssertedBy,
		p.ActorKind == nil || *p.ActorKind != contracts.EnumsV4ActorKindAGENT,
		p.DelegationRef == nil || string(*p.DelegationRef) != a.DelegationRef,
		p.AgentId == nil || string(*p.AgentId) != a.AgentID,
		p.Assurance == nil || *p.Assurance != contracts.EnumsV4AssuranceSESSION, // the edge sets SESSION; STEP_UP is TRU-15's only, never a caller's
		p.AgentVerification == nil || !slices.Equal(SortedFacts(p.AgentVerification.Facts), AllAgentFacts()) || len(p.AgentVerification.Facts) != len(AllAgentFacts()):
		r.add(ReasonPrincipal)
	}
}

// checkProposalSource is the MODE_2 source rule of intent-object.v5: channel proposal, no detected locale, no ASR confidence, a raw_ref naming the Record event.
func checkProposalSource(s contracts.IntentObjectV5Source, r *reasonSet) {
	if s.Mode != contracts.EnumsV4ModeMODE2 || s.Channel != contracts.IntentObjectV5SourceChannelProposal || len(s.LocaleDetected) != 0 || s.AsrConfidence != nil ||
		!proposalRawRefRe.MatchString(s.RawRef) {
		r.add(ReasonSource)
	}
}

// sharedView reads the members every intent shares into the Mode 1 shape, so the proposal meets exactly the checks every intent meets (status, ids, time, correlation, pack,
// node, slots, outcomes). The members whose rule differs for a proposal (source, identity, signature) are given the values that pass the shared rule here; their own rule
// above is the one that decides them.
func sharedView(raw []byte) (contracts.IntentObjectV3, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return contracts.IntentObjectV3{}, false
	}
	var sig contracts.CommonV3Sig
	if json.Unmarshal(m["sig"], &sig) != nil {
		return contracts.IntentObjectV3{}, false
	}
	m["schema_version"] = json.RawMessage(`"` + schemaVersion + `"`)
	m["principal"] = json.RawMessage(`{"principal_id":"usr_00","principal_type":"` + unsetMarker + `","authn_ref":"ses_00","asserted_by":"` + unsetMarker + `"}`)
	m["source"] = json.RawMessage(`{"mode":"MODE_1","channel":"text","locale_detected":[],"asr_confidence":null,"raw_ref":"x"}`)
	whole, err := json.Marshal(m)
	if err != nil {
		return contracts.IntentObjectV3{}, false
	}
	var o contracts.IntentObjectV3
	if json.Unmarshal(whole, &o) != nil {
		return contracts.IntentObjectV3{}, false
	}
	return o, true
}

func canonicalAny(raw []byte) ([]byte, error) {
	var generic any
	if err := decodeNumbers(raw, &generic); err != nil {
		return nil, err
	}
	return crypto.CanonicalJSON(generic)
}
