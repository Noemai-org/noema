package anchor

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; INV-11, INV-21): the correction anchor. The anchor store is write-once, so an anchor that is well formed but wrong can never be deleted. A correction
// is a document of its own kind, appended under the same tenant prefix, that names the wrong anchor by key and version id, gives a reason and carries the Record key's signature. The checker
// reads it (here: its form); the verifier checks the signature and the key, because it holds the keys, and voids exactly the finding the correction names (record/verify). Nothing is deleted.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// CorrectionVersion is the version of the correction document.
const CorrectionVersion = 1

// MaxReasonRunes bounds the operator's reason. It is a bound on a text field, not a threshold of safety.
const MaxReasonRunes = 500

var (
	// versionIDRe is the shape of a store's object version ID: a token with no separator, so it can never name a path or a second object.
	versionIDRe = regexp.MustCompile(`\A[A-Za-z0-9._~-]{1,512}\z`)
	// keyNameRe is the name of an object under the tenant's prefix: one path segment, no slash.
	keyNameRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9._-]{0,200}\.json\z`)
	// signingKeyIDRe is a signing key ID, <identity>.ed25519.<version>.
	signingKeyIDRe = regexp.MustCompile(`\A[a-z][a-z0-9-]{0,62}\.ed25519\.[1-9][0-9]{0,8}\z`)
	sigRe          = regexp.MustCompile(`\A[0-9a-f]{128}\z`)
	correctionName = regexp.MustCompile(`\Acorrection-[0-9a-f]{32}\.json\z`)
)

const keyRoot = "anchors/v1/"

// Correction is the document. It names the wrong anchor by its key and its store version ID (the store keeps every version of a key, so the key alone is not enough).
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

// correctionBody is the document without its signature: the bytes the signature covers.
type correctionBody struct {
	Version        int    `json:"version"`
	TenantID       string `json:"tenant_id"`
	WrongKey       string `json:"wrong_key"`
	WrongVersionID string `json:"wrong_version_id"`
	Reason         string `json:"reason"`
	CorrectedAt    string `json:"corrected_at"`
	KeyID          string `json:"key_id"`
}

// FoundCorrection is a correction read from the store, with where it was found.
type FoundCorrection struct {
	Doc       Correction
	Key       string
	VersionID string
}

// validateBody refuses a document whose fields are not exactly what the operator action writes. It does not look at the signature.
func (c Correction) validateBody() error {
	switch {
	case c.Version != CorrectionVersion:
		return fmt.Errorf("%scorrection version %d is not %d", errPrefix, c.Version, CorrectionVersion)
	case !chain.ValidTenantID(c.TenantID):
		return errors.New(errPrefix + "the correction's tenant ID is not valid")
	case !strings.HasPrefix(c.WrongKey, TenantPrefix(c.TenantID)) || !keyNameRe.MatchString(strings.TrimPrefix(c.WrongKey, TenantPrefix(c.TenantID))) || strings.Contains(c.WrongKey, ".."):
		return errors.New(errPrefix + "the correction names an object that is not directly under its own tenant's prefix")
	case !versionIDRe.MatchString(c.WrongVersionID):
		return errors.New(errPrefix + "the correction's version ID is not a version ID")
	case !signingKeyIDRe.MatchString(c.KeyID):
		return errors.New(errPrefix + "the correction's key ID is not a signing key ID")
	}
	if err := checkReason(c.Reason); err != nil {
		return err
	}
	if t, err := time.Parse(stampLayout, c.CorrectedAt); err != nil || t.Format(stampLayout) != c.CorrectedAt {
		return errors.New(errPrefix + "corrected_at is not a UTC time to the second")
	}
	return nil
}

// checkReason refuses a reason that is empty, blank, longer than MaxReasonRunes, not UTF-8 or holding a control character (a newline included): plain text, one line.
func checkReason(r string) error {
	if !utf8.ValidString(r) || strings.TrimSpace(r) == "" || utf8.RuneCountInString(r) > MaxReasonRunes {
		return errors.New(errPrefix + "the reason must be 1 to 500 characters of plain text")
	}
	for _, c := range r {
		if unicode.IsControl(c) {
			return errors.New(errPrefix + "the reason holds a control character")
		}
	}
	return nil
}

// Validate refuses a document that is not exactly what the operator action writes, signature shape included.
func (c Correction) Validate() error {
	if err := c.validateBody(); err != nil {
		return err
	}
	if !sigRe.MatchString(c.Sig) {
		return errors.New(errPrefix + "the correction's signature is not 128 hex characters in lower letters")
	}
	return nil
}

// SigningBytes is the RFC 8785 form of the document without its signature: what the signature covers, after the domain tag (execution/signing.AnchorCorrectionTag).
func (c Correction) SigningBytes() ([]byte, error) {
	if err := c.validateBody(); err != nil {
		return nil, err
	}
	return crypto.CanonicalJSON(correctionBody{c.Version, c.TenantID, c.WrongKey, c.WrongVersionID, c.Reason, c.CorrectedAt, c.KeyID})
}

// Canonical is the RFC 8785 form of the signed document: the bytes that are stored.
func (c Correction) Canonical() ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return crypto.CanonicalJSON(c)
}

// Key is the object key of the correction: under the tenant's prefix, named by what it corrects. A second correction of the same version has the same key and is stored as a second version; the
// reason and the time are not in the name.
func (c Correction) Key() string {
	sum := sha256.Sum256([]byte(c.WrongKey + "\x00" + c.WrongVersionID))
	return TenantPrefix(c.TenantID) + "correction-" + hex.EncodeToString(sum[:16]) + ".json"
}

// IsCorrectionKey reports whether key has the shape of a correction's key: one segment under a tenant's prefix, named correction-<32 hex>.json. An object at such a key is read as a correction, and
// is a malformed object if it is not one.
func IsCorrectionKey(key string) bool {
	rest, ok := strings.CutPrefix(key, keyRoot)
	if !ok {
		return false
	}
	tenant, name, ok := strings.Cut(rest, "/")
	return ok && chain.ValidTenantID(tenant) && correctionName.MatchString(name)
}

// ParseCorrection reads a stored correction. It refuses unknown members and any bytes that are not the document's canonical form.
func ParseCorrection(b []byte) (Correction, error) {
	var c Correction
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Correction{}, fmt.Errorf("%sparse the correction: %w", errPrefix, err)
	}
	canon, err := c.Canonical()
	if err != nil {
		return Correction{}, err
	}
	if !bytes.Equal(canon, b) {
		return Correction{}, errors.New(errPrefix + "the bytes are not the canonical form of the correction")
	}
	return c, nil
}

// CorrectionRef is the object reference of the Record event that records a correction (REC-07, SECURITY_EVENT kind ANCHOR_CORRECTED, A2301 to A2306): "cor_" and the 32 hex characters of the
// correction's key, correction-<32 hex>.json. It is false for a key that has not the shape of a correction's key.
func CorrectionRef(key string) (string, bool) {
	if !IsCorrectionKey(key) {
		return "", false
	}
	name := key[strings.LastIndex(key, "/")+1:]
	return "cor_" + strings.TrimSuffix(strings.TrimPrefix(name, "correction-"), ".json"), true
}
