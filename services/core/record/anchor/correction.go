package anchor

import "errors"

// CorrectionVersion is the version of the correction document (REC-07, A2241).
const CorrectionVersion = 1

// Correction is the scaffold of the correction anchor.
type Correction struct {
	Version        int    `json:"version"`
	TenantID       string `json:"tenant_id"`
	WrongKey       string `json:"wrong_key"`
	WrongVersionID string `json:"wrong_version_id"`
	Reason         string `json:"reason"`
	CorrectedAt    string `json:"corrected_at"`
	KeyID          string `json:"key_id"`
	Sig            string `json:"sig"`
}

// FoundCorrection is a correction read from the store, with where it was found.
type FoundCorrection struct {
	Doc       Correction
	Key       string
	VersionID string
}

var errScaffold = errors.New(errPrefix + "the correction anchor is not built")

// Validate is the scaffold.
func (c Correction) Validate() error { return errScaffold }

// SigningBytes is the scaffold.
func (c Correction) SigningBytes() ([]byte, error) { return nil, errScaffold }

// Canonical is the scaffold.
func (c Correction) Canonical() ([]byte, error) { return nil, errScaffold }

// Key is the scaffold.
func (c Correction) Key() string { return "" }

// ParseCorrection is the scaffold.
func ParseCorrection([]byte) (Correction, error) { return Correction{}, errScaffold }

// IsCorrectionKey is the scaffold.
func IsCorrectionKey(string) bool { return false }
