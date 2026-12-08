package connector

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// SignatureVerifier is what the gate's caller holds to check a record's signature: qualsig.Verifier, which can verify and cannot sign (A1024).
type SignatureVerifier interface {
	Verify(r *contracts.ConnectorQualificationRecordV1) error
}

// ErrUnsigned is a record whose signature did not verify, or that could not be checked.
var ErrUnsigned = errors.New("connector: qualification record is not signed by a key of this deployment")

// FromSigned is a RED STUB: it refuses everything. The green commit verifies the signature and then calls FromRecord (A953, A1024).
func FromSigned(SignatureVerifier, []byte, string, string) (*Qualification, error) {
	return nil, ErrUnsigned
}
