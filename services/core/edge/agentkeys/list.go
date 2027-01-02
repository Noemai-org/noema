package agentkeys

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// Reason is why a list is INVALID: one value of record-event.v6's AgentKeyListInvalidReason. It is for operators only and is never shown to an agent
// (OD-P-228 point 5).
type Reason string

const (
	ReasonMissing             Reason = "MISSING"
	ReasonUnreadable          Reason = "UNREADABLE"
	ReasonTooLarge            Reason = "TOO_LARGE"
	ReasonUnparsable          Reason = "UNPARSABLE"
	ReasonSchemaInvalid       Reason = "SCHEMA_INVALID"
	ReasonDuplicateID         Reason = "DUPLICATE_ID"
	ReasonDanglingKey         Reason = "DANGLING_KEY"
	ReasonKeyInvalid          Reason = "KEY_INVALID"
	ReasonCountExceeded       Reason = "COUNT_EXCEEDED"
	ReasonTenantMismatch      Reason = "TENANT_MISMATCH"
	ReasonGenerationNotHigher Reason = "GENERATION_NOT_HIGHER" // a reload whose generation is not above the VALID one (A1556; BEN-39 P4)
)

// Reasons lists every Reason; a test holds it equal to the contract's enum.
func Reasons() []Reason {
	return []Reason{ReasonMissing, ReasonUnreadable, ReasonTooLarge, ReasonUnparsable, ReasonSchemaInvalid, ReasonDuplicateID, ReasonDanglingKey,
		ReasonKeyInvalid, ReasonCountExceeded, ReasonTenantMismatch, ReasonGenerationNotHigher}
}

// InvalidError is the one error of a list that cannot be used. It names the reason and nothing of the document.
type InvalidError struct{ Reason Reason }

func (e *InvalidError) Error() string {
	return "agentkeys: the key list is INVALID: " + string(e.Reason)
}

func invalid(r Reason) error { return &InvalidError{Reason: r} }

// Bounds are the A1518 limits a list is read with. Every one is required.
type Bounds struct {
	FileSizeCap    int64
	MaxKeys        int
	MaxDelegations int
}

func (b Bounds) set() bool { return b.FileSizeCap > 0 && b.MaxKeys > 0 && b.MaxDelegations > 0 }

// ErrBoundsUnset is a programming error: a list was read with a zero bound.
var ErrBoundsUnset = errors.New("agentkeys: the bounds are not set")

// Key is one agent key: the kid, the one agent it identifies, and its ES256 public key.
type Key struct {
	Kid     string
	AgentID string
	Public  *ecdsa.PublicKey
}

// Delegation is one link: PrincipalID lets the agent holding Kid propose the capabilities it covers until ExpiresAt. There is no parent (A1518 (d)).
type Delegation struct {
	ID          string
	PrincipalID string
	Kid         string
	ExpiresAt   time.Time
	caps        map[string]bool
}

// Covers reports whether capability is inside the delegation's ceiling. Trust still decides the action (A1490 D2: a delegation only narrows).
func (d Delegation) Covers(capability string) bool { return d.caps[capability] }

// List is one tenant's VALID list. It is immutable once built.
type List struct {
	tenant     string
	generation int64
	digest     string
	keys       map[string]Key
	dlgs       map[string]Delegation
}

func (l *List) Tenant() string       { return l.tenant }
func (l *List) Generation() int64    { return l.generation }
func (l *List) Digest() string       { return l.digest } // SHA-256 of the exact bytes read: a change detector, never an authority
func (l *List) KeyCount() int        { return len(l.keys) }
func (l *List) DelegationCount() int { return len(l.dlgs) }

// Key returns the key with kid; an absent kid is revoked (OD-P-228: revocation is the absence of the entry).
func (l *List) Key(kid string) (Key, bool) {
	k, ok := l.keys[kid]
	return k, ok
}

// Delegation returns the delegation with id; an absent one is revoked.
func (l *List) Delegation(id string) (Delegation, bool) {
	d, ok := l.dlgs[id]
	return d, ok
}

