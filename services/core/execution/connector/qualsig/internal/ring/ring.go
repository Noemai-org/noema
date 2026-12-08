// Package ring is the connector qualification key ring and the signed message (A1024; REQ-OPS-006, REQ-SEC-005; INV-34, INV-29). RED STUB: it compiles and does nothing, so the tests of
// qualsig, qualsig/sign and connector.FromSigned fail for the missing feature and not for a missing symbol. The green commit replaces it.
package ring

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Domain, EnvKeyDir and EnvKeyMaxActive are empty in the stub: the label and the setting names are A1024's and come with the green commit.
const (
	Domain          = ""
	EnvKeyDir       = ""
	EnvKeyMaxActive = ""
)

var (
	// ErrConfig marks a missing or malformed setting.
	ErrConfig = errors.New("qualification keys: not built")
	// ErrKeys marks a key directory that cannot be used.
	ErrKeys = errors.New("qualification keys: not built")
	// ErrMessage marks a record that has no signed form.
	ErrMessage = errors.New("qualification keys: not built")
)

// Ring holds no key in the stub.
type Ring struct{}

// Settings always refuses in the stub.
func Settings(func(string) string) (string, int, error) { return "", 0, ErrConfig }

// Load always refuses in the stub.
func Load(string, int) (*Ring, error) { return nil, ErrKeys }

// Newest is empty in the stub.
func (r *Ring) Newest() string { return "" }

// Sign always refuses in the stub.
func (r *Ring) Sign(string, []byte) (string, error) { return "", ErrKeys }

// Verify always refuses in the stub.
func (r *Ring) Verify(string, []byte, string) bool { return false }

// Message always refuses in the stub.
func Message(contracts.ConnectorQualificationRecordV1, string) ([]byte, error) {
	return nil, ErrMessage
}
