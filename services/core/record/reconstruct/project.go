package reconstruct

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// The twelve sections, in the order of REQ-AUD-003 (contracts/schemas/reconstruction.v3.json).
const (
	secWho        = "WHO"
	secRequest    = "REQUEST"
	secAmbiguity  = "AMBIGUITY"
	secResolution = "RESOLUTION"
	secObserved   = "OBSERVED_STATE"
	secPolicy     = "POLICY"
	secAuthority  = "AUTHORITY"
	secDecision   = "DECISION"
	secAction     = "ACTION"
	secDownstream = "DOWNSTREAM_RESULT"
	secVerify     = "VERIFICATION"
	secExplain    = "EXPLANATION"
)

var sectionOrder = []string{secWho, secRequest, secAmbiguity, secResolution, secObserved, secPolicy, secAuthority, secDecision, secAction,
	secDownstream, secVerify, secExplain}

// The three sources of PERD 32.2: an evidence item, a versioned rule, an authenticated principal's action. A fact with
// none of them is not served ("the model said so is never provenance").
const (
	basisEvidence  = "EVIDENCE"
	basisRule      = "RULE"
	basisPrincipal = "PRINCIPAL_ACTION"
)

// Event types with special projection. The rest are plain table rows.
const (
	evReceipt     = "RECEIPT"
	evDispatch    = "DISPATCH_ATTEMPTED"
	evVerdict     = "VERDICT"
	evExplanation = "EXPLANATION_RENDERED"
	evClarify     = "CLARIFICATION_REQUESTED"
	evGrantIssued = "GRANT_ISSUED"
	evGrantSpent  = "GRANT_SPENT"
	evGrantVoided = "GRANT_VOIDED"
)

// projection says where an event type goes and which payload keys it may contribute as facts. A key missing from the
// payload is left out; a key not listed is never served. Event types not in the table (INTENT_PROPOSED, which is model
// output, lifecycle, control-plane, security and provider events) appear in the timeline only.
// The payload shapes are fixed by REC-04; until then this table is the one place that names them.
type projection struct {
	section  string
	basis    string
	keys     []string
	required []string
}

var (
	observedKeys = []string{"classification", "fact_status", "source"}
	// snapshotKeys are the two members of the sealed snapshot the reconstruction shows: the snapshot's ID and the hash of its evidence set (REC-14 slice 2, A1752). The evidence IDs and the rest of
	// the sealed document are not facts of the reconstruction. The classification the snapshot nests is shown by STATE_RECONCILED, which carries it at the top level.
	snapshotKeys  = []string{"snapshot_id", "evidence_set_hash"}
	authorityKeys = []string{"grant_id", "plan_id", "confirmation_id", "capability_id", "attempt", "reason", "policy_version"}
	// packetKeys are what an approval event names: the grant and capability it is for and the hash of the packet the approver saw (A854); no packet text is in the Record.
	packetKeys = []string{"grant_id", "capability_id", "approval_packet_hash"}
	// slotKeys are what an effect slot event of the remedy names (record-event.v4 EffectSlotReservedPayload and EffectSlotDispatchedPayload, A983); the slot state is the event's own type.
	slotKeys       = []string{"slot_key", "slot_epoch", "grant_id", "capability_id"}
	downstreamKeys = []string{"capability_id", "fact_status", "source", "watch_id", "recovery_request_id", "delivery_status"}
)

