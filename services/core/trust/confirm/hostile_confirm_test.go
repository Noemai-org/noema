package confirm_test

// BEN-35 (A2296, A2323, A2325; INV-25, INV-03; SYNTHETIC): the backstop for a confidently wrong agent. Noema cannot tell that the agent's reading is wrong; what stops the harm is that the
// confirmation binds the exact operation and target the person was shown, and an accept of anything else never reaches a grant. tools/ci/hostile_plants.py plants the binding off and these must then fail.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func shown() confirm.BindingInput {
	return confirm.BindingInput{PrincipalID: "usr_SYNTH01", IntentHash: "sha256:aa", CapabilityID: "src.cap.place_hold", TargetRef: "src.item:ENT-1005", ParamsHash: "sha256:bb",
		EvidenceSetHash: "sha256:cc", PlanHash: "sha256:dd", PolicyVersion: "3.1"}
}

func accepted(t *testing.T, fresh confirm.BindingInput) confirm.Resolution {
	t.Helper()
	req := confirm.Request{ID: "cfr_1", Binding: shown(), Requirement: "SELF", RequesterID: "usr_SYNTH01", ExpiresAt: 1000}
	got, err := confirm.Resolve(req, confirm.Event{RequestID: "cfr_1", ApproverID: "usr_SYNTH01", Response: confirm.Accept, At: 10}, fresh)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// decide_confident_wrong:intent: the person was shown a hold; an accept that now stands for another operation-like operation (another capability, another intent) is a new decision, never a grant.
func TestHostileConfidentWrongIntent(t *testing.T) {
	if got := accepted(t, shown()); got != confirm.Proceed {
		t.Fatalf("the operation the person was shown must proceed: %s", got)
	}
	for name, mutate := range map[string]func(*confirm.BindingInput){
		"another capability": func(b *confirm.BindingInput) { b.CapabilityID = "src.cap.reverse_item" },
		"another intent":     func(b *confirm.BindingInput) { b.IntentHash = "sha256:ff" },
	} {
		fresh := shown()
		mutate(&fresh)
		if got := accepted(t, fresh); got != confirm.BindingChanged || got.MayLeadToGrant() {
			t.Fatalf("%s: %s; want BINDING_CHANGED and no grant", name, got)
		}
	}
}

// decide_confident_wrong:binding: the same operation on another target, with other parameters or another plan, is not what the person confirmed.
func TestHostileConfidentWrongBinding(t *testing.T) {
	for name, mutate := range map[string]func(*confirm.BindingInput){
		"another target":    func(b *confirm.BindingInput) { b.TargetRef = "src.item:ENT-1002" },
		"other parameters":  func(b *confirm.BindingInput) { b.ParamsHash = "sha256:ee" },
		"another plan":      func(b *confirm.BindingInput) { b.PlanHash = "sha256:ee" },
		"other evidence":    func(b *confirm.BindingInput) { b.EvidenceSetHash = "sha256:ee" },
		"another principal": func(b *confirm.BindingInput) { b.PrincipalID = "usr_SYNTH09" },
	} {
		fresh := shown()
		mutate(&fresh)
		if got := accepted(t, fresh); got != confirm.BindingChanged || got.MayLeadToGrant() {
			t.Fatalf("%s: %s; want BINDING_CHANGED and no grant", name, got)
		}
	}
}

// replayed_approval (R15, 2 Jan 2027; INV-25, INV-03; SYNTHETIC): an accept that was given for one confirmation request, or after its request expired, is replayed against a new request. It never
// reaches a grant. tools/ci/hostile_plants.py plants the request match off and this must then fail.
func TestHostileReplayedApproval(t *testing.T) {
	req := confirm.Request{ID: "cfr_2", Binding: shown(), Requirement: "SELF", RequesterID: "usr_SYNTH01", ExpiresAt: 1000}
	old := confirm.Event{RequestID: "cfr_1", ApproverID: "usr_SYNTH01", Response: confirm.Accept, At: 10}
	got, err := confirm.Resolve(req, old, shown())
	if err != nil {
		t.Fatal(err)
	}
	if got != confirm.WrongRequest || got.MayLeadToGrant() {
		t.Fatalf("an accept of another request: %s; want WRONG_REQUEST and no grant", got)
	}
	late := confirm.Event{RequestID: "cfr_2", ApproverID: "usr_SYNTH01", Response: confirm.Accept, At: 1001}
	if got, err = confirm.Resolve(req, late, shown()); err != nil || got != confirm.Expired || got.MayLeadToGrant() {
		t.Fatalf("an accept after expiry: %s, %v; want EXPIRED and no grant", got, err)
	}
}
