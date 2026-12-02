# Session 2026-12-01 21:40 WAT · AMB-05 (A808: the order of the clarification times)

## Session summary
- What changed (PR link: #1133): `packcheck` refuses a pack whose three clarification times are not in the order options expiry < dormancy < expiry, and one whose expiry is above 259200000 ms (`check_clarification_times`, called with the schema and routing checks). Only the order and the ceiling are checked; the values are the pack's (A803), and a missing member stays the schema's finding.
- Why: A808 (trust-limits.v3 approved; the order and the ceiling).
- Tests added (REQ-AMB-006; AGENT-16): `ClarificationTimes` (four tests). Red `ClarificationTimes` failed for the missing function; the fragments were then corrected to the member names the messages carry. Hand mutants: 3 run, 3 killed (options may equal dormancy, dormancy may equal expiry, the ceiling off by one).
- Risks, debt, conflicts: the Go loader does not check the order (A808 names packcheck only); `lapse.FromLimits` (#1099) refuses non-positive and out-of-order values where the timer is built.

## Pre-work for the next agent
- Exact next step: none here.
