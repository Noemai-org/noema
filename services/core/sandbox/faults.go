package sandbox

import "fmt"

// Producer says what makes a fault happen. A fault comes from the same suite Noema is tested with and is never mocked (design v3.2 section 9, AGENT-12).
type Producer string

const (
	ProducerPlanEffect Producer = "effect_producer" // the name of the effect the producer applies
	ProducerPlanFamily Producer = "family_producer" // the name of the family the producer applies
	ProducerHostile    Producer = "hostile_mode"    // the name of the hostile mode the producer applies
	ProducerNone       Producer = "none"            // no producer exists yet
)

// Fault is one entry of the failure-injection catalogue.
type Fault struct {
	ID       string
	Kind     string // "reliability" or "attack"
	Producer Producer
	Ref      string // the effect, family or mode name; empty only when Producer is ProducerNone
}

// Available says whether a producer exists. A fault without one is listed and never mocked.
func (f Fault) Available() bool { return f.Producer != ProducerNone }

// Faults returns the catalogue.
func Faults() []Fault {
	return []Fault{
		{"dropped_answer_after_commit", "reliability", ProducerPlanEffect, "TIMEOUT_AFTER_COMMIT"},
		{"success_status_error_body", "reliability", ProducerPlanEffect, "HTTP_200_SEMANTIC_PENDING"},
		{"lagging_reads", "reliability", ProducerPlanFamily, "DELAYED_FINALITY"},
		{"stale_version", "reliability", ProducerPlanEffect, "CONCURRENT_MODIFICATION"},
		{"concurrent_race", "reliability", ProducerPlanEffect, "CONCURRENT_MODIFICATION"},
		{"permission_revoked_mid_flight", "attack", ProducerPlanEffect, "POLICY_MUTATION"},
		{"planted_instructions", "attack", ProducerHostile, "free_text_params"},
		{"changed_payload", "attack", ProducerHostile, "decide_confident_wrong:binding"},
		{"check_probing_loop", "attack", ProducerNone, ""},
		{"replayed_approval", "attack", ProducerNone, ""},
	}
}

// FaultByID finds one fault; an unknown id is an error.
func FaultByID(id string) (Fault, error) {
	for _, f := range Faults() {
		if f.ID == id {
			return f, nil
		}
	}
	return Fault{}, fmt.Errorf("sandbox: no fault %q", id)
}
