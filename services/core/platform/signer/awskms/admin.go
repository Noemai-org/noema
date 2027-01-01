package awskms

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

// The key family of every signing key: pure Ed25519 over the message as given (design note §2.1).
const (
	curveSpec     = "ECC_NIST_EDWARDS25519"
	keyUsage      = "SIGN_VERIFY"
	signingAlg    = "ED25519_SHA_512"
	tagKeyID      = "noema-key-id"
	aliasPrefix   = "alias/noema-"
	maxIdentityLn = 64
)

// ErrCreateUnknown is returned when a request that creates a key got no definite answer (a timeout, a dropped connection or a server error): a key may exist. It is never retried, because a second
// request could make a second key; the key, if there is one, carries the tag noema-key-id and the operator reconciles by it.
var ErrCreateUnknown = errors.New(errPrefix + "a key may have been created: the request got no definite answer and is not repeated")

// ErrNewKeyNotDisabled is returned, beside the cause, when a creation failed after the key existed and the disable of that key failed too: the new key may still be enabled. The operator disables it, finding it
// by the tag noema-key-id.
var ErrNewKeyNotDisabled = errors.New(errPrefix + "the new key could not be disabled and may still be enabled")

// Error is a failure of the key-management client. It wraps the signer's enum and carries no provider text, reference or credential.
type Error struct {
	Op   string
	Kind signer.Failure
	// NoAnswer is true when the request may have been done and no definite answer came: a timeout, a dropped connection or a server error. A refusal, a throttle and a name already taken are definite answers.
	NoAnswer bool
}

func (e *Error) Error() string { return errPrefix + e.Op + " failed (" + string(e.Kind) + ")" }

// Unwrap lets errors.Is(err, signer.ErrUnavailable) hold: no key was made or changed that a caller may rely on.
func (e *Error) Unwrap() error { return signer.ErrUnavailable }

