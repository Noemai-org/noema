package store

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// The customer service's one command and its synthetic records. Every value is invented (SYNTHETIC; `.invalid` and reserved
// numbers). A contact value is changed only to one the enterprise has verified the customer controls (SoT 34.1 item 9).
var commands = map[string]command{
	"acct.cap.update_contact_channel": updateContactChannel,
}

func seedRecords() map[string]map[string]any {
	return map[string]map[string]any{
		"CUS-2001": {"status": "ACTIVE", "contact_updated": "NO", "contact_recently_changed": "NO", "current_channel_kind": "EMAIL", "email": "old@example.invalid", "phone": "+0000000001", "verified_email": "verified.one@example.invalid", "verified_phone": "+0000000002", "pending_channel": "email", "pending_value": "verified.one@example.invalid", "label": "SYNTHETIC customer one"},
		"CUS-2002": {"status": "ACTIVE", "contact_updated": "NO", "contact_recently_changed": "NO", "current_channel_kind": "EMAIL", "email": "two@example.invalid", "phone": "+0000000003", "pending_channel": "email", "pending_value": "two.new@example.invalid", "label": "SYNTHETIC customer two"},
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
	// A1363: the value the customer asked for is bound by its hash. When the request names one, the value being applied and the record's pending contact must both match it, so a pending
	// contact that was replaced after the approval is refused here, whatever the ownership says.
	if want, bound := params["value_hash"].(string); bound {
		if hashOfValue(value) != want || hashOfValue(facts["pending_value"]) != want {
			return outcome{Refusal: "CONTACT_VALUE_CHANGED"}
		}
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

// hashOfValue is the lower-case hex SHA-256 of a contact value; a value that is not text hashes as the empty text.
func hashOfValue(v any) string {
	t, _ := v.(string)
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// withPendingFacts adds the two facts a read gives about the pending contact (A1364): whether the enterprise has verified that the customer controls it, and its hash, never the value
// itself. They are derived at read time, so an outside change of the pending contact shows in the next read.
func withPendingFacts(facts map[string]any) map[string]any {
	out := make(map[string]any, len(facts)+2)
	for k, v := range facts {
		out[k] = v
	}
	channel, _ := facts["pending_channel"].(string)
	pending, _ := facts["pending_value"].(string)
	if pending == "" || (channel != "email" && channel != "phone") {
		return out
	}
	verified := "NO"
	if facts["verified_"+channel] == pending {
		verified = "YES"
	}
	out["new_contact_verified"], out["pending_contact_hash"] = verified, hashOfValue(pending)
	return out
}
