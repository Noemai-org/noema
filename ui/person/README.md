# ui/person

Date: 2026-12-31 · Status: the data layer of the Principal's pages (screen registry and copy); no page is rendered yet

## What this is for

The Principal's pages (`/me/*`, design v3.2 section 8): Home, Requests, the confirmation page, Connected agents (with the connect screen), Permissions (with the offer screen), Activity, and Profile and security. This folder holds the two layers a redesign replaces without touching behaviour (design 11A): the screen registry (`registry.json`) and the one copy file of this surface (`copy.en.json`).

## Tasks and requirements

- Tasks PGE-01 to PGE-03 (change request CR-2026-12-31-product-design-v3-1; see `status/HO-person-pages.md`).
- Design v3.2 sections 8, 11A, 11B and 12A; tests E34, E40, E41, E42, E46, E47, E49 (section 14) and the confirmation-page rules of 8.4.

## What is done

- `registry.json`: nine screens, each with route, permission, parts and **all ten states** (normal, loading, empty, unavailable, stale, denied, refused, held, long-running, narrow), every state with an action that goes somewhere (E34). The confirmation page adds the states of 8.4: pick a target, none of these, decline, recorded, committed, sent, checking, done, not done, expired, changed, another device.
- `copy.en.json`: every word of the surface as a key. Contract-given words (reason labels, hold reasons, advice) are not in it; they come from the backend.
- `../test/person-registry.test.mjs`: the checks above, caught by 14 hand mutants.

## What is not done

- No page is rendered: the shared tokens and parts are IO's foundation, which has not landed (the `ui/design` pack is [noema#2064](https://github.com/Noemai-org/noema/pull/2064), open). Pages are built on this registry when it does.
- No backend: the confirmation rendering contract and routes, the standing permission and withdrawal routes, and the security report route are not built here (see the status file).
- No sign-in, password, MFA or recovery screen exists or will: the person signs in with the enterprise's own provider (A2305).

## Blockers and constraints

- Founder-owned values (limits, expiries, session lengths) appear nowhere in this folder; a screen shows what the backend gives.
- No text an agent wrote is ever shown on the confirmation page (8.4); the copy file holds presentation words only.

## What it needs

- IO's tokens and parts; the contracts for the confirmation packet, standing permissions and the security report (none exists on `main`).

## Works with

| Folder | Relationship | Link |
|---|---|---|
| ui/design (open pack) | part and token names to follow | [noema#2064](https://github.com/Noemai-org/noema/pull/2064) |
| ui/test | the checks | [person-registry.test.mjs](../test/person-registry.test.mjs) |

## How to run its tests

```
cd ui && node --test test/person-registry.test.mjs
```
