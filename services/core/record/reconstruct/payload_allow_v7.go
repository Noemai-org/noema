package reconstruct

import "strings"

// The payload form record-event.v7 changes (A2411, R17 of 2 Jan 2027; TRU-14; REQ-AUD-003, REQ-AUD-001). record-event.v7 reads the core reason codes from enums.v7, so a refusal of major 7 may state
// CAPABILITY_NOT_ENABLED and SECURITY_SIGNAL, which the table of minor 4.14 (held to record-event.v4.json by its test) does not list. An event of major 7 is served from this form; every other event is served
// as before. payload_allow_v7_test.go holds the form to record-event.v7.json.

var refusalReasonCodesV7 = reasonCodesOf("CAPABILITY_MODE_NOT_SET", "CAPABILITY_NOT_ENABLED", "EVALUATION_FAILED", "SECURITY_SIGNAL")

var trustRefusedV7 = payloadForm{def: "TrustRefusedPayload",
	members: map[string]shape{
		"decision_id":  {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
		"reason_codes": refusalReasonCodesV7,
	},
	required: []string{"decision_id", "reason_codes"},
}

// payloadAllowV7 is payloadAllow with the refusal form of major 7 in place of the one of minor 4.14.
var payloadAllowV7 = compileTable(map[string][]payloadForm{"TRUST_REFUSED": {trustRefusedNoIntent, trustRefusedSummary, trustRefusedV7}})

// formsFor is the list of forms an event of the type and the schema version is served from.
func formsFor(eventType, schemaVersion string) ([]payloadForm, bool) {
	if strings.HasPrefix(schemaVersion, "7.") {
		if forms, ok := payloadAllowV7[eventType]; ok {
			return forms, true
		}
	}
	forms, ok := payloadAllow[eventType]
	return forms, ok
}
