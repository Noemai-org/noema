# services/core/platform/signoutage

Date: 2026-12-25 · Status: built, tested (SEC-24, A2133)

## What this is for

The port through which work that a signing failure refused is reported: a tenant and a class of work, nothing else (no secret, no key, no provider text). The Record appender, Trust's writer, Execution's controller and sweeper call it where a signing failure already refuses their work; `record/outage` implements it over the database and writes the one `SIGNING_OUTAGE_RECOVERED` Record event after recovery (record-event.v4 minor 4.16).

## Tasks and requirements

- SEC-24 (A2133, A2018, A2139). REQ-AUD-001, REQ-SEC-001; INV-07; AGENT-13, AGENT-16.

## What is done

- `Class` and `Classes()`: the closed set `GRANT_ISSUANCE`, `DECISION_RECORD_SIGNING`, `RECEIPT_SIGNING`, `RECORD_APPEND_SIGNING`, equal to the contract's `SigningRefusedCounts` (a test reads the contract).
- `Port`: `Refused`, `Recovered`, `Settle`. A nil `Port` reports nothing.

## How to run its tests

`cd services/core && go test ./platform/signoutage/...`

## What is not done

No implementation here: `record/outage` is the one implementation. No class for a confirmation request: no confirmation request is signed in this tree yet (A2009).
