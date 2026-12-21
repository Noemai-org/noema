// Package proposalgateway is the Mode 2 proposal path of the core (BEN-39 P6; A1490 D1 to D4, D7, D8, D13 to D15; A1499; POC-FR-16): POST /v1/proposals and
// GET /v1/proposals/{proposal_id}. It runs after the edge has verified the agent session (edge/session AgentMiddleware: the token, the role, one
// Authorization header) and after the edge's body bound and identity guard. It checks, in this order and before any evidence is read: the deployment
// enables Mode 2; one signature header; the tenant's VALID key list, the key, its agent and the token's key binding; the proposal signature and its
// freshness; the delegation, its principal and its expiry; the closed body; the delegation's ceiling. Only then does it append PROPOSAL_RECEIVED (Record first), and
// only then does a proposal reach the deterministic builder, the gate, the intent store and Trust. Every refusal an agent sees is one coarse class
// (errors.v5 AgentReasonClass); the internal code stays in the Record and the metrics.
package proposalgateway

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Refusal is a request the gateway does not take further. Class is all the agent is shown; Code is the internal reason, one of the codes errors.v5's
// AgentReasonClassCodes partition, for the metric and the log, never the reply. The class is the contract's partition of the code (classOf), never chosen here.
type Refusal struct {
	Status int
	Class  contracts.ErrorsV5AgentReasonClass
	Code   string
}

func (r *Refusal) Error() string { return "proposalgateway: refused: " + r.Code }

// refuse is the refusal of one code, in the class errors.v5 puts it in. A code the partition does not hold is UNDETERMINED (fail closed).
func refuse(status int, code string) *Refusal {
	class, ok := classOf[string(code)]
	if !ok {
		class = contracts.ErrorsV5AgentReasonClassUNDETERMINED
	}
	return &Refusal{Status: status, Class: class, Code: code}
}

// The refusals before Trust. Every credential fault (the token, the signature, a revoked or unknown key, a revoked, expired or foreign delegation, an
// INVALID list) is the one code SESSION_INVALID: they read the same (A1490 D13 point 5, D15).
var (
	refusedModeOff     = refuse(http.StatusForbidden, "MODE_NOT_ENABLED")
	refusedCredentials = refuse(http.StatusUnauthorized, "SESSION_INVALID")
	refusedRequest     = func(code string) *Refusal { return refuse(http.StatusBadRequest, code) }
	refusedScope       = refuse(http.StatusForbidden, "OUT_OF_SCOPE")
)

// Keys is the tenant's agent key list as it stands at this check (edge/agentkeys Reloader): a VALID list, or an error for an INVALID one.
type Keys interface {
	Current(ctx context.Context, tenant string) (*agentkeys.List, error)
}

// Signatures verifies one proposal signature and its freshness (edge/proposalsig Checker).
type Signatures interface {
	Verify(pub *ecdsa.PublicKey, s proposalsig.Scope, sig []byte) error
}