var projections = map[string]projection{
	"SESSION_VALIDATED":            {secWho, basisPrincipal, []string{"channel", "locale"}, nil},
	"INPUT_RECEIVED":               {secRequest, basisPrincipal, []string{"channel", "locale", "request_id"}, nil},
	"INTENT_ADMITTED":              {secRequest, basisPrincipal, []string{"intent_node", "intent_id"}, nil},
	"INTENT_REJECTED_AT_GATE":      {secRequest, basisRule, []string{"reason_codes"}, nil},
	evClarify:                      {secAmbiguity, basisRule, []string{"clarification_id", "reason_codes", "offered_refs"}, nil},
	"CLARIFICATION_ANSWERED":       {secAmbiguity, basisPrincipal, []string{"clarification_id"}, nil},
	"CLARIFICATION_EXPIRED":        {secAmbiguity, basisRule, []string{"clarification_id"}, nil},
	"CANDIDATES_RESOLVED":          {secResolution, basisRule, []string{"state", "resolved_target", "candidate_count", "top_bp", "second_bp", "margin_bp"}, nil},
	"EVIDENCE_READ":                {secObserved, basisEvidence, observedKeys, nil},
	"EVIDENCE_REFRESHED":           {secObserved, basisEvidence, observedKeys, nil},
	"CONTEXT_SNAPSHOT_SEALED":      {secObserved, basisEvidence, snapshotKeys, nil},
	"STATE_RECONCILED":             {secObserved, basisEvidence, observedKeys, nil},
	"CONTRADICTION_FREEZE_SET":     {secObserved, basisEvidence, observedKeys, nil},
	"CONTRADICTION_FREEZE_CLEARED": {secObserved, basisEvidence, observedKeys, nil},
	"SLA_EVALUATED":                {secObserved, basisEvidence, observedKeys, nil},
	"INBOUND_EVENT_RECEIVED":       {secObserved, basisEvidence, observedKeys, nil},
	"POLICY_EVALUATED":             {secPolicy, basisRule, []string{"policy_id", "policy_version", "rule_ids", "reason_codes"}, nil},
	"POLICY_NO_RULE_MATCHED":       {secPolicy, basisRule, []string{"policy_id", "policy_version"}, nil}, // A2303: the version was evaluated and no rule of it matched
	"CONFIRMATION_REQUESTED":       {secAuthority, basisRule, authorityKeys, nil},
	"CONFIRMATION_RECEIVED":        {secAuthority, basisPrincipal, []string{"confirmation_id", "accepted"}, nil},
	"CONFIRMATION_EXPIRED":         {secAuthority, basisRule, authorityKeys, nil},
	"PLAN_CREATED":                 {secAuthority, basisRule, authorityKeys, nil},
	evGrantIssued:                  {secAuthority, basisRule, authorityKeys, nil},
	evGrantSpent:                   {secAuthority, basisRule, authorityKeys, nil},
	evGrantVoided:                  {secAuthority, basisRule, authorityKeys, nil},
	"REVALIDATION_PASSED":          {secAuthority, basisRule, authorityKeys, nil},
	"REVALIDATION_FAILED":          {secAuthority, basisRule, authorityKeys, nil},
	"DECISION_MADE":                {secDecision, basisRule, []string{"decision_outcome", "reason_codes", "decision_id", "disposition_decision_id", "mode"}, []string{"decision_outcome"}},
	evDispatch:                     {secAction, basisRule, []string{"attempt"}, []string{"capability_id", "execution_state", "grant_state"}},
	evReceipt:                      {secAction, basisRule, []string{"execution_state", "attempt", "receipt_id"}, []string{"capability_id", "execution_state", "grant_state"}},
	"VERIFICATION_READ":            {secDownstream, basisEvidence, downstreamKeys, nil},
	"WATCH_CREATED":                {secDownstream, basisRule, downstreamKeys, nil},
	"WATCH_CHECKED":                {secDownstream, basisEvidence, downstreamKeys, nil},
	"WATCH_CLOSED":                 {secDownstream, basisRule, downstreamKeys, nil},
	"RECOVERY_REQUESTED":           {secDownstream, basisRule, downstreamKeys, nil},
	"CALLBACK_DELIVERY_ATTEMPTED":  {secDownstream, basisRule, downstreamKeys, nil},
	"CALLBACK_DELIVERED":           {secDownstream, basisRule, downstreamKeys, nil},
	"CALLBACK_FAILED":              {secDownstream, basisRule, downstreamKeys, nil},
	"RESOLUTION_POSTED":            {secDownstream, basisRule, downstreamKeys, nil},
	"VERDICT":                      {secVerify, basisEvidence, []string{"capability_id", "verdict", "verdict_id"}, []string{"capability_id", "verdict"}},
	"CONNECTOR_QUALIFIED":          {secAuthority, basisRule, []string{"connector_id", "command", "tier", "qualified_at", "valid_until", "qualification_hash"}, nil},
	"APPROVAL_PACKET_ISSUED":       {secAuthority, basisRule, packetKeys, nil},
	"APPROVAL_GRANTED":             {secAuthority, basisPrincipal, packetKeys, nil},
	"APPROVAL_EXPIRED":             {secAuthority, basisRule, packetKeys, nil},
	"EFFECT_SLOT_RESERVED":         {secAuthority, basisRule, slotKeys, nil},
	"EFFECT_SLOT_DISPATCHED":       {secAuthority, basisRule, slotKeys, nil},
	"EFFECT_SLOT_APPLIED":          {secAuthority, basisRule, slotKeys, nil},
	"EFFECT_SLOT_UNKNOWN":          {secAuthority, basisRule, slotKeys, nil},
	"EFFECT_SLOT_RELEASED":         {secAuthority, basisRule, slotKeys, nil},
	"WORK_ORDER_ISSUED":            {secAuthority, basisRule, []string{"grant_id", "capability_id", "connector_id", "tier", "slot_key", "slot_epoch"}, nil},
	evExplanation:                  {secExplain, basisRule, []string{"fact_id", "text", "bound_fact_status", "disclosed_refs"}, []string{"text", "bound_fact_status"}},
	// The request of a Mode 2 correlation (BEN-39 P11): the PROPOSAL_RECEIVED the edge appended Record-first (record-event.v6 ProposalReceivedPayload). Identifiers only: never a hash
	// of the body, the params or the stated reasoning, never the signature's replay key and never the key list (AGENT-13). The basis is the represented principal's action, the
	// event's actor ([OPEN] for the Architect: PERD 32.2's three bases predate Mode 2). PROPOSAL_DEDUPLICATED and AGENT_KEY_LIST_STATE_CHANGED stay timeline-only.
	"PROPOSAL_RECEIVED": {secRequest, basisPrincipal, []string{"proposal_id", "request_id", "agent_id", "kid", "delegation_ref", "capability_id"}, nil},
}

