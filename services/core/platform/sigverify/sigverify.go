// Package sigverify is the version- and algorithm-aware verifier of grants and Record events (SEC-18, P4; REQ-SEC-005, REQ-AUD-006; SoT §47.4).
//
// The rules, each pinned by a test:
//   - The algorithm belongs to the key ID. The registry fixes it once, when the key is registered; a caller supplies a key ID and a signature, never an
//     algorithm, and a key ID of the form <identity>.<alg>.<N> must name the algorithm it is registered under.
//   - The kind (object type and version) fixes the domain-separated message and which algorithms may sign it; an unknown kind verifies nothing.
//   - HMAC material is verified read-only, for replay and audit (PurposeReplay), and never to authorise or dispatch (PurposeAuthorise). The old HMAC
//     path is removed by SEC-20; this package is not wired into the live path and changes no behaviour there.
//   - Retired keys stay in the registry so old material still verifies in replay, and they authorise nothing new. A revoked key is untrusted from
//     its compromise time.
//   - The signed body names its tenant, and the caller's expected tenant must equal it.
//
// It holds public keys and verifying secrets only. It has no signing function and no path to a private key.
package sigverify

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// Algorithm is how a key signs. It is set by the registry, never by a caller.
type Algorithm string

const (
	HMACSHA256 Algorithm = "hmac-sha256"
	Ed25519    Algorithm = "ed25519"
)

// Kind is an object type and its version. It fixes the signed message and the algorithms that may sign it.
type Kind string

const (
	GrantV1               Kind = "noema/decision-grant/v1"
	GrantV2               Kind = "noema/decision-grant/v2"
	ConfirmationRequestV1 Kind = "noema/confirmation-request/v1"
	// ApprovalEvidenceV1 is the approval evidence of a CONFIRMATION_RECEIVED event (TRU-15; record-event.v4 minor 4.14).
	ApprovalEvidenceV1 Kind = "noema/confirmation-approval/v1"
	ReceiptV1          Kind = "noema/receipt/v1"
	RecordEventV1      Kind = "noema/record-event/v1"
	// RecordEventV6 is the Record event of major 6, which has its own label (A1680); every other major is signed under RecordEventV1's.
	RecordEventV6    Kind = "noema/record-event/v6"
	OutcomeVerdictV1 Kind = "noema/outcome-verdict/v1"
)

// The digest forms (SEC-24, A2016): the kinds whose contract allows an object larger than a key service's message limit, signed over a fixed-size message (crypto.DigestSigningMessage and its tag
// counterpart). Each is a kind of its own, Ed25519 only, with the identity rule of the kind it carries. A signature of the full form never verifies as the digest form and the reverse.
const (
	GrantV1Digest               Kind = "noema/decision-grant/v1+sha256"
	GrantV2Digest               Kind = "noema/decision-grant/v2+sha256"
	ConfirmationRequestV1Digest Kind = "noema/confirmation-request/v1+sha256"
	DecisionRecordV2Digest      Kind = "noema/decision-record/v2+sha256"
	DecisionRecordV3Digest      Kind = "noema/decision-record/v3+sha256"
	ReceiptV1Digest             Kind = "noema/receipt/v1+sha256"
	OutcomeVerdictV1Digest      Kind = "noema/outcome-verdict/v1+sha256"
)

// Purpose says why the caller verifies. Only PurposeAuthorise may lead to a grant being accepted or a write dispatched.
type Purpose int

const (
	// PurposeReplay is replay and audit tooling: it reads history and decides nothing.
	PurposeReplay Purpose = iota + 1
	// PurposeAuthorise is the live path: the result may authorise or dispatch.
	PurposeAuthorise
)

// Status is a key's standing.
type Status string

const (
	StatusActive  Status = "ACTIVE"
	StatusRetired Status = "RETIRED"
	StatusRevoked Status = "REVOKED"
)

// Errors returned by this package. Callers compare with errors.Is.
var (
	ErrUnknownKey = errors.New("sigverify: the key ID is not registered")
	ErrAlgorithm  = errors.New("sigverify: the algorithm does not match the key ID or the kind")
	ErrKind       = errors.New("sigverify: the kind is not known")
	ErrPurpose    = errors.New("sigverify: this material may not be used for this purpose")
	ErrSignature  = errors.New("sigverify: the signature does not verify")
	ErrKeyStatus  = errors.New("sigverify: the key's standing does not allow this use")
	ErrTenant     = errors.New("sigverify: the signed body does not name the expected tenant")
	ErrKeyID      = errors.New("sigverify: the key ID is not in a form this registry accepts")
	ErrRegistry   = errors.New("sigverify: the key set is not usable")
)

