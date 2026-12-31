package sandbox

import "testing"

// SBX-03 (REQ-SBX-003; design 9.12). Blocked and Not run never count as passing.
func TestOnlyPassedCountsAsPassing(t *testing.T) {
	for st, want := range map[Status]bool{StatusPassed: true, StatusFailed: false, StatusBlocked: false, StatusNotRun: false, StatusNotApplicable: false} {
		if st.CountsAsPassing() != want {
			t.Errorf("%s", st)
		}
	}
}

func TestSummaryRules(t *testing.T) {
	r := func(s ...Status) []SuiteResult {
		out := make([]SuiteResult, len(s))
		for i, x := range s {
			out[i] = SuiteResult{Suite: "s", Status: x}
		}
		return out
	}
	cases := []struct {
		name string
		in   []SuiteResult
		want Verdict
	}{
		{"all passed", r(StatusPassed, StatusPassed), VerdictPass},
		{"passed and not applicable", r(StatusPassed, StatusNotApplicable), VerdictPass},
		{"one failed", r(StatusPassed, StatusFailed), VerdictFail},
		{"a block is incomplete, not a pass", r(StatusPassed, StatusBlocked), VerdictIncomplete},
		{"a not-run is incomplete, not a pass", r(StatusPassed, StatusNotRun), VerdictIncomplete},
		{"a failure outranks a block", r(StatusBlocked, StatusFailed), VerdictFail},
		{"nothing applicable is not a pass", r(StatusNotApplicable, StatusNotApplicable), VerdictIncomplete},
		{"no results is not a pass", nil, VerdictIncomplete},
	}
	for _, c := range cases {
		if got := SummariseSuites(c.in); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestParseStatusRefusesAnythingElse(t *testing.T) {
	for _, s := range []string{"passed", "PASSED", "ok", "", "Passed "} {
		if _, err := ParseStatus(s); err == nil && s != "passed" {
			t.Errorf("%q must not parse", s)
		}
	}
	if s, err := ParseStatus("passed"); err != nil || s != StatusPassed {
		t.Fatal("passed parses")
	}
}

func TestTheElevenSuitesAreNamed(t *testing.T) {
	if len(Suites()) != 11 {
		t.Fatalf("want eleven suites, got %d", len(Suites()))
	}
}
