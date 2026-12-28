package modes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// GovernedBasis is what the composition knows about a capability that a GOVERNED setting rests on: the committed capability evidence record (nil when none is committed), and the pack version, the
// connector and the connector's qualified tier the capability runs under now. The operator supplies none of it: the request has no such member, and the composition reads it from committed data.
type GovernedBasis struct {
	Evidence    *contracts.CapabilityEvidenceRecordV2
	PackVersion string
	ConnectorID string
	Tier        string
	// Declaring is how many packs of the tenant's set declare the capability (A2116): the evidence that counts is that of the one that does, and Evidence, PackVersion, ConnectorID and Tier are read for it alone. None,
	// or two, refuses GOVERNED, and none is the zero value.
	Declaring int
	// SetUnread is a tenant bound to a pack that was not loaded here, or whose manifest is not the bound one: what that pack declares is not known, so GOVERNED is refused.
	SetUnread bool
	// HandoffDeclared is whether the pack that declares the capability declares a handoff; HandoffDestination is whether the tenant's setting names a destination the pack hands over to. The console is the one
	// destination, and a handoff to it needs no step (A2043, A2046).
	HandoffDeclared, HandoffDestination bool
}

// CheckHandoff is the other rule of a GOVERNED setting (REQ-TRU-017, A1855, A2046), for every tenant, synthetic or real: what GOVERNED may not do is handed over, so there must be a handoff and somewhere for it to go. A setting stored
// before this rule is held to its first half by the pack's cap (modegate.PackCaps, A1996).
func CheckHandoff(b GovernedBasis) error {
	if !b.HandoffDeclared {
		return refuse(CodeHandoffUndeclared, "GOVERNED needs a pack that declares where what it cannot do is handed over")
	}
	if !b.HandoffDestination {
		return refuse(CodeHandoffDestination, "GOVERNED needs the tenant's own setting of where its handoffs go: the operator console is one")
	}
	return nil
}

var (
	committedRe = regexp.MustCompile(`^([0-9a-f]{7,40}|DEC-[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9][a-z0-9-]{0,120})$`)
	packRe      = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`)
	connectorRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)
)

// ParseEvidenceRecord reads a capability evidence record strictly: contracts/schemas/capability-evidence-record.v2.json, or v1 (the legacy version, read so that a committed record stays readable, and carried as
// a version 2 value). An unknown or repeated member, a missing member, a null where the contract has none, an enum value outside its set, a pattern that does not match and any text after the document
// are refused. A `founder_waiver` member with any value but null, in either version, is refused with ErrWaiverField (A2134: there is no waiver route); a version 2 record has no such member, so a null one is
// an unknown member. The empty template parses; it never counts (CheckGoverned).
func ParseEvidenceRecord(raw []byte) (contracts.CapabilityEvidenceRecordV2, error) {
	if hasWaiverValue(raw) {
		return contracts.CapabilityEvidenceRecordV2{}, ErrWaiverField
	}
	var head struct {
		V string `json:"schema_version"`
	}
	_ = json.Unmarshal(raw, &head) // an unreadable document is refused by the decoder below, for its own reason
	var r contracts.CapabilityEvidenceRecordV2
	switch head.V {
	case string(contracts.CapabilityEvidenceRecordV2SchemaVersion20):
		if err := json.Unmarshal(raw, &r); err != nil {
			return contracts.CapabilityEvidenceRecordV2{}, fmt.Errorf("modes: the evidence record: %w", err)
		}
	case string(contracts.CapabilityEvidenceRecordV1SchemaVersion10):
		var old contracts.CapabilityEvidenceRecordV1
		if err := json.Unmarshal(raw, &old); err != nil {
			return contracts.CapabilityEvidenceRecordV2{}, fmt.Errorf("modes: the evidence record: %w", err)
		}
		if old.FounderWaiver != nil { // the probe above caught a value; this keeps the carry-over safe whatever the probe does
			return contracts.CapabilityEvidenceRecordV2{}, ErrWaiverField
		}
		r = contracts.CapabilityEvidenceRecordV2{SchemaVersion: contracts.CapabilityEvidenceRecordV2SchemaVersion20, Label: contracts.CapabilityEvidenceRecordV2Label(old.Label), CapabilityId: old.CapabilityId,
			PackVersion: old.PackVersion, ConnectorId: old.ConnectorId, RecordCommittedIn: old.RecordCommittedIn,
			EvidenceToEnterGoverned:           carryEnterGoverned(old.EvidenceToEnterGoverned),
			EvidenceToRaiseAutonomyOrExposure: carryRaiseAutonomy(old.EvidenceToRaiseAutonomyOrExposure)}
		if old.ConnectorQualificationTier != nil {
			tier := contracts.CapabilityEvidenceRecordV2ConnectorQualificationTier(*old.ConnectorQualificationTier)
			r.ConnectorQualificationTier = &tier
		}
	default:
		return contracts.CapabilityEvidenceRecordV2{}, errors.New("modes: the evidence record is of a version this core does not read")
	}
	for _, c := range []struct {
		name string
		re   *regexp.Regexp
		v    *string
	}{{"pack_version", packRe, r.PackVersion}, {"connector_id", connectorRe, r.ConnectorId}, {"record_committed_in", committedRe, r.RecordCommittedIn}} {
		if c.v != nil && !c.re.MatchString(*c.v) {
			return contracts.CapabilityEvidenceRecordV2{}, fmt.Errorf("modes: the evidence record: %s is not in the contract's form", c.name)
		}
	}
	return r, nil
}

// hasWaiverValue reports that the document has a `founder_waiver` member with any value but null (A2134): a decision id, free text, the empty string, a number, a boolean, an object or a list. A document
// that is not an object has none; the strict reader refuses it for its own reason.
func hasWaiverValue(raw []byte) bool {
	var probe struct {
		W json.RawMessage `json:"founder_waiver"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.W == nil {
		return false
	}
	return string(bytes.TrimSpace(probe.W)) != "null"
}

