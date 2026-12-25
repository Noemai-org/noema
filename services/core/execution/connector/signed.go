package connector

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// SignatureVerifier is what the gate's caller holds to check a record's signature: qualsig.Verifier, which holds public keys, can verify and cannot sign (A1024, A2010). The signature is bound to
// the tenant the record is stored for, so the tenant is part of the question; an HMAC-signed record (the old form) never verifies.
type SignatureVerifier interface {
	Verify(tenantID string, r *contracts.ConnectorQualificationRecordV1) error
}

// ErrUnsigned is a record whose signature did not verify, or that could not be checked.
var ErrUnsigned = errors.New("connector: qualification record is not signed by a key of this deployment")

// FromSigned is where the signature is verified (A953, A1024): it reads the stored record bytes (the bytes of the qualification table), checks the signature with v and only then calls FromRecord,
// so an unsigned or forged record, or a valid one that names another connector or command, never becomes a Qualification. Every refusal is an error the caller treats as no qualification (tier C).
// A nil verifier refuses everything.
func FromSigned(v SignatureVerifier, tenantID string, raw []byte, wantConnector, wantCommand string) (*Qualification, error) {
	if v == nil {
		return nil, fmt.Errorf("%w: no verifier", ErrUnsigned)
	}
	var r contracts.ConnectorQualificationRecordV1
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("%w: not a qualification record", ErrRecord)
	}
	if err := v.Verify(tenantID, &r); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsigned, err)
	}
	return FromRecord(&r, wantConnector, wantCommand)
}
