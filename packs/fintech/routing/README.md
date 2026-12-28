# packs/fintech/routing

Date: 2026-12-26 · Status: empty (README only); the routing allowlist and `handoff_routes` are inside `fintech_v1.json`

## What this is for
A pack that has a clock may map each phase of that clock to a priority and an owner queue (kind `priority_routing`, at most one file). The fintech pack has no clock: its only one started from a record of the enterprise's case system, and the POC has no case system (ruling A2309, 26 Dec 2026). So this folder holds no table and the manifest lists none.

## What still routes
A handoff goes to Noema's own console (A2043). Which team it is shown to comes from `handoff_routes` in [`../../fintech_v1.json`](../../fintech_v1.json), and only a queue of the pack's `routing_allowlist` may be named.

## If a table is added again
- Schema: [`../../schemas/priority_routing.v1.json`](../../schemas/priority_routing.v1.json). Every phase of the pack's clock needs an entry, and packcheck fails a pack that misses one (`tools/packcheck/test_priority_routing.py`, on the fixture pack in [`../../fixtures/workitems/`](../../fixtures/workitems/README.md)).
- The values are a Founder's (AGENT-16), and the file is pinned in [`../manifest.v3.json`](../manifest.v3.json).