const (
	hmacMinSecret = 32 // bytes: an HMAC-SHA-256 key shorter than its output is refused, as grants.NewKeys does
	edSigHexLen   = 128
	maxKeyIDLen   = 64
)

var (
	// keyIDRe is <identity>.<alg>.<N> (SoT §47.4). The version has no leading zero.
	keyIDRe = regexp.MustCompile(`^([a-z][a-z-]*)\.(hmac|ed25519)\.([1-9][0-9]{0,5})$`)
	// legacyIDRe is the older free form of key ID (for example in the contract fixtures). It is accepted only for a key marked LegacyID.
	legacyIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	edSigRe    = regexp.MustCompile(`^[0-9a-f]{128}$`)
)

// Key is one verifying key. An HMAC key holds its secret; an Ed25519 key holds its public key only.
type Key struct {
	ID string
	// LegacyID marks an ID from before the <identity>.<alg>.<N> form. The algorithm is then pinned by the registration alone.
	LegacyID  bool
	Algorithm Algorithm
	Secret    []byte
	Public    ed25519.PublicKey
	Status    Status
	// CompromisedSince is when a revoked key became untrusted. Zero on a revoked key means untrusted at every time.
	CompromisedSince time.Time
}

// Registry is the set of verifying keys. It is built once and not changed.
type Registry struct{ keys map[string]Key }

// NewRegistry validates the keys and returns the registry. Any unusable key refuses the whole set (fail closed).
func NewRegistry(keys []Key) (*Registry, error) {
	m := make(map[string]Key, len(keys))
	for _, k := range keys {
		if err := k.check(); err != nil {
			return nil, err
		}
		if _, dup := m[k.ID]; dup {
			return nil, fmt.Errorf("%w: key %s is repeated", ErrRegistry, k.ID)
		}
		m[k.ID] = Key{ID: k.ID, LegacyID: k.LegacyID, Algorithm: k.Algorithm, Status: k.Status, CompromisedSince: k.CompromisedSince,
			Secret: append([]byte(nil), k.Secret...), Public: append(ed25519.PublicKey(nil), k.Public...)}
	}
	if err := refuseDuplicatePublicKeys(m); err != nil {
		return nil, err
	}
	return &Registry{keys: m}, nil
}

func (k Key) check() error {
	if len(k.ID) > maxKeyIDLen {
		return fmt.Errorf("%w: too long", ErrKeyID)
	}
	if m := keyIDRe.FindStringSubmatch(k.ID); m != nil {
		if k.LegacyID {
			return fmt.Errorf("%w: %s is in the current form and is not legacy", ErrKeyID, k.ID)
		}
		if string(k.Algorithm) != algorithmOfToken(m[2]) {
			return fmt.Errorf("%w: %s names %s", ErrAlgorithm, k.ID, m[2])
		}
	} else if !k.LegacyID || !legacyIDRe.MatchString(k.ID) {
		return fmt.Errorf("%w: %q", ErrKeyID, k.ID)
	}
	switch k.Status {
	case StatusActive, StatusRetired, StatusRevoked:
	default:
		return fmt.Errorf("%w: key %s has no standing", ErrRegistry, k.ID)
	}
	switch k.Algorithm {
	case HMACSHA256:
		if len(k.Secret) < hmacMinSecret || len(k.Public) != 0 {
			return fmt.Errorf("%w: key %s: an HMAC key needs a secret of at least %d bytes and no public key", ErrRegistry, k.ID, hmacMinSecret)
		}
	case Ed25519:
		if len(k.Secret) != 0 || !crypto.UsableEd25519PublicKey(k.Public) {
			return fmt.Errorf("%w: key %s: an Ed25519 key needs a usable public key and no secret", ErrRegistry, k.ID)
		}
	default:
		return fmt.Errorf("%w: key %s: unknown algorithm", ErrAlgorithm, k.ID)
	}
	return nil
}

