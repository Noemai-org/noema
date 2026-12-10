# packs/fintech/routing

Date: 2026-12-06 · Status: one data file (priority routing), in use and pinned; the routing allowlist is still inside `fintech_v1.json`

## What this is for
When a case is escalated, someone must decide how urgent it is and which internal queue owns it. `priority_routing.v1.json` maps each SLA (service-level) phase the pack names to a priority (`HIGH`, `NORMAL` or `LOW`) and an owner queue taken from the pack's routing allowlist. The core reads the table as data. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-09 – in tasks.csv: "acct pack v1: acct.cap.update_contact_channel (GUARDED_UPDATE)", Unassessed. `status/PCK-09.md` and the old README use PCK-09 for this table (ruling A644, interim). The two disagree.
- PCK-01 – Fintech pack v1 rewritten – Done (tasks.csv); owns the allowlist in `fintech_v1.json`.
- REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-NFR-005 (old README); PERD 23.5 (priority derives from the phase).

## What is done
- `priority_routing.v1.json`: id `fin.priority_routing`, version 1, label SYNTHETIC. Every phase must have an entry; packcheck fails a pack that misses one (A660, interim) and `Lookup` for an unlisted phase returns the zero entry and false, never a silent `NORMAL`.
- Schema: [`../../schemas/priority_routing.v1.json`](../../schemas/priority_routing.v1.json). Pinned in the manifest with kind `priority_routing` (at most one). Read through `services/core/platform/priorityrouting` from bytes `platform/packload` verified.

## What is not done
- The values are SYNTHETIC and not a Founder-approved policy (the file says so).
- The routing allowlist and `handoff_routes` stay in `fintech_v1.json`; no separate file.

## Blockers and constraints
- Rulings A644 and A660 are interim, relayed, not yet committed (per the old README); AGENT-16 for values.
- Editing the file means updating its SHA-256 in the manifest. Protected path: `/packs/` in [`.github/CODEOWNERS`](../../../.github/CODEOWNERS).

## What it needs
- A Founder decision on the values; a committed record of A644 and A660.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Schema | Shape of the table | [`../../schemas/priority_routing.v1.json`](../../schemas/priority_routing.v1.json) |
| Manifest | Pins the file | [`../manifest.v2.json`](../manifest.v2.json) |
| Reader | Looks up a phase | [`../../../services/core/platform/priorityrouting`](../../../services/core/platform/priorityrouting) |
| Pack loader | Verifies bytes | [`../../../services/core/platform/packload`](../../../services/core/platform/packload) |
| packcheck | Checks every phase has an entry | [`../../../tools/packcheck`](../../../tools/packcheck) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate`. Go: `cd services/core && go test ./platform/priorityrouting ./platform/packload`. Not run in this session.

## Sources and gaps
- Read: the old README, the JSON header, `status/PCK-09.md` (first lines), tasks.csv, `git log`.
- Not established: whether A644 and A660 are now committed.
