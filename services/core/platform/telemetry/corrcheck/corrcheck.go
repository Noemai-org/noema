// Package corrcheck checks the correlation chain of an action in the Record, of a log line and of a metric series (OBS-04; REQ-AUD-004, REQ-OBS-002; SoT 43.11, 49; AGENT-13; PERD 44.2).
// Standard library, plus the row type of the Record and the sample type of the registry. It reads; it writes nothing and repairs nothing.
//
// A finding names a kind, the event, and a fixed sentence. It never carries a payload value, a log value or a label value: the checker's output is safe to log (AGENT-13).
//
// What the Record check covers, from the identifiers the emitters write today (verified against a real run, adapters/outcome_e2e): every row carries a correlation ID of the contract's shape
// that is the action's own, the same one in the signed body and, where a payload names it, in the payload; every row has its event ID (the record_event_id of SoT 43.11); a grant event's object
// is a grant, a decision event's a decision, a verdict event's a verdict; a receipt names the grant it is of, a verification read names its receipt and verdict, a verdict names its receipt;
// and each link points to an event of the same case. The checks are rules of the chain's own shape, not a second source of truth: the Record is.
package corrcheck

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Kind names a finding. The set is closed.
type Kind string

// The finding kinds.
const (
	CorrelationAbsent      Kind = "CORRELATION_ABSENT"
	CorrelationMalformed   Kind = "CORRELATION_MALFORMED"
	CorrelationOther       Kind = "CORRELATION_OTHER"
	BodyCorrelationDiffers Kind = "BODY_CORRELATION_DIFFERS"
	EventIDAbsent          Kind = "EVENT_ID_ABSENT"
	LinkAbsent             Kind = "LINK_ABSENT"
	LinkDangling           Kind = "LINK_DANGLING"
	LinkConflict           Kind = "LINK_CONFLICT"
	PayloadUnreadable      Kind = "PAYLOAD_UNREADABLE"
	LogUnreadable          Kind = "LOG_UNREADABLE"
	LogCorrelationAbsent   Kind = "LOG_CORRELATION_ABSENT"
	LogCorrelationBad      Kind = "LOG_CORRELATION_MALFORMED"
	SeriesCarriesIdentity  Kind = "SERIES_CARRIES_IDENTITY"
)

// Finding is one failed check. Detail is fixed text.
type Finding struct {
	Kind      Kind
	Seq       int64
	EventID   string
	EventType string
	Detail    string
}

// correlationShape is the contract's correlation ID (record/chain: corr_ and 2 to 32 letters or digits; platform/telemetry has the same).
var correlationShape = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)

// objectPrefix is the identifier an event's object_ref must be, by event type (PERD 32.2, as the emitters write them).
var objectPrefix = map[string]string{"DECISION_MADE": "dec_", "GRANT_ISSUED": "grt_", "REVALIDATION_PASSED": "grt_", "GRANT_SPENT": "grt_", "DISPATCH_ATTEMPTED": "grt_", "RECEIPT": "grt_", "VERDICT": "ver_"}

func finding(r chain.Row, k Kind, detail string) Finding {
	return Finding{Kind: k, Seq: r.Seq, EventID: r.EventID, EventType: r.EventType, Detail: detail}
}

// CheckCorrelation checks the rows of one action, all the rows of the correlation, in any order. With completed set, the action must hold a verdict and every read's verdict must be one of the action's.
func CheckCorrelation(rows []chain.Row, correlationID string, completed bool) []Finding {
	var out []Finding
	docs := make([]map[string]any, len(rows)) // the parsed payloads
	issued, receipts, verdicts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, r := range rows {
		out = append(out, checkRow(r, correlationID)...)
		if r.Payload != nil {
			var m map[string]any
			if err := json.Unmarshal([]byte(*r.Payload), &m); err != nil {
				out = append(out, finding(r, PayloadUnreadable, "the payload is not a JSON object"))
			} else {
				docs[i] = m
			}
		}
		if r.AboutHandoff() {
			continue // it is not the verdict of a write (A1891)
		}
		switch r.EventType {
		case "GRANT_ISSUED":
			issued[r.ObjectRef] = true
		case "VERDICT":
			if !r.AboutHandoff() {
				verdicts[r.ObjectRef] = true
			}
		case "RECEIPT":
			if id, ok := str(docs[i], "receipt_id"); ok {
				receipts[id] = true
			}
		}
	}
	for i, r := range rows {
		out = append(out, checkLinks(r, docs[i], correlationID, issued, receipts, verdicts, completed)...)
	}
	if completed && len(verdicts) == 0 {
		out = append(out, Finding{Kind: LinkAbsent, Detail: "a completed correlation holds a VERDICT event"})
	}
	return out
}