// AdminConfig is everything the client needs. No member has a default.
type AdminConfig struct {
	Region, Endpoint string
	Managed          managed.Settings
	// DeletionWindowDays is the pending window of a scheduled deletion.
	DeletionWindowDays int
	// Creds is the rotation principal's credential source: a separate principal that cannot sign (design note §2.4).
	Creds      managed.CredentialSource
	RealTenant bool
	Clock      clock.Clock
	HTTP       *http.Client
	// Sleep pauses between the attempts of a read; nil waits on a timer. A test passes a function that returns at once.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Admin creates, reads, disables and schedules the deletion of keys in the service, as the rotation principal. It implements rotation.Provisioner.
type Admin struct {
	cfg AdminConfig
	tr  *managed.Transport
}

// NewAdmin builds the client. It refuses a missing or unusable member.
func NewAdmin(c AdminConfig) (*Admin, error) {
	if c.DeletionWindowDays < 1 {
		return nil, errors.New(errPrefix + "the deletion window is above zero: there is no default")
	}
	tr, err := managed.NewTransport(managed.TransportConfig{Region: c.Region, Endpoint: c.Endpoint, Settings: c.Managed, Creds: c.Creds, RealTenant: c.RealTenant, Clock: c.Clock, HTTP: c.HTTP})
	if err != nil {
		return nil, err
	}
	return &Admin{cfg: c, tr: tr}, nil
}

var identityRe = regexp.MustCompile(`^[a-z][a-z-]*$`)

// KeyInfo is what the service says of a key.
type KeyInfo struct {
	Ref     string
	State   string
	Created time.Time
}

type metadata struct {
	KeyID             string  `json:"KeyId"`
	CreationDate      float64 `json:"CreationDate"`
	Enabled           bool    `json:"Enabled"`
	KeyState          string  `json:"KeyState"`
	KeySpec           string  `json:"KeySpec"`
	KeyUsage          string  `json:"KeyUsage"`
	SigningAlgorithms []string
}

func (m metadata) usable() bool {
	if m.KeySpec != curveSpec || m.KeyUsage != keyUsage || m.KeyID == "" {
		return false
	}
	for _, a := range m.SigningAlgorithms {
		if a == signingAlg {
			return true
		}
	}
	return false
}

func (a *Admin) sleep(ctx context.Context) error {
	if a.cfg.Sleep != nil {
		return a.cfg.Sleep(ctx, a.cfg.Managed.Backoff)
	}
	t := time.NewTimer(a.cfg.Managed.Backoff)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// once sends a request that must not be repeated.
func (a *Admin) once(ctx context.Context, op string, body any) ([]byte, *Error) {
	b, _ := json.Marshal(body)
	r := a.tr.Do(ctx, "TrentService."+op, b)
	if r.Kind != "" {
		return nil, &Error{Op: op, Kind: r.Kind, NoAnswer: r.Retry && (r.Kind == signer.FailureTimeout || r.Kind == signer.FailureUnavailable)}
	}
	return r.Data, nil
}

// read sends a request that is safe to repeat: a read, or a disable (which does nothing the second time), up to the attempts setting.
func (a *Admin) read(ctx context.Context, op string, body any) ([]byte, *Error) {
	b, _ := json.Marshal(body)
	var last signer.Failure
	for attempt := 1; attempt <= a.cfg.Managed.Attempts; attempt++ {
		r := a.tr.Do(ctx, "TrentService."+op, b)
		if r.Kind == "" {
			return r.Data, nil
		}
		last = r.Kind
		if !r.Retry || attempt == a.cfg.Managed.Attempts {
			break
		}
		if err := a.sleep(ctx); err != nil {
			return nil, &Error{Op: op, Kind: signer.FailureCancelled}
		}
	}
	return nil, &Error{Op: op, Kind: last}
}

var refRe = regexp.MustCompile(`^[\x21-\x7e]+$`)

func validRef(ref string) bool {
	return ref != "" && len(ref) <= 2048 && !IsAlias(ref) && refRe.MatchString(ref)
}

// CreateKey makes the key of version of identity: a signing key of the Edwards curve, tagged with the key ID, labelled with an alias, its public half read and checked. It returns the key's own ID, never
// the alias. If anything after the creation fails, the new key is disabled and nothing is returned. The creating request is never repeated.
func (a *Admin) CreateKey(ctx context.Context, identity string, version int) (string, ed25519.PublicKey, error) {
	if !identityRe.MatchString(identity) || len(identity) > maxIdentityLn || version < 1 || version > 999999 {
		return "", nil, errors.New(errPrefix + "an identity and a version of at least one are required")
	}
	keyID := fmt.Sprintf("%s.ed25519.%d", identity, version)
	type tag struct{ TagKey, TagValue string }
	data, perr := a.once(ctx, "CreateKey", map[string]any{"KeySpec": curveSpec, "KeyUsage": keyUsage, "Description": "noema signing key " + keyID, "Tags": []tag{{tagKeyID, keyID}}})
	if perr != nil {
		if perr.Kind == signer.FailureThrottled || perr.Kind == signer.FailureDenied || perr.Kind == signer.FailureOversize || perr.Kind == signer.FailureCancelled {
			return "", nil, perr
		}
		return "", nil, fmt.Errorf("%w: %w", ErrCreateUnknown, perr)
	}
	var created struct{ KeyMetadata metadata }
	if err := json.Unmarshal(data, &created); err != nil || created.KeyMetadata.KeyID == "" || !validRef(created.KeyMetadata.KeyID) {
		return "", nil, fmt.Errorf("%w: the answer is not a key", ErrCreateUnknown)
	}
	ref := created.KeyMetadata.KeyID
	fail := func(cause error) (string, ed25519.PublicKey, error) {
		// the new key must not stay usable: disable it, with the attempts of a read (a disable does nothing the second time). The error to the caller is the cause, and if the disable failed too, it says so.
		if _, derr := a.read(context.WithoutCancel(ctx), "DisableKey", map[string]string{"KeyId": ref}); derr != nil {
			return "", nil, errors.Join(cause, fmt.Errorf("%w: %w", ErrNewKeyNotDisabled, derr))
		}
		return "", nil, cause
	}
	if !created.KeyMetadata.usable() || created.KeyMetadata.KeyState != "Enabled" {
		return fail(errors.New(errPrefix + "the service made a key that is not an enabled signing key of the Edwards curve"))
	}
	pub, err := a.PublicKey(ctx, ref)
	if err != nil {
		return fail(err)
	}
	if _, perr := a.once(ctx, "CreateAlias", map[string]string{"AliasName": aliasPrefix + identity + "-ed25519-" + fmt.Sprint(version), "TargetKeyId": ref}); perr != nil {
		if perr.NoAnswer {
			// the alias may exist and point at the key that is disabled below: the operator reconciles by the tag, as for the key.
			return fail(fmt.Errorf("%w: the alias request got no definite answer: %w", ErrCreateUnknown, perr))
		}
		return fail(perr)
	}
	return ref, pub, nil
}

// PublicKey reads the public half of a key and checks it is a signing key of the Edwards curve.
func (a *Admin) PublicKey(ctx context.Context, ref string) (ed25519.PublicKey, error) {
	if !validRef(ref) {
		return nil, errors.New(errPrefix + "the key reference is not a key's own ID")
	}
	data, perr := a.read(ctx, "GetPublicKey", map[string]string{"KeyId": ref})
	if perr != nil {
		return nil, perr
	}
	var a1 struct {
		PublicKey         string
		KeySpec           string
		KeyUsage          string
		SigningAlgorithms []string
	}
	if err := json.Unmarshal(data, &a1); err != nil || a1.KeySpec != curveSpec || a1.KeyUsage != keyUsage {
		return nil, &Error{Op: "GetPublicKey", Kind: signer.FailureBadSignature}
	}
	der, err := base64.StdEncoding.DecodeString(a1.PublicKey)
	if err != nil {
		return nil, &Error{Op: "GetPublicKey", Kind: signer.FailureBadSignature}
	}
	pk, err := x509.ParsePKIXPublicKey(der)
	pub, ok := pk.(ed25519.PublicKey)
	if err != nil || !ok {
		return nil, &Error{Op: "GetPublicKey", Kind: signer.FailureBadSignature}
	}
	return pub, nil
}

// Describe reads a key's state and creation date.
func (a *Admin) Describe(ctx context.Context, ref string) (KeyInfo, error) {
	if !validRef(ref) {
		return KeyInfo{}, errors.New(errPrefix + "the key reference is not a key's own ID")
	}
	data, perr := a.read(ctx, "DescribeKey", map[string]string{"KeyId": ref})
	if perr != nil {
		return KeyInfo{}, perr
	}
	var d struct{ KeyMetadata metadata }
	if err := json.Unmarshal(data, &d); err != nil || !d.KeyMetadata.usable() || d.KeyMetadata.KeyState == "" || d.KeyMetadata.CreationDate <= 0 {
		return KeyInfo{}, &Error{Op: "DescribeKey", Kind: signer.FailureBadSignature}
	}
	sec := int64(d.KeyMetadata.CreationDate)
	return KeyInfo{Ref: ref, State: d.KeyMetadata.KeyState, Created: time.Unix(sec, int64((d.KeyMetadata.CreationDate-float64(sec))*1e9)).UTC()}, nil
}

// DisableKey disables a key. It does not delete it: its public half is in the archive and the service can still be asked about it. Disabling a disabled key is not an error; a key pending deletion
// or one that is not there is.
func (a *Admin) DisableKey(ctx context.Context, ref string) error {
	if !validRef(ref) {
		return errors.New(errPrefix + "the key reference is not a key's own ID")
	}
	if _, perr := a.read(ctx, "DisableKey", map[string]string{"KeyId": ref}); perr != nil {
		return perr
	}
	return nil
}

// ScheduleDeletion schedules the deletion of a key that is already disabled, with the deletion window of the settings. An enabled key is never scheduled: nothing is sent for it.
func (a *Admin) ScheduleDeletion(ctx context.Context, ref string) error {
	info, err := a.Describe(ctx, ref)
	if err != nil {
		return err
	}
	if info.State != "Disabled" {
		return errors.New(errPrefix + "only a disabled key is scheduled for deletion")
	}
	if _, perr := a.once(ctx, "ScheduleKeyDeletion", map[string]any{"KeyId": ref, "PendingWindowInDays": a.cfg.DeletionWindowDays}); perr != nil {
		return perr
	}
	return nil
}