// grant_state values (reconstruction.v3.json, ACTION facts).
const (
	grantValid     = "VALID"
	grantMissing   = "MISSING"
	grantExpired   = "EXPIRED"
	grantSpent     = "SPENT"
	grantUnmatched = "UNMATCHED"
)

// Limits and patterns of reconstruction.v3.json and common.v1.json. A fact outside them is an error, never served.
const (
	maxSafeInt      = 1<<53 - 1
	maxServedInt    = 9999  // an integer fact has at most four digits (A154): a number cannot be masked, so a longer one is refused
	maxServedScore  = 10000 // A1479: the ranking scores top_bp, second_bp and margin_bp are 0 to 10000 basis points, and 10000 is a full match; they alone may have five digits, and never more
	maxFactString   = 200
	maxFactList     = 50
	maxClaimText    = 300
	maxCandidates   = 20
	maxTimelineText = 300
)

var (
	factKeyRe  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	packIDRe   = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	resourceRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`)
	// maskedRefRe is resourceRe for a reference Trust stored masked (A2318): the id may hold the mark of a hidden digit.
	maskedRefRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.*-]{1,64}$`)
	upperCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	// digestRe is a SHA-256 digest as the Record writes it (common.v1 Hash). It is masked like any other string when it holds a long run of digits, because reconstruction.v3 and v4 refuse such a fact (A278); the whole digest is in the Record and in the exported bundle (REQ-AUD-007).
	digestRe    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	objectRefRe = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)
	// mintedBody is the body of an ID the core minted: 26 Crockford base32 characters, the first 0 to 7 (a ULID).
	mintedBody = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)

	// idShapes is the contract shape of each ID fact the projection serves as written (common.v1; policy_id is a pack ID). An `_id` fact is exempt from masking
	// only when its value has the shape of its own key; any other value, and any `_id` key not listed, is masked like every scalar (Codex P1 on noema#492, A154).
	idShapes = map[string]*regexp.Regexp{
		"request_id":              regexp.MustCompile(`^req_[0-9A-Za-z]{2,32}$`),
		"proposal_id":             regexp.MustCompile(`^prp_[0-9A-Za-z]{2,32}$`), // common.v3 ProposalId, minted by the core (BEN-39)
		"intent_id":               regexp.MustCompile(`^int_[0-9A-Za-z]{2,32}$`),
		"clarification_id":        regexp.MustCompile(`^clr_[0-9A-Za-z]{2,32}$`),
		"confirmation_id":         regexp.MustCompile(`^cf[re]_[0-9A-Za-z]{2,32}$`),
		"decision_id":             regexp.MustCompile(`^dec_[0-9A-Za-z]{2,32}$`),
		"disposition_decision_id": regexp.MustCompile(`^dec_[0-9A-Za-z]{2,32}$`),
		"plan_id":                 regexp.MustCompile(`^pln_[0-9A-Za-z]{2,32}$`),
		"grant_id":                regexp.MustCompile(`^grt_[0-9A-Za-z]{2,32}$`),
		"receipt_id":              regexp.MustCompile(`^rcp_[0-9A-Za-z]{2,32}$`),
		"verdict_id":              regexp.MustCompile(`^ver_[0-9A-Za-z]{2,32}$`),
		"watch_id":                regexp.MustCompile(`^wat_[0-9A-Za-z]{2,32}$`),
		"recovery_request_id":     regexp.MustCompile(`^rrq_[0-9A-Za-z]{2,32}$`),
		// The identifiers of a Mode 2 REQUEST (A1681: IDs are not masked), common.v3 AgentId, AgentKeyId and DelegationId. Each is exempt only as every key here is: in its own shape,
		// and either holding no run of five digits or minted and cited by the Record; any other value is masked.
		"agent_id":       regexp.MustCompile(`^agt_[0-9A-Za-z]{2,32}$`),
		"kid":            regexp.MustCompile(`^agk_[0-9A-Za-z]{2,32}$`),
		"delegation_ref": regexp.MustCompile(`^dlg_[0-9A-Za-z]{2,32}$`),
		"snapshot_id":    regexp.MustCompile(`^evs_[0-9A-Za-z]{2,32}$`),
	}
)

