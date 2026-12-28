package reconstruct

import "github.com/Noemai-org/noema/services/core/platform/ids"

// The three payloads of record-event.v4 minor 4.14 (A1956, A1957, TRU-15; REQ-AUD-003, A1110), restated as payload_allow.go restates the others and held to the contract by the same test.

const (
	patHash      = `^sha256:[0-9a-f]{64}$`
	patPackID    = `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`
	patSlotName  = `^[a-z][a-z0-9_]*$`
	patFactID    = `^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`
	patTimestamp = `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`
)

var (
	packID    = shape{kind: "string", pats: []string{patPackID}}
	graphNode = shape{kind: "string", pats: []string{patSlotName}, maxLen: 64}
	planStep  = shape{kind: "integer", hi: maxSafeInt, hasHi: true}
	factID    = shape{kind: "string", pats: []string{patFactID}}
)

var planCreated = []payloadForm{{def: "PlanCreatedPayload",
	members: map[string]shape{
		"admitting_edges": {kind: "array", unique: true, items: &shape{kind: "object",
			members:  map[string]shape{"step_index": planStep, "from_node": graphNode, "to_node": graphNode},
			required: []string{"from_node", "step_index", "to_node"}}},
		"decision_id":   {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
		"graph_id":      packID,
		"graph_version": {kind: "string", pats: []string{`^[0-9]+\.[0-9]+\.[0-9]+$`}},
		"intent_node":   packID,
		"plan_hash":     {kind: "string", pats: []string{patHash}},
		"plan_id":       {kind: "string", pats: []string{`^pln_[0-9A-Za-z]{2,32}$`}},
		"steps": {kind: "array", minItems: 1, items: &shape{kind: "object",
			members:  map[string]shape{"step": planStep, "node_id": graphNode, "capability_id": packID},
			required: []string{"capability_id", "node_id", "step"}}},
	},
	required: []string{"decision_id", "graph_version", "intent_node", "plan_hash", "plan_id", "steps"},
}}

var confirmationReceived = []payloadForm{{def: "ConfirmationReceivedPayload",
	members: map[string]shape{
		"accepted": {kind: "boolean"},
		"approval": {kind: "object",
			members: map[string]shape{
				"authenticated_at": {kind: "string", pats: []string{patTimestamp}},
				"binding_hash":     {kind: "string", pats: []string{patHash}},
				"channel":          {kind: "string", pats: []string{patSlotName}},
				"method":           {kind: "array", minItems: 1, unique: true, items: &factID},
				"sig": {kind: "object",
					members: map[string]shape{
						"key_id": {kind: "string", pats: []string{`^trust\.ed25519\.[1-9][0-9]{0,5}$`}, text: textKeyID},
						"value":  {kind: "string", pats: []string{`^[0-9a-f]{128}$`}, text: textSignature},
					},
					required: []string{"key_id", "value"}},
			},
			required: []string{"authenticated_at", "binding_hash", "channel", "method", "sig"}},
		"confirmation_id":         {kind: "string", pats: []string{`^cfe_[0-9A-Za-z]{2,32}$`}},
		"confirmation_request_id": {kind: "string", pats: []string{`^cfr_[0-9A-Za-z]{2,32}$`}},
	},
	required: []string{"accepted", "confirmation_id", "confirmation_request_id"},
}}

// answerText and answerTexts are the text members of the structured answer: 1 to 300 characters with no run of five or more digits.
var answerText = shape{kind: "string", minLen: 1, maxLen: 300, text: textDigits}

func answerTexts(most int) shape { return shape{kind: "array", maxItems: most, items: &answerText} }

// sentAnswer is the answer document that was sent (investigation-response.v1 last_answer).
var sentAnswer = shape{kind: "object",
	members: map[string]shape{
		"advice":                     {kind: "object", members: map[string]shape{"do": answerTexts(4), "do_not": answerTexts(4)}, required: []string{"do", "do_not"}},
		ids.WorkItem + "_ref_masked": {kind: "string", minLen: 1, maxLen: 64, text: textMasked},
		"done":                       {kind: "object", members: map[string]shape{"summary": answerText, "verified": {kind: "boolean"}}, required: []string{"summary", "verified"}},
		"found":                      answerTexts(8),
		"next":                       {kind: "object", members: map[string]shape{"what": answerText, "when": {kind: "string", minLen: 1, maxLen: 100, text: textDigits}}, required: []string{"what"}},
		"not_known": {kind: "array", maxItems: 8, items: &shape{kind: "object",
			members: map[string]shape{"what": answerText, "why": answerText}, required: []string{"what", "why"}}},
		"schema_version": {kind: "string", pats: []string{`^[0-9]+\.[0-9]+$`}},
	},
	required: []string{"advice", "done", "found", "next", "not_known", "schema_version"}}

var explanationRendered = []payloadForm{explanationNoClaim, {def: "ExplanationRenderedPayload",
	members: map[string]shape{
		"answer": sentAnswer,
		"claims": {kind: "array", minItems: 1, items: &shape{kind: "object",
			members: map[string]shape{
				"bound_fact_status": {kind: "string", enum: []string{"KNOWN"}, nullable: true},
				"disclosed_refs":    {kind: "array", unique: true, items: &shape{kind: "string", pats: []string{`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`}}},
				"fact_id":           factID,
				"fact_ids":          {kind: "array", minItems: 1, unique: true, items: &factID},
				"text":              {kind: "string", minLen: 1, maxLen: 300, text: textClaim},
			},
			required: []string{"bound_fact_status", "disclosed_refs", "text"}}},
		"template_id":      {kind: "string", pats: []string{`^[A-Za-z][A-Za-z0-9-]*/[a-z][a-z0-9._]*/[A-Z][A-Z0-9_]*$`}},
		"template_version": {kind: "string", pats: []string{patHash}},
		"validator_result": {kind: "string", enum: []string{"PASSED"}},
	},
	required: []string{"claims", "template_id", "template_version", "validator_result"},
}}
