package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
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
	cfg    Config
	base   *url.URL
	client *http.Client
}

var _ signer.Signer = (*Signer)(nil)

// New builds a Signer for https://kms.<region>.amazonaws.com. It refuses a Config with a missing or unusable member.
func New(c Config) (*Signer, error) {
	if !regionRe.MatchString(c.Region) {
		return nil, errors.New(errPrefix + "the region is not a region name")
	}
	return newAt(c, "https://kms."+c.Region+".amazonaws.com")
}

// newAt is New for a given endpoint. It is not exported: no caller outside this package's tests names an endpoint, so a credential cannot be pointed at another host.
func newAt(c Config, endpoint string) (*Signer, error) {
	switch {
	case !keyIDRe.MatchString(c.KeyID):
		return nil, errors.New(errPrefix + "the key ID is not <identity>.ed25519.<N>")
	case len(c.ProviderKey) > 2048 || !refRe.MatchString(c.ProviderKey):
		return nil, errors.New(errPrefix + "the provider key reference is not set")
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
	base, err := url.Parse(endpoint)
	if err != nil || base.Host == "" {
		return nil, errors.New(errPrefix + "the endpoint is not a URL")
	}
	hc := &http.Client{}
	if c.HTTP != nil {
		copied := *c.HTTP
		hc = &copied
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.Public = append(ed25519.PublicKey(nil), c.Public...)
	return &Signer{cfg: c, base: base, client: hc}, nil
}

// KeyID is the Noema key ID this Signer signs under.
func (s *Signer) KeyID() string { return s.cfg.KeyID }

// Algorithm is "ed25519".
func (s *Signer) Algorithm() string { return "ed25519" }

// outcome is the result of one request.
type outcome struct {
	kind  signer.Failure
	retry bool
	data  []byte
}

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
		o := s.call(ctx, "TrentService.Sign", body)
		if o.kind == "" {
			sig, err := s.signature(msg, o.data)
			if err != nil {
				return "", s.failed(signer.FailureBadSignature, err)
			}
			if s.cfg.Observer != nil {
				s.cfg.Observer.Signed(s.cfg.KeyID)
			}
			return sig, nil
		}
		if !o.retry || attempt == s.cfg.Settings.Attempts {
			return "", s.failed(o.kind, nil)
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
	o := s.call(ctx, "TrentService.GetPublicKey", body)
	if o.kind != "" {
		return s.failed(o.kind, nil)
	}
	var a struct{ PublicKey string }
	if err := json.Unmarshal(o.data, &a); err != nil {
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

// credentials returns the credentials for one request, or the failure that refuses them. A real tenant takes short-lived credentials only.
func (s *Signer) credentials(ctx context.Context) (Credentials, signer.Failure) {
	c, err := s.cfg.Creds.Credentials(ctx)
	if err != nil {
		return Credentials{}, signer.FailureUnavailable
	}
	if c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return Credentials{}, signer.FailureDenied
	}
	now := s.cfg.Clock.Now()
	if !c.Expires.IsZero() && !c.Expires.After(now) {
		return Credentials{}, signer.FailureDenied
	}
	if s.cfg.RealTenant && (c.Expires.IsZero() || c.Expires.Sub(now) > s.cfg.Settings.CredentialMaxAge) {
		return Credentials{}, signer.FailureDenied
	}
	// A2132: a credential issued in the future is not one the platform issued; for a real tenant one issued longer ago than the required age setting is stale.
	if !c.Issued.IsZero() && (c.Issued.After(now) || (s.cfg.RealTenant && now.Sub(c.Issued) > s.cfg.Settings.CredentialMaxAge)) {
		return Credentials{}, signer.FailureDenied
	}
	return c, ""
}

// call sends one signed request and classifies the answer. kind is empty for a 200.
func (s *Signer) call(ctx context.Context, target string, body []byte) outcome {
	if err := ctx.Err(); err != nil {
		return outcome{kind: signer.FailureCancelled}
	}
	creds, kind := s.credentials(ctx)
	if kind != "" {
		return outcome{kind: kind, retry: kind == signer.FailureUnavailable}
	}
	cctx, cancel := context.WithTimeout(ctx, s.cfg.Settings.CallTimeout)
	defer cancel()
	sum := sha256.Sum256(body)
	payload := hex.EncodeToString(sum[:])
	amzDate := s.cfg.Clock.Now().UTC().Format("20060102T150405Z")
	hdrs := map[string]string{"content-type": "application/x-amz-json-1.1", "host": s.base.Host, "x-amz-date": amzDate, "x-amz-target": target}
	if creds.SessionToken != "" {
		hdrs["x-amz-security-token"] = creds.SessionToken
	}
	auth := signV4(v4Request{Method: http.MethodPost, Path: "/", Headers: hdrs, PayloadHash: payload, KeyID: creds.AccessKeyID, Secret: creds.SecretAccessKey, AmzDate: amzDate,
		Region: s.cfg.Region, Service: "kms"})
	target0 := *s.base
	target0.Path = "/"
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, target0.String(), bytes.NewReader(body))
	if err != nil {
		return outcome{kind: signer.FailureUnavailable}
	}
	for k, v := range hdrs {
		if k != "host" {
			req.Header.Set(k, v)
		}
	}
	req.Header.Set("Authorization", auth)
	resp, err := s.client.Do(req)
	if err != nil {
		return classifyTransport(ctx, cctx)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return classifyTransport(ctx, cctx)
	}
	if cctx.Err() != nil {
		// The call's own deadline (or the caller's cancellation) ended before the answer was complete: whatever arrived with it is not an answer to this call. The race is real: the transport can hand
		// back a response that the other side wrote as the connection closed.
		return classifyTransport(ctx, cctx)
	}
	if len(data) > maxAnswerBytes {
		return outcome{kind: signer.FailureBadSignature}
	}
	return classifyStatus(resp.StatusCode, data)
}

func classifyTransport(parent, call context.Context) outcome {
	if parent.Err() != nil {
		return outcome{kind: signer.FailureCancelled}
	}
	if errors.Is(call.Err(), context.DeadlineExceeded) {
		return outcome{kind: signer.FailureTimeout, retry: true}
	}
	return outcome{kind: signer.FailureUnavailable, retry: true}
}

func classifyStatus(status int, data []byte) outcome {
	switch {
	case status == http.StatusOK:
		return outcome{data: data}
	case status >= 500:
		return outcome{kind: signer.FailureUnavailable, retry: true}
	case status >= 300 && status < 400:
		return outcome{kind: signer.FailureUnavailable}
	}
	var e struct {
		Type string `json:"__type"`
	}
	_ = json.Unmarshal(data, &e)
	t := e.Type
	if i := strings.LastIndexAny(t, "#"); i >= 0 {
		t = t[i+1:]
	}
	switch {
	case strings.HasPrefix(t, "Throttling"), t == "TooManyRequestsException", t == "RequestLimitExceeded", t == "LimitExceededException":
		return outcome{kind: signer.FailureThrottled, retry: true}
	case strings.HasPrefix(t, "AccessDenied"), t == "UnrecognizedClientException", t == "InvalidSignatureException", t == "IncompleteSignature", t == "ExpiredTokenException",
		t == "InvalidClientTokenId", t == "MissingAuthenticationToken":
		return outcome{kind: signer.FailureDenied}
	case t == "DisabledException", t == "KMSInvalidStateException", t == "NotFoundException", t == "KeyUnavailableException", t == "InvalidKeyUsageException":
		return outcome{kind: signer.FailureKeyDisabled}
	case t == "ValidationException":
		return outcome{kind: signer.FailureOversize}
	}
	return outcome{kind: signer.FailureUnavailable}
}

// NewForTest is New with an endpoint, for the tests of other packages that run a Signer against the in-process double (platform/signer/keyservicetest). Production code never calls it: a test in this
// package fails if any non-test file outside this package and keyservicetest names it, so no credential can be pointed at another host.
func NewForTest(c Config, endpoint string) (*Signer, error) { return newAt(c, endpoint) }

// Backend says where this Signer's keys live: in a managed key service. trust/keycustody reads it to decide whether GOVERNED may stand on a real tenant (A1894).
func (s *Signer) Backend() string { return "managed" }

// MessageLimit is the largest message this Signer sends, in bytes: the writers choose the digest form for a document whose full-form message would exceed it (A2130, platform/signer.DigestFormFor).
func (s *Signer) MessageLimit() int { return s.cfg.Settings.MaxMessageBytes }
