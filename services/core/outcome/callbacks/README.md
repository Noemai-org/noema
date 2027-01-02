# services/core/outcome/callbacks

Date: 2027-01-02 · Status: deliverer built with ports; no production wiring yet

## What this is for

The callback events of a held or handed-off action (`outcome-updated.v2`): `action.held`, `action.hold_released`, `action.hold_refused`, `action.hold_expired`, `action.handed_off`. A notification is information, never authority: it never releases, refuses or changes a hold.

## Requirements

REQ-VER-005, REQ-API-006, REQ-SEC-009; INV-30; AGENT-09, AGENT-13, AGENT-16. Task ING-23 (OUT-05 stays the owner of the `outcome.updated` verdict callback).

## What is done

- `Deliverer.Deliver`: reads the Record first (`ErrNotRecorded`, nothing sent otherwise); derives `event_id` from the Record event id, so every attempt and every offer carries the same one; sends the same signed bytes on each attempt; retries a timeout, a network error, a 5xx and a 429 up to the budget; stops at a other 4xx (`ErrRefused`); marks an accepted event in the sent so it is not sent again.
- `Summary`: the summary is a template over the kind and one hold-reason word; no operator text can reach it (`Fact` has no free-text member).
- `Config`: `RetryBudget` and `Timeout` are config fields with **no default** (`New` refuses a value that is not positive). No backoff is chosen here: the caller decides when to offer the fact again.
- Tests: `deliver_test.go` (Record-first, same event id on retry, one expired notice, budget, refusal, template-only summary, no defaults, a valid v2 body per kind).

## What is not done

- The production `Poster` (over `platform/egress`), `Sent` (a table, a migration) and `Signer`. The key handling of the callback signature is an [OPEN] decision; the port takes the canonical bytes and returns a key id and a value.
- The reader that turns ACTION_HELD, HOLD_* and HANDOFF_OPENED Record events into `Fact`s (the hold writer is Trust's, R16).
- Founder values for the budget and the timeout.

## How to run its tests

`cd services/core && go test -race ./outcome/callbacks/`