// mask keeps only the last four digits of every run of five or more (REQ-AUD-003 "Masked"), whatever the script of the digits. The definition of a run and of the limit is the one in
// record/payloadguard (A194): this function only delegates, so a separator added there is masked here. It applies to free text and plain scalar facts; references, IDs and enum values
// are checked by their contract pattern first; an ID or an enum value is served as written, because the reader matches on it, and a resource reference is masked like any scalar after the check (A331). Masking is idempotent, so text that Explanation already masked is unchanged.
func mask(s string) string { return payloadguard.Mask(s) }

// maskText is mask for customer-visible text, the `text` of a claim: a whole money string is shown as it is (A331). No other fact has that exemption.
func maskText(s string) string { return payloadguard.MaskText(s) }

// errProjection marks a Record object that cannot be served under the contract. The endpoint refuses rather than serve
// a partial or invalid narrative.
type errProjection struct{ detail, why string }

func (e *errProjection) Error() string { return "reconstruct: cannot project the Record: " + e.detail }

func projErr(format string, a ...any) error {
	why := format
	if len(a) > 0 { // the fact key the rule names is one of the code's own (snake_case); any other value stays a placeholder
		if k, ok := a[0].(string); ok && whyKeyRe.MatchString(k) {
			why = strings.Replace(format, "%s", k, 1)
		}
	}
	return &errProjection{detail: fmt.Sprintf(format, a...), why: why}
}

var whyKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// Why is the fixed text of the rule that refused a reconstruction as unprojectable: the format of the refusal, with the fact key it names when that is one of the code's own, and never a value of the
// Record (AGENT-13, A1310). It is empty for any other error. The access path logs it so a refusal says which rule it was.
func Why(err error) string {
	var pe *errProjection
	if errors.As(err, &pe) {
		return pe.why
	}
	return ""
}

// fact checks one value against the contract and returns it in the form it is served.
func fact(key string, v any, known map[string]bool) (any, error) {
	if !factKeyRe.MatchString(key) {
		return nil, projErr("fact key %q is not snake_case", key)
	}
	switch key {
	case "decision_outcome":
		return enumFact(key, v, decisionOutcomes)
	case "execution_state":
		return enumFact(key, v, executionStates)
	case "verdict":
		return enumFact(key, v, verdicts)
	case "bound_fact_status":
		if v == nil {
			return nil, nil
		}
		return enumFact(key, v, factStatuses)
	case "capability_id":
		return patternFact(key, v, packIDRe)
	case "resolved_target":
		if v == nil {
			return nil, nil
		}
		ref, err := patternFact(key, v, resourceRe)
		if err != nil {
			return nil, err
		}
		return mask(ref.(string)), nil // a reference is masked like any other string (A331): its body may hold a long run of digits and a letter
	case "classification":
		return patternFact(key, v, upperCodeRe)
	case "approval_packet_hash", "qualification_hash", "evidence_set_hash":
		digest, err := patternFact(key, v, digestRe)
		if err != nil {
			return nil, err
		}
		return mask(digest.(string)), nil // the contract refuses a fact with five digits in a row (A278), and most digests hold one: masked like any other string (A331)
	case "tier":
		return enumFact(key, v, connectorTiers)
	case "mode":
		return enumFact(key, v, modes)
	case "top_bp", "second_bp", "margin_bp":
		return intFact(key, v, 0, maxServedScore) // served as the Record holds it, never clamped (A1479)
	case "slot_epoch":
		return intFact(key, v, 1, maxServedInt)
	case "candidate_count":
		return intFact(key, v, 0, maxCandidates)
	case "attempt":
		return intFact(key, v, 1, maxServedInt)
	case "text":
		s, ok := v.(string)
		if !ok || s == "" || len([]rune(s)) > maxClaimText {
			return nil, projErr("%s is not a string of 1 to %d characters", key, maxClaimText)
		}
		return maskText(s), nil
	case "rule_ids":
		return ruleIDsFact(key, v)
	case "disclosed_refs", "offered_refs":
		shape := resourceRe
		if key == "offered_refs" { // the resources behind the options of a question (A2318), stored masked
			shape = maskedRefRe
		}
		list, err := listFact(key, v)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if !shape.MatchString(r) {
				return nil, projErr("%s holds %q, which is not a resource reference", key, r)
			}
		}
		for i, r := range list {
			list[i] = mask(r) // masked like any other string (A331); the reader matches a reference by the same function on both sides
		}
		return list, nil
	}
	switch x := v.(type) {
	case nil, bool:
		return x, nil
	case string:
		if len([]rune(x)) > maxFactString {
			return nil, projErr("%s is longer than %d characters", key, maxFactString)
		}
		if re, ok := idShapes[key]; ok && re.MatchString(x) && (citedMintedID(key, x, known) || mask(x) == x) {
			return x, nil // an ID cited by other facts, in the shape of its contract (PERD 32.3 prefixes); anything else is masked
		}
		return mask(x), nil
	case json.Number:
		return intFact(key, x, 0, maxServedInt)
	case []any:
		list, err := listFact(key, x)
		if err != nil {
			return nil, err
		}
		for i, item := range list {
			list[i] = mask(item) // a list fact is text like any scalar; the references of disclosed_refs have their own branch and are checked by pattern
		}
		return list, nil
	}
	return nil, projErr("%s is not a scalar or a list of strings", key)
}

