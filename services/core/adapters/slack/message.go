package slack

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// subjectPrefix is the one kind of subject the connector serves.
const subjectPrefix = "noema.handoff:"

// params is the closed set of parameters: each a string of codes and references, never prose (A1873). None of the patterns admits a space, '<', '>', '@', '&' or a control character, so no value
// can carry a sentence, a mention or the target's markup.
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

// text is the message: fixed wording around the closed parameters.
func text(p map[string]json.RawMessage) (string, error) {
	v := map[string]string{}
	for name := range params {
		var s string
		if err := json.Unmarshal(p[name], &s); err != nil {
			return "", err
		}
		v[name] = s
	}
	evidence := "none"
	if v["evidence_refs"] != "" {
		evidence = strings.ReplaceAll(v["evidence_refs"], ",", ", ")
	}
	return strings.Join([]string{
		"Noema handoff " + v["handoff_ref"],
		"Decision: " + v["decision_ref"],
		"Reason code: " + v["reason"],
		"Still unresolved: " + v["unresolved"],
		"Target: " + v["target_ref"],
		"Evidence references: " + evidence,
		"Open the operator console to act on it. Replies to this message are not read.",
	}, "\n"), nil
}

// The metadata of a message: an event type of our own and one opaque reference.
const eventType = "noema_handoff"

type metadata struct {
	EventType    string  `json:"event_type"`
	EventPayload payload `json:"event_payload"`
}

type payload struct {
	Reference string `json:"reference"`
}

// referenceRe reads a reference: the handoff, the idempotency key and the digest of the payload. The lookup needs all three to say which handoff, which key and which payload a message is.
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

// preStore are the documented error codes of a post that the target refuses before it stores anything: a definite refusal. Every other code leaves the outcome to the read-back.
var preStore = []string{"channel_not_found", "not_in_channel", "is_archived", "restricted_action", "no_text", "msg_too_long", "invalid_json", "json_not_object", "invalid_arguments", "invalid_metadata_format",
	"metadata_must_be_sent_from_app", "metadata_too_large"}

// refusedCredential are the codes that say the credential does not work or lacks its scope.
var refusedCredential = []string{"not_authed", "invalid_auth", "account_inactive", "token_revoked", "token_expired", "missing_scope", "no_permission", "org_login_required", "not_allowed_token_type"}

func isCredential(code string) bool { return slices.Contains(refusedCredential, code) }
