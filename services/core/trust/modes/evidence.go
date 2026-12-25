package modes

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

// GovernedBasis is what the composition knows about a capability that a GOVERNED setting rests on: the committed capability evidence record (nil when none is committed), and the pack version, the
// connector and the connector's qualified tier the capability runs under now. The operator supplies none of it: the request has no such member, and the composition reads it from committed data.
type GovernedBasis struct {
	Evidence    *contracts.CapabilityEvidenceRecordV1
	PackVersion string
	ConnectorID string
	Tier        string
	// PacksBound is how many packs the tenant is bound to (tenant_pack_set). 0 and 1 are one pack; more than one refuses GOVERNED until a design note (A1792 (e)).
	PacksBound int
	// Custody is what the composition and the live status say about the key custody GOVERNED rests on (SEC-24; A1894, A2017): managed signers, a rotation in force, current anchors. The zero value is a
	// refusal on a real tenant, so a composition that supplies nothing never passes. It is never read from a request.
	Custody keycustody.Inputs
}

var (
	waiverRe    = regexp.MustCompile(`^DEC-[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9][a-z0-9-]{0,120}$`)
	committedRe = regexp.MustCompile(`^([0-9a-f]{7,40}|DEC-[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9][a-z0-9-]{0,120})$`)
	packRe      = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`)
	connectorRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)
)

// ParseEvidenceRecord reads a capability evidence record (contracts/schemas/capability-evidence-record.v1.json) strictly: an unknown or repeated member, a missing member, a null where the
// contract has none, an enum value outside its set, a pattern that does not match and any text after the document are refused. The empty template parses; it never counts (CheckGoverned).
func ParseEvidenceRecord(raw []byte) (contracts.CapabilityEvidenceRecordV1, error) {
	var r contracts.CapabilityEvidenceRecordV1
	if err := json.Unmarshal(raw, &r); err != nil {
		return contracts.CapabilityEvidenceRecordV1{}, fmt.Errorf("modes: the evidence record: %w", err)
	}
	for _, c := range []struct {
		name string
		re   *regexp.Regexp
		v    *string
	}{{"pack_version", packRe, r.PackVersion}, {"connector_id", connectorRe, r.ConnectorId}, {"founder_waiver", waiverRe, r.FounderWaiver}, {"record_committed_in", committedRe, r.RecordCommittedIn}} {
		if c.v != nil && !c.re.MatchString(*c.v) {
			return contracts.CapabilityEvidenceRecordV1{}, fmt.Errorf("modes: the evidence record: %s is not in the contract's form", c.name)
		}
	}
	return r, nil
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
	case r.SchemaVersion != contracts.CapabilityEvidenceRecordV1SchemaVersion10:
		return refuse(CodeGovernedEvidence, "the capability evidence record is of a version this core does not read")
	case r.Label != contracts.CapabilityEvidenceRecordV1LabelVALIDATED:
		return refuse(CodeGovernedEvidence, "the capability evidence record is not labelled VALIDATED: a synthetic record satisfies nothing on a real tenant")
	case string(r.CapabilityId) != capabilityID:
		return refuse(CodeGovernedEvidence, "the capability evidence record is for another capability")
	case r.RecordCommittedIn == nil || !committedRe.MatchString(*r.RecordCommittedIn):
		return refuse(CodeGovernedEvidence, "the capability evidence record is not committed")
	}
	if r.FounderWaiver != nil {
		// A1792 (d), A1895: the committed D-25 capability evidence record is the only route to GOVERNED on a real tenant, and a record that carries a `founder_waiver` is not one.
		return refuse(CodeGovernedEvidence, "GOVERNED on a real tenant needs the committed capability evidence record; there is no waiver route")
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
	return CustodyRefusal(false, b)
}

// CustodyRefusal is the key-custody part of GOVERNED (A1894, A2017): nil, or a refusal wrapping the missing part (keycustody.ErrNotManaged, ErrNoRotation or ErrNotAnchored), which names no value. It is the
// only place the custody is judged: CheckGoverned calls it at the set-time and the grant gate calls it at issuance, so the two cannot differ. A synthetic tenant is not touched.
func CustodyRefusal(synthetic bool, b GovernedBasis) error {
	if err := keycustody.Refusal(synthetic, b.Custody); err != nil {
		return &Refusal{Code: CodeGovernedEvidence, Reason: "GOVERNED on a real tenant needs " + err.Error(), cause: err}
	}
	return nil
}

func enterGovernedSet(e contracts.CapabilityEvidenceRecordV1EvidenceToEnterGoverned) bool {
	if e.IndependentCaseCount == nil || *e.IndependentCaseCount < 1 || blank(e.SelectionMethod) || blank(e.BoundMethod) || len(e.BlockingFailureClasses) == 0 {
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
