# Session 2026-12-07 · BEN-03 (A1001, webhook and watch_deadline drivers)

## Session summary
- What changed: `watch_deadline:pass` is driven when `--watch-deadline-timeout-s` is given: the runner reads the case's reconstruction until the Record holds `WATCH_CLOSED`, else `WATCH_DEADLINE_NOT_OBSERVED`. Stacked on noema#1417.
- Webhook: the driver already existed (A667, A682). It needs only IL's `--webhook-payloads`; FE's file (noema#957) is the shape `read_payloads` accepts.
- Why: A1001. No clock of the core is moved (REQ-TST-006); the A1017 clock is for the mock services only.
- Risks: each read while waiting is a RECORD_ACCESSED; every one is in `requests.jsonl`, so the expected count stays derived. Read interval 5 s.
- Tests added: `benchmark/runner/test_watch_deadline.py` (REQ-BEN-002, REQ-VER-004).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL's Outcome watch (`services/core/outcome/watch` holds only `doc.go` on main) must close watches before any such case can pass.
- Open questions: how long a journeys run may wait (IL, with the deadline the synthetic pack gives).
- Still blocked: BEN-TMO-0010 also needs `DELAYED_SETTLEMENT` on `mock-switch`, which this build cannot reach.
