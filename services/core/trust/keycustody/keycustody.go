// Package keycustody is the key-custody part of the GOVERNED check (SEC-24; A1894, A1895, A2017; REQ-SEC-005; SoT §47.4; INV-03; design note §1.4 and §1.5).
//
// On a real tenant, GOVERNED needs three things: the signing keys of every signing identity are in a managed key service, a rotation is in force, and the Record chain heads are anchored. A synthetic tenant
// and ASSISTED are not touched (A1894), and there is no waiver (A1895): this package has no way to skip a part, and an input that is missing or unreadable is a refusal, never a pass.
//
// It is called by the one mode check (trust/modes.CheckGoverned) and nowhere else, at the set-time and at grant issuance (A2017), so a lapse of any of the three after GOVERNED was set treats the capability
// as ASSISTED and raises the alert the caller owns. It reads the composition and live status, never tenant data, a request or a console field. The reason it returns names the missing part and never a value.
//
// It decides nothing about a number: the rotation interval, the anchor interval and the tolerance are required inputs with no default (AGENT-16), and an unset one is a refusal.
//
// May import: platform/signer. Must never: import execution, outcome or record internals, a provider, or read the database.
package keycustody

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/signer"
)

// Backend is where a signing identity's private keys live.
type Backend string

// The backends. A backend is a fact about the composed signer (its type), never a string that could drift from it.
const (
	File    Backend = "file"
	Managed Backend = "managed"
)

// Backended is implemented by a Signer whose keys live in a managed key service (managed.Signer). A Signer without it is a key file.
type Backended interface{ Backend() string }

// BackendOf is the backend of a composed signer: Managed only if the signer says so by its type, File for everything else, nil included (the safe side).
func BackendOf(s signer.Signer) Backend {
	if b, ok := s.(Backended); ok && b.Backend() == string(Managed) {
		return Managed
	}
	return File
}

// Inputs are the facts the check reads. The composition fills them from what it built and from live status.
type Inputs struct {
	Now time.Time
	// Identities is the closed set of signing identities on a GOVERNED path (the composition's, from deployed configuration): every one of them must have a managed signer. An empty set is a refusal.
	Identities []string
	// Signers is the composed signer of each identity. An identity of Identities that is absent here is not managed.
	Signers map[string]signer.Signer
	// ActiveKeyCreated is when the newest active key of each identity was created.
	ActiveKeyCreated map[string]time.Time
	// RotationInterval is the longest an active key may be in force (the Founder's value; at least quarterly in SoT §47.4). Zero is a refusal.
	RotationInterval time.Duration
	// RotationAlertAfter is how long an active key may be in force before a rotation is due (the Founder's value, the approved 60 days in the bench configuration; configuration, no default). A key older than
	// this and not older than RotationInterval (the hard ceiling) raises an alert and holds GOVERNED. Zero means no alert is configured: none is raised and none is guessed.
	RotationAlertAfter time.Duration
	// NewestAnchor is when the newest stored anchor of the tenant's chain head was made; AnchorFound is false when there is none; AnchorUnreadable is true when the status could not be read.
	NewestAnchor     time.Time
	AnchorFound      bool
	AnchorUnreadable bool
	// AnchorInterval and AnchorTolerance bound how old the newest anchor may be: AnchorInterval plus AnchorTolerance (Founder values). Either unset is a refusal.
	AnchorInterval, AnchorTolerance time.Duration
}

// Refusals. Each names the missing part and no value.
var (
	ErrNotManaged  = errors.New("keycustody: the signing keys are not all in a managed key service")
	ErrNoRotation  = errors.New("keycustody: no key rotation is in force")
	ErrNotAnchored = errors.New("keycustody: the Record chain heads are not anchored")
)

// Refusal is nil when GOVERNED may stand on this custody, and the first missing part otherwise. synthetic is true for a synthetic tenant, which the file backend serves (A1894).
func Refusal(synthetic bool, in Inputs) error {
	if synthetic {
		return nil
	}
	if !allManaged(in) {
		return ErrNotManaged
	}
	if !rotationInForce(in) {
		return ErrNoRotation
	}
	if !anchorsCurrent(in) {
		return ErrNotAnchored
	}
	return nil
}

func allManaged(in Inputs) bool {
	if len(in.Identities) == 0 {
		return false
	}
	for _, id := range in.Identities {
		s, ok := in.Signers[id]
		if !ok || BackendOf(s) != Managed {
			return false
		}
	}
	return true
}

// rotationInForce is true only if every identity of Identities has an active key no older than the interval, and none is dated after now (a clock jump or a wrong date is not a fresh key).
func rotationInForce(in Inputs) bool {
	if in.RotationInterval <= 0 || in.Now.IsZero() {
		return false
	}
	for _, id := range in.Identities {
		created, ok := in.ActiveKeyCreated[id]
		if !ok || created.After(in.Now) || in.Now.Sub(created) > in.RotationInterval {
			return false
		}
	}
	return true
}

// RotationDue is true when the custody holds (callers ask it only then) and some identity's active key has been in force longer than RotationAlertAfter. It is an alert, never a refusal: only
// RotationInterval, the ceiling, lapses the custody (rotationInForce).
func RotationDue(in Inputs) bool {
	if in.RotationAlertAfter <= 0 || in.Now.IsZero() {
		return false
	}
	for _, id := range in.Identities {
		if created, ok := in.ActiveKeyCreated[id]; ok && !created.After(in.Now) && in.Now.Sub(created) > in.RotationAlertAfter {
			return true
		}
	}
	return false
}

func anchorsCurrent(in Inputs) bool {
	if in.AnchorUnreadable || !in.AnchorFound || in.AnchorInterval <= 0 || in.AnchorTolerance <= 0 || in.Now.IsZero() {
		return false
	}
	if in.NewestAnchor.After(in.Now) {
		return false
	}
	return in.Now.Sub(in.NewestAnchor) <= in.AnchorInterval+in.AnchorTolerance
}
