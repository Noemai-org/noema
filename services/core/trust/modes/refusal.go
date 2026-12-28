package modes

import "errors"

// Code is the closed set of reasons a refusal carries. A caller reads the code and never the text (AGENTS §7).
type Code string

// The codes. None names a tenant, a person or a value (AGENT-13).
const (
	CodeNotPermitted       Code = "NOT_PERMITTED"                // the operator lacks the permission, a tenant or a principal
	CodeCrossTenant        Code = "CROSS_TENANT"                 // the prior setting is another tenant's
	CodeInvalid            Code = "INVALID_CONFIG"               // the request is not a config
	CodeStaleVersion       Code = "STALE_VERSION"                // the operator did not see the current version
	CodeStepUpRequired     Code = "STEP_UP_REQUIRED"             // a raise without a strong login
	CodeKillSwitchOn       Code = "KILL_SWITCH_ON"               // a raise while the tenant's kill switch is on
	CodeGovernedEvidence   Code = "GOVERNED_EVIDENCE_REQUIRED"   // GOVERNED on a real tenant without a committed evidence record (no waiver path, A1792 (d))
	CodeHandoffUndeclared  Code = "HANDOFF_NOT_DECLARED"         // GOVERNED for a capability whose pack declares no handoff (REQ-TRU-017, A1855, A2046)
	CodeHandoffDestination Code = "HANDOFF_DESTINATION_REQUIRED" // GOVERNED for a tenant with no setting that names a destination its pack hands over to (REQ-TRU-017, A1855)
	CodeSegmentUnsupported Code = "SEGMENT_UNSUPPORTED"          // a non-default segment, which nothing can enforce yet
	CodeUnchanged          Code = "UNCHANGED"                    // the request changes nothing
	CodeNoConfig           Code = "NO_CONFIG"                    // the capability has no setting: inactive
	CodeModeInsufficient   Code = "MODE_INSUFFICIENT"            // the mode in force allows no write
	CodeApprovalRequired   Code = "APPROVAL_REQUIRED"            // ASSISTED and no named approver's approval
	CodeConfigChanged      Code = "CONFIG_CHANGED"               // the setting is not the one the grant was bound to
	CodeTokenReplayed      Code = "TOKEN_REPLAYED"               // the operator token's once-only id was spent by an earlier change (TRU-22)
	CodeAlreadySet         Code = "ALREADY_SET"                  // a provisioning seed found a setting: provisioning never overwrites one (TRU-22)
	CodeAssistedNotOpen    Code = "ASSISTED_NOT_AVAILABLE"       // any ASSISTED setting until nobody can approve their own action (TRU-23; A2126)
)

// ErrRefused is what every Refusal wraps: errors.Is(err, ErrRefused) tells a refusal from a fault.
var ErrRefused = errors.New("modes: refused")

// Refusal is a typed refusal with a plain reason. InForce is the mode that was in force when a step was refused for its mode (MODE_INSUFFICIENT); it is Off, the zero value, for every other refusal, which
// names none (TRU-RELEASE-2b, A2026).
type Refusal struct {
	Code    Code
	Reason  string
	InForce Mode
}

// Error is the reason, in words that name no tenant, person or value.
func (r *Refusal) Error() string { return "modes: " + string(r.Code) + ": " + r.Reason }

// Is makes every Refusal match ErrRefused.
func (r *Refusal) Is(target error) bool { return target == ErrRefused }

func refuse(c Code, reason string) error { return &Refusal{Code: c, Reason: reason} }

// IsShadow reports that err is a step refused because its capability is in SHADOW (after the caps): MODE_INSUFFICIENT with SHADOW in force, and nothing else. SHADOW decides and records the decision it
// would have made and issues no grant (SoT v1.18 §39), so a caller that records decisions treats this refusal, and no other, as the mode and not as a failure (A2026). A refusal that names SHADOW under
// another code, a nil error and an error that is not a Refusal are not it.
func IsShadow(err error) bool {
	var r *Refusal
	return errors.As(err, &r) && r.Code == CodeModeInsufficient && r.InForce == Shadow
}

// CodeOf is the code of a refusal, and "" for any other error and for nil.
func CodeOf(err error) Code {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
}

// ErrWaiverField is the typed reason of a capability evidence record that carries any value in `founder_waiver` (A2134; A1895: there is no waiver route). It names no value.
var ErrWaiverField = errors.New("modes: the capability evidence record carries a founder_waiver; there is no waiver route and the field is refused")