// citedMintedID is true for an ID the core minted and the Record itself names: a lower-case prefix, an underscore and the 26 Crockford characters of a ULID, and the object_ref of
// an event of this correlation (known). The shape alone is no proof, since digits satisfy it (the Security Reviewer's finding on noema#492: 26 digits, or a card number followed by
// letters, has the shape), so an ID is exempt from masking only when the Record cites it as an object. Such an ID may hold a run of digits (about one in fifteen does), and the
// reader matches on it, so it is served as written. A request ID is chosen by the caller, so it is never exempt; any other ID that holds a long run of digits is masked.
func citedMintedID(key, id string, known map[string]bool) bool {
	if key == "request_id" || !known[id] {
		return false
	}
	_, body, ok := strings.Cut(id, "_")
	return ok && mintedBody.MatchString(body)
}

func enumFact(key string, v any, set map[string]bool) (any, error) {
	s, ok := v.(string)
	if !ok || !set[s] {
		return nil, projErr("%s is not a value of its contract enum", key)
	}
	return s, nil
}

func patternFact(key string, v any, re *regexp.Regexp) (any, error) {
	s, ok := v.(string)
	if !ok || !re.MatchString(s) {
		return nil, projErr("%s does not match its contract pattern", key)
	}
	return s, nil
}

func intFact(key string, v any, lo, hi int64) (any, error) {
	n, ok := v.(json.Number)
	if !ok {
		return nil, projErr("%s is not an integer", key)
	}
	i, err := n.Int64()
	if err != nil || i < lo || i > hi {
		return nil, projErr("%s is not an integer from %d to %d", key, lo, hi)
	}
	return i, nil
}

func listFact(key string, v any) ([]string, error) {
	raw, ok := v.([]any)
	if !ok || len(raw) > maxFactList {
		return nil, projErr("%s is not a list of at most %d strings", key, maxFactList)
	}
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		s, ok := x.(string)
		if !ok || len([]rune(s)) > maxFactString {
			return nil, projErr("%s holds an item that is not a string of at most %d characters", key, maxFactString)
		}
		out = append(out, s)
	}
	return out, nil
}

// facts projects the listed payload keys and checks the required ones are present.
func facts(p projection, known map[string]bool, payload map[string]any, extra map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, k := range p.keys {
		v, ok := payload[k]
		if !ok {
			continue
		}
		f, err := fact(k, v, known)
		if err != nil {
			return nil, err
		}
		out[k] = f
	}
	for k, v := range extra {
		f, err := fact(k, v, known)
		if err != nil {
			return nil, err
		}
		out[k] = f
	}
	for _, k := range p.required {
		if _, ok := out[k]; !ok {
			return nil, projErr("the required fact %s is missing", k)
		}
	}
	return out, nil
}

// stored is one verified event of the correlation, decoded.
type stored struct {
	id, eventType, objectRef, writtenBy, kind string
	at                                        string
	body                                      map[string]any
	payload                                   map[string]any
}

// item is one reconstruction item (reconstruction.v3.json $defs/Item).
type item struct {
	section string
	value   map[string]any
}

