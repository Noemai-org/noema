package understanding

// TRU-21 (REQ-TRU-017, REQ-TRU-009; SoT v1.18 §43.2a; AGENT-15): where the pack version is bound in the confirmation's binding hash. The binding hash covers `intent_hash` (confirmation-request.v1), and the
// intent hash is the SHA-256 of the canonical Intent Object, which carries `pack.pack_version` as a required member. So a confirmation given under one pack version cannot bind an intent admitted under another:
// the hash differs and the answer is BINDING_CHANGED, never a grant. This pins that chain; no contract change is needed. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func TestThePackVersionIsBoundThroughTheIntentHash(t *testing.T) {
	mk := func(version string) string {
		o := contracts.IntentObjectV3{Pack: contracts.IntentObjectV3Pack{PackId: "tst", PackVersion: contracts.CommonV1Semver(version)}}
		canon, err := canonical(o)
		if err != nil {
			t.Fatal(err)
		}
		return hashOf(canon)
	}
	a, b := mk("1.0.0"), mk("1.0.1")
	if a == b || a != mk("1.0.0") {
		t.Fatalf("the intent hash does not depend on the pack version alone: %s %s", a, b)
	}
	bind := func(intentHash string) string {
		h, err := confirm.BindingHash(confirm.BindingInput{PrincipalID: "usr_1", IntentHash: intentHash, CapabilityID: "tst.cap.example_write", TargetRef: "tgt_1", ParamsHash: "sha256:p", EvidenceSetHash: "sha256:e", PlanHash: "sha256:l", PolicyVersion: "tst.pol@1.0"})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if bind(a) == bind(b) {
		t.Error("two pack versions give one binding hash")
	}
}