func checkRow(r chain.Row, correlationID string) []Finding {
	var out []Finding
	switch {
	case r.CorrelationID == "":
		out = append(out, finding(r, CorrelationAbsent, "the row has no correlation ID"))
	case !correlationShape.MatchString(r.CorrelationID):
		out = append(out, finding(r, CorrelationMalformed, "the correlation ID does not have the contract's shape"))
	case r.CorrelationID != correlationID:
		out = append(out, finding(r, CorrelationOther, "the row belongs to another correlation"))
	}
	if r.EventID == "" {
		out = append(out, finding(r, EventIDAbsent, "the row has no event ID"))
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
		out = append(out, finding(r, PayloadUnreadable, "the signed body is absent or not a JSON object"))
	} else if c, _ := body["correlation_id"].(string); c != r.CorrelationID {
		out = append(out, finding(r, BodyCorrelationDiffers, "the signed body's correlation ID is not the row's"))
	}
	return out
}

func str(doc map[string]any, key string) (string, bool) {
	s, ok := doc[key].(string)
	return s, ok && s != ""
}

func checkLinks(r chain.Row, doc map[string]any, correlationID string, issued, receipts, verdicts map[string]bool, completed bool) []Finding {
	if r.AboutHandoff() {
		return checkHandoffVerdict(r, doc)
	}
	var out []Finding
	if p, ok := objectPrefix[r.EventType]; ok && !strings.HasPrefix(r.ObjectRef, p) && !r.AboutHandoff() {
		out = append(out, finding(r, LinkAbsent, "the event's object is not the identifier its type is of"))
	}
	if c, ok := str(doc, "correlation_id"); ok && c != correlationID {
		out = append(out, finding(r, LinkConflict, "the payload names another correlation"))
	}
	if grantEvent[r.EventType] && strings.HasPrefix(r.ObjectRef, "grt_") && len(issued) > 0 && !issued[r.ObjectRef] {
		out = append(out, finding(r, LinkDangling, "the grant was not issued in this correlation"))
	}
	switch r.EventType {
	case "GRANT_SPENT", "RECEIPT":
		g, ok := str(doc, "grant_id")
		switch {
		case !ok:
			out = append(out, finding(r, LinkAbsent, "the payload names no grant"))
		case g != r.ObjectRef:
			out = append(out, finding(r, LinkConflict, "the payload's grant is not the event's object"))
		}
	}
	switch r.EventType {
	case "RECEIPT":
		if id, ok := str(doc, "receipt_id"); !ok || !strings.HasPrefix(id, "rcp_") {
			out = append(out, finding(r, LinkAbsent, "the payload names no receipt"))
		}
	case "VERIFICATION_READ":
		rc, okR := str(doc, "receipt_id")
		vd, okV := str(doc, "verdict_id")
		if !okR || !okV {
			out = append(out, finding(r, LinkAbsent, "the read names no receipt or no verdict"))
			break
		}
		if !receipts[rc] {
			out = append(out, finding(r, LinkDangling, "the read's receipt is not in this correlation"))
		}
		if completed && !verdicts[vd] {
			out = append(out, finding(r, LinkDangling, "the read's verdict is not in this correlation"))
		}
	case "VERDICT":
		if r.AboutHandoff() { // A1891: it names the handoff that was opened, and no receipt
			if h, ok := str(doc, "handoff_ref"); r.Payload != nil && (!ok || h != r.ObjectRef) {
				out = append(out, finding(r, LinkConflict, "the verdict on a handoff does not name the event's object"))
			}
			break
		}
		v, _ := doc["verdict"].(map[string]any)
		vd, okV := str(v, "verdict_id")
		rc, okR := str(v, "receipt_id")
		switch {
		case doc == nil || !okV || !okR:
			out = append(out, finding(r, LinkAbsent, "the verdict names no verdict ID or no receipt"))
		case vd != r.ObjectRef:
			out = append(out, finding(r, LinkConflict, "the verdict's ID is not the event's object"))
		case !receipts[rc]:
			out = append(out, finding(r, LinkDangling, "the verdict's receipt is not in this correlation"))
		}
		if c, ok := str(v, "correlation_id"); ok && c != correlationID {
			out = append(out, finding(r, LinkConflict, "the verdict names another correlation"))
		}
	}
	if r.Payload == nil && payloadRequired[r.EventType] {
		out = append(out, finding(r, LinkAbsent, "the event has no payload, and its links are in it"))
	}
	return out
}