// project turns the correlation's events, in chain order, into section items.
func project(events []stored) ([]item, error) {
	known := make(map[string]bool, len(events))
	for _, ev := range events {
		known[ev.objectRef] = true
	}
	var out []item
	for i, ev := range events {
		p, ok := projections[ev.eventType]
		if !ok {
			continue
		}
		if !objectRefRe.MatchString(ev.objectRef) {
			return nil, projErr("event %s has an object_ref outside the contract pattern", ev.id)
		}
		mk := func(f map[string]any) item {
			return item{p.section, map[string]any{"record_event_id": ev.id, "object_ref": ev.objectRef, "basis": p.basis, "facts": f}}
		}
		switch ev.eventType {
		case evExplanation:
			claims, ok := ev.payload["claims"].([]any)
			if !ok {
				return nil, projErr("event %s has no list of claims", ev.id)
			}
			for _, c := range claims {
				claim, ok := c.(map[string]any)
				if !ok {
					return nil, projErr("event %s holds a claim that is not an object", ev.id)
				}
				f, err := facts(p, known, claim, nil)
				if err != nil {
					return nil, err
				}
				out = append(out, mk(f))
			}
			continue
		case evDispatch:
			if receiptFollows(events, i) {
				continue // the receipt of this attempt is its ACTION item
			}
			capability := capabilityOf(events, i)
			extra := map[string]any{"capability_id": capability, "execution_state": "DISPATCHED", "grant_state": grantState(events, i)}
			f, err := facts(p, known, ev.payload, extra)
			if err != nil {
				return nil, fmt.Errorf("dispatch %s: %w", ev.id, err)
			}
			out = append(out, mk(f))
			continue
		case evReceipt:
			capability := capabilityOf(events, i)
			extra := map[string]any{"capability_id": capability, "grant_state": grantState(events, i)}
			f, err := facts(p, known, ev.payload, extra)
			if err != nil {
				return nil, fmt.Errorf("receipt %s: %w", ev.id, err)
			}
			out = append(out, mk(f))
			continue
		case evVerdict:
			if strings.HasPrefix(ev.objectRef, "hof_") {
				continue // Outcome's verdict that a handoff was opened (A1891) is about no write; its HANDOFF_OPENED event is served with its payload
			}
			payload := ev.payload
			if doc, ok := ev.payload["verdict"].(map[string]any); ok {
				// Outcome's event carries the signed verdict document; its verdict and id are the facts. The capability is the one of the receipt it verified.
				payload = map[string]any{"verdict": doc["verdict"], "verdict_id": doc["verdict_id"], "capability_id": capabilityOfReceipt(events, doc["receipt_id"])}
			}
			f, err := facts(p, known, payload, nil)
			if err != nil {
				return nil, fmt.Errorf("verdict %s: %w", ev.id, err)
			}
			out = append(out, mk(f))
			continue
		case "EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED", "EFFECT_SLOT_APPLIED", "EFFECT_SLOT_UNKNOWN", "EFFECT_SLOT_RELEASED":
			// The state of the remedy's slot is the event's own type (enums.v2 SlotState), never a payload member.
			f, err := facts(p, known, ev.payload, map[string]any{"slot_state": strings.TrimPrefix(ev.eventType, "EFFECT_SLOT_")})
			if err != nil {
				return nil, fmt.Errorf("event %s: %w", ev.id, err)
			}
			out = append(out, mk(f))
			continue
		case "WORK_ORDER_ISSUED":
			// A tier-C command is the only one handed off as a work order (INV-34, REQ-EXE-010): any other tier is a record that cannot be served.
			if ev.payload["tier"] != "C" {
				return nil, projErr("event %s: a work order names a tier other than C", ev.id)
			}
		case evClarify:
			f, err := facts(p, known, ev.payload, map[string]any{"clarification_asked": true})
			if err != nil {
				return nil, err
			}
			out = append(out, mk(f))
			continue
		}
		f, err := facts(p, known, ev.payload, nil)
		if err != nil {
			return nil, fmt.Errorf("event %s: %w", ev.id, err)
		}
		out = append(out, mk(f))
	}
	return out, nil
}

