package modes

import (
	"fmt"
	"slices"
	"time"
)

// PermissionModeChange is the one permission that lets an operator change a mode. It is its own permission, never a role name, and an exact match: it is separate from the approver and the proposer
// rights (SoT §39 approval invariant (d); docs/design/operator-role.md).
const PermissionModeChange = "mode.change"

// Assurance is how strongly the operator logged in, in the words of enums.v2 Assurance. The token verifier derives it (the freshness limit and the factors are its configuration); Decide reads the word.
type Assurance string

// The three values of the contract.
const (
	AssuranceUnspecified Assurance = "UNSPECIFIED"
	AssuranceSession     Assurance = "SESSION"
	AssuranceStepUp      Assurance = "STEP_UP"
)

// Operator is the verified identity of the person making the change. Every member comes from the verified operator token and from nothing else (INV-12): the request names none of them.
type Operator struct {
	PrincipalID string // "operator:<id>"
	TenantID    string
	Permissions []string
	Assurance   Assurance
	// TokenID is the once-only id (`jti`) of the operator token the change was made with, spent in the same transaction as the change (TRU-22). Empty for a change that was not made with a token
	// (the provisioning command's, which is a named operator run by whoever holds the tenant's admin login); the store spends none then.
	TokenID string
}

// Request is what the operator asks for (contracts/schemas/mode-change-request.v1.json).
type Request struct {
	CapabilityID    string
	Segment         string
	ExpectedVersion int64 // the version the operator saw; 0 for none
	ReadEnabled     bool
	WriteMode       WriteMode
	Window          Window
}

// Context is what the caller knows beside the request. Now is the injected clock's reading (INV-21).
type Context struct {
	Now             time.Time
	Caps            Caps
	SyntheticTenant bool // true only for a tenant provisioned as synthetic; the zero value is a real tenant
	// RealStanding is true only when a real standing source is composed (A1787). The zero value is false: a tenant that is not synthetic cannot be raised to ASSISTED or GOVERNED without one.
	RealStanding bool
	KillSwitchOn bool
	Governed     GovernedBasis
	// AssistedOpen is whether an ASSISTED setting may be made at all. The zero value refuses it, for a synthetic tenant too, and no composition sets it until the rule that nobody approves their own action is
	// enforced (TRU-23, noema#1629; A2126).
	AssistedOpen bool
}

// Direction is what a change does to the authority the capability has.
type Direction string

// The directions. RAISE is any step up the order, reads going on, or a window that is not inside the prior one (more authority in space or in time); LOWER is a step down; SIDEWAYS keeps the mode and
// narrows or keeps the window.
const (
	DirectionRaise    Direction = "RAISE"
	DirectionLower    Direction = "LOWER"
	DirectionSideways Direction = "SIDEWAYS"
)

// Outcome is an accepted change: the next version to store, what it does to authority and the mode in force with the caps that held it down. A refused change has the zero Outcome.
type Outcome struct {
	Direction Direction
	Next      Config
	Effective Mode
	CappedBy  []Cap
}

