package store

import "math"

// RecreditCommand is the one governed write: a billing re-credit of a bundle that was charged and not provisioned. The ID is PROVISIONAL: no committed `tel` pack declares a write command yet
// (status/ENV-25.md). There is no command that moves money, adjusts a balance freely or changes a subscriber (BD-08).
const RecreditCommand = "tel.cap.recredit_bundle_charge" // #nosec G101 -- the name of a capability, not a secret

type seed struct {
	id, kind string
	facts    map[string]any
}

func bundle(status string, amount int64) map[string]any {
	return map[string]any{"subscriber": "SUB-4001", "provisioning_status": status, "amount_minor": amount, "currency": "NGN", "recredited_minor": 0, "label": "SYNTHETIC bundle charge"}
}

// seedRecords is invented data only (SYNTHETIC).
func seedRecords() []seed {
	return []seed{
		{"SUB-4001", "subscriber", map[string]any{"status": "ACTIVE", "label": "SYNTHETIC subscriber"}},
		{"BND-3001", "bundle", bundle("FAILED", 150000)},
		{"BND-3002", "bundle", bundle("PROVISIONED", 150000)},
		{"BND-3003", "bundle", bundle("PENDING", 150000)},
		{"BND-3004", "bundle", bundle("FAILED", 50000)},
	}
}

func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		if x != math.Trunc(x) || math.Abs(x) > 9007199254740991 {
			return 0, false
		}
		return int64(x), true
	}
	return 0, false
}

// recreditRule reads the locked record's facts and the parameters and returns the new facts, or the refusal code. Only a bundle whose provisioning FAILED is eligible: a PENDING one may still succeed.
// The parameters are exactly subject, amount_minor (integer minor units) and the charge's own currency.
func recreditRule(kind string, facts, params map[string]any) (map[string]any, string) {
	if kind != "bundle" {
		return nil, "SUBJECT_NOT_ELIGIBLE"
	}
	if facts["provisioning_status"] == "PROVISIONED" {
		return nil, "ORIGINAL_EFFECT_CONFIRMED"
	}
	if facts["provisioning_status"] != "FAILED" {
		return nil, "SUBJECT_NOT_ELIGIBLE"
	}
	done, _ := toInt(facts["recredited_minor"]) // written only by this function and the seed
	if done != 0 {
		return nil, "ALREADY_CORRECTED"
	}
	amount, ok := toInt(params["amount_minor"])
	if !ok || amount < 1 || len(params) != 3 || params["currency"] != facts["currency"] {
		return nil, "PARAMETER_INVALID"
	}
	if charged, _ := toInt(facts["amount_minor"]); amount > charged {
		return nil, "MAGNITUDE_EXCEEDS_BOUND"
	}
	out := make(map[string]any, len(facts))
	for k, v := range facts {
		out[k] = v
	}
	out["recredited_minor"] = amount
	return out, ""
}
