package proposalsig

// RED stub (ING-01): the API of the RFC 9421 profile verifier, accepting every request, so the profile tests fail on their assertions and not on a build
// error. The next commit replaces it. It is never a head.

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	ProfileTag = ""
	PassHeader = ""
)

var (
	ErrUnavailable = errors.New("proposalsig: the signature could not be checked")
	ErrNonceUsed   = errors.New("proposalsig: nonce already used")
	errSF          = errors.New("structured field")
)

type NonceMemory interface {
	Claim(ctx context.Context, keyID, nonce string, until time.Time) error
}

type VerifierConfig struct {
	PublicAddress   string
	FreshnessWindow time.Duration
	Skew            time.Duration
	Clock           clock.Clock
	Nonces          NonceMemory
}

type RegisteredKey struct {
	ID     string
	Public *ecdsa.PublicKey
}

type Verified struct {
	KeyID       string
	Created     int64
	Expires     int64
	Nonce       string
	PassPresent bool
}

type Verifier struct{}

func NewVerifier(VerifierConfig) (*Verifier, error) { return &Verifier{}, nil }

func (*Verifier) Verify(context.Context, *http.Request, []byte, RegisteredKey) (Verified, error) {
	return Verified{}, nil
}

type sfItem struct{}
type sfParam struct{}
type sfMember struct {
	inner  bool
	list   []sfItem
	params []sfParam
}

func parseDictionary(string) ([]sfMember, error)             { return nil, nil }
func serializeInnerList([]sfItem, []sfParam) string          { return "" }
func verifyP256SHA256(*ecdsa.PublicKey, []byte, []byte) bool { return false }
