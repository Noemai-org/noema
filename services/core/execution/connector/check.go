package connector

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrInconsistent is a record the ops route refuses to sign: its shape, window or tier does not agree with the evidence the record itself carries.
var ErrInconsistent = errors.New("connector: the qualification record is not consistent with its evidence")

var (
	connectorIDRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)
	commandRe     = regexp.MustCompile(`^[a-z][a-z0-9_.]{1,63}$`)
	hashRe        = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	timestampRe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
	principalRe   = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
)

func inconsistent(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInconsistent, fmt.Sprintf(format, a...))
}

func instant(s string) (time.Time, error) {
	if !timestampRe.MatchString(s) {
		return time.Time{}, errors.New("not a UTC RFC 3339 instant")
	}
	return time.Parse(time.RFC3339Nano, s)
}

// Check is what the ops route runs before it signs a record (A884, A1020, A1024; INV-34). The signer is the root of every tier, so a record the evidence does not support is refused before
// it is signed: the claimed tier may be lower than the evidence supports, never higher. It checks the patterns of the contract (the Go types do not), the window against the injected
// clock (qualified no later than now, valid_until after both qualified_at and now) and the tier rules of A884 over missing_guarantees, the absence conditions and the attestations. It
// reads no signature and adds no tier.
func Check(r *contracts.ConnectorQualificationRecordV1, now time.Time) error {
	if r == nil {
		return inconsistent("no record")
	}
	if r.SchemaVersion != "1.0" && r.SchemaVersion != "1.1" && r.SchemaVersion != safetySchema {
		return inconsistent("unknown schema version")
	}
	if r.SafetyChecksPassed != nil && r.SchemaVersion != safetySchema {
		return inconsistent("safety_checks_passed belongs to a 1.2 record")
	}
	if safetyFailed(r) && r.Tier != contracts.ConnectorQualificationRecordV1TierC {
		return inconsistent("a record with a failed safety check is tier C")
	}
	if !connectorIDRe.MatchString(r.ConnectorId) || !commandRe.MatchString(r.Command) || !hashRe.MatchString(string(r.KitRunSha256)) {
		return inconsistent("connector_id, command or kit_run_sha256 is outside the contract's pattern")
	}
	qualifiedAt, err := instant(string(r.QualifiedAt))
	if err != nil {
		return inconsistent("qualified_at: %v", err)
	}
	validUntil, err := instant(string(r.ValidUntil))
	if err != nil {
		return inconsistent("valid_until: %v", err)
	}
	if !validUntil.After(qualifiedAt) || qualifiedAt.After(now) || !validUntil.After(now) {
		return inconsistent("the window is not a window that holds now")
	}
	if r.Attestations != nil {
		if r.SchemaVersion == "1.0" || r.Tier == contracts.ConnectorQualificationRecordV1TierA {
			return inconsistent("an attestation belongs to a record of 1.1 or later and never to tier A")
		}
		for _, a := range *r.Attestations {
			if !principalRe.MatchString(string(a.AttestedBy)) {
				return inconsistent("an attestation names no principal")
			}
			if _, err := instant(string(a.AttestedAt)); err != nil {
				return inconsistent("attested_at: %v", err)
			}
			if _, err := instant(string(a.ExpiresAt)); err != nil {
				return inconsistent("an attestation's expires_at: %v", err)
			}
		}
	}
	switch r.Tier {
	case contracts.ConnectorQualificationRecordV1TierC:
		return nil
	case contracts.ConnectorQualificationRecordV1TierA:
		if len(r.MissingGuarantees) > 0 {
			return inconsistent("tier A has no missing guarantee")
		}
		if !r.AbsenceConditions.ReadYourWrites && r.AbsenceConditions.LagBoundSeconds == nil {
			return inconsistent("tier A needs read-your-writes or a declared lag bound")
		}
	case contracts.ConnectorQualificationRecordV1TierB:
		for _, m := range r.MissingGuarantees {
			if m != contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNOPERORIGINALRULE &&
				m != contracts.ConnectorQualificationRecordV1MissingGuaranteesItemUNFENCEDOTHERWRITERS {
				return inconsistent("tier B allows only NO_PER_ORIGINAL_RULE and UNFENCED_OTHER_WRITERS to be missing")
			}
		}
	default:
		return inconsistent("tier is not A, B or C")
	}
	if r.AbsenceConditions.DedupWindowSeconds <= r.AbsenceConditions.RetryHorizonSeconds {
		return inconsistent("the dedup window must exceed the retry horizon for tier A or B")
	}
	return nil
}
