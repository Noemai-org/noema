package decide_test

// ING-17 (A2077, A2078; design v4.3 §10.1; REQ-TRU-025; INV-21): decision = f(the complete, frozen decision envelope). The behavioural tests SR asked for on #1859: changing any
// one element that can change Trust's answer changes the hash, and an envelope that misses one is refused, never hashed. The envelope is the contract's own valid fixture (SYNTHETIC).

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func envelope(t *testing.T) contracts.DecisionEnvelopeV1 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "valid", "decision-envelope", "envelope.json"))
	if err != nil {
		t.Fatal(err)
	}
	var e contracts.DecisionEnvelopeV1
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func envelopeHash(t *testing.T, e contracts.DecisionEnvelopeV1) string {
	t.Helper()
	h, err := decide.EnvelopeHash(e)
	if err != nil {
		t.Fatalf("a complete envelope is refused: %v", err)
	}
	return h
}

// Each element of design §10.1, changed alone to another valid value.
var envelopeChanges = map[string]func(*contracts.DecisionEnvelopeV1){
	"the tenant": func(e *contracts.DecisionEnvelopeV1) {
		e.TenantId, e.Authority.TenantId = "ten_SYNTHETIC02", "ten_SYNTHETIC02"
	},
	"the deployment": func(e *contracts.DecisionEnvelopeV1) {
		e.Deployment.DeploymentId, e.Authority.DeploymentId = "dep_SYNTHETIC02", "dep_SYNTHETIC02"
	},
	"the deployment's key":   func(e *contracts.DecisionEnvelopeV1) { e.Deployment.KeyId = "agk_SYNTHETICKEY2" },
	"the key status":         func(e *contracts.DecisionEnvelopeV1) { e.Deployment.KeyStatus = "BLOCKED" },
	"the acting principal":   func(e *contracts.DecisionEnvelopeV1) { e.Authority.ActingPrincipal.PrincipalId = "usr_SYNTHETIC09" },
	"the affected party":     func(e *contracts.DecisionEnvelopeV1) { e.Authority.AffectedParty.PrincipalId = "usr_SYNTHETIC09" },
	"the permission":         func(e *contracts.DecisionEnvelopeV1) { e.Authority.PermissionId = "prm_SYNTHETIC02" },
	"the permission version": func(e *contracts.DecisionEnvelopeV1) { e.Authority.PermissionVersion++ },
	"the delegation chain":   func(e *contracts.DecisionEnvelopeV1) { e.Authority.DelegationChain[0].PermissionVersion++ },
	"the sign-in strength":   func(e *contracts.DecisionEnvelopeV1) { e.Authority.SignIn.Strength = "synthetic.weak" },
	"the sign-in time":       func(e *contracts.DecisionEnvelopeV1) { e.Authority.SignIn.SignedInAt = "2026-12-25T09:00:01Z" },
	"the proposal": func(e *contracts.DecisionEnvelopeV1) {
		e.ProposalHash = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	},
	"the operation contract":    func(e *contracts.DecisionEnvelopeV1) { e.Operation.ContractVersion = "1.0.1" },
	"the target":                func(e *contracts.DecisionEnvelopeV1) { e.TargetRef = "tgt_SYNTHETIC09" },
	"the target's version":      func(e *contracts.DecisionEnvelopeV1) { e.TargetVersion += "9" },
	"the policy version":        func(e *contracts.DecisionEnvelopeV1) { e.PolicyVersion = "9.9.9" },
	"the pack version":          func(e *contracts.DecisionEnvelopeV1) { e.PackVersion = "9.9.9" },
	"the configuration version": func(e *contracts.DecisionEnvelopeV1) { e.ConfigurationVersion++ },
	"the switch versions": func(e *contracts.DecisionEnvelopeV1) {
		e.Switches = append(e.Switches, contracts.DecisionEnvelopeV1Versioned{Ref: "swt_SYNTHETIC09", Version: 2})
	},
	"the limits read": func(e *contracts.DecisionEnvelopeV1) {
		e.LimitsRead = append(e.LimitsRead, contracts.DecisionEnvelopeV1Versioned{Ref: "lim_SYNTHETIC09", Version: 2})
	},
	"the connector qualification": func(e *contracts.DecisionEnvelopeV1) { e.ConnectorQualificationRef += "9" },
	"the evaluation time":         func(e *contracts.DecisionEnvelopeV1) { e.EvaluatedAt = "2026-12-25T09:59:59Z" },
	"the version of the code":     func(e *contracts.DecisionEnvelopeV1) { e.CodeVersion = "ffffffffffffffffffffffffffffffffffffffff" },
}

