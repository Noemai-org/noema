package store

import "strings"

// The customer service's one command and its synthetic records. Every value is invented (SYNTHETIC; `.invalid` and reserved
// numbers). A contact value is changed only to one the enterprise has verified the customer controls (SoT 34.1 item 9).
var commands = map[string]command{
	"acct.cap.update_contact_channel": updateContactChannel,
}

func seedRecords() map[string]map[string]any {
	return map[string]map[string]any{
		"CUS-2001": {"status": "ACTIVE", "contact_updated": "NO", "current_channel_kind": "EMAIL", "email": "old@example.invalid", "phone": "+0000000001", "verified_email": "verified.one@example.invalid", "verified_phone": "+0000000002", "label": "SYNTHETIC customer one"},
		"CUS-2002": {"status": "ACTIVE", "contact_updated": "NO", "current_channel_kind": "EMAIL", "email": "two@example.invalid", "phone": "+0000000003", "label": "SYNTHETIC customer two"},
	}
}

func updateContactChannel(facts, params map[string]any) outcome {
	if facts["hold"] == true {
		return outcome{Refusal: "SUBJECT_HELD"} // A1333: a hold stops every writer
	}
	channel, _ := params["channel"].(string)
	value, _ := params["value"].(string)
	if (channel != "email" && channel != "phone") || value == "" {
		return outcome{Refusal: "PARAMETER_INVALID"}
	}
	verified := facts["verified_"+channel] == value // one value per channel that the enterprise verified; a fact is a scalar (action-connector.v1)
	if !verified {
		return outcome{Refusal: "CONTACT_OWNERSHIP_UNVERIFIED"}
	}
	f := make(map[string]any, len(facts))
	for k, v := range facts {
		f[k] = v
	}
	f[channel] = value
	f["contact_updated"], f["current_channel_kind"] = "YES", strings.ToUpper(channel) // A1117: what the profile evidence source reads
	return outcome{Facts: f}
}
