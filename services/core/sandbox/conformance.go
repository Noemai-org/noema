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

// SummariseSuites: any Failed is Fail; otherwise any Blocked or Not run, or nothing applicable, is Incomplete; otherwise Pass.
func SummariseSuites(rs []SuiteResult) Verdict {
	passed := 0
	incomplete := false
	for _, r := range rs {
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
	if incomplete || passed == 0 {
		return VerdictIncomplete
	}
	return VerdictPass
}
