# services/core/evidence/noticerelay

Date: 2026-12-24 · Status: built; wired in `cmd/core` through `evidence/notices`

## What this is for

The client that pulls the notices an enterprise's sources sent to the webhook relay (`GET /v1/deliveries`, DEC-2026-10-16 E6). The core dials out; the relay never reaches the core, so the core has no route for notices. The relay checks each signature and its age; this client checks the form, the size and the hash of what it gets, and reads nothing out of a body.

It is here and not under `adapters/` because the relay is Noema's own part and not a target system, and because `adapters/` can be reached from neither `cmd/core` (golint `import-adapters`) nor a new `evidence` package without an exemption in the neutrality guard's configuration, which is a ruling's to give (A949, A1225).

## Tasks and requirements

- OUT-04 · REQ-API-008 · INV-19, INV-20 · AGENT-16 (no bound has a default).

## How it fails

Every failure takes nothing: `ErrTooLarge` (the answer is over the configured bound), `ErrRefused` (the credential), `ErrAnswer` (not in the relay's form, out of order, or a body that is not the one the relay hashed), `ErrUnavailable` (everything else, a redirect included). No error names a body, a token or an address. The client does not retry: its caller asks again at its next poll.

## Limits

- The size bound must hold the largest single delivery the relay keeps (its body in base64). One that does not fit stops the pulling at that delivery, with a warning at each poll; it is never skipped.
- The relay keeps its deliveries in its own process. If only the relay restarts, its numbering starts again and a running core asks for numbers past it until the core starts again. The time of the wait still ends the wait.

## How to run its tests

From `services/core/`: `go test ./evidence/noticerelay/`.
