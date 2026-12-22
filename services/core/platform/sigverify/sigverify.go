// Package sigverify is the version- and algorithm-aware verifier of grants and Record events (SEC-18, P4).
package sigverify

import (
	"crypto/ed25519"
	"errors"
	"time"
)

type (
	Algorithm string
	Kind      string
	Purpose   int
	Status    string
)

const (
	HMACSHA256 Algorithm = "hmac-sha256"
	Ed25519    Algorithm = "ed25519"

	GrantV1               Kind = "noema/decision-grant/v1"
	GrantV2               Kind = "noema/decision-grant/v2"
	ConfirmationRequestV1 Kind = "noema/confirmation-request/v1"
	ReceiptV1             Kind = "noema/receipt/v1"
	RecordEventV1         Kind = "noema/record-event/v1"
	OutcomeVerdictV1      Kind = "noema/outcome-verdict/v1"

	PurposeReplay Purpose = iota + 1
	PurposeAuthorise

	StatusActive  Status = "ACTIVE"
	StatusRetired Status = "RETIRED"
	StatusRevoked Status = "REVOKED"
)

var (
	ErrUnknownKey = errors.New("sigverify: unimplemented")
	ErrAlgorithm  = errors.New("sigverify: unimplemented algorithm")
	ErrKind       = errors.New("sigverify: unimplemented kind")
	ErrPurpose    = errors.New("sigverify: unimplemented purpose")
	ErrSignature  = errors.New("sigverify: unimplemented signature")
	ErrKeyStatus  = errors.New("sigverify: unimplemented status")
	ErrTenant     = errors.New("sigverify: unimplemented tenant")
	ErrKeyID      = errors.New("sigverify: unimplemented key id")
	ErrRegistry   = errors.New("sigverify: unimplemented registry")
)

type Key struct {
	ID               string
	LegacyID         bool
	Algorithm        Algorithm
	Secret           []byte
	Public           ed25519.PublicKey
	Status           Status
	CompromisedSince time.Time
}

type Signed struct {
	Kind   Kind
	Tenant string
	KeyID  string
	Value  string
	Canon  []byte
	At     time.Time
}

type Registry struct{}

func NewRegistry([]Key) (*Registry, error)                          { return &Registry{}, nil }
func (*Registry) Verify(Purpose, Signed) error                      { return nil }
func (*Registry) VerifyDocument(Purpose, Kind, string, []byte) error { return nil }
func SigningMessage(Kind, []byte) ([]byte, error)                   { return nil, nil }