// The patterns of common.v3 the generated types do not check. A test holds each equal to the contract's.
var (
	tenantRe     = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	kidRe        = regexp.MustCompile(`^agk_[0-9A-Za-z]{2,32}$`)
	agentRe      = regexp.MustCompile(`^agt_[0-9A-Za-z]{2,32}$`)
	delegationRe = regexp.MustCompile(`^dlg_[0-9A-Za-z]{2,32}$`)
	principalRe  = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	capabilityRe = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	versionRe    = regexp.MustCompile(`^1\.[0-9]+$`)
	pemRe        = regexp.MustCompile(`^-----BEGIN PUBLIC KEY-----\n[A-Za-z0-9+/=\n]+-----END PUBLIC KEY-----\n?$`)
	timestampRe  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
)

// maxPEM is agent-key-list.v1's maxLength of public_key_pem.
const maxPEM = 1000

// Patterns returns the contract definition each loader pattern mirrors.
func Patterns() map[string]string {
	return map[string]string{"TenantId": tenantRe.String(), "AgentKeyId": kidRe.String(), "AgentId": agentRe.String(), "DelegationId": delegationRe.String(),
		"PrincipalId": principalRe.String(), "PackId": capabilityRe.String()}
}

// ReadFile reads one tenant's list at path, at most FileSizeCap+1 bytes (A1518: a read limit, not a stat, so a growing or swapped file cannot pass the
// cap), and parses it. A missing file is MISSING; any other read failure is UNREADABLE.
func ReadFile(path, tenant string, b Bounds) (*List, error) {
	if !b.set() {
		return nil, ErrBoundsUnset
	}
	raw, err := readLimited(path, b.FileSizeCap)
	if err != nil {
		return nil, err
	}
	return Parse(raw, tenant, b)
}

// readLimited returns at most cap+1 bytes of the file; more than cap is TOO_LARGE.
func readLimited(path string, cap int64) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is a key list file the operator names in configuration; read within a size bound
	if errors.Is(err, fs.ErrNotExist) {
		return nil, invalid(ReasonMissing)
	}
	if err != nil {
		return nil, invalid(ReasonUnreadable)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, cap+1))
	if err != nil {
		return nil, invalid(ReasonUnreadable)
	}
	if int64(len(raw)) > cap {
		return nil, invalid(ReasonTooLarge)
	}
	return raw, nil
}

// Parse builds a VALID list from the exact bytes of one tenant's file, or returns an *InvalidError. Nothing of a refused document is kept.
func Parse(raw []byte, tenant string, b Bounds) (*List, error) {
	if !b.set() {
		return nil, ErrBoundsUnset
	}
	if int64(len(raw)) > b.FileSizeCap {
		return nil, invalid(ReasonTooLarge)
	}
	if !wellFormed(raw) {
		return nil, invalid(ReasonUnparsable)
	}
	var d contracts.AgentKeyListV1
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, invalid(ReasonSchemaInvalid)
	}
	if err := checkShape(d); err != nil {
		return nil, err
	}
	if string(d.TenantId) != tenant {
		return nil, invalid(ReasonTenantMismatch)
	}
	if len(d.Keys) > b.MaxKeys || len(d.Delegations) > b.MaxDelegations {
		return nil, invalid(ReasonCountExceeded)
	}
	l := &List{tenant: tenant, generation: d.Generation, digest: crypto.Hash(raw), keys: make(map[string]Key, len(d.Keys)), dlgs: make(map[string]Delegation, len(d.Delegations))}
	publics := make(map[string]bool, len(d.Keys)) // the DER of each public key: one key names one kid (SR on noema#1581)
	for _, k := range d.Keys {
		if _, dup := l.keys[string(k.Kid)]; dup {
			return nil, invalid(ReasonDuplicateID)
		}
		pub, err := session.ParsePublicKeyPEM([]byte(k.PublicKeyPem))
		if err != nil {
			return nil, invalid(ReasonKeyInvalid)
		}
		der, err := x509.MarshalPKIXPublicKey(pub)
		if err != nil {
			return nil, invalid(ReasonKeyInvalid)
		}
		if publics[string(der)] {
			return nil, invalid(ReasonDuplicateID)
		}
		publics[string(der)] = true
		l.keys[string(k.Kid)] = Key{Kid: string(k.Kid), AgentID: string(k.AgentId), Public: pub}
	}
	for _, g := range d.Delegations {
		if _, dup := l.dlgs[string(g.DelegationId)]; dup {
			return nil, invalid(ReasonDuplicateID)
		}
		if _, ok := l.keys[string(g.Kid)]; !ok {
			return nil, invalid(ReasonDanglingKey)
		}
		exp, err := time.Parse(time.RFC3339Nano, string(g.ExpiresAt))
		if err != nil {
			return nil, invalid(ReasonSchemaInvalid)
		}
		caps := make(map[string]bool, len(g.Capabilities))
		for _, c := range g.Capabilities {
			caps[string(c)] = true
		}
		l.dlgs[string(g.DelegationId)] = Delegation{ID: string(g.DelegationId), PrincipalID: string(g.PrincipalId), Kid: string(g.Kid), ExpiresAt: exp.UTC(), caps: caps}
	}
	return l, nil
}

