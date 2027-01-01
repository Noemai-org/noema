// Package rotation is the rotation, retirement and revocation of a signing key in a managed key service (SEC-24; A2019; REQ-SEC-005, REQ-SEC-006; SoT §47.4; INV-03; design note §3).
//
// One authorised operator with a fresh sign-in may begin a rotation, retire a key and revoke one. The authority comes from the caller (an Actor derived from the verified session: the permission and the time of
// the sign-in), and the freshness window is a required setting with no default. Everything this package does to keys goes through three ports, so the control plane is separate from signing: a Provisioner
// that creates and disables keys and cannot sign, a Publisher that makes a public key visible to every verifier, and an Archive that records retirement and revocation.
//
// The order is the safe one, and a test pins each step:
//   - Begin: create the key, publish its public half, and check that every verifier sees it. A key that is not visible is never handed out, so it is never given a signer (design note D5).
//   - Retire: archive the key's public half first (old signatures stay verifiable), then disable the key in the service. A failed archive leaves the key enabled.
//   - Revoke: disable the key at once, then archive it as revoked with compromised_since, whatever the disable did: a compromise untrusts the key even when the service cannot be reached.
//
// A refusal of the Actor happens before any call to a port and writes no audit entry.
//
// May import: platform/clock-like Clock, platform/sigverify/keydir (the directory publisher). Must never: sign, hold a private key, or call a signer.
package rotation

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"
)

const errPrefix = "rotation: "

// Errors.
var (
	// ErrNotAuthorised is returned for an Actor that may not rotate or whose sign-in is not fresh. It carries no reason a caller could use to probe the rule.
	ErrNotAuthorised = errors.New(errPrefix + "not authorised")
	// ErrNotPublished is returned when a new key is not visible to the verifiers after it was published.
	ErrNotPublished = errors.New(errPrefix + "the new public key is not visible to the verifiers")
)

// Actor is the operator, as the verified session says: never a value from a request body.
type Actor struct {
	ID string
	// MayRotate is true when the operator's role holds the permission to rotate keys.
	MayRotate bool
	// SignedInAt is when the operator signed in (the signed login time).
	SignedInAt time.Time
}

