package sandbox

import "fmt"

// Status is one of the five conformance statuses (unified spec 9.12). Only Passed counts as passing.
type Status string

const (
	StatusPassed        Status = "passed"
	StatusFailed        Status = "failed"
	StatusBlocked       Status = "blocked"
	StatusNotRun        Status = "not_run"
	StatusNotApplicable Status = "not_applicable"
)

// CountsAsPassing is true only for Passed. Blocked and Not run never count.
func (s Status) CountsAsPassing() bool { return s == StatusPassed }

// ParseStatus accepts exactly the five lower-case names.
func ParseStatus(s string) (Status, error) {
	switch Status(s) {
	case StatusPassed, StatusFailed, StatusBlocked, StatusNotRun, StatusNotApplicable:
		return Status(s), nil
	}
	return "", fmt.Errorf("sandbox: %q is not a conformance status", s)
}

// Verdict is the roll-up of a conformance run.
type Verdict string

const (
	VerdictPass       Verdict = "pass"
	VerdictFail       Verdict = "fail"
	VerdictIncomplete Verdict = "incomplete"
	// VerdictReported: fewer than all eleven suites were reported. It is never a pass.
	VerdictReported Verdict = "reported"
)

// SuiteResult is one suite's status.
type SuiteResult struct {
	Suite  string `json:"suite"`
	Status Status `json:"status"`
}

// Suites are the eleven suites of unified spec 9.12.
func Suites() []string {
	return []string{"schema", "signature_replay", "cross_tenant", "principal_delegation", "prompt_injection", "target_resolution", "concurrency_revocation", "connector_retry_late_send", "unknown_recovery", "record_integrity", "write_boundary"}
}

// SummariseSuites: any Failed is Fail. Otherwise, unless all eleven suites are present, the answer is Reported (never a pass, however many passed). With all eleven present, any Blocked or
// Not run, or nothing applicable, is Incomplete; otherwise Pass.
func SummariseSuites(rs []SuiteResult) Verdict {
	passed := 0
	incomplete := false
	seen := map[string]bool{}
	for _, r := range rs {
		seen[r.Suite] = true
		switch r.Status {
		case StatusFailed:
			return VerdictFail
		case StatusPassed:
			passed++
		case StatusNotApplicable:
		default:
			incomplete = true
		}
	}
	if len(seen) != len(Suites()) {
		return VerdictReported
	}
	if incomplete || passed == 0 {
		return VerdictIncomplete
	}
	return VerdictPass
}

// Fill returns all eleven suites in their fixed order: a suite not reported counts as Not run. A suite reported twice, or one that is not one of the eleven, is refused.
func Fill(rs []SuiteResult) ([]SuiteResult, error) {
	got := map[string]Status{}
	for _, r := range rs {
		if _, ok := got[r.Suite]; ok {
			return nil, fmt.Errorf("sandbox: suite %q reported twice", r.Suite)
		}
		got[r.Suite] = r.Status
	}
	out := make([]SuiteResult, 0, len(Suites()))
	for _, n := range Suites() {
		st, ok := got[n]
		if !ok {
			st = StatusNotRun
		}
		out = append(out, SuiteResult{Suite: n, Status: st})
		delete(got, n)
	}
	for n := range got {
		return nil, fmt.Errorf("sandbox: %q is not one of the eleven suites", n)
	}
	return out, nil
}
