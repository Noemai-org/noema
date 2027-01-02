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
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Refusal is a request the gateway does not take further. Class is all the agent is shown; Code is the internal reason, one of the codes errors.v5's
// AgentReasonClassCodes partition, for the metric and the log, never the reply. The class is the contract's partition of the code (classOf), never chosen here.
type Refusal struct {
	Status     int
	Class      contracts.ErrorsV5AgentReasonClass
	Code       string
	RetryAfter time.Duration // sent as Retry-After, in whole seconds, when positive
	Message    string        // replaces the class's fixed message when set; always a fixed text, never built from the request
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
	// refusedUnavailable is a check that could not be made (the nonce memory did not answer): TRY_LATER, never an acceptance (release 2).
	refusedUnavailable = refuse(http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE")
	refusedRequest     = func(code string) *Refusal { return refuse(http.StatusBadRequest, code) }
	// refusedScope is a capability outside the delegation. It is answered exactly as a body outside the contract (SCHEMA_INVALID: its status, class and
	// message), so the reply is no oracle of the delegation's ceiling (SR on noema#1588; A1679; A1490 D15, "no probing"). OUT_OF_SCOPE is the code the Record
	// keeps (failure.code).
	refusedScope = refusedRequest("SCHEMA_INVALID")
)

// codeOutOfScope is the internal code of refusedScope: the Record keeps it, the agent is never shown it.
const codeOutOfScope = "OUT_OF_SCOPE"

// Keys is the tenant's agent key list as it stands at this check (edge/agentkeys Reloader): a VALID list, or an error for an INVALID one.
type Keys interface {
	Current(ctx context.Context, tenant string) (*agentkeys.List, error)
}

// Signatures verifies one proposal signature and its freshness (edge/proposalsig Checker).
type Signatures interface {
	Verify(pub *ecdsa.PublicKey, s proposalsig.Scope, sig []byte) error
}

// RequestSignatures verifies one agent request signature under the RFC 9421 profile, with the tenant's own nonce memory (edge/proposalsig Verifier,
// edge/agentnonce; ING-01 release 2; design v4.3 §5.3; A2068, A2214). ErrUnavailable is a check that could not be made, never an acceptance.
type RequestSignatures interface {
	Verify(ctx context.Context, tenant string, r *http.Request, body []byte, key proposalsig.RegisteredKey) (proposalsig.Verified, error)
}

// Inbound is one agent-route request as the edge hands it on: the verified agent session, the method, the route path, the headers and the exact body.
type Inbound struct {
	// Request is the request as received: its method, target and headers are what the RFC 9421 profile signs (release 2). Header is its Header.
	Request *http.Request
	Agent   session.AgentPrincipal
	Method  string
	Path    string
	Header  http.Header
	Body    []byte
	// CorrelationID is the one the edge minted for this request: the correlation a status read's refusal is recorded on.
	CorrelationID string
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
	requests RequestSignatures
	now      func() time.Time
}

// failure is a refusal of verify, with how the Record keeps it (A1679, A1518, A1510 item 2): kind is the SecurityKind of a refusal after the agent session,
// shape a body that fails the contract after its signature verified (the gate's refusal). Neither is set for a request whose Authorization header fails the
// middleware's own check, repeated here: it has no session.
type failure struct {
	r     *Refusal
	kind  string
	code  string // the internal code recorded when it is not r.Code (OUT_OF_SCOPE)
	shape bool
}

// recorded is the internal code the Record keeps for the failure.
func (f *failure) recorded() string {
	if f.code != "" {
		return f.code
	}
	return f.r.Code
}

func refusedAs(r *Refusal, kind string) *failure { return &failure{r: r, kind: kind} }

// verify runs D3 steps 3 to 8 for one request: the token, the signature header, the VALID list, the key, the signature over the exact bytes, the
// delegation, then the body and, for a proposal, the delegation's ceiling. A status read (proposal false) has no body and no ceiling. Verified carries the
// signature's hash as soon as the header is read, so a later refusal can be recorded against it.
func (v verifier) verify(ctx context.Context, in Inbound, proposal bool) (Verified, *failure) {
	a := in.Agent
	auth := in.Header.Values("Authorization")
	token, ok := strings.CutPrefix(firstOf(auth), "Bearer ")
	if len(auth) != 1 || !ok || token == "" {
		return Verified{}, &failure{r: refusedCredentials}
	}
	if longRun(a.AgentID, a.DelegationRef, a.KeyID, a.ID) { // A2052: refused before anything is recorded, so the reference is never stored
		return Verified{}, &failure{r: refusedCredentials}
	}
	kid, sigValue, err := signatureOf(in, proposal)
	if err != nil { // after the session: recorded (A1510 item 2), with no signature to name
		return Verified{}, refusedAs(refusedCredentials, kindSignatureInvalid)
	}
	if longRun(kid) { // A2052, as above: the header's kid is the agent's
		return Verified{}, &failure{r: refusedCredentials}
	}
	out := Verified{Kid: kid, SignatureSHA256: sigHash(sigValue), Body: in.Body}
	list, err := v.keys.Current(ctx, a.Tenant)
	if err != nil || list == nil || list.Tenant() != a.Tenant {
		return out, refusedAs(refusedCredentials, kindCredentialRevoked)
	}
	key, ok := list.Key(kid)
	if !ok {
		return out, refusedAs(refusedCredentials, kindCredentialRevoked)
	}
	if key.AgentID != a.AgentID || a.KeyID != kid {
		return out, refusedAs(refusedCredentials, kindSignatureInvalid)
	}
	// The signature before the delegation (as P7b orders it, A1683): both refusals read the same, but a request the agent's key did not sign is recorded as
	// SIGNATURE_INVALID whatever else is wrong with it.
	if f := v.checkSignature(ctx, in, proposal, token, key); f != nil {
		return out, f
	}
	d, ok := list.Delegation(a.DelegationRef)
	if !ok || d.Kid != kid || d.PrincipalID != a.ID || !v.now().Before(d.ExpiresAt) {
		return out, refusedAs(refusedCredentials, kindDelegationInvalid)
	}
	out.Session = understanding.AgentSession{Session: understanding.Session{TenantID: a.Tenant, PrincipalID: a.ID, PrincipalType: a.PrincipalType, AuthnRef: a.AuthnRef,
		AssertedBy: a.AssertedBy}, AgentID: a.AgentID, DelegationRef: a.DelegationRef, Facts: understanding.AllAgentFacts()}
	out.KeyListDigest, out.KeyListGen = list.Digest(), list.Generation()
	// The body is read only once the signature over its exact bytes holds: an unsigned or mis-signed request learns nothing of the contract's rules.
	if proposal {
		if out.Proposal, err = parseProposal(in.Body); err != nil {
			return out, bodyFault(refusedRequest("SCHEMA_INVALID"), in.Body)
		}
	} else if len(in.Body) != 0 { // a status read has no body: one that names an identity is still the body-identity refusal (A1497 item 1, A1683)
		return out, bodyFault(refusedRequest("INPUT_INVALID"), in.Body)
	}
	if out.Proposal != nil && !d.Covers(string(out.Proposal.CapabilityId)) {
		return out, &failure{r: refusedScope, kind: kindDelegationInvalid, code: codeOutOfScope}
	}
	return out, nil
}

// signatureOf is the keyid and signature value a request was signed under, unverified: a proposal's from the RFC 9421 profile (release 2; the legacy header
// no longer admits one), a status read's from the legacy header until the follow verb, a POST with a body, replaces it (A2064, A2068).
func signatureOf(in Inbound, proposal bool) (string, []byte, error) {
	if proposal {
		// The profile signs the request as received; the method and path the gateway acts on must be that request's own.
		if in.Request == nil || in.Request.URL == nil || in.Request.Method != in.Method || in.Request.URL.EscapedPath() != in.Path {
			return "", nil, proposalsig.ErrInvalid
		}
		return proposalsig.Peek(in.Request.Header)
	}
	p, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
	if err != nil {
		return "", nil, err
	}
	return p.Kid, p.Signature, nil
}

// checkSignature verifies the request's signature with the registered key. A proposal is checked under the profile against the public address and the tenant's
// nonce memory: a memory that cannot answer is DEPENDENCY_UNAVAILABLE (TRY_LATER), never an acceptance, and is not a credential fault.
func (v verifier) checkSignature(ctx context.Context, in Inbound, proposal bool, token string, key agentkeys.Key) *failure {
	if proposal {
		_, err := v.requests.Verify(ctx, in.Agent.Tenant, in.Request, in.Body, proposalsig.RegisteredKey{ID: key.Kid, Public: key.Public})
		switch {
		case errors.Is(err, proposalsig.ErrUnavailable):
			return &failure{r: refusedUnavailable}
		case err != nil:
			return refusedAs(refusedCredentials, kindSignatureInvalid)
		}
		return nil
	}
	p, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
	if err != nil {
		return refusedAs(refusedCredentials, kindSignatureInvalid)
	}
	scope := proposalsig.Scope{Audience: v.audience, Tenant: in.Agent.Tenant, Method: in.Method, Path: in.Path, BodySHA256: crypto.Hash(in.Body),
		TokenSHA256: crypto.Hash([]byte(token)), Kid: p.Kid, Created: p.Created, Expires: p.Expires, Nonce: p.Nonce}
	if err := v.sigs.Verify(key.Public, scope, p.Signature); err != nil {
		return refusedAs(refusedCredentials, kindSignatureInvalid)
	}
	return nil
}

// bodyFault is a body refused after its signature verified: the gate's refusal (SHAPE, A1679), and also the body-identity refusal when the body names an
// identity (PRINCIPAL_OVERRIDE_ATTEMPT, A1497 item 1 as A1510 narrows it, A1683). Any other body fault has no SecurityKind ([OPEN] P7b-2).
func bodyFault(r *Refusal, body []byte) *failure {
	f := &failure{r: r, shape: true}
	if bodyNamesIdentity(body) {
		f.kind = kindPrincipalOverride
	}
	return f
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
	if !requestIDRe.MatchString(string(p.RequestId)) || !packIDRe.MatchString(string(p.CapabilityId)) || !resourceRe.MatchString(string(p.TargetRef)) || p.Params == nil ||
		longRun(string(p.TargetRef)) {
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

// longRun reports whether any of the references holds a run of more than payloadguard.Limit digits, by the Record guard's own definition of a run (A2052): the guard's
// Mask changes a string exactly when it holds such a run. The guard itself is unchanged; its exemption of core-minted ID shapes does not apply here, because these
// references are the agent's, not the core's (A1835). The request ID is not checked here: it is the client's UUID, which the guard exempts by its own rule.
func longRun(refs ...string) bool {
	for _, r := range refs {
		if payloadguard.Mask(r) != r {
			return true
		}
	}
	return false
}

// TenantVerifiers is the RFC 9421 check of every tenant: each tenant's Verifier holds that tenant's own nonce memory (edge/agentnonce over the tenant's
// core-edge login). A tenant with no Verifier is refused.
type TenantVerifiers map[string]*proposalsig.Verifier

// Verify checks r under the tenant's Verifier.
func (t TenantVerifiers) Verify(ctx context.Context, tenant string, r *http.Request, body []byte, key proposalsig.RegisteredKey) (proposalsig.Verified, error) {
	v, ok := t[tenant]
	if !ok || v == nil {
		return proposalsig.Verified{}, proposalsig.ErrInvalid
	}
	return v.Verify(ctx, r, body, key)
}