// CheckDeclaring is the rule that says whose evidence counts (A2116; docs/design/operator-role.md, section 6), for every tenant, synthetic or real: the capability is declared by exactly one pack of the tenant's set.
func CheckDeclaring(b GovernedBasis) error {
	switch {
	case b.SetUnread:
		return refuse(CodeGovernedEvidence, "GOVERNED needs every pack the tenant is bound to, and one of them cannot be read here")
	case b.Declaring < 1:
		return refuse(CodeGovernedEvidence, "GOVERNED needs a pack of the tenant's set that declares the capability, and none does")
	case b.Declaring > 1:
		return refuse(CodeGovernedEvidence, "GOVERNED is refused: two packs of the tenant's set declare the capability, so nobody can say whose evidence counts")
	}
	return nil
}

// CheckGoverned is the rule "No silent downgrade" of SoT §39 and D-25: setting GOVERNED on a real tenant needs a committed capability evidence record for the capability (the only route, A1895; no waiver, A1792 (d)). synthetic is true only for a tenant provisioned as synthetic; every other tenant is real. It returns nil, or a refusal with CodeGovernedEvidence whose reason says which part is
// missing and never carries a value.
//
// A record counts only when it is committed, its label is VALIDATED (a SYNTHETIC record satisfies nothing on a real tenant), and it is for this capability. It carries no waiver (A1792 (d), A1895: the record is the
// only route on a real tenant), and then:
//   - evidence: the record's pack version, connector and tier are the ones the capability runs under now, and every value of `evidence_to_enter_governed` is set. The values are the Founder's: this
//     function checks that they are present and positive or non-blank, and compares no number with any other.
func CheckGoverned(synthetic bool, capabilityID string, b GovernedBasis) error {
	if synthetic {
		return nil
	}
	r := b.Evidence
	switch {
	case r == nil:
		return refuse(CodeGovernedEvidence, "GOVERNED needs the committed capability evidence record, and none is committed for this capability")
	case r.SchemaVersion != contracts.CapabilityEvidenceRecordV2SchemaVersion20:
		return refuse(CodeGovernedEvidence, "the capability evidence record is of a version this core does not read")
	case r.Label != contracts.CapabilityEvidenceRecordV2LabelVALIDATED:
		return refuse(CodeGovernedEvidence, "the capability evidence record is not labelled VALIDATED: a synthetic record satisfies nothing on a real tenant")
	case string(r.CapabilityId) != capabilityID:
		return refuse(CodeGovernedEvidence, "the capability evidence record is for another capability")
	case r.RecordCommittedIn == nil || !committedRe.MatchString(*r.RecordCommittedIn):
		return refuse(CodeGovernedEvidence, "the capability evidence record is not committed")
	}
	if r.PackVersion == nil || *r.PackVersion != b.PackVersion || b.PackVersion == "" {
		return refuse(CodeGovernedEvidence, "the capability evidence record was gathered under another pack version")
	}
	if r.ConnectorId == nil || *r.ConnectorId != b.ConnectorID || b.ConnectorID == "" {
		return refuse(CodeGovernedEvidence, "the capability evidence record was gathered under another connector")
	}
	if r.ConnectorQualificationTier == nil || string(*r.ConnectorQualificationTier) != b.Tier || b.Tier == "" {
		return refuse(CodeGovernedEvidence, "the capability evidence record was gathered under another connector qualification tier")
	}
	if !enterGovernedSet(r.EvidenceToEnterGoverned) {
		return refuse(CodeGovernedEvidence, "the capability evidence record leaves a value of the evidence to enter GOVERNED unset")
	}
	return nil
}

func enterGovernedSet(e contracts.CapabilityEvidenceRecordV2EvidenceToEnterGoverned) bool {
	if e.IndependentScenarioCount == nil || *e.IndependentScenarioCount < 1 || blank(e.SelectionMethod) || blank(e.BoundMethod) || len(e.BlockingFailureClasses) == 0 {
		return false
	}
	for _, c := range e.BlockingFailureClasses {
		if strings.TrimSpace(c) == "" {
			return false
		}
	}
	return true
}

func blank(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

// carryEnterGoverned and carryRaiseAutonomy map a version 1 evidence block to version 2 field by field: version 2 names the count
// independent_scenario_count where version 1 named it independent_case_count, so the two structs are no longer convertible
// (contracts/README.md, capability-evidence-record.v2 migration note).
func carryEnterGoverned(o contracts.CapabilityEvidenceRecordV1EvidenceToEnterGoverned) contracts.CapabilityEvidenceRecordV2EvidenceToEnterGoverned {
	return contracts.CapabilityEvidenceRecordV2EvidenceToEnterGoverned{IndependentScenarioCount: o.IndependentCaseCount,
		SelectionMethod: o.SelectionMethod, BoundMethod: o.BoundMethod, BlockingFailureClasses: o.BlockingFailureClasses}
}

func carryRaiseAutonomy(o contracts.CapabilityEvidenceRecordV1EvidenceToRaiseAutonomyOrExposure) contracts.CapabilityEvidenceRecordV2EvidenceToRaiseAutonomyOrExposure {
	return contracts.CapabilityEvidenceRecordV2EvidenceToRaiseAutonomyOrExposure{IndependentScenarioCount: o.IndependentCaseCount,
		SelectionMethod: o.SelectionMethod, BoundMethod: o.BoundMethod, BlockingFailureClasses: o.BlockingFailureClasses}
}