// Inbound is one agent-route request as the edge hands it on: the verified agent session, the method, the route path, the headers and the exact body.
type Inbound struct {
	Agent  session.AgentPrincipal
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// Verified is what the gateway established for one request, never read from the request: the agent session with all nine facts, the VALID list that
// admitted it, and the hashes the Record keeps.
type Verified struct {
	Session         understanding.AgentSession
	Kid             string
	KeyListDigest   string
	KeyListGen      int64
	SignatureSHA256 string
	Proposal        *contracts.ActionProposalV1 // nil for a status read
	Body            []byte
}

// verifier holds what every agent route checks.
type verifier struct {
	audience string
	keys     Keys
	sigs     Signatures
	now      func() time.Time
}

// verify runs D3 steps 3 to 8 for one request: the token, the signature header, the VALID list, the key, the signature over the exact bytes, the delegation,
// then the body and, for a proposal, the delegation's ceiling (the signature before the delegation since A1683; the reply is the same either way). A status read (proposal false) has no body and no ceiling. With a refusal it returns the
// SecurityKind record-event.v6 gives it (BEN-39 P7b), or "" for one no kind covers; the refusal itself is the same whatever the kind (D13 point 5, D15).
func (v verifier) verify(ctx context.Context, in Inbound, proposal bool) (Verified, *Refusal, string) {
	a := in.Agent
	auth := in.Header.Values("Authorization")
	token, ok := strings.CutPrefix(firstOf(auth), "Bearer ")
	if len(auth) != 1 || !ok || token == "" {
		return Verified{}, refusedCredentials, "" // the middleware's own check, repeated: a request that fails it has no session to audit
	}
	params, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
	if err != nil {
		return Verified{}, refusedCredentials, kindSignatureInvalid
	}
	list, err := v.keys.Current(ctx, a.Tenant)
	if err != nil || list == nil || list.Tenant() != a.Tenant {
		return Verified{}, refusedCredentials, kindCredentialRevoked // no VALID list of the tenant holds the key
	}
	key, ok := list.Key(params.Kid)
	if !ok {
		return Verified{}, refusedCredentials, kindCredentialRevoked
	}
	if key.AgentID != a.AgentID || a.KeyID != params.Kid {
		return Verified{}, refusedCredentials, kindSignatureInvalid // signed under a key that is not the session's ([OPEN] P7b-4)
	}
	scope := proposalsig.Scope{Audience: v.audience, Tenant: a.Tenant, Method: in.Method, Path: in.Path, BodySHA256: crypto.Hash(in.Body),
		TokenSHA256: crypto.Hash([]byte(token)), Kid: params.Kid, Created: params.Created, Expires: params.Expires, Nonce: params.Nonce}
	// The signature is checked before the delegation: both refusals are the same SESSION_INVALID, but a request the agent's key did not sign is recorded as
	// SIGNATURE_INVALID whatever else is wrong with it, so a stolen token alone never records a kind of the signed class against the agent (A1683).
	if err := v.sigs.Verify(key.Public, scope, params.Signature); err != nil {
		return Verified{}, refusedCredentials, kindSignatureInvalid
	}
	d, ok := list.Delegation(a.DelegationRef)
	if !ok || d.Kid != params.Kid || d.PrincipalID != a.ID || !v.now().Before(d.ExpiresAt) {
		return Verified{}, refusedCredentials, kindDelegationInvalid
	}
	// The body is read only once the signature over its exact bytes holds: an unsigned or mis-signed request learns nothing of the contract's rules.
	var p *contracts.ActionProposalV1
	if proposal {
		if p, err = parseProposal(in.Body); err != nil {
			if bodyNamesIdentity(in.Body) { // the body-identity refusal (A1497 item 1); any other body fault has no kind ([OPEN] P7b-2)
				return Verified{}, refusedRequest("SCHEMA_INVALID"), kindPrincipalOverride
			}
			return Verified{}, refusedRequest("SCHEMA_INVALID"), ""
		}
	} else if len(in.Body) != 0 {
		if bodyNamesIdentity(in.Body) { // a status read has no body: one that names an identity is still the body-identity refusal (A1497 item 1, A1683)
			return Verified{}, refusedRequest("INPUT_INVALID"), kindPrincipalOverride
		}
		return Verified{}, refusedRequest("INPUT_INVALID"), ""
	}
	if p != nil && !d.Covers(string(p.CapabilityId)) {
		return Verified{}, refusedScope, kindDelegationInvalid // record-event.v6: a delegation that does not cover the capability
	}
	s := understanding.AgentSession{Session: understanding.Session{TenantID: a.Tenant, PrincipalID: a.ID, PrincipalType: a.PrincipalType, AuthnRef: a.AuthnRef,
		AssertedBy: a.AssertedBy}, AgentID: a.AgentID, DelegationRef: a.DelegationRef, Facts: understanding.AllAgentFacts()}
	return Verified{Session: s, Kid: params.Kid, KeyListDigest: list.Digest(), KeyListGen: list.Generation(), SignatureSHA256: crypto.Hash(params.Signature),
		Proposal: p, Body: in.Body}, nil, ""
}

// bodyNamesIdentity reports whether any JSON document of b, read in order until one does not decode, names an identity as the edge's body guard reads names
// (session.NamesIdentity). Data after a document that names an identity, or an identity in a document after the first, is still the body-identity refusal
// (A1497 item 1 as A1510 narrows it; A1683, SR's finding). It decides no refusal: the body is refused whatever this says.
func bodyNamesIdentity(b []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	for {
		var doc json.RawMessage
		if dec.Decode(&doc) != nil {
			return false
		}
		if session.NamesIdentity(doc) {
			return true
		}
	}
}

func firstOf(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// parseProposal reads the body as a closed action-proposal.v1: one JSON object, no member repeated at any depth (D3 step 4), nothing after it.
func parseProposal(b []byte) (*contracts.ActionProposalV1, error) {
	if !noRepeats(b) {
		return nil, errors.New("a member is repeated")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	var p contracts.ActionProposalV1
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("data after the object")
	}
	if err := checkShape(p); err != nil {
		return nil, err
	}
	return &p, nil
}

// The patterns and bounds of action-proposal.v1 and common.v3, which the generated type does not check (it checks members only).
var (
	requestIDRe  = regexp.MustCompile(`\A[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\z`)
	packIDRe     = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	resourceRe   = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}\z`)
	slotNameRe   = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)
	errShape     = errors.New("the proposal is not the contract's shape")
	maxParamText = 200  // action-proposal.v1 params string maxLength
	maxReasoning = 2000 // action-proposal.v1 stated_reasoning maxLength
)

func checkShape(p contracts.ActionProposalV1) error {
	if !requestIDRe.MatchString(string(p.RequestId)) || !packIDRe.MatchString(string(p.CapabilityId)) || !resourceRe.MatchString(string(p.TargetRef)) || p.Params == nil {
		return errShape
	}
	if p.StatedReasoning != nil {
		if n := utf8.RuneCountInString(*p.StatedReasoning); n < 1 || n > maxReasoning || !utf8.ValidString(*p.StatedReasoning) {
			return errShape
		}
	}
	for name, raw := range p.Params {
		if !slotNameRe.MatchString(name) || !paramValue(raw) {
			return errShape
		}
	}
	return nil
}

// paramValue is the params oneOf: a string of 1 to 200 characters, an integer, or a boolean.
func paramValue(raw contracts.ActionProposalV1ParamsValue) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	t, err := dec.Token()
	if err != nil {
		return false
	}
	switch v := t.(type) {
	case string:
		n := utf8.RuneCountInString(v)
		return n >= 1 && n <= maxParamText
	case bool:
		return true
	case json.Number:
		_, err := strconv.ParseInt(v.String(), 10, 64)
		return err == nil
	}
	return false
}

// noRepeats reports whether b is one JSON value in which no object repeats a member, at any depth.
func noRepeats(b []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return walk(dec)
}

func walk(dec *json.Decoder) bool {
	t, err := dec.Token()
	if err != nil {
		return false
	}
	d, ok := t.(json.Delim)
	if !ok {
		return true
	}
	switch d {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			name, ok := k.(string)
			if err != nil || !ok || seen[name] {
				return false
			}
			seen[name] = true
			if !walk(dec) {
				return false
			}
		}
	case '[':
		for dec.More() {
			if !walk(dec) {
				return false
			}
		}
	default:
		return false
	}
	_, err = dec.Token()
	return err == nil
}
