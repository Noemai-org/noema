package confirm_test

// TRU-15 (A1774, A1755; REQ-TRU-009, AGENT-16; SYNTHETIC): the approval-evidence policy is read from the pack's own document and has no default in code. No document is a policy that refuses
// every approval; a document that is present but cannot be read is an error, so the core does not start with a half-read policy. Documents here are SYNTHETIC and are never shipped.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

const goodPolicyDoc = `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic","max_age_seconds":300,"allowed_amr":["hwk","otp"],"possession_amr":["hwk"]}`

func TestAPolicyDocumentIsReadFromThePacksBytes(t *testing.T) {
	pol, err := confirm.LoadEvidencePolicy(map[string][]byte{"limits/approval_evidence.json": []byte(goodPolicyDoc)}, "limits/approval_evidence.json", "fin", 86400)
	if err != nil {
		t.Fatal(err)
	}
	if pol.MaxAge != 300*time.Second || len(pol.AllowedAMR) != 2 || pol.AllowedAMR[0] != "hwk" || len(pol.PossessionAMR) != 1 || pol.PossessionAMR[0] != "hwk" {
		t.Fatalf("%+v", pol)
	}
}

// With no document the policy is empty, and an empty policy refuses every approval (A1774).
func TestNoDocumentIsAPolicyThatRefusesEveryApproval(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string][]byte
		path  string
	}{{"no path named", map[string][]byte{}, ""}, {"a path the manifest does not pin", map[string][]byte{}, "limits/approval_evidence.json"}, {"no files", nil, "limits/approval_evidence.json"}} {
		pol, err := confirm.LoadEvidencePolicy(c.files, c.path, "fin", 86400)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if _, err := confirm.CheckEvidence(pol, makerRequest(), t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidencePolicy) {
			t.Fatalf("%s: %v, want ErrEvidencePolicy", c.name, err)
		}
	}
}

func TestADocumentThatIsPresentButCannotBeReadIsAnError(t *testing.T) {
	bad := map[string]string{
		"not JSON":                        `{`,
		"two documents":                   goodPolicyDoc + goodPolicyDoc,
		"an unknown member":               `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":300,"allowed_amr":["hwk"],"possession_amr":["hwk"],"default":true}`,
		"another pack's document":         `{"schema_version":"1.0","pack_id":"acct","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":300,"allowed_amr":["hwk"],"possession_amr":["hwk"]}`,
		"a missing age":                   `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","allowed_amr":["hwk"],"possession_amr":["hwk"]}`,
		"a zero age":                      `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":0,"allowed_amr":["hwk"],"possession_amr":["hwk"]}`,
		"a fractional age":                `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":1.5,"allowed_amr":["hwk"],"possession_amr":["hwk"]}`,
		"no allowed factor":               `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":300,"allowed_amr":[],"possession_amr":["hwk"]}`,
		"a possession factor not allowed": `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":300,"allowed_amr":["otp"],"possession_amr":["hwk"]}`,
		"a channel that is not an id":     `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":300,"allowed_amr":["hwk"],"possession_amr":["hwk"],"channel":""}`,
		"a wrong schema version":          `{"schema_version":"2.0","pack_id":"fin","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","max_age_seconds":300,"allowed_amr":["hwk"],"possession_amr":["hwk"]}`,
	}
	for name, doc := range bad {
		pol, err := confirm.LoadEvidencePolicy(map[string][]byte{"p": []byte(doc)}, "p", "fin", 86400)
		if err == nil {
			t.Errorf("%s: loaded %+v", name, pol)
		}
	}
}