// checkHandoffVerdict checks the verdict on the opening of a handoff (handoff-verdict-payload.v1): it names the handoff it is about, and no receipt.
func checkHandoffVerdict(r chain.Row, doc map[string]any) []Finding {
	switch ref, ok := str(doc, "handoff_ref"); {
	case !ok:
		return []Finding{finding(r, LinkAbsent, "the verdict names no handoff")}
	case ref != r.ObjectRef:
		return []Finding{finding(r, LinkConflict, "the verdict's handoff is not the event's object")}
	}
	return nil
}

var grantEvent = map[string]bool{"REVALIDATION_PASSED": true, "GRANT_SPENT": true, "DISPATCH_ATTEMPTED": true, "RECEIPT": true}
var payloadRequired = map[string]bool{"RECEIPT": true, "VERIFICATION_READ": true, "VERDICT": true, "GRANT_SPENT": true}

// CheckChain groups a tenant's rows by correlation and checks each action (as not completed: whether an action is completed is the caller's to say, CheckCorrelation). A row with no correlation ID cannot be
// grouped and is reported on its own.
func CheckChain(rows []chain.Row) []Finding {
	var out []Finding
	by := map[string][]chain.Row{}
	for _, r := range rows {
		if r.CorrelationID == "" {
			out = append(out, finding(r, CorrelationAbsent, "the row has no correlation ID"))
			continue
		}
		by[r.CorrelationID] = append(by[r.CorrelationID], r)
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, CheckCorrelation(by[k], k, false)...)
	}
	return out
}

// CheckLogLine checks one JSON log line of the request path: it is a JSON object whose correlation_id is the contract's shape (REQ-AUD-004: 100% of request-path lines carry it). The full field
// set of PERD 44.2 is the log linter's (REC-02), not this check's.
func CheckLogLine(line []byte) []Finding {
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil || m == nil {
		return []Finding{{Kind: LogUnreadable, Detail: "the line is not a JSON object"}}
	}
	v, present := m["correlation_id"]
	if !present || v == "" || v == nil {
		return []Finding{{Kind: LogCorrelationAbsent, Detail: "the line has no correlation_id"}}
	}
	if s, ok := v.(string); !ok || !correlationShape.MatchString(s) {
		return []Finding{{Kind: LogCorrelationBad, Detail: "the line's correlation_id does not have the contract's shape"}}
	}
	return nil
}

var (
	enumWord  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	digitRun  = regexp.MustCompile(`[0-9]{5}`)
	longRun   = regexp.MustCompile(`[0-9A-Za-z]{10,}`)
	idPrefix  = []string{"corr_", "ten_", "usr_", "ses_", "req_", "int_", "dec_", "grt_", "rcp_", "ver_", "cas_", ids.WorkItem + "_", "recev_", "evr_", "obx_", "inv_"}
	idLabel   = map[string]bool{"tenant": true, "principal": true, "session": true, "user": true, "account": true, ids.WorkItem: true, "request": true, "intent": true, "decision": true, "grant": true, "receipt": true, "verdict": true}
	spanLabel = map[string]bool{"trace_id": true, "span_id": true}
)

// CheckSamples checks the exposed series: no label is named for an identifier or a person, and no label value is an identifier, a digit run or free text. A series that carries a correlation ID
// would be one series per case (PERD 44.1: enums only). Metrics have no exemplars in this code, so there is no exemplar path to check.
func CheckSamples(samples []metrics.Sample) []Finding {
	var out []Finding
	for _, s := range samples {
		keys := make([]string, 0, len(s.Labels))
		for k := range s.Labels {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.HasSuffix(k, "_id") || idLabel[k] || spanLabel[k] {
				out = append(out, Finding{Kind: SeriesCarriesIdentity, EventType: s.Name, Detail: "a label is named for an identifier or a person"})
			}
			if looksLikeID(s.Labels[k]) {
				out = append(out, Finding{Kind: SeriesCarriesIdentity, EventType: s.Name, Detail: "a label value is not an enum word"})
			}
		}
	}
	return out
}

func looksLikeID(v string) bool {
	if !enumWord.MatchString(v) || digitRun.MatchString(v) {
		return true
	}
	for _, p := range idPrefix {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	for _, run := range longRun.FindAllString(v, -1) {
		if strings.ContainsAny(run, "0123456789") {
			return true
		}
	}
	return false
}