// identityOf is the identity group of a key ID of the current form; an ID of another form has none.
func identityOf(id string) string {
	if m := keyIDRe.FindStringSubmatch(id); m != nil {
		return m[1]
	}
	return ""
}

func algorithmOfToken(tok string) string {
	if tok == "hmac" {
		return string(HMACSHA256)
	}
	return string(Ed25519)
}

// rule is what a kind fixes: the message and the algorithms that may sign it.
type rule struct {
	message func(canon []byte) []byte
	algs    map[Algorithm]bool
	// edIdentity is the one identity whose Ed25519 key may sign this kind ("" for a kind any emitter's key may sign). A key of another identity is ErrIdentity (SEC-20).
	edIdentity string
	// document is true for a kind that VerifyDocument can canonicalise (the sig is a member of the document and is dropped).
	document bool
}

func labelled(label string) func([]byte) []byte {
	return func(canon []byte) []byte { return crypto.SigningMessage(label, canon) }
}

func digestLabelled(label string) func([]byte) []byte {
	return func(canon []byte) []byte { return crypto.DigestSigningMessage(label, canon) }
}

// digestTagged is tagged for the digest form: the tag with the suffix before its line feed, then the SHA-256 of the canonical bytes.
func digestTagged(tag string) func([]byte) []byte {
	return func(canon []byte) []byte {
		sum := sha256.Sum256(canon)
		return append([]byte(strings.TrimSuffix(tag, "\n")+crypto.DigestLabelSuffix+"\n"), sum[:]...)
	}
}

func tagged(tag string) func([]byte) []byte {
	return func(canon []byte) []byte { return append([]byte(tag), canon...) }
}

var both = map[Algorithm]bool{HMACSHA256: true, Ed25519: true}
var edOnly = map[Algorithm]bool{Ed25519: true}

// rules is the table of kinds. The labels and tags are the ones the signers use today (a test pins them to those packages).
var rules = map[Kind]rule{
	GrantV1:               {message: labelled(crypto.GrantLabel), algs: both, document: true, edIdentity: IdentityTrust},
	GrantV2:               {message: labelled(crypto.GrantLabelV2), algs: both, document: true, edIdentity: IdentityTrust},
	ConfirmationRequestV1: {message: labelled(crypto.ConfirmationRequestLabel), algs: both, document: true, edIdentity: IdentityTrust},
	ApprovalEvidenceV1:    {message: labelled(crypto.ConfirmationApprovalLabel), algs: edOnly, edIdentity: IdentityTrust},
	DecisionRecordV2:      {message: labelled(crypto.DecisionRecordLabelV2), algs: both, edIdentity: IdentityTrust},
	DecisionRecordV3:      {message: labelled(crypto.DecisionRecordLabelV3), algs: both, edIdentity: IdentityTrust},
	DecisionRecordV4:      {message: labelled(crypto.DecisionRecordLabelV4), algs: both, edIdentity: IdentityTrust},
	DecisionRecordV5:      {message: labelled(crypto.DecisionRecordLabelV5), algs: both, edIdentity: IdentityTrust},
	ReceiptV1:             {message: tagged("noema/receipt/v1\n"), algs: edOnly, edIdentity: "core-execution"},
	RecordEventV1:         {message: tagged("noema/record-event/v1\n"), algs: edOnly},
	RecordEventV6:         {message: tagged("noema/record-event/v6\n"), algs: edOnly},
	OutcomeVerdictV1:      {message: tagged("noema/outcome-verdict/v1\n"), algs: edOnly, edIdentity: "core-outcome"},

	GrantV1Digest:               {message: digestLabelled(crypto.GrantLabel), algs: edOnly, document: true, edIdentity: IdentityTrust},
	GrantV2Digest:               {message: digestLabelled(crypto.GrantLabelV2), algs: edOnly, document: true, edIdentity: IdentityTrust},
	ConfirmationRequestV1Digest: {message: digestLabelled(crypto.ConfirmationRequestLabel), algs: edOnly, document: true, edIdentity: IdentityTrust},
	DecisionRecordV2Digest:      {message: digestLabelled(crypto.DecisionRecordLabelV2), algs: edOnly, edIdentity: IdentityTrust},
	DecisionRecordV3Digest:      {message: digestLabelled(crypto.DecisionRecordLabelV3), algs: edOnly, edIdentity: IdentityTrust},
	ReceiptV1Digest:             {message: digestTagged("noema/receipt/v1\n"), algs: edOnly, edIdentity: "core-execution"},
	OutcomeVerdictV1Digest:      {message: digestTagged("noema/outcome-verdict/v1\n"), algs: edOnly, edIdentity: "core-outcome"},
}

