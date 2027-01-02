package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
)

const errPrefix = "managed: "

// The answers of the service are small: a signature is 64 bytes. A larger answer is a failure.
const maxAnswerBytes = 8 << 10

var (
	regionRe = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
	keyIDRe  = regexp.MustCompile(`^[a-z][a-z-]*\.ed25519\.[1-9][0-9]{0,5}$`)
	refRe    = regexp.MustCompile(`^[\x21-\x7e]+$`)
)

// ErrPublicKeyMismatch is returned by Pin when the service's public key for the key reference is not the one the core pinned: the reference was re-pointed, or the wrong key was configured. The core does not start.
var ErrPublicKeyMismatch = errors.New(errPrefix + "the service's public key is not the one pinned for this key ID")

// Credentials are what a request is signed with. A static key has no Expires and no SessionToken.
type Credentials struct {
	AccessKeyID, SecretAccessKey, SessionToken string
	// Expires is when a short-lived credential ends. The zero time means a long-lived key.
	Expires time.Time
	// Issued is when the credential was issued, when the source knows it (the mounted file does, A2132). The zero time means unknown.
	Issued time.Time
}

// CredentialSource gives the credentials of one power's principal (a separate principal per power, design note §2.4). It is asked for each signature, so a rotated credential is used at once.
type CredentialSource interface {
	Credentials(ctx context.Context) (Credentials, error)
}

// Config is everything a Signer needs. No member has a default.
type Config struct {
	// KeyID is the Noema key ID, <identity>.ed25519.<N>.
	KeyID string
	// ProviderKey is the service's reference to the one key of this key version. It is a placeholder in every document and test and a configuration value in a deployment, never in the repository.
	ProviderKey string
	// Public is the public key pinned for KeyID: the one the public-key directory holds.
	Public   ed25519.PublicKey
	Region   string
	Settings Settings
	Creds    CredentialSource
	// RealTenant is true for a real tenant: short-lived credentials only, and no bench settings.
	RealTenant bool
	Clock      clock.Clock
	// HTTP is the client; nil means a default one. Its redirect policy is replaced: a redirect is never followed.
	HTTP     *http.Client
	Observer signer.Observer
	// Sleep pauses between attempts; nil waits on a timer. A test passes a function that returns at once.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Signer signs through a managed key service. It is safe for concurrent use.
type Signer struct {
	cfg Config
	tr  *Transport
}

var _ signer.Signer = (*Signer)(nil)

// New builds a Signer for https://kms.<region>.amazonaws.com. It refuses a Config with a missing or unusable member.
func New(c Config) (*Signer, error) {
	if !regionRe.MatchString(c.Region) {
		return nil, errors.New(errPrefix + "the region is not a region name")
	}
	return newAt(c, "https://kms."+c.Region+".amazonaws.com")
}

// newAt is New for a given endpoint.
func newAt(c Config, endpoint string) (*Signer, error) {
	switch {
	case !keyIDRe.MatchString(c.KeyID):
		return nil, errors.New(errPrefix + "the key ID is not <identity>.ed25519.<N>")
	case len(c.ProviderKey) > 2048 || !refRe.MatchString(c.ProviderKey):
		return nil, errors.New(errPrefix + "the provider key reference is not set")
	case strings.HasPrefix(c.ProviderKey, "alias/") || strings.Contains(c.ProviderKey, ":alias/"):
		return nil, errors.New(errPrefix + "the provider key reference is an alias, which can be re-pointed: a key version is one key")
	case len(c.Public) != ed25519.PublicKeySize:
		return nil, errors.New(errPrefix + "the pinned public key is not set")
	case !regionRe.MatchString(c.Region):
		return nil, errors.New(errPrefix + "the region is not a region name")
	case c.Creds == nil:
		return nil, errors.New(errPrefix + "there is no credential source")
	case c.Clock == nil:
		return nil, errors.New(errPrefix + "the signer needs a clock")
	case c.RealTenant && c.Settings.Label == "SYNTHETIC":
		return nil, errors.New(errPrefix + "a real tenant does not run on settings labelled SYNTHETIC")
	}
	if err := c.Settings.check(); err != nil {
		return nil, err
	}
	tr, err := NewTransport(TransportConfig{Region: c.Region, Endpoint: endpoint, Settings: c.Settings, Creds: c.Creds, RealTenant: c.RealTenant, Clock: c.Clock, HTTP: c.HTTP})
	if err != nil {
		return nil, err
	}
	c.Public = append(ed25519.PublicKey(nil), c.Public...)
	return &Signer{cfg: c, tr: tr}, nil
}

// KeyID is the Noema key ID this Signer signs under.
func (s *Signer) KeyID() string { return s.cfg.KeyID }

// Algorithm is "ed25519".
func (s *Signer) Algorithm() string { return "ed25519" }

// failed is the end of a Sign or Pin that gave nothing: it tells the observer once and returns the typed error.
func (s *Signer) failed(kind signer.Failure, cause error) error {
	if s.cfg.Observer != nil {
		s.cfg.Observer.Failed(s.cfg.KeyID, kind)
	}
	return &signer.Error{Kind: kind, Cause: cause}
}

// Sign returns the signature of msg as 128 lower-case hex characters, or a *signer.Error and no signature. The message is sent as given, in pure Ed25519.
func (s *Signer) Sign(ctx context.Context, msg []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", s.failed(signer.FailureCancelled, err)
	}
	if len(msg) > s.cfg.Settings.MaxMessageBytes {
		return "", s.failed(signer.FailureOversize, nil)
	}
	body, err := json.Marshal(map[string]string{"KeyId": s.cfg.ProviderKey, "Message": base64.StdEncoding.EncodeToString(msg), "MessageType": "RAW", "SigningAlgorithm": "ED25519_SHA_512"})
	if err != nil {
		return "", s.failed(signer.FailureUnavailable, err)
	}
	for attempt := 1; attempt <= s.cfg.Settings.Attempts; attempt++ {
		o := s.tr.Do(ctx, "TrentService.Sign", body)
		if o.Kind == "" {
			sig, err := s.signature(msg, o.Data)
			if err != nil {
				return "", s.failed(signer.FailureBadSignature, err)
			}
			if s.cfg.Observer != nil {
				s.cfg.Observer.Signed(s.cfg.KeyID)
			}
			return sig, nil
		}
		if !o.Retry || attempt == s.cfg.Settings.Attempts {
			return "", s.failed(o.Kind, nil)
		}
		if err := s.sleep(ctx); err != nil {
			return "", s.failed(signer.FailureCancelled, err)
		}
	}
	return "", s.failed(signer.FailureUnavailable, nil)
}

