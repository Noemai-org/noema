package connector

import (
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrRecord is a qualification record the gate cannot read; the caller treats it as no qualification.
var ErrRecord = errors.New("connector: qualification record is not readable")

// FromRecord reads the gate's input from a signed connector qualification record (A864, A884). The signature is verified before this is called. It returns the tier the gate may act on and the
// instant the qualification stops counting: tier B holds only when the missing guarantees are NO_PER_ORIGINAL_RULE and UNFENCED_OTHER_WRITERS, tier A only with none, and anything else is tier C.
func FromRecord(r *contracts.ConnectorQualificationRecordV1, wantConnector, wantCommand string) (*Qualification, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: nil", ErrRecord)
	}
	if wantConnector == "" || wantCommand == "" {
		return nil, fmt.Errorf("%w: no wanted connector or command", ErrRecord)
	}
	if r.ConnectorId != wantConnector || r.Command != wantCommand {
		return nil, fmt.Errorf("%w: record is for another connector or command", ErrRecord)
	}
	exp, err := time.Parse(time.RFC3339, string(r.ValidUntil))
	if err != nil {
		return nil, fmt.Errorf("%w: valid_until", ErrRecord)
	}
	var tier Tier
	switch r.Tier {
	case contracts.ConnectorQualificationRecordV1TierA:
		tier = TierA
		if len(r.MissingGuarantees) > 0 {
			tier = TierC
		}
	case contracts.ConnectorQualificationRecordV1TierB:
		tier = TierB
		for _, m := range r.MissingGuarantees {
			if m != contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNOPERORIGINALRULE &&
				m != contracts.ConnectorQualificationRecordV1MissingGuaranteesItemUNFENCEDOTHERWRITERS {
				tier = TierC
			}
		}
	case contracts.ConnectorQualificationRecordV1TierC:
		tier = TierC
	default:
		return nil, fmt.Errorf("%w: tier", ErrRecord)
	}
	// A1041: an attestation that has lapsed drops the command to tier C, checked when the command is evaluated, so the qualification ends at the earliest of the window and each attestation's
	// expiry. An attestation never extends the window, and one whose expiry cannot be read is a record the gate refuses.
	if r.Attestations != nil {
		for _, a := range *r.Attestations {
			at, err := time.Parse(time.RFC3339, string(a.ExpiresAt))
			if err != nil {
				return nil, fmt.Errorf("%w: attestation expires_at", ErrRecord)
			}
			if at.Before(exp) {
				exp = at
			}
		}
	}
	return &Qualification{Tier: tier, ExpiresAt: exp}, nil
}
