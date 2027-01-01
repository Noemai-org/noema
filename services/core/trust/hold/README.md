# trust/hold

What it does: the ceiling on held actions (per tenant, per principal) and the maximum age of a hold. A pure decision; the caller counts and passes limits. No default values in code.

REQs: REQ-TRU-010, REQ-STM-001 (TRU-14; A2381 O4). SoT §23.3.

Run its tests: `cd services/core && go test ./trust/hold/`.

Approved values (Founder, 31 Dec 2026): 100 per tenant, 10 per principal, 60 minutes. They belong to the deployment's configuration and to tests, never to this package.

## The held-event cap (Founder ruling of 1 Jan 2027)
`EventLimits.MaxEventsPerHold` is the most events one hold may carry. It has no default in code, so an unset cap admits nothing (`AdmitEvent`, reason `hold_event_cap_full`). It is not wired into any route. Tests inject SYNTHETIC numbers. Tests: `eventcap_test.go` (REQ-TRU-010, REQ-STM-001).