func (s *Signer) sleep(ctx context.Context) error {
	if s.cfg.Sleep != nil {
		return s.cfg.Sleep(ctx, s.cfg.Settings.Backoff)
	}
	t := time.NewTimer(s.cfg.Settings.Backoff)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// signature reads the answer to a Sign request and verifies it under the pinned public key before returning it.
func (s *Signer) signature(msg, data []byte) (string, error) {
	var a struct {
		Signature        string
		SigningAlgorithm string
	}
	if err := json.Unmarshal(data, &a); err != nil || a.SigningAlgorithm != "ED25519_SHA_512" {
		return "", errors.New(errPrefix + "the answer is not an Ed25519 signature")
	}
	raw, err := base64.StdEncoding.DecodeString(a.Signature)
	if err != nil || len(raw) != ed25519.SignatureSize {
		return "", errors.New(errPrefix + "the signature is not 64 bytes")
	}
	if !ed25519.Verify(s.cfg.Public, msg, raw) {
		return "", errors.New(errPrefix + "the signature does not verify under the pinned public key")
	}
	return hex.EncodeToString(raw), nil
}

// Pin reads the public key of the provider key and checks it is the pinned one. It is the start-up check of a key reference (design note §2.2).
func (s *Signer) Pin(ctx context.Context) error {
	body, err := json.Marshal(map[string]string{"KeyId": s.cfg.ProviderKey})
	if err != nil {
		return err
	}
	o := s.tr.Do(ctx, "TrentService.GetPublicKey", body)
	if o.Kind != "" {
		return s.failed(o.Kind, nil)
	}
	var a struct{ PublicKey string }
	if err := json.Unmarshal(o.Data, &a); err != nil {
		return s.failed(signer.FailureBadSignature, err)
	}
	der, err := base64.StdEncoding.DecodeString(a.PublicKey)
	if err != nil {
		return s.failed(signer.FailureBadSignature, err)
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	got, ok := pub.(ed25519.PublicKey)
	if err != nil || !ok {
		return s.failed(signer.FailureBadSignature, err)
	}
	if !bytes.Equal(got, s.cfg.Public) {
		return ErrPublicKeyMismatch
	}
	return nil
}

// NewAt is New with an endpoint, which is a setting (A2146): it must be https and carry nothing but a host and a port. Only platform/signer/awskms names one in production code, from its validated settings.
func NewAt(c Config, endpoint string) (*Signer, error) { return newAt(c, endpoint) }

// NewForTest is New with an endpoint, for the tests of other packages that run a Signer against the in-process double (platform/signer/keyservicetest). Production code never calls it: a test in this
// package fails if any non-test file outside this package and keyservicetest names it, so no credential can be pointed at another host.
func NewForTest(c Config, endpoint string) (*Signer, error) { return newAt(c, endpoint) }

// Backend says where this Signer's keys live: in a managed key service. trust/keycustody reads it to decide whether GOVERNED may stand on a real tenant (A1894).
func (s *Signer) Backend() string { return "managed" }

// MessageLimit is the largest message this Signer sends, in bytes: the writers choose the digest form for a document whose full-form message would exceed it (A2130, platform/signer.DigestFormFor).
func (s *Signer) MessageLimit() int { return s.cfg.Settings.MaxMessageBytes }