// SigningMessage returns the exact bytes a signature of kind covers over canon (the RFC 8785 bytes of the signed body).
func SigningMessage(kind Kind, canon []byte) ([]byte, error) {
	r, ok := rules[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrKind, kind)
	}
	return r.message(canon), nil
}

// Signed is one signed object as the verifier is given it.
type Signed struct {
	Kind Kind
	// Tenant is the tenant the caller expects; the signed body must name the same one.
	Tenant string
	KeyID  string
	// Value is the signature, lower-case hex.
	Value string
	// Canon is the RFC 8785 form of the signed body, without any sig member.
	Canon []byte
	// At is when the object was signed, for a revoked key's compromise time. Zero when unknown.
	At time.Time
}

// Verify checks one signed object. The order is fixed so that a refusal never depends on a secret: purpose, kind, key, algorithm and use, standing,
// tenant, then the signature itself.
func (r *Registry) Verify(p Purpose, s Signed) error {
	if r == nil || len(r.keys) == 0 {
		return fmt.Errorf("%w: no registry", ErrRegistry)
	}
	if p != PurposeReplay && p != PurposeAuthorise {
		return fmt.Errorf("%w: no purpose", ErrPurpose)
	}
	rl, ok := rules[s.Kind]
	if !ok {
		return fmt.Errorf("%w: %q", ErrKind, s.Kind)
	}
	k, ok := r.keys[s.KeyID]
	if !ok {
		return ErrUnknownKey
	}
	if !rl.algs[k.Algorithm] {
		return fmt.Errorf("%w: %s may not sign %s", ErrAlgorithm, k.Algorithm, s.Kind)
	}
	if p == PurposeAuthorise && k.Algorithm == HMACSHA256 {
		return fmt.Errorf("%w: HMAC material is verified read-only, for replay and audit (SoT §47.4)", ErrPurpose)
	}
	if k.Algorithm == Ed25519 && rl.edIdentity != "" && identityOf(k.ID) != rl.edIdentity {
		return fmt.Errorf("%w: %s", ErrIdentity, s.Kind)
	}
	if err := k.allows(p, s.At); err != nil {
		return err
	}
	if err := boundTenant(s.Canon, s.Tenant); err != nil {
		return err
	}
	msg := rl.message(s.Canon)
	switch k.Algorithm {
	case HMACSHA256:
		if !crypto.Verify(k.Secret, msg, s.Value) {
			return ErrSignature
		}
	case Ed25519:
		if !edSigRe.MatchString(s.Value) {
			return ErrSignature
		}
		sig, err := hex.DecodeString(s.Value)
		if err != nil || !ed25519.Verify(k.Public, msg, sig) {
			return ErrSignature
		}
	}
	return nil
}

func (k Key) allows(p Purpose, at time.Time) error {
	switch k.Status {
	case StatusActive:
		return nil
	case StatusRetired:
		if p == PurposeAuthorise {
			return fmt.Errorf("%w: key %s is retired", ErrKeyStatus, k.ID)
		}
		return nil
	default: // StatusRevoked
		if p == PurposeAuthorise || k.CompromisedSince.IsZero() || at.IsZero() || !at.Before(k.CompromisedSince) {
			return fmt.Errorf("%w: key %s is revoked", ErrKeyStatus, k.ID)
		}
		return nil
	}
}

// boundTenant checks that the canonical body names the tenant the caller expects.
func boundTenant(canon []byte, want string) error {
	if want == "" {
		return fmt.Errorf("%w: no expected tenant", ErrTenant)
	}
	var body struct {
		Tenant *string `json:"tenant_id"`
	}
	if err := json.Unmarshal(canon, &body); err != nil || body.Tenant == nil || *body.Tenant != want {
		return ErrTenant
	}
	return nil
}

