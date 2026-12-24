package outcomee2e_test

// A1317 (REQ-VER-001, REQ-EXE-006, AGENT-13, INV-04): the payload the target holds, read back through the REAL adapter FindEvidence from the REAL mock-case, hashes to the value the receipt's step_params
// discloses (DiscloseParams, HASHED) for the same string, so the verification compares like with like. The payloads carry non-ASCII text, whitespace and JSON-looking content. SYNTHETIC.

import (
	"strconv"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func TestAPayloadReadBackFromTheTargetHashesToWhatTheReceiptDiscloses(t *testing.T) {
	payloads := []string{
		"synthetic: ọ̀nà àbáyọ, naïve café, 日本語, emoji 🙂",
		"  leading and trailing whitespace \t and a tab\nand a newline\r\nand CRLF  ",
		`{"looks":"like json","n":[1,2,3],"nested":{"a":null},"s":"with \"quotes\" and é"}`,
		"[1, 2,   3]",
		"line one\n\nline three with trailing spaces   \n",
	}
	f := newFollowUp(t, planOf())
	for i, payload := range payloads {
		key := "idk_round_trip_" + strconv.Itoa(i)
		if res := f.cases.AppendEvidence(bg(t), adapters.AppendEvidenceInput{IdempotencyKey: key, TenantID: tenant, CaseID: f.caseID, Payload: payload, Timeout: 5 * time.Second}); res.Class != adapters.ClassAck2xx {
			t.Fatalf("payload %d was not written: %+v", i, res)
		}
		page, err := f.cases.FindEvidence(bg(t), adapters.RecordQuery{TenantID: tenant, IdempotencyKey: key, Limit: 10})
		if err != nil || !page.Complete || len(page.Items) != 1 {
			t.Fatalf("payload %d read back: %+v, %v", i, page, err)
		}
		got := page.Items[0]
		if got.Payload != payload {
			t.Fatalf("payload %d came back changed: %q, want %q", i, got.Payload, payload)
		}
		received, err := crypto.HashOf(got.Payload)
		if err != nil {
			t.Fatal(err)
		}
		disclosed, err := controller.DiscloseParams(map[string]any{"payload": payload}, map[string]controller.ParamHandling{"payload": controller.HandlingHashed})
		if err != nil {
			t.Fatal(err)
		}
		if received != disclosed["payload"] {
			t.Fatalf("payload %d: the core's hash of what it received is %v, the receipt discloses %v", i, received, disclosed["payload"])
		}
		if res := f.verify(evidenceOutcome, key, f.caseID, f.evidenceBindings(payload)); res.Verdict != verifier.Achieved {
			t.Fatalf("payload %d: %+v, want ACHIEVED", i, res)
		}
	}
}
