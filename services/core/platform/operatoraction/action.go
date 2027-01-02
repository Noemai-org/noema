// Package operatoraction is the checked form of one operator action the console starts, and the hash its token is bound to (UI-08 slice 2; REQ-TRU-017, REQ-SEC-001; INV-12, INV-21; A2021, A2022, A1905).
//
// The hash is the one trust/operator computes (ActionHash for a mode change, BrakeClearActionHash for a release): the object is the tenant and the action's members, in the RFC 8785 order, hashed with
// SHA-256 and written `sha256:` and 64 lower-case hex digits. The console links no signer and no Trust code, so it computes the same hash here from the standard library, and a test in this package
// holds the two to each other byte for byte. The identity provider signs a token for that hash (audience `operator`) and the ops process's operator.Verifier recomputes it (EXE-12, A2165; the first to
// merge wins, AGENTS section 11). The once-only ID of a token is the provider's own `jti`; the one-time ID of an Action is the console's handle on its own pending action and is in no hash.
//
// Every value is a short printable ASCII string, a whole number within 2^53-1 or a boolean, so the canonical text is plain JSON with sorted keys and no escaping beyond the quote and the backslash.
//
// May import: the standard library only (the console links this package and may link no signer and no Trust code).
//
// Must never: sign; read a clock; accept a parameter the kind does not name; accept a value that is not printable ASCII.
package operatoraction

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Kind is one action a person can start. Its name is the permission it needs (A2022).
type Kind string

// The kinds a person can start: a mode change, a stop, a release (slice 2) and the opening of one handoff (slice 3, EXE-18 A1891, A2021).
const (
	ModeChange  Kind = "mode.change"
	BrakeEngage Kind = "brake.engage"
	BrakeClear  Kind = "brake.clear"
	HandoffOpen Kind = "handoff.open"
	// ApprovalAnswer is an approver's answer to one confirmation request, bound to the exact packet shown (UI-08 slice 4). The ops process accepts no such kind: it is the core's confirmation route that receives the answer.
	ApprovalAnswer Kind = "approval.answer"
	// HeldOverride and HeldDecide are the operator's decision on one held action (UI-08, O9 of docs#485): an override has its own permission, and a refusal, a re-check and a recorded outcome share the
	// other. The kind's name is the permission (A2022) and the `action` member of the hash, as trust/operator.HeldActionHash has it. The ops process accepts the token for exactly one decision.
	HeldOverride Kind = "held.override"
	HeldDecide   Kind = "held.decide"
)

const maxSafeInt = 9007199254740991

