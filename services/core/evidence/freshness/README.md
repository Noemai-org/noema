# services/core/evidence/freshness

Date: 2026-12-06 · Status: built and unit-tested; used by `layer` for the limit, the refresh session is not yet called

## What this is for

An evidence item is only usable while it is fresh. This package computes the effective freshness limit (the strictest of the source's limit, the trust profile's limit and an optional per-source override, and which of them set it), checks an item's age against it, and runs one evaluation (`Session`) in which a stale source is re-read at most once.

## Tasks and requirements

- EVD-02 – Effective freshness measured from `read_at`; one refresh per source; UNAVAILABLE on failure – Ready (tasks.csv; `status/EVD-02.md` says slice 1)
- PERD REQ: REQ-CTX-003. SoT: INV-16, INV-21, INV-23.

## What is done

- `Effective(Limits)` returns the limit and `limit_set_by`; `Check(readAt, now, limit)` is STALE only when older than the limit, so exactly at the limit is fresh (PERD 21.1).
- `Session.Ensure`: one refresh per source; a failed, still-stale or unrecordable refresh makes the source UNAVAILABLE and returns no item; `EVIDENCE_REFRESHED` goes to a `Sink` before the refreshed item is used; a refreshed item is checked against the current clock and limit (INV-16).
- No freshness value is set here: limits come from the pack. `layer.effectiveLimit` delegates to `Effective`.

## What is not done

- No other package calls `Session` or implements `Sink` (grep of imports). The `Sink` that appends `EVIDENCE_REFRESHED` to the chain, and the call from Trust's read path, are the next slice per `status/EVD-02.md`.
- `doc.go` says "empty boundary package" and "stricter of the source's limit and the profile's" (stale; not edited).

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. Must never relax a freshness limit; time only via `platform/clock`. Read retry budget is 0 beyond this one refresh (OD-P-112 stays open; agents never set a budget, AGENT-16).

## What it needs

The read path that calls `Session`; a `Sink` adapter on the Record.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/layer` | imports `Effective` | [../layer](../layer/README.md) |
| `evidence/readhostility` | records the no-retry behaviour | [../readhostility](../readhostility/README.md) |
| Status note | slice history | [EVD-02](../../../../status/EVD-02.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/freshness/`.

## Sources and gaps

Read: `freshness.go`, `doc.go`, `status/EVD-02.md`, tasks.csv, grep of importers. This folder had no README before.
