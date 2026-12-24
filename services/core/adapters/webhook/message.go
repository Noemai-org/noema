package webhook

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// subjectPrefix is the one kind of subject the connector serves.
const subjectPrefix = "noema.handoff:"

// params is the closed set of parameters: each a string of codes and references, never prose (A1873). None of the patterns admits a space, '<', '>', '@', '&' or a control character, so no value
// can carry a sentence or markup.
var params = map[string]*regexp.Regexp{
	"handoff_ref":   regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`),
	"decision_ref":  regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,40}\z`),
	"reason":        regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`),
	"unresolved":    regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`),
	"evidence_refs": regexp.MustCompile(`\A([A-Za-z0-9_.:*-]{1,64}(,[A-Za-z0-9_.:*-]{1,64})*)?\z`),
	"target_ref":    regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[*]{0,8}[A-Za-z0-9]{1,4}\z`),
}

const maxEvidence = 512

func handoffOf(subject string) (string, bool) {
	ref, ok := strings.CutPrefix(subject, subjectPrefix)
	return ref, ok && params["handoff_ref"].MatchString(ref)
}

// plan is the allowlist of an apply request. Every parameter is required and every other name is refused; nothing is dropped and nothing is sent (A886).
func plan(req contracts.ActionConnectorV1ApplyRequest) (map[string]json.RawMessage, string) {
	ref, ok := handoffOf(string(req.SubjectRef))
	if !ok {
		return nil, "SUBJECT_NOT_SERVED"
	}
	if len(req.Params) != len(params) {
		return nil, "PARAMETER_INVALID"
	}
	out := map[string]json.RawMessage{}
	for name, raw := range req.Params {
		re, known := params[name]
		var v string
		if !known || len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &v) != nil || !re.MatchString(v) || len(v) > maxEvidence {
			return nil, "PARAMETER_INVALID"
		}
		if name == "handoff_ref" && v != ref {
			return nil, "SUBJECT_MISMATCH"
		}
		canonical, err := json.Marshal(v)
		if err != nil {
			return nil, "PARAMETER_INVALID"
		}
		out[name] = canonical
	}
	return out, ""
}

// delivery is the body of a POST: codes and references only. Reference is what the status is read by, DeliveryReference which delivery this is.
type delivery struct {
	Type              string `json:"type"`
	Reference         string `json:"reference"`
	DeliveryReference string `json:"delivery_reference"`
	DecisionRef       string `json:"decision_ref"`
	Reason            string `json:"reason"`
	Unresolved        string `json:"unresolved"`
	EvidenceRefs      string `json:"evidence_refs"`
	TargetRef         string `json:"target_ref"`
}

const deliveryType = "noema.handoff"

// body builds the exact bytes that are signed and sent. The same request always gives the same bytes; the time is in the signature, not here.
func body(handoff, ref string, p map[string]json.RawMessage) ([]byte, error) {
	d := delivery{Type: deliveryType, Reference: handoff, DeliveryReference: ref}
	for name, into := range map[string]*string{"decision_ref": &d.DecisionRef, "reason": &d.Reason, "unresolved": &d.Unresolved, "evidence_refs": &d.EvidenceRefs, "target_ref": &d.TargetRef} {
		if err := json.Unmarshal(p[name], into); err != nil {
			return nil, err
		}
	}
	return json.Marshal(d)
}

// referenceRe reads a reference: the handoff, the idempotency key and the digest of the payload. The lookup needs all three to say which handoff, which key and which payload a delivery is.
var referenceRe = regexp.MustCompile(`\Anhr1\.(hof_[0-9A-Za-z]{2,32})\.([0-9a-f]{64})\.([0-9a-f]{64})\z`)

const (
	keyPrefix    = "idk_v1_"
	digestPrefix = "sha256:"
)

func reference(handoff, key, digest string) string {
	return "nhr1." + handoff + "." + strings.TrimPrefix(key, keyPrefix) + "." + strings.TrimPrefix(digest, digestPrefix)
}

func parseReference(s string) (handoff, key, digest string, ok bool) {
	m := referenceRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", "", false
	}
	return m[1], keyPrefix + m[2], digestPrefix + m[3], true
}
