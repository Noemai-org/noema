package proposalgateway

import (
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"context"
	"errors"
)

var errNotBuilt = errors.New("proposalgateway: not built")

// Security is a red stub.
func (j *RecordJournal) Security(context.Context, SecurityEvent) error { return errNotBuilt }

// RefusedSignature is a red stub.
func (j *RecordJournal) RefusedSignature(context.Context, string, string) (string, bool, error) {
	return "", false, errNotBuilt
}

// Progress is a red stub.
func (j *RecordJournal) Progress(context.Context, string, string) (Progress, error) {
	return Progress{}, errNotBuilt
}

// Hold is a red stub.
func (j *RecordJournal) Hold(context.Context, string, string) (func(), error) { return func() {}, nil }

// sigHash is the hash of a signature's bytes as received: the replay key (A1518).
func sigHash(sig []byte) string { return crypto.Hash(sig) }
