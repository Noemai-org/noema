package reconstruct

// The payload forms record-event.v4 minor 4.15 adds (A2156, A2157; TRU-14; REQ-AUD-003, A1110), restated as payload_allow.go restates the others and held to the contract by the same test. Each
// is selected by a member the other forms of its type do not have.

var (
	principalRef = shape{kind: "string", pats: []string{`^usr_[0-9A-Za-z]{2,32}$`}}
	timestamp    = shape{kind: "string", pats: []string{patTimestamp}}
	hash         = shape{kind: "string", pats: []string{patHash}}
)

var trustRefusedNoIntent = payloadForm{def: "TrustRefusedNoIntentPayload", when: "reference_hash",
	members:  map[string]shape{"principal_ref": principalRef, "reason_codes": reasonCodes, "reference_hash": hash},
	required: []string{"principal_ref", "reason_codes", "reference_hash"},
}

var trustRefusedSummary = payloadForm{def: "TrustRefusedSummaryPayload", when: "refused_count",
	members: map[string]shape{"counted_from": timestamp, "counted_to": timestamp, "principal_ref": principalRef,
		"refused_count": {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true}},
	required: []string{"counted_from", "counted_to", "principal_ref", "refused_count"},
}

var explanationNoClaim = payloadForm{def: "ExplanationNoClaimPayload", when: "decision_id",
	members: map[string]shape{
		"answer":           sentAnswer,
		"claims":           {kind: "array", empty: true, items: &shape{kind: "string", minLen: 1, maxLen: 300, text: textClaim}},
		"decision_id":      {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
		"template_id":      {kind: "string", pats: []string{`^[A-Za-z][A-Za-z0-9-]*/[a-z][a-z0-9._]*/[A-Z][A-Z0-9_]*$`}},
		"template_version": hash,
		"validator_result": {kind: "string", enum: []string{"PASSED"}},
	},
	required: []string{"claims", "decision_id", "template_id", "template_version", "validator_result"},
}