// capabilityOf is the pack capability an action was dispatched under. The dispatch records it as "capability" (ruling A117: the execution-limits budget key; the
// reconstruction outputs it as capability_id); logical_action is the grant's
// capability, a pack ID, since the fix of G1 (noema#243), and is only the fallback for a Record written before the dispatch carried the capability. The event at i is a
// dispatch or a receipt of one attempt of one grant.
func capabilityOf(events []stored, i int) any {
	ev := events[i]
	grant, _ := ev.payload["grant_id"].(string)
	if grant == "" {
		grant = ev.objectRef
	}
	attempt, _ := ev.payload["attempt"].(json.Number)
	for j := range events {
		d := events[j]
		if d.eventType != evDispatch || d.objectRef != grant {
			continue
		}
		if a, _ := d.payload["attempt"].(json.Number); a == attempt {
			if c, ok := d.payload["capability"]; ok {
				return c
			}
		}
	}
	return ev.payload["logical_action"]
}

// capabilityOfReceipt is the capability of the receipt with the given receipt_id, or nil when the Record holds no such receipt.
func capabilityOfReceipt(events []stored, receiptID any) any {
	for i, ev := range events {
		if ev.eventType == evReceipt && ev.payload["receipt_id"] == receiptID {
			return capabilityOf(events, i)
		}
	}
	return nil
}

// receiptFollows reports whether the dispatch at i has a RECEIPT of the same grant and attempt after it.
func receiptFollows(events []stored, i int) bool {
	d := events[i]
	attempt, _ := d.payload["attempt"].(json.Number)
	for j := i + 1; j < len(events); j++ {
		r := events[j]
		if r.eventType != evReceipt || r.objectRef != d.objectRef {
			continue
		}
		if a, _ := r.payload["attempt"].(json.Number); a == attempt {
			return true
		}
	}
	return false
}

// grantState derives the grant's state at the moment of the spend behind the receipt at index i, from the Record alone
// (reconstruction.v3.json, ACTION grant_state): VALID only when the grant was issued in this correlation, spent once,
// for this attempt, before it expired, for this capability, and not voided first. Any other value on a dispatch is a
// breach of INV-03 that the reconstruction shows rather than hides.
func grantState(events []stored, i int) string {
	rc := events[i]
	grantID, _ := rc.payload["grant_id"].(string)
	if grantID == "" {
		grantID = rc.objectRef // a dispatch names its grant by its object_ref
	}
	attempt, _ := rc.payload["attempt"].(json.Number)
	var issued *stored
	spends, spendIdx := 0, -1
	voidedBeforeSpend := false
	for j := 0; j < i; j++ {
		ev := events[j]
		if ev.objectRef != grantID {
			continue
		}
		switch ev.eventType {
		case evGrantIssued:
			if issued == nil {
				issued = &events[j]
			}
		case evGrantSpent:
			spends++
			if a, _ := ev.payload["attempt"].(json.Number); spendIdx < 0 && a == attempt {
				spendIdx = j
			}
		case evGrantVoided:
			if spendIdx < 0 {
				voidedBeforeSpend = true
			}
		}
	}
	switch {
	case grantID == "" || issued == nil:
		return grantMissing
	case spendIdx < 0 || voidedBeforeSpend:
		return grantUnmatched
	case spends > 1:
		return grantSpent
	}
	if exp, ok := issued.payload["expires_at"].(string); ok {
		e, err1 := time.Parse(time.RFC3339Nano, exp)
		s, err2 := time.Parse(time.RFC3339Nano, events[spendIdx].at)
		if err1 != nil || err2 != nil || !s.Before(e) {
			return grantExpired
		}
	}
	if c, ok := issued.payload["capability_id"].(string); ok && c != capabilityOf(events, i) {
		return grantUnmatched
	}
	return grantValid
}

// timelineText is the rendered line for one event: its type in words and its emitter. It is built from the Record only
// and names IDs, never personal data.
func timelineText(ev stored) string {
	words := strings.ToLower(strings.ReplaceAll(ev.eventType, "_", " "))
	text := strings.ToUpper(words[:1]) + words[1:] + " (" + ev.writtenBy + ")"
	if ev.kind != "" {
		text += ": " + ev.kind
	}
	if r := []rune(text); len(r) > maxTimelineText {
		text = string(r[:maxTimelineText])
	}
	return mask(text)
}
