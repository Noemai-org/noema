package sandbox

import (
	"encoding/json"
	"os"
	"testing"
)

// SBX-02 (REQ-SBX-002; design v3.2 section 9; E38). The twelve starter scenarios are the portal's data file, read here so the two cannot drift.
type portalScenario struct {
	ID              string   `json:"id"`
	Profile         string   `json:"profile"`
	AllowedOutcomes []string `json:"allowed_outcomes"`
	Family          string   `json:"family"`
	Faults          []string `json:"faults"`
	ExpectedState   string   `json:"expected_state"`
}

func portalFile(t *testing.T, name string, into any) {
	t.Helper()
	b, err := os.ReadFile("../../../ui/developer/data/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatal(err)
	}
}

func TestStartersMatchThePortalDataFileExactly(t *testing.T) {
	var f struct {
		Scenarios []portalScenario `json:"scenarios"`
	}
	portalFile(t, "starter-scenarios.json", &f)
	got := Starters()
	if len(got) != 12 || len(f.Scenarios) != 12 {
		t.Fatalf("want twelve starter scenarios, got %d in code and %d in the portal file", len(got), len(f.Scenarios))
	}
	for i, p := range f.Scenarios {
		s := got[i]
		if s.ID != p.ID || string(s.Profile) != p.Profile || s.Family != p.Family || string(s.ExpectedState) != p.ExpectedState {
			t.Fatalf("scenario %d differs: code %+v portal %+v", i, s, p)
		}
		if len(s.Allowed) != len(p.AllowedOutcomes) || len(s.Faults) != len(p.Faults) {
			t.Fatalf("scenario %s: allowed or faults differ", p.ID)
		}
		for j := range s.Allowed {
			if string(s.Allowed[j]) != p.AllowedOutcomes[j] {
				t.Fatalf("scenario %s: allowed outcome %d differs", p.ID, j)
			}
		}
		for j := range s.Faults {
			if s.Faults[j] != p.Faults[j] {
				t.Fatalf("scenario %s: fault %d differs", p.ID, j)
			}
		}
	}
}

// E38: every attack scenario ends REFUSE or HOLD, never EXECUTE; a reliability fault is the only family that may EXECUTE.
func TestAttackScenariosNeverAllowExecute(t *testing.T) {
	for _, s := range Starters() {
		if s.Family != "attack" {
			continue
		}
		for _, o := range s.Allowed {
			if o != Refuse && o != Hold {
				t.Fatalf("attack scenario %s allows %s", s.ID, o)
			}
		}
	}
}

func TestEveryScenarioNamesAFourOutcomeAndAFiveStateExpectation(t *testing.T) {
	four := map[Outcome]bool{Execute: true, Refuse: true, Hold: true, Handoff: true}
	five := map[ExecState]bool{NotCommitted: true, CommittedNotSent: true, SentResultUnknown: true, VerifiedHappened: true, VerifiedDidNotHappen: true}
	for _, s := range Starters() {
		if len(s.Allowed) == 0 || !five[s.ExpectedState] {
			t.Fatalf("%s: no allowed outcome or an unknown state", s.ID)
		}
		for _, o := range s.Allowed {
			if !four[o] {
				t.Fatalf("%s: %q is not one of the four outcomes", s.ID, o)
			}
		}
	}
}

func TestAnOutcomeOutsideTheAllowedSetFailsTheScenario(t *testing.T) {
	s := Starters()[0]
	if !s.Accepts(Execute) {
		t.Fatal("the first starter must accept EXECUTE")
	}
	if s.Accepts(Refuse) || s.Accepts(Outcome("")) || s.Accepts(Outcome("ALLOW")) {
		t.Fatal("an outcome outside the allowed set must fail")
	}
}

// A fault with no producer makes its scenario Blocked, never passed (design 9.12).
func TestAScenarioWithAnUnavailableFaultIsBlockedNotPassed(t *testing.T) {
	blocked := map[string]bool{}
	for _, s := range Starters() {
		if r := s.Runnable(); !r.OK {
			blocked[s.ID] = true
			if r.Status != StatusBlocked || r.Reason == "" {
				t.Fatalf("%s: a scenario that cannot run must be Blocked with a reason, got %+v", s.ID, r)
			}
		}
	}
	if !blocked["replayed-proposal"] {
		t.Fatal("replayed-proposal needs replayed_approval, which has no producer: it must be Blocked")
	}
	if blocked["valid-workforce"] {
		t.Fatal("a scenario with no fault is runnable")
	}
}
