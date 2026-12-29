package modes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// HoldReason says why a capability has nobody to hand over to. The empty value is no hold.
type HoldReason string

const (
	// HoldNoHandoff: the loaded pack does not hand over to the operator console.
	HoldNoHandoff HoldReason = "NO_HANDOFF_DECLARED"
	// HoldNoDestination: the pack does, and the tenant has chosen no destination for the capability.
	HoldNoDestination HoldReason = "NO_HANDOFF_DESTINATION"
)

// Held is a stored GOVERNED that runs in ASSISTED because nobody can be handed a matter (SoT §39 "No silent downgrade"; A2121). It is one thing to say: another version of the setting, another reason or another
// pack version is another one.
type Held struct {
	CapabilityID  string
	ConfigVersion int64
	Reason        HoldReason
	PackVersion   string
}

// Ref is the reference of the hold on the Record.
func (h Held) Ref() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q %d %q %q", h.CapabilityID, h.ConfigVersion, h.Reason, h.PackVersion))
	return "hold_" + hex.EncodeToString(sum[:])
}

// HeldFrom says whether the setting is held, that is whether it would be GOVERNED now but for the hold. A lower cap of the connector's tier or of policy is what holds it then, and names itself.
func HeldFrom(cfg *Config, c Caps, now time.Time) (Held, bool) {
	if cfg == nil || c.Hold == "" || cfg.Active(now) != Governed || min(c.Tier, c.Policy) != Governed {
		return Held{}, false
	}
	return Held{CapabilityID: cfg.CapabilityID, ConfigVersion: cfg.Version, Reason: c.Hold, PackVersion: c.PackVersion}, true
}

// UnrecordedHold is the answer of a gate that finds a hold the Record does not say. Nothing is decided until it does.
type UnrecordedHold struct{ Held }

func (e *UnrecordedHold) Error() string {
	return fmt.Sprintf("modes: %s is GOVERNED and held at ASSISTED (%s), and the Record does not say so yet", e.CapabilityID, e.Reason)
}
