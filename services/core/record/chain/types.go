package chain

import (
	"bytes"
	_ "embed" // actors.json
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// actorsJSON is the one machine-readable source of the emitter and principal-kind sets (PERD v1.17 section 32.1). The writer and the
// verifier derive their sets from it and keep no list of their own; types_test.go and tools/contracts/test_record_event_v3.py fail
// when contracts/schemas/record-event.v3.json lists anything else.
//
//go:embed actors.json
var actorsJSON []byte

// actorTable is actors.json. An emitter with the scope RUNTIME is one the core may append as; the contract lists every emitter, and
// the core refuses the ones with any other scope (the benchmark runner's identity: the core never writes the Record as it).
type actorTable struct {
	Emitters []struct {
		Name    string `json:"name"`
		Section string `json:"section"`
		Scope   string `json:"scope"`
		Note    string `json:"note"`
	} `json:"emitters"`
	NotEmitters []struct {
		Name    string `json:"name"`
		Section string `json:"section"`
		Reason  string `json:"reason"`
	} `json:"not_emitters"`
	// ContractOnly are names the contract lists that are no emitter: the core and the database refuse them.
	ContractOnly []struct {
		Name    string `json:"name"`
		Section string `json:"section"`
		Reason  string `json:"reason"`
	} `json:"contract_only"`
	PrincipalKinds []struct {
		Name    string `json:"name"`
		Section string `json:"section"`
		Note    string `json:"note"`
	} `json:"principal_kinds"`
	Description string `json:"description"`
}

const scopeRuntime = "RUNTIME"

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// The closed sets of contracts/schemas/record-event.v3.json. A test (types_test.go) reads the schema and requires these
// sets to equal its enums, so the writer, the verifier and the contract cannot drift apart. An unknown member is rejected.
var (
	// eventTypes are the Record event types of PERD 32.2.
	eventTypes = setOf(
		"INPUT_RECEIVED", "INPUT_DEDUPLICATED", "SESSION_VALIDATED", "INTENT_PROPOSED", "INTENT_ADMITTED", "INTENT_REJECTED_AT_GATE", "LEXICON_APPLIED", "AUDIO_RETAINED",
		"CANDIDATES_RESOLVED", "CLARIFICATION_REQUESTED", "CLARIFICATION_ANSWERED", "CLARIFICATION_EXPIRED",
		"EVIDENCE_READ", "EVIDENCE_REFRESHED", "CONTEXT_SNAPSHOT_SEALED", "STATE_RECONCILED", "CONTRADICTION_FREEZE_SET", "CONTRADICTION_FREEZE_CLEARED", "SLA_EVALUATED", "INBOUND_EVENT_RECEIVED",
		"POLICY_EVALUATED", "DECISION_MADE", "CONFIRMATION_REQUESTED", "CONFIRMATION_RECEIVED", "CONFIRMATION_EXPIRED", "PLAN_CREATED", "GRANT_ISSUED", "GRANT_VOIDED",
		"REVALIDATION_PASSED", "REVALIDATION_FAILED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "CIRCUIT_STATE_CHANGED",
		"VERIFICATION_READ", "VERDICT", "WATCH_CREATED", "WATCH_CHECKED", "WATCH_CLOSED", "RECOVERY_REQUESTED", "CALLBACK_DELIVERY_ATTEMPTED", "CALLBACK_DELIVERED", "CALLBACK_FAILED",
		"EXPLANATION_RENDERED", "EXPLANATION_BLOCKED",
		"INVESTIGATION_STATE_CHANGED", "INVESTIGATION_RESUMED", "OPS_ALERT_RAISED", "RESOLUTION_POSTED",
		"POLICY_PUBLISHED", "PACK_LOADED", "KILL_SWITCH_CHANGED", "KEY_ROTATED", "CONFIG_CHANGED",
		"SECURITY_EVENT", "PROVIDER_FAILOVER", "MEMORY_OBSERVATION_RECORDED",
	)
	securityKinds = setOf("INJECTION_DETECTED", "PRINCIPAL_OVERRIDE_ATTEMPT", "SIGNATURE_INVALID", "CROSS_SCOPE_ATTEMPT", "REQUEST_ID_REUSED", "IDEMPOTENCY_COLLISION", "CHAIN_BREAK", "CONFIRMATION_REFUSED",
		"KILL_SWITCH_CLEARED", "KILL_SWITCH_CLEAR_REFUSED", "FIELD_TRUNCATED", "ANCHOR_CORRECTED")
	// eventTypesV4 are the Record event types of contracts/schemas/record-event.v4.json: the v3 set, the sixteen types of governed writes (CON-10, A870, A879), TRIPWIRE_FIRED (minor 4.9, A1768) and
	// TRUST_REFUSED (minor 4.11, A205).
	// A test (schema_versions_test.go) requires this set to equal the schema's enum. A type that is in both sets is written as "3.0" unless the caller names a v4 minor.
	eventTypesV4 = setOf(append(sorted(eventTypes), "EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_UNKNOWN", "EFFECT_SLOT_RELEASED",
		"APPROVAL_PACKET_ISSUED", "APPROVAL_GRANTED", "APPROVAL_EXPIRED", "EXPOSURE_RESERVED", "EXPOSURE_RELEASED", "POST_REMEDY_WATCH_OPENED", "POST_REMEDY_WATCH_CLOSED",
		"INCIDENT_OPENED", "CONNECTOR_QUALIFIED", "EXPOSURE_RECORDED", "WORK_ORDER_ISSUED",
		"TRIPWIRE_FIRED",             // minor 4.9 (A1768): a tripwire firing, written by Execution
		"TRUST_REFUSED",              // minor 4.11 (A205), its payload last changed at 4.14 (A2285): a Trust refusal, written by Trust beside DECISION_MADE
		"HANDOFF_OPENED",             // minor 4.13 (A1891): an operator opened a console-only handoff
		"POLICY_NO_RULE_MATCHED",     // minor 4.14 (A2303): a policy version was evaluated and no rule of it matched
		"HOLD_DECISION_RECORDED")...) // minor 4.19 (O9): an operator's one decision on a held action
	// eventTypesV6 are the Record event types of contracts/schemas/record-event.v6.json (BEN-39 P1d): the v4 set (which v5 carries unchanged) and the three
	// Mode 2 types. A test (v6_test.go) requires this set to equal the schema's enum.
	eventTypesV6 = setOf(append(sorted(eventTypesV4), "PROPOSAL_RECEIVED", "PROPOSAL_DEDUPLICATED", "AGENT_KEY_LIST_STATE_CHANGED")...)
	// eventTypesV8 are the Record event types of record-event.v8 (ING-22): the v6 set and the four hold types.
	eventTypesV8 = setOf(append(sorted(eventTypesV6), "ACTION_HELD", "HOLD_RELEASED", "HOLD_REFUSED", "HOLD_EXPIRED")...)
	// securityKindsV4 are the SecurityKinds of record-event.v4: the v3 set and TRIPWIRE_RULES_REFUSED (minor 4.14, A1960), which a "3.0" event never carries.
	securityKindsV4 = setOf(append(sorted(securityKinds), "TRIPWIRE_RULES_REFUSED")...)
	// securityKindsV6 are the SecurityKinds of record-event.v6: the v4 set and the three Mode 2 kinds, written only after a valid agent session (A1490).
	securityKindsV6 = setOf(append(sorted(securityKindsV4), "DELEGATION_INVALID", "CREDENTIAL_REVOKED", "PROPOSAL_REPLAYED")...)
	// grantVoidReasons are the nine reasons PERD 27.1 and REQ-EXE-003 name for a void grant, kept distinct.
	grantVoidReasons = setOf("INTENT_SUPERSEDED", "STATE_CHANGED", "POLICY_SUPERSEDED", "SIGNATURE_INVALID", "EXPIRED", "BINDING_MISMATCH", "WRITES_DISABLED",
		"REVALIDATION_UNAVAILABLE", "REJECTED_STALE_VERSION")
	// grantVoidReasonsV4 are the reasons of record-event.v4 and v6: the nine and CIRCUIT_OPEN (minor 4.14, CAP-01), which a "3.0" event never carries.
	grantVoidReasonsV4      = setOf(append(sorted(grantVoidReasons), "CIRCUIT_OPEN")...)
	providerFailoverReasons = setOf("PROVIDER_ERROR", "TIMEOUT", "REFUSED_REPLY")
)

// ErrActorsTable is returned when the embedded actors.json cannot be loaded: it is malformed, repeats a name, names an emitter that
// is also a non-emitter, or leaves a set empty. The sets are static data and a wrong one must never be used, so a table that did not
// load makes every append and every verification refuse (fail closed); nothing here panics (REQ-TST-010).
var ErrActorsTable = errors.New(errPrefix + "actors.json is invalid")

// actorSets are the sets derived from actors.json.
type actorSets struct {
	emitters       map[string]bool // identities the core may append as: scope RUNTIME
	contractSet    map[string]bool // every identity the contract lists, whatever the scope
	principalKinds map[string]bool
}

// actors and actorsErr are loaded once, when the package is initialised. On an error actors is the zero value, whose nil maps answer
// "not an emitter" and "not a principal kind" to every question.
var actors, actorsErr = loadActors(actorsJSON)

func loadActors(data []byte) (actorSets, error) {
	var t actorTable
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return actorSets{}, fmt.Errorf("%w: %v", ErrActorsTable, err)
	}
	sets := actorSets{emitters: map[string]bool{}, contractSet: map[string]bool{}, principalKinds: map[string]bool{}}
	seen := map[string]bool{}
	for _, e := range t.Emitters {
		if !nameRe.MatchString(e.Name) || e.Section == "" || e.Scope == "" || seen[e.Name] {
			return actorSets{}, fmt.Errorf("%w: emitter %q is malformed or repeated", ErrActorsTable, e.Name)
		}
		seen[e.Name] = true
		sets.contractSet[e.Name] = true
		if e.Scope == scopeRuntime {
			sets.emitters[e.Name] = true
		}
	}
	for _, n := range t.NotEmitters {
		if !nameRe.MatchString(n.Name) || seen[n.Name] {
			return actorSets{}, fmt.Errorf("%w: non-emitter %q is malformed or also an emitter", ErrActorsTable, n.Name)
		}
		seen[n.Name] = true
	}
	for _, c := range t.ContractOnly {
		if !nameRe.MatchString(c.Name) || c.Section == "" || c.Reason == "" || seen[c.Name] {
			return actorSets{}, fmt.Errorf("%w: contract-only name %q is malformed or listed twice", ErrActorsTable, c.Name)
		}
		seen[c.Name] = true
		sets.contractSet[c.Name] = true
	}
	for _, k := range t.PrincipalKinds {
		if !nameRe.MatchString(k.Name) || sets.principalKinds[k.Name] {
			return actorSets{}, fmt.Errorf("%w: principal kind %q is malformed or repeated", ErrActorsTable, k.Name)
		}
		sets.principalKinds[k.Name] = true
	}
	if len(sets.emitters) == 0 || len(sets.principalKinds) == 0 {
		return actorSets{}, fmt.Errorf("%w: an empty set", ErrActorsTable)
	}
	return sets, nil
}

