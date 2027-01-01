# personpage

Date: 2026-12-31 · Status: first slice, the pure connection rules; no route, store or page yet

## What this is for

The backend of the Principal's page (design v3.3 section 8). `connection/` holds the rules of one person's connection of one agent: connect with nothing preselected, pause, resume with a fresh bound proof, narrow, Always ask me, disconnect, and the effect of an unrecognised or a verified key change.

## Tasks and requirements

PGE-02; REQ-PGE-003; INV-12, AGENT-10 (identity from the session, never a body), AGENT-16 (no limit in code), E8, E26.

## What it does not do

No clock, store, route or limit: the caller passes the time, the freshness age of a sign-in proof (zero refuses, never a default) and the enterprise ceiling, and writes each returned `Change` (who, what, before, after) to the Record. Error values are package-local until the routes map them to codes of `/contracts/errors`.

## How to run its tests

```
cd services/core && go test ./personpage/...
```

## Review fixes (2027-01-01)

- An operator pause leaves a stop, an unrecognised-key-change break and a security hold as they are (E8).
- `SetExpiry` and `AcceptOffer` need a fresh sign-in proof bound to that one action (`set_expiry`, `accept_offer`), fresh within a configured age (zero refuses). Only the person can do either, and not on a connection an organisation stopped, a key change broke, or that is disconnected.
- Seven hand mutants were run and all were caught: the operator-pause guard cut to each of its two halves, no proof check in either method, no ceiling check on an accepted offer, an operator allowed to set an expiry, and a zero freshness age allowed.
- New change names `CONNECTION_EXPIRY_SET` and `CONNECTION_OFFER_ACCEPTED`; registering them as Record event types is a separate record-event version PR.