// Policy is the required setting of the rotation. It has no default.
type Policy struct {
	// FreshSignIn is the longest since the operator's sign-in. Zero or less is a refusal to build a Rotator.
	FreshSignIn time.Duration
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Provisioner is the control plane of the key service: it creates and disables keys and cannot sign.
type Provisioner interface {
	// CreateKey makes the key of version of identity and returns the service's reference to it and its public key.
	CreateKey(ctx context.Context, identity string, version int) (ref string, pub ed25519.PublicKey, err error)
	// DisableKey disables the key. A disabled key is not deleted: its public half is in the archive and the service can still be asked about it.
	DisableKey(ctx context.Context, ref string) error
}

// Publisher makes a public key visible to every verifier.
type Publisher interface {
	Publish(ctx context.Context, keyID string, pub ed25519.PublicKey) error
	// Visible is true only if the verifiers hold exactly this public key under this key ID.
	Visible(ctx context.Context, keyID string, pub ed25519.PublicKey) (bool, error)
}

// Archive records the end of a key's life. The archive is append-only.
type Archive interface {
	Retire(ctx context.Context, keyID string, pub ed25519.PublicKey, at time.Time) error
	Revoke(ctx context.Context, keyID string, pub ed25519.PublicKey, since time.Time) error
}

// Entry is one audit line. It names the operator and the key and no key material.
type Entry struct {
	Action  string // BEGIN, RETIRE or REVOKE
	ActorID string
	KeyID   string
	At      time.Time
}

// Config is what a Rotator needs.
type Config struct {
	Provisioner Provisioner
	Publisher   Publisher
	Archive     Archive
	Clock       Clock
	Policy      Policy
	// Audit is told of each action that was allowed, after it was done. Nil: none.
	Audit func(Entry)
}

// Rotator performs the three actions.
type Rotator struct{ c Config }

// New builds a Rotator. A missing port or a freshness setting of zero or less is refused.
func New(c Config) (*Rotator, error) {
	if c.Provisioner == nil || c.Publisher == nil || c.Archive == nil || c.Clock == nil {
		return nil, errors.New(errPrefix + "a provisioner, a publisher, an archive and a clock are required")
	}
	if c.Policy.FreshSignIn <= 0 {
		return nil, errors.New(errPrefix + "the sign-in freshness is a required setting: there is no default")
	}
	return &Rotator{c: c}, nil
}

func (r *Rotator) authorise(a Actor) error {
	now := r.c.Clock.Now()
	if a.ID == "" || !a.MayRotate || a.SignedInAt.IsZero() || a.SignedInAt.After(now) || now.Sub(a.SignedInAt) > r.c.Policy.FreshSignIn {
		return ErrNotAuthorised
	}
	return nil
}

func (r *Rotator) audit(action string, a Actor, keyID string) {
	if r.c.Audit != nil {
		r.c.Audit(Entry{Action: action, ActorID: a.ID, KeyID: keyID, At: r.c.Clock.Now()})
	}
}

// Pending is a new key that is created, published and visible. It has no signer yet: the composition builds one after a restart (managedcustody.Open).
type Pending struct {
	KeyID       string
	ProviderRef string
	Public      ed25519.PublicKey
}

// Begin creates the key of version, publishes its public half and checks every verifier sees it.
func (r *Rotator) Begin(ctx context.Context, a Actor, identity string, version int) (Pending, error) {
	if err := r.authorise(a); err != nil {
		return Pending{}, err
	}
	if identity == "" || version < 1 {
		return Pending{}, errors.New(errPrefix + "an identity and a version of at least one are required")
	}
	ref, pub, err := r.c.Provisioner.CreateKey(ctx, identity, version)
	if err != nil {
		return Pending{}, fmt.Errorf("%screate: %w", errPrefix, err)
	}
	if len(pub) != ed25519.PublicKeySize || ref == "" {
		return Pending{}, errors.New(errPrefix + "the service returned no usable key")
	}
	keyID := fmt.Sprintf("%s.ed25519.%d", identity, version)
	if err := r.c.Publisher.Publish(ctx, keyID, pub); err != nil {
		return Pending{}, fmt.Errorf("%spublish: %w", errPrefix, err)
	}
	ok, err := r.c.Publisher.Visible(ctx, keyID, pub)
	if err != nil {
		return Pending{}, fmt.Errorf("%svisible: %w", errPrefix, err)
	}
	if !ok {
		return Pending{}, ErrNotPublished
	}
	r.audit("BEGIN", a, keyID)
	return Pending{KeyID: keyID, ProviderRef: ref, Public: append(ed25519.PublicKey(nil), pub...)}, nil
}

// Retire archives the key's public half and then disables the key in the service.
func (r *Rotator) Retire(ctx context.Context, a Actor, keyID string, pub ed25519.PublicKey, ref string) error {
	if err := r.authorise(a); err != nil {
		return err
	}
	if err := r.c.Archive.Retire(ctx, keyID, pub, r.c.Clock.Now()); err != nil {
		return fmt.Errorf("%sarchive: %w", errPrefix, err)
	}
	if err := r.c.Provisioner.DisableKey(ctx, ref); err != nil {
		return fmt.Errorf("%sdisable: %w", errPrefix, err)
	}
	r.audit("RETIRE", a, keyID)
	return nil
}

// Revoke disables the key at once and archives it as revoked from since, whatever the disable did. A compromise time in the future is refused.
func (r *Rotator) Revoke(ctx context.Context, a Actor, keyID string, pub ed25519.PublicKey, ref string, since time.Time) error {
	if err := r.authorise(a); err != nil {
		return err
	}
	if since.IsZero() || since.After(r.c.Clock.Now()) {
		return errors.New(errPrefix + "the compromise time is missing or in the future")
	}
	disableErr := r.c.Provisioner.DisableKey(ctx, ref)
	archiveErr := r.c.Archive.Revoke(ctx, keyID, pub, since)
	if archiveErr != nil {
		return fmt.Errorf("%sarchive: %w", errPrefix, errors.Join(archiveErr, disableErr))
	}
	r.audit("REVOKE", a, keyID)
	if disableErr != nil {
		return fmt.Errorf("%sdisable (the key is archived as revoked): %w", errPrefix, disableErr)
	}
	return nil
}
