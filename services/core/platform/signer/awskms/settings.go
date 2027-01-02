package awskms

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

var keyIDRe = regexp.MustCompile(`^([a-z][a-z-]*)\.ed25519\.([1-9][0-9]{0,5})$`)

// Settings are the settings of the backend. None has a default and none is in code: they come from a document the deployment supplies (AGENT-16, REQ-OPS-003).
type Settings struct {
	// Label says where the values come from. "SYNTHETIC" marks bench values, which a real tenant refuses.
	Label string
	// Region and Endpoint name the service. The endpoint is a setting, https and nothing else (A2146).
	Region, Endpoint string
	// Managed holds the deadline, attempts, backoff, message limit and credential age of the signer.
	Managed managed.Settings
	// DeletionWindowDays is the pending window a retired key is scheduled for deletion with.
	DeletionWindowDays int
	// RotationCredentials is the mounted file of the rotation principal (the control plane: it cannot sign).
	RotationCredentials string
	// Identities maps each power's identity to the mounted credential file of its principal: one provider identity per power (A2015).
	Identities map[string]string
	// Keys maps each key ID to its one provider key: one provider key per key version (A2015).
	Keys map[string]string
}

type settingsDocument struct {
	SchemaVersion       *string           `json:"schema_version"`
	Label               *string           `json:"label"`
	Region              *string           `json:"region"`
	Endpoint            *string           `json:"endpoint"`
	CallTimeoutMS       *int64            `json:"call_timeout_ms"`
	Attempts            *int              `json:"attempts"`
	BackoffMS           *int64            `json:"backoff_ms"`
	MaxMessageBytes     *int              `json:"max_message_bytes"`
	CredentialMaxAge    *int64            `json:"credential_max_age_s"`
	DeletionWindowDays  *int              `json:"deletion_window_days"`
	RotationCredentials *string           `json:"rotation_credentials"`
	Identities          map[string]string `json:"identities"`
	Keys                map[string]string `json:"keys"`
}

// LoadSettings reads the settings from a document. The document is strict: every member is required, an unknown member, a duplicate, a value of zero or less, trailing data and an empty label are
// errors, and so is anything that would let one key serve two versions or one principal serve two powers.
func LoadSettings(data []byte) (Settings, error) {
	bad := errors.New(errPrefix + "the settings document is not valid")
	if hasDuplicateMember(data) {
		return Settings{}, bad
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d settingsDocument
	if err := dec.Decode(&d); err != nil {
		return Settings{}, bad
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Settings{}, errors.New(errPrefix + "the settings document has data after its end")
	}
	switch {
	case d.SchemaVersion == nil || *d.SchemaVersion != documentVersion:
		return Settings{}, errors.New(errPrefix + "the settings document has no supported schema_version")
	case d.Label == nil || *d.Label == "":
		return Settings{}, errors.New(errPrefix + "the settings document needs a label")
	case d.Region == nil || d.Endpoint == nil || d.CallTimeoutMS == nil || d.Attempts == nil || d.BackoffMS == nil || d.MaxMessageBytes == nil || d.CredentialMaxAge == nil ||
		d.DeletionWindowDays == nil || d.RotationCredentials == nil || d.Identities == nil || d.Keys == nil:
		return Settings{}, errors.New(errPrefix + "every setting is required and none has a default")
	}
	s := Settings{Label: *d.Label, Region: *d.Region, Endpoint: *d.Endpoint, DeletionWindowDays: *d.DeletionWindowDays, RotationCredentials: *d.RotationCredentials, Identities: d.Identities, Keys: d.Keys,
		Managed: managed.Settings{Label: *d.Label, CallTimeout: time.Duration(*d.CallTimeoutMS) * time.Millisecond, Attempts: *d.Attempts, Backoff: time.Duration(*d.BackoffMS) * time.Millisecond,
			MaxMessageBytes: *d.MaxMessageBytes, CredentialMaxAge: time.Duration(*d.CredentialMaxAge) * time.Second}}
	if err := s.check(); err != nil {
		return Settings{}, err
	}
	return s, nil
}

func (s Settings) check() error {
	if !managed.ValidRegion(s.Region) {
		return errors.New(errPrefix + "the region is not a region name")
	}
	if _, err := managed.ValidEndpoint(s.Endpoint); err != nil {
		return err
	}
	if err := s.Managed.Validate(); err != nil {
		return err
	}
	if s.DeletionWindowDays < 1 {
		return errors.New(errPrefix + "the deletion window is above zero: there is no default")
	}
	if len(s.Identities) == 0 || len(s.Keys) == 0 {
		return errors.New(errPrefix + "at least one identity and one key are required")
	}
	files := map[string]bool{}
	if !filepath.IsAbs(s.RotationCredentials) {
		return errors.New(errPrefix + "the rotation credential file is an absolute path")
	}
	files[s.RotationCredentials] = true
	for id, f := range s.Identities {
		if id == "rotation" || !regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(id) || !filepath.IsAbs(f) || files[f] {
			return errors.New(errPrefix + "an identity needs its own absolute credential file, and is not the rotation principal")
		}
		files[f] = true
	}
	refs := map[string]bool{}
	for keyID, ref := range s.Keys {
		m := keyIDRe.FindStringSubmatch(keyID)
		if m == nil {
			return errors.New(errPrefix + "a key ID is not <identity>.ed25519.<N>")
		}
		if _, ok := s.Identities[m[1]]; !ok {
			return errors.New(errPrefix + "a key belongs to an identity with no credential file")
		}
		if ref == "" || len(ref) > 2048 || IsAlias(ref) || refs[ref] {
			return errors.New(errPrefix + "a key version needs its own provider key, never an alias")
		}
		refs[ref] = true
	}
	return nil
}

// IsAlias is true for an alias name or an alias ARN: an alias can be re-pointed at another key, so it is never a key reference (design note §2.2).
func IsAlias(ref string) bool {
	return strings.HasPrefix(ref, "alias/") || strings.Contains(ref, ":alias/")
}

// Newest is the key ID and provider key of the highest key version of an identity, or "" when it has none.
func (s Settings) Newest(identity string) (keyID, ref string) {
	best := 0
	for id, r := range s.Keys {
		m := keyIDRe.FindStringSubmatch(id)
		if m == nil || m[1] != identity {
			continue
		}
		if n, _ := strconv.Atoi(m[2]); n > best {
			best, keyID, ref = n, id, r
		}
	}
	return keyID, ref
}

// CredentialFile is the mounted credential file of the power that owns the key ID.
func (s Settings) CredentialFile(keyID string) (string, bool) {
	m := keyIDRe.FindStringSubmatch(keyID)
	if m == nil {
		return "", false
	}
	if _, ok := s.Keys[keyID]; !ok {
		return "", false
	}
	f, ok := s.Identities[m[1]]
	return f, ok
}

// KeyIDs are the key IDs of the settings, in order.
func (s Settings) KeyIDs() []string {
	out := make([]string, 0, len(s.Keys))
	for id := range s.Keys {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