// checkShape holds what agent-key-list.v1 says and the generated type does not check: the version, the patterns, the generation and the
// capability list (non-empty, unique).
func checkShape(d contracts.AgentKeyListV1) error {
	if !versionRe.MatchString(d.SchemaVersion) || d.Generation < 1 || !tenantRe.MatchString(string(d.TenantId)) || d.Keys == nil || d.Delegations == nil {
		return invalid(ReasonSchemaInvalid)
	}
	for _, k := range d.Keys {
		if !kidRe.MatchString(string(k.Kid)) || !agentRe.MatchString(string(k.AgentId)) || k.Alg != "ES256" || !pemRe.MatchString(k.PublicKeyPem) || len(k.PublicKeyPem) > maxPEM ||
			longDigitRun(string(k.Kid)) || longDigitRun(string(k.AgentId)) {
			return invalid(ReasonSchemaInvalid)
		}
	}
	for _, g := range d.Delegations {
		if !delegationRe.MatchString(string(g.DelegationId)) || !principalRe.MatchString(string(g.PrincipalId)) || !kidRe.MatchString(string(g.Kid)) ||
			!timestampRe.MatchString(string(g.ExpiresAt)) || len(g.Capabilities) == 0 || longDigitRun(string(g.DelegationId)) || longDigitRun(string(g.Kid)) {
			return invalid(ReasonSchemaInvalid)
		}
		seen := make(map[string]bool, len(g.Capabilities))
		for _, c := range g.Capabilities {
			if !capabilityRe.MatchString(string(c)) || seen[string(c)] {
				return invalid(ReasonSchemaInvalid)
			}
			seen[string(c)] = true
		}
	}
	return nil
}

// longDigitRun reports whether id holds more than payloadguard.Limit digits in a row (A2051, A1985). The patterns above admit only ASCII letters and digits, so
// a run is a run of ASCII digits. The limit is the Record guard's own constant, read and never restated; the guard itself is unchanged (A2052). These IDs are the
// tenant's, not the core's, so no ID shape is exempt: a ULID-shaped ID with a long run is refused here although the guard would exempt the shape.
func longDigitRun(id string) bool {
	run := 0
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			run = 0
			continue
		}
		if run++; run > payloadguard.Limit {
			return true
		}
	}
	return false
}

// wellFormed is one JSON document with no member repeated at any depth and nothing after it. encoding/json keeps the last of two equal
// members; a list that says two things is refused instead.
func wellFormed(raw []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !walk(dec) {
		return false
	}
	_, err := dec.Token()
	return errors.Is(err, io.EOF)
}

func walk(dec *json.Decoder) bool {
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return true
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return false
			}
			key, ok := k.(string)
			if !ok || seen[key] {
				return false
			}
			seen[key] = true
			if !walk(dec) {
				return false
			}
		}
	case '[':
		for dec.More() {
			if !walk(dec) {
				return false
			}
		}
	default:
		return false
	}
	_, err = dec.Token()
	return err == nil
}
