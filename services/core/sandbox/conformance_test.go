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

func allEleven(st Status) []SuiteResult {
	out := make([]SuiteResult, 0, 11)
	for _, n := range Suites() {
		out = append(out, SuiteResult{Suite: n, Status: st})
	}
	return out
}

func with(rs []SuiteResult, suite string, st Status) []SuiteResult {
	out := append([]SuiteResult(nil), rs...)
	for i := range out {
		if out[i].Suite == suite {
			out[i].Status = st
		}
	}
	return out
}

func TestSummaryRules(t *testing.T) {
	cases := []struct {
		name string
		in   []SuiteResult
		want Verdict
	}{
		{"all eleven passed", allEleven(StatusPassed), VerdictPass},
		{"passed and not applicable, all eleven", with(allEleven(StatusPassed), "schema", StatusNotApplicable), VerdictPass},
		{"one failed", with(allEleven(StatusPassed), "schema", StatusFailed), VerdictFail},
		{"a failure outranks a missing suite", []SuiteResult{{Suite: "schema", Status: StatusFailed}}, VerdictFail},
		{"all eleven, one blocked: incomplete", with(allEleven(StatusPassed), "schema", StatusBlocked), VerdictIncomplete},
		{"all eleven, one not run: incomplete", with(allEleven(StatusPassed), "schema", StatusNotRun), VerdictIncomplete},
		{"all eleven, none applicable: incomplete, never a pass", allEleven(StatusNotApplicable), VerdictIncomplete},
		{"two suites reported, both passed: reported, never passed", []SuiteResult{{Suite: "schema", Status: StatusPassed}, {Suite: "write_boundary", Status: StatusPassed}}, VerdictReported},
		{"ten of eleven passed: reported", allEleven(StatusPassed)[:10], VerdictReported},
		{"no results is reported with nothing in it, never a pass", nil, VerdictReported},
	}
	for _, c := range cases {
		if got := SummariseSuites(c.in); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

// A suite that was not reported counts as Not run, and the full list always has all eleven.
func TestFillCompletesTheElevenWithNotRunAndRefusesADuplicateOrAnUnknownSuite(t *testing.T) {
	got, err := Fill([]SuiteResult{{Suite: "write_boundary", Status: StatusPassed}})
	if err != nil || len(got) != 11 {
		t.Fatalf("%v %v", got, err)
	}
	for i, n := range Suites() {
		want := StatusNotRun
		if n == "write_boundary" {
			want = StatusPassed
		}
		if got[i].Suite != n || got[i].Status != want {
			t.Fatalf("%d: %+v", i, got[i])
		}
	}
	if _, err := Fill([]SuiteResult{{Suite: "schema", Status: StatusPassed}, {Suite: "schema", Status: StatusFailed}}); err == nil {
		t.Fatal("a suite reported twice must be refused")
	}
	if _, err := Fill([]SuiteResult{{Suite: "nope", Status: StatusPassed}}); err == nil {
		t.Fatal("an unknown suite must be refused")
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
