package decide_test

// SR2 on #1859 (ING-17; A2077, A2078; design v4.3 §10.1; REQ-TRU-025; INV-21). Finding 1: a required list left nil, a list entry missing its members, and a value that is
// not one of its contract's values are refused, never hashed; an empty list is valid, because a decision can read none. Finding 2: an envelope that disagrees with itself
// or with the decision input is refused. Finding 3: the order of the evidence, switch and limit reads never changes the hash, and a read named twice is refused. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

var envelopeMalformed = map[string]func(*contracts.DecisionEnvelopeV1){
	"no evidence list":                   func(e *contracts.DecisionEnvelopeV1) { e.Evidence = nil },
	"no switch list":                     func(e *contracts.DecisionEnvelopeV1) { e.Switches = nil },
	"no limits list":                     func(e *contracts.DecisionEnvelopeV1) { e.LimitsRead = nil },
	"no value origins":                   func(e *contracts.DecisionEnvelopeV1) { e.ValueOrigins = nil },
	"no delegation chain":                func(e *contracts.DecisionEnvelopeV1) { e.Authority.DelegationChain = nil },
	"an empty switch read":               func(e *contracts.DecisionEnvelopeV1) { e.Switches = []contracts.DecisionEnvelopeV1Versioned{{}} },
	"a switch read with no version":      func(e *contracts.DecisionEnvelopeV1) { e.Switches[0].Version = 0 },
	"a switch reference not in its form": func(e *contracts.DecisionEnvelopeV1) { e.Switches[0].Ref = "sw.synthetic" },
	"an empty limit read":                func(e *contracts.DecisionEnvelopeV1) { e.LimitsRead = []contracts.DecisionEnvelopeV1Versioned{{}} },
	"an empty evidence read":             func(e *contracts.DecisionEnvelopeV1) { e.Evidence = []contracts.DecisionEnvelopeV1EvidenceRead{{}} },
	"an evidence read with no source":    func(e *contracts.DecisionEnvelopeV1) { e.Evidence[0].SourceRef = "" },
	"an evidence read with no freshness": func(e *contracts.DecisionEnvelopeV1) { e.Evidence[0].FreshUntil = "" },
	"an empty delegation link": func(e *contracts.DecisionEnvelopeV1) {
		e.Authority.DelegationChain = []contracts.AgentAuthorityV1DelegationLink{{}}
	},
	"a delegation link with no grantor": func(e *contracts.DecisionEnvelopeV1) { e.Authority.DelegationChain[0].GrantedBy.PrincipalId = "" },
	"a delegation link with no expiry":  func(e *contracts.DecisionEnvelopeV1) { e.Authority.DelegationChain[0].ExpiresAt = "" },
	"a value origin with no name": func(e *contracts.DecisionEnvelopeV1) {
		e.ValueOrigins[""] = contracts.AgentAccessCommonV1ValueOriginRECORD
	},
	"a value origin not one of its values":  func(e *contracts.DecisionEnvelopeV1) { e.ValueOrigins["note"] = "GUESSED" },
	"a mode not one of its values":          func(e *contracts.DecisionEnvelopeV1) { e.Mode = "garbage" },
	"a clock quality not one of its values": func(e *contracts.DecisionEnvelopeV1) { e.ClockQuality = "garbage" },
	"a key status not one of its values":    func(e *contracts.DecisionEnvelopeV1) { e.Deployment.KeyStatus = "garbage" },
	"a profile not one of its values":       func(e *contracts.DecisionEnvelopeV1) { e.Authority.Profile = "garbage" },
	"a boundary level not one of its values": func(e *contracts.DecisionEnvelopeV1) {
		e.WriteBoundaryLevel = "garbage"
	},
	"an authority of another tenant":     func(e *contracts.DecisionEnvelopeV1) { e.Authority.TenantId = "ten_SYNTHETIC02" },
	"an authority of another deployment": func(e *contracts.DecisionEnvelopeV1) { e.Authority.DeploymentId = "dep_SYNTHETIC02" },
	"a switch read twice": func(e *contracts.DecisionEnvelopeV1) {
		e.Switches = append(e.Switches, contracts.DecisionEnvelopeV1Versioned{Ref: e.Switches[0].Ref, Version: e.Switches[0].Version + 1})
	},
	"a limit read twice":  func(e *contracts.DecisionEnvelopeV1) { e.LimitsRead = append(e.LimitsRead, e.LimitsRead[0]) },
	"evidence read twice": func(e *contracts.DecisionEnvelopeV1) { e.Evidence = append(e.Evidence, e.Evidence[0]) },
}