var (
	tenantRe     = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	oneTimeRe    = regexp.MustCompile(`\Aota_[A-Za-z0-9_-]{22,64}\z`)
	capabilityRe = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	handoffRe    = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)
	requestRe    = regexp.MustCompile(`\Acfr_[0-9A-Za-z]{2,32}\z`)
	packetHashRe = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
	segmentRe    = regexp.MustCompile(`\A([a-z][a-z0-9_]{0,31})?\z`)
	writeModes   = map[string]bool{"OFF": true, "SHADOW": true, "ASSISTED": true, "GOVERNED": true}
	timeRe       = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z\z`)
	heldRefRe    = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	heldVerRe    = regexp.MustCompile(`\Ah[a-z]{64}\z`)
	principalKey = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
)

// Action is a checked action. Build one with New.
type Action struct {
	Kind      Kind
	TenantID  string
	OneTimeID string
	params    map[string]any
}

// ModeChangeParams are the parameters of a mode change: the members of mode-change-request.v1 that name the change (the tenant is the action's own). A window bound that is "" is absent.
func ModeChangeParams(capabilityID, segment string, expectedVersion int64, readEnabled bool, writeMode, notBefore, notAfter string) map[string]any {
	p := map[string]any{"capability_id": capabilityID, "segment": segment, "expected_version": expectedVersion, "read_enabled": readEnabled, "write_mode": writeMode}
	if notBefore != "" {
		p["not_before"] = notBefore
	}
	if notAfter != "" {
		p["not_after"] = notAfter
	}
	return p
}

// BrakeParams are the parameters of a brake: the scope's kind (`tenant`, `capability` or `principal`) and its key, which is empty for the tenant and nothing else.
func BrakeParams(scopeKind, scopeKey string) map[string]any {
	return map[string]any{"scope_kind": scopeKind, "scope_key": scopeKey}
}

// HandoffOpenParams are the parameters of the opening of one handoff: its reference, the unique key of its row (`hof_` and 2 to 32 letters or digits). The tenant is the action's own.
func HandoffOpenParams(handoffRef string) map[string]any {
	return map[string]any{"handoff_ref": handoffRef}
}

// ApprovalAnswerParams are the parameters of an approver's answer: the confirmation request (`cfr_`), the answer (`ACCEPT` or `DECLINE`) and the hash of the packet the approver was shown. The tenant is the action's own.
func ApprovalAnswerParams(requestID, response, packetHash string) map[string]any {
	return map[string]any{"request_id": requestID, "response": response, "packet_hash": packetHash}
}

// HeldDecisionParams are the parameters of one decision on a held action: the action (`inv_`), the version of the hold the person was shown, the decision (OVERRIDE, REFUSE, RECHECK or RECORD_OUTCOME), the
// hash of the person's own words (the words themselves are in no hash and in no token) and, for a recorded outcome only, what they say they saw. An empty `observed` is absent. The tenant is the action's own.
func HeldDecisionParams(ref, version, decision, reasonHash, observed string) map[string]any {
	p := map[string]any{"action_ref": ref, "hold_version": version, "decision": decision, "reason_hash": reasonHash}
	if observed != "" {
		p["observed"] = observed
	}
	return p
}

// NewOneTimeID reads 128 bits from r and returns the one-time ID: `ota_` and 22 base64url characters. A short read is an error and gives no ID.
func NewOneTimeID(r io.Reader) (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", errors.New("operatoraction: no randomness")
	}
	return "ota_" + base64.RawURLEncoding.EncodeToString(b), nil
}

// New checks an action: a known kind, a tenant ID, a one-time ID of the stored shape and exactly the parameters of the kind, each of its own type and shape. The parameters are copied.
func New(kind Kind, tenantID, oneTimeID string, params map[string]any) (Action, error) {
	if !tenantRe.MatchString(tenantID) {
		return Action{}, errors.New("operatoraction: the tenant is not an ID")
	}
	if !oneTimeRe.MatchString(oneTimeID) {
		return Action{}, errors.New("operatoraction: the one-time ID is not of its shape")
	}
	var err error
	switch kind {
	case ModeChange:
		err = checkMode(params)
	case BrakeEngage, BrakeClear:
		err = checkBrake(params)
	case HandoffOpen:
		err = checkHandoff(params)
	case ApprovalAnswer:
		err = checkApproval(params)
	case HeldOverride, HeldDecide:
		err = checkHeld(kind, params)
	default:
		err = errors.New("operatoraction: the kind is not one of this form")
	}
	if err != nil {
		return Action{}, err
	}
	cp := make(map[string]any, len(params))
	for k, v := range params {
		cp[k] = v
	}
	return Action{Kind: kind, TenantID: tenantID, OneTimeID: oneTimeID, params: cp}, nil
}

func exact(params map[string]any, required []string, optional ...string) error {
	allowed := map[string]bool{}
	for _, r := range required {
		allowed[r] = true
		if _, ok := params[r]; !ok {
			return errors.New("operatoraction: a parameter is missing")
		}
	}
	for _, o := range optional {
		allowed[o] = true
	}
	for k := range params {
		if !allowed[k] {
			return errors.New("operatoraction: a parameter is not one of the kind's")
		}
	}
	return nil
}

func str(params map[string]any, name string) (string, bool) {
	s, ok := params[name].(string)
	if !ok {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return "", false
		}
	}
	return s, len(s) <= 256
}

func checkMode(p map[string]any) error {
	if err := exact(p, []string{"capability_id", "segment", "expected_version", "read_enabled", "write_mode"}, "not_before", "not_after"); err != nil {
		return err
	}
	c, ok1 := str(p, "capability_id")
	sg, ok2 := str(p, "segment")
	wm, ok3 := str(p, "write_mode")
	v, ok4 := p["expected_version"].(int64)
	_, ok5 := p["read_enabled"].(bool)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !capabilityRe.MatchString(c) || !segmentRe.MatchString(sg) || !writeModes[wm] || v < 0 || v > maxSafeInt {
		return errors.New("operatoraction: a parameter of the mode change is not of its type or shape")
	}
	for _, name := range []string{"not_before", "not_after"} {
		if _, present := p[name]; present {
			if t, ok := str(p, name); !ok || !timeRe.MatchString(t) {
				return errors.New("operatoraction: a window bound is not an RFC 3339 UTC time")
			}
		}
	}
	return nil
}

func checkHandoff(p map[string]any) error {
	if err := exact(p, []string{"handoff_ref"}); err != nil {
		return err
	}
	ref, ok := str(p, "handoff_ref")
	if !ok || !handoffRe.MatchString(ref) {
		return errors.New("operatoraction: the handoff is not a handoff reference")
	}
	return nil
}

func checkApproval(p map[string]any) error {
	if err := exact(p, []string{"request_id", "response", "packet_hash"}); err != nil {
		return err
	}
	id, ok1 := str(p, "request_id")
	resp, ok2 := str(p, "response")
	hash, ok3 := str(p, "packet_hash")
	if !ok1 || !ok2 || !ok3 || !requestRe.MatchString(id) || (resp != "ACCEPT" && resp != "DECLINE") || !packetHashRe.MatchString(hash) {
		return errors.New("operatoraction: a parameter of the answer is not of its type or shape")
	}
	return nil
}

func checkHeld(kind Kind, p map[string]any) error {
	if err := exact(p, []string{"action_ref", "hold_version", "decision", "reason_hash"}, "observed"); err != nil {
		return err
	}
	ref, ok1 := str(p, "action_ref")
	ver, ok2 := str(p, "hold_version")
	dec, ok3 := str(p, "decision")
	hash, ok4 := str(p, "reason_hash")
	if !ok1 || !ok2 || !ok3 || !ok4 || !heldRefRe.MatchString(ref) || !heldVerRe.MatchString(ver) || !packetHashRe.MatchString(hash) {
		return errors.New("operatoraction: a parameter of the decision is not of its type or shape")
	}
	switch {
	case kind == HeldOverride && dec == "OVERRIDE":
	case kind == HeldDecide && (dec == "REFUSE" || dec == "RECHECK" || dec == "RECORD_OUTCOME"):
	default:
		return errors.New("operatoraction: the decision is not one of this kind's")
	}
	_, present := p["observed"]
	if present != (dec == "RECORD_OUTCOME") {
		return errors.New("operatoraction: an attestation is for a recorded outcome only, and a recorded outcome has one")
	}
	if present {
		if o, ok := str(p, "observed"); !ok || (o != "HAPPENED" && o != "DID_NOT_HAPPEN") {
			return errors.New("operatoraction: the attestation is HAPPENED or DID_NOT_HAPPEN")
		}
	}
	return nil
}

func checkBrake(p map[string]any) error {
	if err := exact(p, []string{"scope_kind", "scope_key"}); err != nil {
		return err
	}
	kind, ok1 := str(p, "scope_kind")
	key, ok2 := str(p, "scope_key")
	if !ok1 || !ok2 {
		return errors.New("operatoraction: a parameter of the brake is not of its type")
	}
	switch kind {
	case "tenant":
		if key != "" {
			return errors.New("operatoraction: the tenant's own brake has no key")
		}
	case "capability":
		if !capabilityRe.MatchString(key) {
			return errors.New("operatoraction: the capability scope's key is not a capability ID")
		}
	case "principal":
		if !principalKey.MatchString(key) {
			return errors.New("operatoraction: the principal scope's key is not a principal name")
		}
	default:
		return errors.New("operatoraction: the scope is not tenant, capability or principal")
	}
	return nil
}

// Permission is the permission the action needs: the kind's own name (A2022).
func (a Action) Permission() string { return string(a.Kind) }

// Param returns a copy-safe view of one parameter and whether it exists.
func (a Action) Param(name string) (any, bool) { v, ok := a.params[name]; return v, ok }

// modeSchemaVersion is the schema_version the mode-change request carries (mode-change-request.v1) and trust/operator.ActionHash puts in the hash.
const modeSchemaVersion = "1.0"

// members are the members of the object the token is bound to: the very objects trust/operator hashes (ActionHash for a mode change, BrakeClearActionHash for a release), so the hash the console
// asks the identity provider to sign is the hash the ops process's verifier recomputes (EXE-12, A2165; the first to merge wins, AGENTS section 11). A stop is the certificate's and needs no token, but
// has a hash of the same form for its own sign-in.
func (a Action) members() map[string]any {
	m := map[string]any{"tenant_id": a.TenantID}
	switch a.Kind {
	case ModeChange:
		m["schema_version"] = modeSchemaVersion
		for k, v := range a.params {
			m[k] = v
		}
	default:
		m["action"] = string(a.Kind)
		for k, v := range a.params {
			m[k] = v
		}
		if k, ok := a.params["scope_kind"].(string); ok {
			m["scope_kind"] = strings.ToUpper(k) // trust/operator hashes the scope's kind as the brake names it: TENANT, CAPABILITY, PRINCIPAL
		}
	}
	return m
}

// Canonical is the RFC 8785 text of the object the action's token is bound to. The one-time ID is not in it: the once-only ID of a token is the identity provider's own `jti`, spent by the core.
func (a Action) Canonical() []byte {
	m := a.members()
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		writeString(&b, k)
		b.WriteByte(':')
		switch v := m[k].(type) {
		case string:
			writeString(&b, v)
		case int64:
			b.WriteString(strconv.FormatInt(v, 10))
		case bool:
			b.WriteString(strconv.FormatBool(v))
		default:
			panic(fmt.Sprintf("operatoraction: a checked action holds a %T", v)) // unreachable: New admits three types
		}
	}
	b.WriteByte('}')
	return []byte(b.String())
}

// writeString writes s as a JSON string. Every value is printable ASCII (New refuses the rest), so the only escapes are the two RFC 8785 gives.
func writeString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
}

// Hash is `sha256:` and the lower-case hex SHA-256 of the canonical text.
func (a Action) Hash() string {
	sum := sha256.Sum256(a.Canonical())
	return "sha256:" + hex.EncodeToString(sum[:])
}
