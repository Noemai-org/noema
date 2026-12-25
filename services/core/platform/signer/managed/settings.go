package managed

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
)

const settingsSchemaVersion = "1.0"

// Settings are the numbers of the managed signer. None has a default and none is in code: they come from a document the deployment supplies, and the Founder's and the engineering lead's values go into
// it (AGENT-16, REQ-OPS-003). A value of zero or less is refused, so a missing value cannot become "no deadline" or "no limit".
type Settings struct {
	// Label says where the values come from. "SYNTHETIC" marks bench values, which a real tenant refuses.
	Label string
	// CallTimeout is the deadline of one request to the service.
	CallTimeout time.Duration
	// Attempts is how many requests one signature may take, the first included: at least one.
	Attempts int
	// Backoff is the pause between two attempts.
	Backoff time.Duration
	// MaxMessageBytes is the largest message the service accepts; a larger one is refused before it is sent.
	MaxMessageBytes int
	// CredentialMaxAge is the longest a credential may be valid for, for a real tenant.
	CredentialMaxAge time.Duration
}

type settingsDocument struct {
	SchemaVersion    *string `json:"schema_version"`
	Label            *string `json:"label"`
	CallTimeoutMS    *int64  `json:"call_timeout_ms"`
	Attempts         *int    `json:"attempts"`
	BackoffMS        *int64  `json:"backoff_ms"`
	MaxMessageBytes  *int    `json:"max_message_bytes"`
	CredentialMaxAge *int64  `json:"credential_max_age_s"`
}

// LoadSettings reads the settings from a document. The document is strict: every member is required, an unknown member, a value of zero or less, trailing data and an empty label are errors.
func LoadSettings(data []byte) (Settings, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d settingsDocument
	if err := dec.Decode(&d); err != nil {
		return Settings{}, errors.New(errPrefix + "the settings document is not valid")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Settings{}, errors.New(errPrefix + "the settings document has data after its end")
	}
	switch {
	case d.SchemaVersion == nil || *d.SchemaVersion != settingsSchemaVersion:
		return Settings{}, errors.New(errPrefix + "the settings document has no supported schema_version")
	case d.Label == nil || *d.Label == "":
		return Settings{}, errors.New(errPrefix + "the settings document needs a label")
	case d.CallTimeoutMS == nil || d.Attempts == nil || d.BackoffMS == nil || d.MaxMessageBytes == nil || d.CredentialMaxAge == nil:
		return Settings{}, errors.New(errPrefix + "every setting is required and none has a default")
	}
	s := Settings{Label: *d.Label, CallTimeout: time.Duration(*d.CallTimeoutMS) * time.Millisecond, Attempts: *d.Attempts, Backoff: time.Duration(*d.BackoffMS) * time.Millisecond,
		MaxMessageBytes: *d.MaxMessageBytes, CredentialMaxAge: time.Duration(*d.CredentialMaxAge) * time.Second}
	if err := s.check(); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// Validate is nil when every setting is above zero: there is no default.
func (s Settings) Validate() error { return s.check() }

func (s Settings) check() error {
	if s.CallTimeout <= 0 || s.Attempts < 1 || s.Backoff <= 0 || s.MaxMessageBytes < 1 || s.CredentialMaxAge <= 0 {
		return errors.New(errPrefix + "every setting must be above zero: there is no default")
	}
	return nil
}
