package modes

import "time"

// Binding is what a grant is bound to at issuance: the setting it was issued under and the mode in force then. Trust writes it in the grant's own transaction and Execution compares it with the
// setting at dispatch (SoT §39 "Mode config is versioned data. Its version is bound into authorisation and revalidated at dispatch").
type Binding struct {
	TenantID      string
	CapabilityID  string
	Segment       string
	ConfigVersion int64
	Effective     Mode
	// CustodyLapse is true when the key custody lapsed and held GOVERNED down to ASSISTED for this grant (A2017). The caller raises the alert; it is not stored with the grant.
	CustodyLapse bool
}

// Path says how the step reached its grant. Confirmed is true when a confirmation event is spent for it; NamedApprover is true when that confirmation was an approval by the approver the
// enterprise's setting names (`ROLE:<role>` or MAKER_CHECKER) and not the requester's own confirmation of intent (SELF).
type Path struct {
	Confirmed     bool
	NamedApprover bool
}

// AuthorizeStep is what Trust asks before it issues the grant of one write step. cfg is the capability's current setting (nil when it has none), caps are the three caps, p says how the step was
// approved, and now is the injected clock. It returns the binding to store with the grant, or a refusal:
//
//   - no setting: inactive (NO_CONFIG);
//   - OFF, READ or SHADOW, or a window that is closed: no grant, whatever the path (MODE_INSUFFICIENT), so these modes perform no write;
//   - ASSISTED: a grant only after the named approver's approval (APPROVAL_REQUIRED); a confirmation of the requester's own intent is not that;
//   - GOVERNED: a grant with no per-action approval.
//
// The mode that counts is the effective one, so a cap below the setting changes what the step needs, and an absent cap allows nothing.
//
// custody is the result of CustodyRefusal for the tenant at this moment: nil when the key custody holds (or the tenant is synthetic), or the missing part (A2017). A lapse treats GOVERNED as
// ASSISTED: the step needs its named approver, the binding carries ASSISTED, and CustodyLapse is true. A lapse never raises a mode and changes nothing below GOVERNED.
func AuthorizeStep(cfg *Config, caps Caps, p Path, now time.Time, custody error) (Binding, error) {
	if cfg == nil {
		return Binding{}, refuse(CodeNoConfig, "the capability has no mode setting, so it is inactive")
	}
	eff, _ := Effective(cfg.Active(now), caps)
	if !BehaviourOf(eff).IssuesGrants {
		return Binding{}, refuse(CodeModeInsufficient, "the mode in force for this capability allows no write")
	}
	lapse := false
	if custody != nil && eff == Governed {
		eff, lapse = Assisted, true
	}
	if BehaviourOf(eff).RequiresApproval && !(p.Confirmed && p.NamedApprover) {
		return Binding{}, refuse(CodeApprovalRequired, "in ASSISTED every action needs its named approver's approval")
	}
	return Binding{TenantID: cfg.TenantID, CapabilityID: cfg.CapabilityID, Segment: cfg.Segment, ConfigVersion: cfg.Version, Effective: eff, CustodyLapse: lapse}, nil
}

// RevalidateDispatch is what Execution asks before it spends a grant (INV-17). cfg is the capability's setting now (nil when it has none). The dispatch is allowed only when the setting is the one
// the grant was bound to, by identity (tenant, capability and segment) and by version, and is still in force at or above the bound mode. Any other version, up or down, refuses: a change
// during an in-flight operation is enforced, and the case goes back to Trust to be decided again. A binding with no version or no mode binds nothing and refuses.
//
// Only a write that has not been spent is refused here. A write already dispatched is never asked: its find_effect recovery, read-back and verdict do not call this, so a downgrade never leaves it
// in OUTCOME_UNKNOWN.
func RevalidateDispatch(b Binding, cfg *Config, now time.Time) error {
	if b.ConfigVersion < 1 || !BehaviourOf(b.Effective).IssuesGrants {
		return refuse(CodeConfigChanged, "the grant is not bound to a mode setting")
	}
	if cfg == nil {
		return refuse(CodeNoConfig, "the capability has no mode setting, so it is inactive")
	}
	if cfg.TenantID != b.TenantID || cfg.CapabilityID != b.CapabilityID || cfg.Segment != b.Segment || cfg.Version != b.ConfigVersion {
		return refuse(CodeConfigChanged, "the mode setting changed after the grant was issued")
	}
	if cfg.Active(now) < b.Effective {
		return refuse(CodeModeInsufficient, "the mode setting is no longer in force")
	}
	return nil
}
