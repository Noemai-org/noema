package explanation_test

// CON-03 (A2224(b), A2381; REQ-SEC-003, REQ-API-001, REQ-EXP-001; AGENT-15): the explanation's facts are explanation-facts.v4 in the core. Nothing stores a facts document (the Record
// keeps the rendered answer, never the facts), so no reader of an older major is needed; these tests pin that the generated version 3 type still reads a version 3 document (the contract
// is kept) and that the version 4 type refuses it, so a document of one major is never taken for the other.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const v3Facts = `{"schema_version":"3.0","correlation_id":"cor_01HZX3Y7K8M9N0P1Q2R3S4T5V6","locale":"en-NG","facts":[],"unknowns":[],"actions":[{"capability_label":"Check","verdict":"ACHIEVED","case_ref_masked":"REF-1"}],"advice":[],"next_steps":[],"outcome_id":"outcome.example","classification":"x"}`

func TestAVersion3ActionMemberIsNotAVersion4Member(t *testing.T) {
	var old contracts.ExplanationFactsV3
	if err := json.Unmarshal([]byte(v3Facts), &old); err != nil {
		t.Fatalf("the kept version 3 type must still read a version 3 document: %v", err)
	}
	if len(old.Actions) != 1 || old.Actions[0].CaseRefMasked == nil || *old.Actions[0].CaseRefMasked != "REF-1" {
		t.Fatalf("version 3 member lost: %+v", old.Actions)
	}
	var now contracts.ExplanationFactsV4
	if err := json.Unmarshal([]byte(v3Facts), &now); err == nil {
		t.Fatal("version 4 accepted the version 3 member name: a document of one major was taken for the other")
	}
	renamed := strings.Replace(v3Facts, "case_ref_masked", "scenario_ref_masked", 1)
	if err := json.Unmarshal([]byte(renamed), &now); err != nil {
		t.Fatalf("version 4 refused its own member: %v", err)
	}
	if now.Actions[0].ScenarioRefMasked == nil || *now.Actions[0].ScenarioRefMasked != "REF-1" {
		t.Fatalf("scenario_ref_masked lost: %+v", now.Actions)
	}
}