func TestAMalformedEnvelopeIsRefusedNeverHashed(t *testing.T) {
	for name, bad := range envelopeMalformed {
		e := envelope(t)
		bad(&e)
		if h, err := decide.EnvelopeHash(e); !errors.Is(err, decide.ErrEnvelopeIncomplete) {
			t.Errorf("an envelope with %s gives (%q, %v), want ErrEnvelopeIncomplete", name, h, err)
		}
	}
}

func TestAnEnvelopeThatReadNothingIsHashed(t *testing.T) {
	e := envelope(t)
	e.Evidence, e.Switches, e.LimitsRead = []contracts.DecisionEnvelopeV1EvidenceRead{}, []contracts.DecisionEnvelopeV1Versioned{}, []contracts.DecisionEnvelopeV1Versioned{}
	e.ValueOrigins, e.Authority.DelegationChain = map[string]contracts.AgentAccessCommonV1ValueOrigin{}, []contracts.AgentAuthorityV1DelegationLink{}
	if _, err := decide.EnvelopeHash(e); err != nil {
		t.Fatalf("an envelope whose decision read no evidence, switch or limit is refused: %v", err)
	}
}

func TestTheOrderOfTheReadsNeverChangesTheHash(t *testing.T) {
	two := func() contracts.DecisionEnvelopeV1 {
		e := envelope(t)
		e.Evidence = append(e.Evidence, contracts.DecisionEnvelopeV1EvidenceRead{EvidenceId: "evr_SYNTHETIC02", SourceRef: "src_SYNTHETIC02", ReadAt: e.Evidence[0].ReadAt, FreshUntil: e.Evidence[0].FreshUntil, Complete: true})
		e.Switches = append(e.Switches, contracts.DecisionEnvelopeV1Versioned{Ref: "swt_SYNTHETIC02", Version: 1})
		e.LimitsRead = append(e.LimitsRead, contracts.DecisionEnvelopeV1Versioned{Ref: "lim_SYNTHETIC02", Version: 1})
		return e
	}
	base := envelopeHash(t, two())
	e := two()
	e.Evidence[0], e.Evidence[1] = e.Evidence[1], e.Evidence[0]
	e.Switches[0], e.Switches[1] = e.Switches[1], e.Switches[0]
	e.LimitsRead[0], e.LimitsRead[1] = e.LimitsRead[1], e.LimitsRead[0]
	if got := envelopeHash(t, e); got != base {
		t.Fatalf("the same reads in another order give %s, not %s (INV-21)", got, base)
	}
	if e.Evidence[0].EvidenceId != "evr_SYNTHETIC02" || e.Switches[0].Ref != "swt_SYNTHETIC02" || e.LimitsRead[0].Ref != "lim_SYNTHETIC02" {
		t.Fatalf("hashing reordered the caller's envelope: %v %v %v", e.Evidence[0].EvidenceId, e.Switches[0].Ref, e.LimitsRead[0].Ref)
	}
}

func TestTheInputRefusesAnEnvelopeEvaluatedAtAnotherTime(t *testing.T) {
	e := envelope(t) // evaluated_at 2026-12-25T09:00:00Z
	in := baseInput()
	in.EvaluatedAt = 1_798_189_200 // 2026-12-25T09:00:00Z
	in.Envelope = &e
	if _, err := decide.InputHash(in); err != nil {
		t.Fatalf("an envelope evaluated at the input's clock reading is refused: %v", err)
	}
	in.EvaluatedAt++
	if _, err := decide.InputHash(in); !errors.Is(err, decide.ErrEnvelopeIncomplete) {
		t.Fatalf("an envelope evaluated a second away from the input's clock reading gives %v, want ErrEnvelopeIncomplete", err)
	}
}
