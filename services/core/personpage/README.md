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
