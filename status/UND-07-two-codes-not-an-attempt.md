# UND-07 · two-codes-not-an-attempt (28 Dec 2026)

Follow-up to the review on noema#1684 (carried by #1830, merged). One table case: a REJECT with the reason codes OUT_OF_SCOPE and NOT_AUTHORIZED is not a prohibited attempt. Test only; the code was right. The mutant `len(p.Reasons) > 1 ||` in `attempts.go` now fails the test (run by hand).

Files: `services/core/platform/alerting/attempts_test.go`, the status file
Tests: `go test ./platform/alerting` passes on the code and fails on the hand mutant. The paged-read gap from Codex on noema#1684 is not done here
Review items not answered by this PR stay with their owners on noema#1684.