func setOf(members ...string) map[string]bool {
	m := make(map[string]bool, len(members))
	for _, s := range members {
		m[s] = true
	}
	return m
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// Emitters lists the identities the core accepts as written_by, sorted: the table's emitters with the scope RUNTIME.
func Emitters() []string { return sorted(actors.emitters) }

// ContractEmitters lists every identity the contract (record-event.v3.json) lists as written_by, sorted. The core accepts the
// ones in Emitters; the difference is what the table marks as not written by the core.
func ContractEmitters() []string { return sorted(actors.contractSet) }

// PrincipalKinds lists the accepted kinds of a person's principal, sorted.
func PrincipalKinds() []string { return sorted(actors.principalKinds) }

// GrantVoidReasons lists the GRANT_VOIDED reasons of record-event.v3, sorted.
func GrantVoidReasons() []string { return sorted(grantVoidReasons) }

// GrantVoidReasonsV4 lists the GRANT_VOIDED reasons of record-event.v4 and v6, sorted.
func GrantVoidReasonsV4() []string { return sorted(grantVoidReasonsV4) }

// SecurityKindsV4 lists the SecurityKinds of record-event.v4, sorted.
func SecurityKindsV4() []string { return sorted(securityKindsV4) }

// SecurityKinds lists the SECURITY_EVENT kinds of record-event.v3, sorted.
func SecurityKinds() []string { return sorted(securityKinds) }

// EventTypes lists the accepted Record event types, sorted.
func EventTypes() []string { return sorted(eventTypes) }

// EventTypesV4 lists the Record event types of record-event.v4, sorted.
func EventTypesV4() []string { return sorted(eventTypesV4) }

// EventTypesV6 lists the Record event types of record-event.v6, sorted.
func EventTypesV6() []string { return sorted(eventTypesV6) }

// EventTypesV8 are the Record event types of contracts/schemas/record-event.v8.json (ING-22): the v6 set and the four hold types.
func EventTypesV8() []string { return sorted(eventTypesV8) }

// SecurityKindsV6 lists the SecurityKinds of record-event.v6, sorted.
func SecurityKindsV6() []string { return sorted(securityKindsV6) }

// principalKindsV6 is the principal-kind set of record-event.v5 and v6: the table's kinds with the end user's stored name read as KindEndUser (A1072).
func principalKindsV6() map[string]bool {
	out := make(map[string]bool, len(actors.principalKinds))
	for k := range actors.principalKinds {
		out[KindOfStored(k)] = true
	}
	return out
}

// InvalidError is an event the Appender refuses before it writes anything, with the fixed name of the field or condition that refused it (never a value), so a log can say which refusal it was (A1310).
type InvalidError struct {
	Field string
	err   error
}

func (e *InvalidError) Error() string { return e.err.Error() }
func (e *InvalidError) Unwrap() error { return e.err }

// Invalid marks err as the refusal of the named field or condition.
func Invalid(field string, err error) error { return &InvalidError{Field: field, err: err} }

// InvalidField is the fixed name of the field an Appender refusal names, or empty for any other error.
func InvalidField(err error) string {
	var e *InvalidError
	if errors.As(err, &e) {
		return e.Field
	}
	return ""
}

// AboutHandoff reports whether a row is Outcome's verdict on the opening of a handoff (A1879, A1891; handoff-verdict-payload.v1) and not the verdict of a receipt. Its object_ref is the handoff's
// reference, which no verdict of a receipt has. A reader that asks what a governed write came to must leave it out.
func (r Row) AboutHandoff() bool {
	return r.EventType == "VERDICT" && strings.HasPrefix(r.ObjectRef, "hof_")
}