// Decide is the one authenticated operator action. It returns the next version of the setting, or a typed refusal and the zero Outcome: the prior setting is then still the one in force, because
// nothing was produced to store, and nothing here ever lowers a mode on its own.
//
// The order: the operator's identity and permission; the request is a config; the prior is this capability's, in this tenant; the direction; a change that changes nothing; for a raise, a strong
// login and no kill switch; the version (a raise must name the version it saw; a lowering is judged against the current setting, so a stale view never holds one up); and for a raise to GOVERNED,
// the evidence rule and the handoff rule. Lowering needs only a valid operator with the permission. No change sets ASSISTED while Context.AssistedOpen is false, a lowering included: SHADOW and OFF are there for that.
func Decide(op Operator, req Request, prior *Config, ctx Context) (Outcome, error) {
	if !operatorRe.MatchString(op.PrincipalID) || op.TenantID == "" || !slices.Contains(op.Permissions, PermissionModeChange) {
		return Outcome{}, refuse(CodeNotPermitted, "the operator may not change a mode")
	}
	next := Config{TenantID: op.TenantID, CapabilityID: req.CapabilityID, Segment: req.Segment, Version: 1, ReadEnabled: req.ReadEnabled, WriteMode: req.WriteMode, Window: req.Window,
		ChangedBy: op.PrincipalID, ChangedAt: ctx.Now}
	if prior != nil {
		next.Version = prior.Version + 1
	}
	if err := next.Validate(); err != nil {
		return Outcome{}, refuse(CodeInvalid, err.Error())
	}
	if req.Segment != "" {
		return Outcome{}, refuse(CodeSegmentUnsupported, "a setting for a segment is not kept until the segment of an action can be told")
	}
	if next.WriteMode == WriteAssisted && !ctx.AssistedOpen {
		return Outcome{}, refuse(CodeAssistedNotOpen, "ASSISTED cannot be set yet: nothing here stops a person from approving their own action. SHADOW and OFF can be set")
	}
	if prior != nil && (prior.TenantID != op.TenantID) {
		return Outcome{}, refuse(CodeCrossTenant, "the prior setting is not this tenant's")
	}
	if prior != nil && (prior.CapabilityID != req.CapabilityID || prior.Segment != req.Segment) {
		return Outcome{}, refuse(CodeInvalid, "the prior setting is for another capability")
	}
	dir, err := directionOf(prior, next)
	if err != nil {
		return Outcome{}, err
	}
	if dir == DirectionRaise {
		if err := checkRaise(op, req, prior, ctx); err != nil {
			return Outcome{}, err
		}
		if next.Requested() >= Assisted && !ctx.SyntheticTenant && !ctx.RealStanding {
			// A1787: ASSISTED and GOVERNED rest on an approver's standing in force. A tenant that is not synthetic has the real source or it has neither mode; the prior mode stays.
			return Outcome{}, refuse(CodeInvalid, "ASSISTED and GOVERNED need a real standing source for a tenant that is not synthetic, and none is composed")
		}
		if next.WriteMode == WriteGoverned {
			if err := CheckDeclaring(ctx.Governed); err != nil {
				return Outcome{}, err
			}
			if err := CheckGoverned(ctx.SyntheticTenant, req.CapabilityID, ctx.Governed); err != nil {
				return Outcome{}, err
			}
			if err := CheckHandoff(ctx.Governed); err != nil {
				return Outcome{}, err
			}
		}
	}
	eff, by := Effective(next.Active(ctx.Now), ctx.Caps)
	return Outcome{Direction: dir, Next: next, Effective: eff, CappedBy: by}, nil
}

// checkRaise holds the rules a change that adds authority must meet: a strong login, no kill switch, and the version the operator saw.
func checkRaise(op Operator, req Request, prior *Config, ctx Context) error {
	if op.Assurance != AssuranceStepUp {
		return refuse(CodeStepUpRequired, "raising a mode needs a fresh strong login")
	}
	if ctx.KillSwitchOn {
		return refuse(CodeKillSwitchOn, "the tenant's kill switch is on: nothing is raised until a person clears it")
	}
	var current int64
	if prior != nil {
		current = prior.Version
	}
	if req.ExpectedVersion != current {
		return refuse(CodeStaleVersion, fmt.Sprintf("the setting has changed since you read it: read the current version and decide again"))
	}
	return nil
}

// directionOf compares the request with the prior setting. With no prior the capability is inactive, so any state above OFF is a raise and a first OFF is a record of the choice (a lowering).
func directionOf(prior *Config, next Config) (Direction, error) {
	nm := next.Requested()
	if prior == nil {
		if nm > Off {
			return DirectionRaise, nil
		}
		return DirectionLower, nil
	}
	pm := prior.Requested()
	switch {
	case nm > pm:
		return DirectionRaise, nil
	case nm > Off && !next.Window.within(prior.Window):
		return DirectionRaise, nil // the same or a lower mode over more time is more authority
	case nm < pm:
		return DirectionLower, nil
	case nm == Off || next.Window.equal(prior.Window):
		return "", refuse(CodeUnchanged, "the request changes nothing")
	}
	return DirectionSideways, nil
}