// VerifyDocument verifies a grant or a confirmation request that carries its own sig member: it reads sig.key_id and sig.value, drops sig, and
// canonicalises the rest. Other kinds are verified with Verify, because their signature is stored beside the body.
func (r *Registry) VerifyDocument(p Purpose, kind Kind, tenant string, doc []byte) error {
	rl, ok := rules[kind]
	if !ok || !rl.document {
		return fmt.Errorf("%w: %q is not a self-signed document", ErrKind, kind)
	}
	if err := noRepeatedMembers(doc); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber() // an integer stays an integer: a float never reaches a signature (INV-21)
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("%w: not a JSON object", ErrSignature)
	}
	sig, _ := m["sig"].(map[string]any)
	keyID, _ := sig["key_id"].(string)
	value, _ := sig["value"].(string)
	if keyID == "" || value == "" {
		return fmt.Errorf("%w: no sig.key_id and sig.value", ErrSignature)
	}
	delete(m, "sig")
	canon, err := crypto.CanonicalJSON(m)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSignature, err)
	}
	return r.Verify(p, Signed{Kind: kind, Tenant: tenant, KeyID: keyID, Value: value, Canon: canon})
}

// noRepeatedMembers refuses a document in which any object repeats a member name: a decoder into a map keeps the last, a signer may have kept the first.
func noRepeatedMembers(doc []byte) error {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	if err := walk(dec); err != nil {
		return fmt.Errorf("%w: %v", ErrSignature, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing data", ErrSignature)
	}
	return nil
}

func walk(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch d {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return err
			}
			name, _ := kt.(string)
			if seen[name] {
				return fmt.Errorf("member %q is repeated", name)
			}
			seen[name] = true
			if err := walk(dec); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			if err := walk(dec); err != nil {
				return err
			}
		}
	}
	_, err = dec.Token() // the closing delimiter
	return err
}

// Family is a signed object type that has a digest form (SEC-24, A2130): the five whose contracts can exceed a key service's message limit.
type Family string

// The families.
const (
	FamilyGrant               Family = "decision-grant"
	FamilyConfirmationRequest Family = "confirmation-request"
	FamilyDecisionRecord      Family = "decision-record"
	FamilyReceipt             Family = "execution-receipt"
	FamilyVerdict             Family = "outcome-verdict"
)

// versionKinds maps a family and the major of its schema_version to the kind that verifies it. A new major is signed in the digest form (A2016) and every old major keeps the kind it always had, so
// an old signature verifies as it did. A major that is not listed has no kind, and the document is refused. A Record event is not here: its contract bounds it below the limit.
var versionKinds = map[Family]map[string]Kind{
	FamilyGrant:               {"1": GrantV1, "2": GrantV2, "3": GrantV2Digest},
	FamilyConfirmationRequest: {"1": ConfirmationRequestV1, "2": ConfirmationRequestV1Digest},
	FamilyDecisionRecord:      {"5": DecisionRecordV3Digest},
	FamilyReceipt:             {"1": ReceiptV1, "2": ReceiptV1Digest},
	FamilyVerdict:             {"1": OutcomeVerdictV1, "2": OutcomeVerdictV1Digest},
}

// KindForVersion is the kind that verifies a document of the family whose schema_version is as given. It reads the version strictly (digits, a dot, digits, nothing else) and nothing but the version
// decides: not a request, not a stored note and not the signer. ok is false for a version that is malformed, a major that is not one of the family's, and a family with no digest form.
func KindForVersion(f Family, schemaVersion string) (Kind, bool) {
	major, minor, found := strings.Cut(schemaVersion, ".")
	if !found || !plainNumber(major) || !plainNumber(minor) {
		return "", false
	}
	k, ok := versionKinds[f][major]
	return k, ok
}

// plainNumber is one or more ASCII digits with no leading zero (a lone zero is allowed).
func plainNumber(s string) bool {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// SigningMessageForVersion is the message a document of the family signed in its version's form covers, when that form is a digest form (the family's new major): found is false for every other version,
// whose message is the one its own kind has always had. It is the one place a reader takes the digest form from, next to KindForVersion.
func SigningMessageForVersion(f Family, schemaVersion string, canon []byte) ([]byte, bool) {
	k, ok := KindForVersion(f, schemaVersion)
	if !ok || !strings.HasSuffix(string(k), "+sha256") {
		return nil, false
	}
	m, err := SigningMessage(k, canon)
	return m, err == nil
}
