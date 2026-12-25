// Package opsview holds the shapes the ops process answers on its two read-only routes, the mode preview and the facts of the capabilities, and the codes its write routes refuse with (UI-08 slice 2;
// REQ-UI-003, REQ-TRU-017; INV-12; A2025). The ops process writes them and the console reads them, and neither may link the other's code (the console links no Trust or Execution package), so the
// shapes live here: standard library only, no behaviour.
//
// These are an internal wire between two processes of the core, not a contract of an end user or a page: what a page sees is the console-*.v1 contracts, which the console builds from these.
package opsview

// ModePreview is what a mode change would do, as the decision itself answered it (trust/modes.Decide, through the store's preview). The modes are the five words of the operator states.
type ModePreview struct {
	Seen               int64    `json:"seen"`
	Before             string   `json:"before"`
	BeforeEffective    string   `json:"before_effective"`
	Change             string   `json:"change"` // RAISE, LOWER or SIDEWAYS; empty when the change is refused for a reason that is not about direction
	After              string   `json:"after"`
	AfterEffective     string   `json:"after_effective"`
	CappedBy           []string `json:"capped_by"` // PACK, TIER, POLICY
	FreshLoginRequired bool     `json:"fresh_login_required"`
	Refusal            *Refusal `json:"refusal"`
}

// Refusal is a refusal of the rules: the closed code. The reason is the core's own sentence and is NOT shown to a person: the console says its own words for the code.
type Refusal struct {
	Code string `json:"code"`
}

// Facts is what limits one capability and what its evidence and connector are.
type Facts struct {
	CapabilityID    string `json:"capability_id"`
	Label           string `json:"label"`
	Synthetic       bool   `json:"synthetic"`
	CapPack         string `json:"cap_pack"`
	CapTier         string `json:"cap_tier"`
	CapPolicy       string `json:"cap_policy"`
	EvidenceMet     bool   `json:"evidence_met"`    // the evidence rule of GOVERNED is met (always for a synthetic tenant)
	EvidenceNeeded  bool   `json:"evidence_needed"` // false for a synthetic tenant
	RealStanding    bool   `json:"real_standing"`
	KillSwitchOn    bool   `json:"kill_switch_on"`
	ConnectorKnown  bool   `json:"connector_known"`
	ConnectorID     string `json:"connector_id"`    // empty when the capability is not a governed write
	ConnectorFound  bool   `json:"connector_found"` // a qualification record is stored
	ConnectorTier   string `json:"connector_tier"`
	ConnectorUntil  string `json:"connector_until"` // RFC 3339 UTC; empty when none
	ConnectorExpiry bool   `json:"connector_expired"`
	// The setting in force: SettingVersion 0 and SettingMode OFF when the capability has none (inactive). Effective is the mode it gives now after the caps; CappedBy names every cap below it.
	SettingVersion int64    `json:"setting_version"`
	SettingMode    string   `json:"setting_mode"`
	NotBefore      string   `json:"not_before"` // RFC 3339 UTC; empty when unbounded
	NotAfter       string   `json:"not_after"`
	ChangedBy      string   `json:"changed_by"` // operator:<id>; empty when there is no setting
	ChangedAt      string   `json:"changed_at"`
	Effective      string   `json:"effective_mode"`
	CappedBy       []string `json:"capped_by"`
}

// FactsAnswer is the answer of the facts route.
type FactsAnswer struct {
	AsOf         string  `json:"as_of"`
	Capabilities []Facts `json:"capabilities"`
}

// The codes a write route refuses a person's act with, besides the mode rules' own (NOT_PERMITTED, STEP_UP_REQUIRED, STALE_VERSION, KILL_SWITCH_ON, GOVERNED_EVIDENCE_REQUIRED, TOKEN_REPLAYED,
// UNCHANGED, INVALID_CONFIG, SEGMENT_UNSUPPORTED, CROSS_TENANT).
const (
	CodeTokenNotForRequest = "TOKEN_NOT_FOR_REQUEST"
	CodePersonRequired     = "PERSON_REQUIRED" // a release asked for by a certificate alone (A2023)
	CodeNotPermitted       = "NOT_PERMITTED"
	CodeStepUpRequired     = "STEP_UP_REQUIRED"
	CodeTokenReplayed      = "TOKEN_REPLAYED"
)

// ActionIDHeader carries the one-time ID of the action a person's token was bound to. Its presence is what makes a route read the token as a standard sign-in token (the new form); its absence
// leaves the legacy operator token and the certificate-alone stop exactly as they were.
const ActionIDHeader = "Noema-Action-Id"

// Answer is the body of a refusal of a write route: `{"error":"refused","code":…,"reason":…}`; the console reads the code only.
type Answer struct {
	Error  string `json:"error"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
}
