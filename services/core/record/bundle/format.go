package bundle

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The two document formats and the anchor word.
const (
	Format     = "noema/record-bundle/v1"
	KeysFormat = "noema/record-keys/v1"

	// AnchorsNotChecked is Result.Anchors until the anchor check lands with REC-07 (A830): the verifier says what it did not check.
	AnchorsNotChecked = "NOT_CHECKED"
)

// Kind says what a finding is. The chain kinds are chain.BreakKind's, the same words as the nightly job's.
type Kind = chain.BreakKind

// The kinds a bundle adds to the chain's.
const (
	KindFormat       Kind = "FORMAT"        // the bundle is not a record-bundle/v1 document
	KindKeys         Kind = "KEYS"          // the key set is not a record-keys/v1 document
	KindSignature    Kind = "SIGNATURE"     // an event's signature does not verify against the key set
	KindUntrustedKey Kind = "UNTRUSTED_KEY" // signed under a revoked key at or after compromised_since
	KindHead         Kind = "HEAD_MISMATCH" // the bundle's head is not its newest event
)

// Error is the first finding. It names the kind, the sequence number (0 when it is not about one event) and a fixed description; it never carries a
// signature, a payload or a key (AGENT-13).
type Error struct {
	Kind   Kind
	Seq    int64
	Detail string
}

func (e *Error) Error() string {
	return fmt.Sprintf("record bundle: %s at seq %d: %s", e.Kind, e.Seq, e.Detail)
}

// Head is the chain head the bundle claims: the sequence number and hash of the newest event, or 0 and the genesis hash for no event.
type Head struct {
	Seq  int64  `json:"seq"`
	Hash string `json:"hash"`
}

// Event is one stored Record event as record_event holds it: the hashed body, the projection columns, the payload stored beside it and the signature.
// The signed bytes are not exported: they are the RFC 8785 form of the body, recomputed by the verifier.
type Event struct {
	Seq           int64   `json:"seq"`
	EventID       string  `json:"event_id"`
	PrevHash      string  `json:"prev_hash"`
	Hash          string  `json:"hash"`
	WrittenBy     string  `json:"written_by"`
	Actor         string  `json:"actor"`
	EventType     string  `json:"event_type"`
	ObjectRef     string  `json:"object_ref"`
	PayloadHash   string  `json:"payload_hash"`
	CorrelationID string  `json:"correlation_id"`
	SchemaVersion string  `json:"schema_version"`
	Body          string  `json:"body"`
	Payload       *string `json:"payload"`
	SigKeyID      string  `json:"sig_key_id"`
	SigValue      string  `json:"sig_value"`
}

// Bundle is one tenant's whole chain. It holds no key: the key set is a separate document, published apart from the bundle.
type Bundle struct {
	Format   string  `json:"format"`
	TenantID string  `json:"tenant_id"`
	Head     Head    `json:"head"`
	Events   []Event `json:"events"`
}

// Key is one public key and its state (REC-08, D5): ACTIVE, RETIRED (still verifies what it signed) or REVOKED from CompromisedSince.
type Key struct {
	KeyID            string  `json:"key_id"`
	Identity         string  `json:"identity"`
	PublicKey        string  `json:"public_key"` // 64 lower-case hex characters
	Status           string  `json:"status"`
	CompromisedSince *string `json:"compromised_since,omitempty"` // RFC 3339; present exactly when the status is REVOKED
}

// KeySet is the published public keys the verifier trusts.
type KeySet struct {
	Format string `json:"format"`
	Keys   []Key  `json:"keys"`
}

// Result is what a clean verification says. Anchors says plainly that the anchor check was not made.
type Result struct {
	TenantID string
	Events   int64
	HeadHash string
	Anchors  string
	// AnchorCount is how many stored anchors the anchor check read; 0 unless Anchors is CHECKED.
	AnchorCount int
}
