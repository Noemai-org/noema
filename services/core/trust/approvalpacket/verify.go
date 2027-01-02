package approvalpacket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

var (
	// ErrPacketMajor is a stored text whose schema_version is not a major this build reads (2, 3 or 4), or is not a version at all.
	ErrPacketMajor = errors.New("approvalpacket: the packet's major version is unknown")
	// ErrPacketHash is a stored text that is not the canonical text its stored hash names, under the shape its own major gives it.
	ErrPacketHash = errors.New("approvalpacket: the stored text does not hash to the stored hash")
	// ErrPacketTenant is a packet that belongs to another tenant than the reader's.
	ErrPacketTenant = errors.New("approvalpacket: the packet is another tenant's")
)

var (
	reStoredHash = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
	reMajor      = regexp.MustCompile(`\A([0-9]+)\.[0-9]+\z`)
)

// Verified is a stored packet that passed Verify: the major it was read under and its hash.
type Verified struct {
	Major int
	Hash  string
}

// Verify reads a stored packet of any major this build holds (2, 3 and 4; A2224(b)): stored data is immutable, so a version 3 packet is still read under version 3 and re-hashes to the hash it
// was bound under (INV-25), and a version 4 packet is read under version 4's own, stricter shape. The reader refuses an unknown major, a text that is not the exact text the stored hash names,
// a text that is not in the canonical form (the form is the one that was hashed on write), and a packet of another tenant. It decides nothing about what to show.
func Verify(text, storedHash, tenant string) (Verified, error) {
	if !reStoredHash.MatchString(storedHash) {
		return Verified{}, fmt.Errorf("%w: the stored hash is malformed", ErrPacketHash)
	}
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal([]byte(text), &head); err != nil {
		return Verified{}, fmt.Errorf("%w: no readable schema_version", ErrPacketMajor)
	}
	m := reMajor.FindStringSubmatch(head.SchemaVersion)
	if m == nil {
		return Verified{}, fmt.Errorf("%w: %q", ErrPacketMajor, head.SchemaVersion)
	}
	sum := sha256.Sum256([]byte(text))
	if "sha256:"+hex.EncodeToString(sum[:]) != storedHash {
		return Verified{}, ErrPacketHash
	}
	var (
		packetFor string
		canonical string
		err       error
	)
	switch m[1] {
	case "2":
		packetFor, canonical, err = decodeAs(text, m[1], func(p contracts.ApprovalPacketV2) string { return string(p.TenantId) }, nil)
	case "3":
		packetFor, canonical, err = decodeAs(text, m[1], func(p contracts.ApprovalPacketV3) string { return string(p.TenantId) }, nil)
	case "4":
		packetFor, canonical, err = decodeAs(text, m[1], func(p contracts.ApprovalPacketV4) string { return string(p.TenantId) }, v4Text)
	default:
		return Verified{}, fmt.Errorf("%w: major %s", ErrPacketMajor, m[1])
	}
	if err != nil {
		return Verified{}, err
	}
	if tenant == "" || packetFor != tenant {
		return Verified{}, ErrPacketTenant
	}
	if canonical != text {
		return Verified{}, fmt.Errorf("%w: not the canonical form", ErrPacketHash)
	}
	major, err := strconv.Atoi(m[1])
	if err != nil {
		return Verified{}, fmt.Errorf("%w: major %s", ErrPacketMajor, m[1])
	}
	return Verified{Major: major, Hash: storedHash}, nil
}

// decodeAs decodes the text under one major's own generated shape (unknown members and the shape's patterns refuse), and gives the tenant it names and its canonical re-encoding.
func decodeAs[P contracts.ApprovalPacketV2 | contracts.ApprovalPacketV3 | contracts.ApprovalPacketV4](text, major string, tenantOf func(P) string, extra func(P) error) (string, string, error) {
	var p P
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		return "", "", fmt.Errorf("%w: major %s: %v", ErrPacketHash, major, err)
	}
	if extra != nil {
		if err := extra(p); err != nil {
			return "", "", err
		}
	}
	canon, err := canonicalText(p)
	if err != nil {
		return "", "", err
	}
	return tenantOf(p), canon, nil
}

func canonicalText(p any) (string, error) {
	canon, err := crypto.CanonicalJSON(p)
	if err != nil {
		return "", fmt.Errorf("approvalpacket: canonical form: %w", err)
	}
	return string(canon), nil
}