func TestChangingAnyElementOfTheEnvelopeChangesItsHash(t *testing.T) {
	base := envelopeHash(t, envelope(t))
	for name, change := range envelopeChanges {
		e := envelope(t)
		change(&e)
		if got := envelopeHash(t, e); got == base {
			t.Errorf("changing %s leaves the envelope's hash %s unchanged", name, got)
		}
	}
	if again := envelopeHash(t, envelope(t)); again != base {
		t.Fatalf("the same envelope gives two hashes: %s and %s (INV-21)", base, again)
	}
}

// Each element, left out. A missing element is refused, never hashed, so no decision can be recorded from an envelope that lacks it.
var envelopeGaps = map[string]func(*contracts.DecisionEnvelopeV1){
	"the tenant":                               func(e *contracts.DecisionEnvelopeV1) { e.TenantId = "" },
	"the deployment":                           func(e *contracts.DecisionEnvelopeV1) { e.Deployment.DeploymentId = "" },
	"the key status":                           func(e *contracts.DecisionEnvelopeV1) { e.Deployment.KeyStatus = "" },
	"the acting principal":                     func(e *contracts.DecisionEnvelopeV1) { e.Authority.ActingPrincipal.PrincipalId = "" },
	"the affected party":                       func(e *contracts.DecisionEnvelopeV1) { e.Authority.AffectedParty.PrincipalId = "" },
	"the permission":                           func(e *contracts.DecisionEnvelopeV1) { e.Authority.PermissionId = "" },
	"the permission version":                   func(e *contracts.DecisionEnvelopeV1) { e.Authority.PermissionVersion = 0 },
	"the sign-in strength":                     func(e *contracts.DecisionEnvelopeV1) { e.Authority.SignIn.Strength = "" },
	"the sign-in time":                         func(e *contracts.DecisionEnvelopeV1) { e.Authority.SignIn.SignedInAt = "" },
	"the proposal":                             func(e *contracts.DecisionEnvelopeV1) { e.ProposalHash = "" },
	"the operation":                            func(e *contracts.DecisionEnvelopeV1) { e.Operation.Name = "" },
	"the target":                               func(e *contracts.DecisionEnvelopeV1) { e.TargetRef = "" },
	"the target's version":                     func(e *contracts.DecisionEnvelopeV1) { e.TargetVersion = "" },
	"the policy version":                       func(e *contracts.DecisionEnvelopeV1) { e.PolicyVersion = "" },
	"the pack version":                         func(e *contracts.DecisionEnvelopeV1) { e.PackVersion = "" },
	"the configuration version":                func(e *contracts.DecisionEnvelopeV1) { e.ConfigurationVersion = 0 },
	"the mode":                                 func(e *contracts.DecisionEnvelopeV1) { e.Mode = "" },
	"the connector qualification":              func(e *contracts.DecisionEnvelopeV1) { e.ConnectorQualificationRef = "" },
	"the write-boundary level":                 func(e *contracts.DecisionEnvelopeV1) { e.WriteBoundaryLevel = "" },
	"the evaluation time":                      func(e *contracts.DecisionEnvelopeV1) { e.EvaluatedAt = "" },
	"the clock quality":                        func(e *contracts.DecisionEnvelopeV1) { e.ClockQuality = "" },
	"the version of the code":                  func(e *contracts.DecisionEnvelopeV1) { e.CodeVersion = "" },
	"a code version that is not a full commit": func(e *contracts.DecisionEnvelopeV1) { e.CodeVersion = "abc123" },
}

func TestAnEnvelopeMissingAnElementIsRefusedNeverHashed(t *testing.T) {
	for name, gap := range envelopeGaps {
		e := envelope(t)
		gap(&e)
		if h, err := decide.EnvelopeHash(e); !errors.Is(err, decide.ErrEnvelopeIncomplete) {
			t.Errorf("an envelope without %s gives (%q, %v), want ErrEnvelopeIncomplete", name, h, err)
		}
	}
}

// The decision input hash carries the envelope: two decisions over the same intent and evidence but different envelopes are not the same input.
func TestTheDecisionInputHashCarriesTheEnvelope(t *testing.T) {
	in := baseInput()
	in.EvaluatedAt = 1_798_189_200 // the envelope's own evaluation time, 2026-12-25T09:00:00Z
	e := envelope(t)
	in.Envelope = &e
	with, err := decide.InputHash(in)
	if err != nil {
		t.Fatal(err)
	}
	changed := envelope(t)
	changed.Authority.PermissionVersion++
	in.Envelope = &changed
	other, err := decide.InputHash(in)
	if err != nil {
		t.Fatal(err)
	}
	if with == other {
		t.Fatalf("the decision input hash %s does not change with the envelope", with)
	}
	gap := envelope(t)
	gap.Mode = ""
	in.Envelope = &gap
	if _, err := decide.InputHash(in); !errors.Is(err, decide.ErrEnvelopeIncomplete) {
		t.Fatalf("an incomplete envelope gives %v at InputHash, want ErrEnvelopeIncomplete", err)
	}
}
